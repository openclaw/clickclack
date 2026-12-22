package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

type channelDeletionQueries interface {
	OtherChannelExists(context.Context, string) (bool, error)
	HasExternalChannelQuotes(context.Context, sql.NullString) (bool, error)
	AudienceCurrentRecipients(context.Context, string) ([]string, error)
	CountChannelMessages(context.Context, sql.NullString) (int64, error)
	DeleteExclusiveChannelUploads(context.Context, sql.NullString) ([]string, error)
	DeleteArchivedChannel(context.Context, string) (int64, error)
	CountChannelEvents(context.Context, sql.NullString) (int64, error)
}

type ChannelDeletion struct {
	Recipients    []string
	StoragePaths  []string
	AuditMetadata string
}

func DeleteChannel(ctx context.Context, q channelDeletionQueries, ch store.Channel, input store.DeleteChannelInput) (ChannelDeletion, error) {
	if ch.ID != input.ConfirmChannelID || ch.Name != input.ConfirmName {
		return ChannelDeletion{}, fmt.Errorf("%w: confirm the current channel ID and name", store.ErrChannelDeletion)
	}
	if ch.ArchivedAt == nil {
		return ChannelDeletion{}, fmt.Errorf("%w: archive the channel first", store.ErrChannelDeletion)
	}
	if ch.Name == store.GuestChannelName || ch.ExternalManaged || ch.ExternalRef != nil {
		return ChannelDeletion{}, fmt.Errorf("%w: guest and externally mapped channels are protected", store.ErrChannelDeletion)
	}
	other, err := q.OtherChannelExists(ctx, ch.ID)
	if err != nil {
		return ChannelDeletion{}, err
	}
	if !other {
		return ChannelDeletion{}, fmt.Errorf("%w: cannot delete the last channel", store.ErrChannelDeletion)
	}
	id := sql.NullString{String: ch.ID, Valid: true}
	quoted, err := q.HasExternalChannelQuotes(ctx, id)
	if err != nil {
		return ChannelDeletion{}, err
	}
	if quoted {
		return ChannelDeletion{}, fmt.Errorf("%w: messages are quoted outside the channel", store.ErrChannelDeletion)
	}
	recipients, err := q.AudienceCurrentRecipients(ctx, ch.ID)
	if err != nil {
		return ChannelDeletion{}, err
	}
	if len(recipients) == 0 {
		return ChannelDeletion{}, store.ErrWorkspaceOwnerRequired
	}
	messages, err := q.CountChannelMessages(ctx, id)
	if err != nil {
		return ChannelDeletion{}, err
	}
	paths, err := q.DeleteExclusiveChannelUploads(ctx, id)
	if err != nil {
		return ChannelDeletion{}, err
	}
	affected, err := q.DeleteArchivedChannel(ctx, ch.ID)
	if err != nil {
		return ChannelDeletion{}, err
	}
	if affected != 1 {
		return ChannelDeletion{}, store.ErrChannelDeletion
	}
	events, err := q.CountChannelEvents(ctx, id)
	if err != nil {
		return ChannelDeletion{}, err
	}
	metadata, err := json.Marshal(map[string]any{"name": ch.Name, "messages": messages, "uploads": len(paths), "events": events})
	if err != nil {
		return ChannelDeletion{}, err
	}
	return ChannelDeletion{Recipients: recipients, StoragePaths: paths, AuditMetadata: string(metadata)}, nil
}
