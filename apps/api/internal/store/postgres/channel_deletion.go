package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/internal/sqlstore"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

func (s *Store) DeleteChannel(ctx context.Context, input store.DeleteChannelInput) ([]store.PendingUploadCleanup, store.Event, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, store.Event{}, err
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	workspaceID, err := q.GetChannelWorkspace(ctx, input.ChannelID)
	if err != nil {
		return nil, store.Event{}, err
	}
	_, err = q.ChannelDeletionOwner(ctx, storedb.ChannelDeletionOwnerParams{WorkspaceID: workspaceID, UserID: input.ActorUserID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.Event{}, store.ErrWorkspaceOwnerRequired
	}
	if err != nil {
		return nil, store.Event{}, err
	}
	if err := requireNoModerationBlockTx(ctx, tx, workspaceID, input.ActorUserID); err != nil {
		return nil, store.Event{}, err
	}
	if _, err := q.LockChannelForUpdate(ctx, input.ChannelID); err != nil {
		return nil, store.Event{}, err
	}
	if err := q.LockChannelUploads(ctx, sql.NullString{String: input.ChannelID, Valid: true}); err != nil {
		return nil, store.Event{}, err
	}
	row, err := q.GetChannel(ctx, input.ChannelID)
	if err != nil {
		return nil, store.Event{}, err
	}
	deletion, err := sqlstore.DeleteChannel(ctx, q, storeChannelFromGetChannel(row), input)
	if err != nil {
		return nil, store.Event{}, err
	}
	cleanups, err := queueUploadCleanups(ctx, q, workspaceID, deletion.StoragePaths)
	if err != nil {
		return nil, store.Event{}, err
	}
	if err := q.RecordChannelDeletionAudit(ctx, storedb.RecordChannelDeletionAuditParams{
		ID: newID("aud"), WorkspaceID: workspaceID, ActorUserID: input.ActorUserID,
		ChannelID: input.ChannelID, MetadataJson: deletion.AuditMetadata, CreatedAt: now(),
	}); err != nil {
		return nil, store.Event{}, err
	}
	event, err := insertEventWithRecipients(ctx, tx, workspaceID, "", "channel.deleted", nil, map[string]string{"channel_id": input.ChannelID}, deletion.Recipients)
	if err != nil {
		return nil, store.Event{}, err
	}
	if err := q.DeleteChannelEvents(ctx, sql.NullString{String: input.ChannelID, Valid: true}); err != nil {
		return nil, store.Event{}, err
	}
	return cleanups, event, tx.Commit()
}
