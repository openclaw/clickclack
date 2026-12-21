package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func (s *Store) ListAppInstallations(ctx context.Context, workspaceID, requesterID string) ([]store.AppInstallation, error) {
	if err := s.requireMembership(ctx, workspaceID, requesterID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, appInstallationSelect()+`
		WHERE workspace_id = $1 AND revoked_at IS NULL
		ORDER BY app_slug, created_at, id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAppInstallations(rows)
}

func (s *Store) CreateAppInstallation(ctx context.Context, input store.CreateAppInstallationInput) (store.AppInstallation, error) {
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	appSlug := slug(input.AppSlug)
	if workspaceID == "" {
		return store.AppInstallation{}, errors.New("workspace_id is required")
	}
	if appSlug == "" {
		return store.AppInstallation{}, errors.New("app_slug is required")
	}
	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		displayName = appSlug
	}
	if len(displayName) > 80 {
		return store.AppInstallation{}, errors.New("display_name is too long")
	}
	botUserID := strings.TrimSpace(input.BotUserID)
	if botUserID == "" {
		return store.AppInstallation{}, errors.New("bot_user_id is required")
	}
	createdBy := strings.TrimSpace(input.CreatedBy)
	setupNonce, err := store.NormalizeSetupNonce(input.SetupNonce)
	if err != nil {
		return store.AppInstallation{}, err
	}
	config := input.Config
	if config == nil {
		config = map[string]any{}
	}
	configJSON, err := json.Marshal(config)
	if err != nil {
		return store.AppInstallation{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.AppInstallation{}, err
	}
	defer tx.Rollback()
	if setupNonce != "" {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, "clickclack.app-installation-setup."+createdBy, setupNonce); err != nil {
			return store.AppInstallation{}, err
		}
	}
	if err := requireWorkspaceManagerTx(ctx, tx, workspaceID, createdBy); err != nil {
		return store.AppInstallation{}, err
	}
	if _, err := lockActiveWorkspaceBotTx(ctx, tx, workspaceID, botUserID); err != nil {
		return store.AppInstallation{}, err
	}
	if setupNonce != "" {
		existing, replayErr := scanAppInstallation(tx.QueryRowContext(
			ctx,
			appInstallationSelect()+` WHERE created_by = $1 AND setup_nonce = $2 FOR UPDATE`,
			createdBy,
			setupNonce,
		))
		if replayErr == nil {
			existingConfigJSON, marshalErr := json.Marshal(existing.Config)
			if marshalErr != nil {
				return store.AppInstallation{}, marshalErr
			}
			if existing.WorkspaceID != workspaceID ||
				existing.AppSlug != appSlug ||
				existing.DisplayName != displayName ||
				existing.BotUserID != botUserID ||
				existing.RevokedAt != nil ||
				string(existingConfigJSON) != string(configJSON) {
				return store.AppInstallation{}, store.ErrSetupNonceConflict
			}
			return existing, tx.Commit()
		}
		if !errors.Is(replayErr, sql.ErrNoRows) {
			return store.AppInstallation{}, replayErr
		}
	}
	installation := store.AppInstallation{
		ID:          newID("app"),
		WorkspaceID: workspaceID,
		AppSlug:     appSlug,
		DisplayName: displayName,
		BotUserID:   botUserID,
		Config:      config,
		CreatedBy:   createdBy,
		CreatedAt:   now(),
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO app_installations (id, workspace_id, app_slug, display_name, bot_user_id, config_json, created_by, setup_nonce, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		installation.ID,
		installation.WorkspaceID,
		installation.AppSlug,
		installation.DisplayName,
		installation.BotUserID,
		string(configJSON),
		sqlOptionalText(installation.CreatedBy),
		setupNonce,
		installation.CreatedAt,
	)
	if err != nil {
		return store.AppInstallation{}, err
	}
	return installation, tx.Commit()
}

func (s *Store) RevokeAppInstallation(ctx context.Context, installationID, requesterID string, options store.RevokeAppInstallationOptions) (store.RevokeAppInstallationResult, error) {
	installationID = strings.TrimSpace(installationID)
	if installationID == "" {
		return store.RevokeAppInstallationResult{}, errors.New("installation_id is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.RevokeAppInstallationResult{}, err
	}
	defer tx.Rollback()
	if options.DeleteBot {
		var botUserID string
		if err := tx.QueryRowContext(ctx, `
			SELECT bot_user_id
			FROM app_installations
			WHERE id = $1`, installationID).Scan(&botUserID); err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		if err := lockBotLifecycleTx(ctx, tx, botUserID); err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
	}
	installation, err := scanAppInstallation(tx.QueryRowContext(ctx, appInstallationSelect()+` WHERE id = $1 FOR UPDATE`, installationID))
	if err != nil {
		return store.RevokeAppInstallationResult{}, err
	}
	if err := requireWorkspaceManagerTx(ctx, tx, installation.WorkspaceID, requesterID); err != nil {
		return store.RevokeAppInstallationResult{}, err
	}
	result := store.RevokeAppInstallationResult{Installation: installation}
	if options.DeleteBot {
		deleted, counts, err := s.deleteBotTx(ctx, tx, installation.BotUserID, requesterID)
		if err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		if result.Installation.RevokedAt == nil {
			result.Installation.RevokedAt = &deleted.DeletedAt
		}
		result.Revoked.SlashCommands = counts.slashCommands
		result.Revoked.EventSubscriptions = counts.eventSubscriptions
		result.Revoked.BotTokens = counts.botTokens
		result.DeletedBot = &deleted
		if err := tx.Commit(); err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		return result, nil
	}
	if installation.RevokedAt != nil {
		if err := tx.Commit(); err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		return result, nil
	}
	if options.RevokeBotTokens {
		bot, err := scanUser(tx.QueryRowContext(ctx, `
			SELECT id, kind, owner_user_id, display_name, handle, avatar_url, created_at
			FROM users
			WHERE id = $1`, installation.BotUserID))
		if err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		if err := requireBotTokenManagerTx(ctx, tx, installation.WorkspaceID, bot, requesterID); err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
	}
	revokedAt := now()
	count, err := revokeRows(ctx, tx, `UPDATE app_installations SET revoked_at = $1 WHERE id = $2 AND revoked_at IS NULL`, revokedAt, installationID)
	if err != nil {
		return store.RevokeAppInstallationResult{}, err
	}
	if count != 1 {
		return store.RevokeAppInstallationResult{}, errors.New("app installation changed during revoke")
	}
	if options.RevokeSlashCommands {
		count, err = revokeRows(ctx, tx, `UPDATE slash_commands SET revoked_at = $1 WHERE app_installation_id = $2 AND revoked_at IS NULL`, revokedAt, installationID)
		if err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		result.Revoked.SlashCommands = count
	}
	if options.RevokeEventSubscriptions {
		count, err = revokeRows(ctx, tx, `UPDATE event_subscriptions SET revoked_at = $1 WHERE app_installation_id = $2 AND revoked_at IS NULL`, revokedAt, installationID)
		if err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		result.Revoked.EventSubscriptions = count
	}
	if options.RevokeBotTokens {
		count, err = revokeRows(ctx, tx, `UPDATE bot_tokens SET revoked_at = $1 WHERE workspace_id = $2 AND bot_user_id = $3 AND revoked_at IS NULL`, revokedAt, installation.WorkspaceID, installation.BotUserID)
		if err != nil {
			return store.RevokeAppInstallationResult{}, err
		}
		result.Revoked.BotTokens = count
	}
	result.Installation.RevokedAt = &revokedAt
	if err := tx.Commit(); err != nil {
		return store.RevokeAppInstallationResult{}, err
	}
	return result, nil
}

func revokeRows(ctx context.Context, tx *sql.Tx, query string, args ...any) (int, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (s *Store) getAppInstallation(ctx context.Context, installationID string) (store.AppInstallation, error) {
	return scanAppInstallation(s.db.QueryRowContext(ctx, appInstallationSelect()+` WHERE id = $1`, installationID))
}

func appInstallationSelect() string {
	return `SELECT id, workspace_id, app_slug, display_name, bot_user_id, config_json, created_by, created_at, revoked_at FROM app_installations`
}

func scanAppInstallations(rows *sql.Rows) ([]store.AppInstallation, error) {
	out := []store.AppInstallation{}
	for rows.Next() {
		installation, err := scanAppInstallation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, installation)
	}
	return out, rows.Err()
}

func scanAppInstallation(row scanner) (store.AppInstallation, error) {
	var installation store.AppInstallation
	var configJSON string
	var createdBy, revokedAt sql.NullString
	if err := row.Scan(
		&installation.ID,
		&installation.WorkspaceID,
		&installation.AppSlug,
		&installation.DisplayName,
		&installation.BotUserID,
		&configJSON,
		&createdBy,
		&installation.CreatedAt,
		&revokedAt,
	); err != nil {
		return store.AppInstallation{}, err
	}
	if createdBy.Valid {
		installation.CreatedBy = createdBy.String
	}
	if revokedAt.Valid {
		installation.RevokedAt = &revokedAt.String
	}
	if err := json.Unmarshal([]byte(configJSON), &installation.Config); err != nil {
		return store.AppInstallation{}, err
	}
	if installation.Config == nil {
		installation.Config = map[string]any{}
	}
	return installation, nil
}
