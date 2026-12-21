package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

func (s *Store) SetBotCommands(ctx context.Context, workspaceID, botUserID string, commands []store.BotCommandInput) ([]store.BotCommand, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return nil, errors.New("workspace_id is required")
	}
	botUserID = strings.TrimSpace(botUserID)
	if botUserID == "" {
		return nil, errors.New("bot_user_id is required")
	}
	normalized, err := store.NormalizeBotCommands(commands)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	qtx := s.q.WithTx(tx)
	if _, err := lockActiveWorkspaceBotTx(ctx, tx, workspaceID, botUserID); err != nil {
		return nil, err
	}
	if _, err := qtx.LockBotCommandSet(ctx, storedb.LockBotCommandSetParams{
		WorkspaceID: workspaceID,
		BotUserID:   botUserID,
	}); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.ErrModerationRestricted
		}
		return nil, err
	}
	if err := requireNoModerationBlockTx(ctx, tx, workspaceID, botUserID); err != nil {
		return nil, err
	}
	if err := qtx.DeleteBotCommandsForBot(ctx, storedb.DeleteBotCommandsForBotParams{
		WorkspaceID: workspaceID,
		BotUserID:   botUserID,
	}); err != nil {
		return nil, err
	}
	timestamp := now()
	for _, command := range normalized {
		if err := qtx.InsertBotCommand(ctx, storedb.InsertBotCommandParams{
			ID:          newID("botcmd"),
			WorkspaceID: workspaceID,
			BotUserID:   botUserID,
			Command:     command.Command,
			Description: command.Description,
			ArgsHint:    command.ArgsHint,
			CreatedAt:   timestamp,
			UpdatedAt:   timestamp,
		}); err != nil {
			return nil, err
		}
	}
	rows, err := qtx.ListBotCommandsForBot(ctx, storedb.ListBotCommandsForBotParams{
		WorkspaceID: workspaceID,
		BotUserID:   botUserID,
	})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	out := make([]store.BotCommand, 0, len(rows))
	for _, row := range rows {
		out = append(out, storeBotCommand(row))
	}
	return out, nil
}

func (s *Store) ListBotCommands(ctx context.Context, workspaceID, requesterID string) ([]store.WorkspaceBotCommand, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return nil, errors.New("workspace_id is required")
	}
	requesterID = strings.TrimSpace(requesterID)
	if requesterID == "" {
		return nil, errors.New("requester_id is required")
	}
	if err := s.requireMembership(ctx, workspaceID, requesterID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListWorkspaceBotCommands(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]store.WorkspaceBotCommand, 0, len(rows))
	for _, row := range rows {
		out = append(out, store.WorkspaceBotCommand{
			ID:          row.ID,
			Command:     row.Command,
			Description: row.Description,
			ArgsHint:    row.ArgsHint,
			Bot: store.BotCommandBot{
				ID:          row.BotUserID,
				Handle:      row.BotHandle,
				DisplayName: row.BotDisplayName,
				AvatarURL:   row.BotAvatarUrl,
			},
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}

func storeBotCommand(row storedb.BotCommand) store.BotCommand {
	return store.BotCommand{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		BotUserID:   row.BotUserID,
		Command:     row.Command,
		Description: row.Description,
		ArgsHint:    row.ArgsHint,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}
