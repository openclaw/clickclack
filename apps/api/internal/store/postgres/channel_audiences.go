package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

func requireChannelAudienceOwner(ctx context.Context, tx *sql.Tx, channelID, userID string) (string, error) {
	q := storedb.New(tx)
	workspaceID, err := q.GetChannelWorkspace(ctx, channelID)
	if err != nil {
		return "", err
	}
	role, err := memberRoleTx(ctx, tx, workspaceID, userID)
	if err != nil {
		return "", err
	}
	if role != store.WorkspaceRoleOwner {
		return "", store.ErrModerationRestricted
	}
	user, err := q.GetUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if user.Kind != "human" {
		return "", store.ErrModerationRestricted
	}
	if err = requireNoModerationBlockTx(ctx, tx, workspaceID, userID); err != nil {
		return "", err
	}
	return workspaceID, nil
}

func (s *Store) GetChannelAudience(ctx context.Context, channelID, userID string) (store.ChannelAudience, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.ChannelAudience{}, err
	}
	defer tx.Rollback()
	if _, err = requireChannelAudienceOwner(ctx, tx, channelID, userID); err != nil {
		return store.ChannelAudience{}, err
	}
	return readChannelAudience(ctx, storedb.New(tx), channelID)
}

func readChannelAudience(ctx context.Context, q *storedb.Queries, channelID string) (store.ChannelAudience, error) {
	restricted, err := q.GetChannelAudience(ctx, channelID)
	if err != nil {
		return store.ChannelAudience{}, err
	}
	ids, err := q.ListChannelMembers(ctx, channelID)
	if err != nil {
		return store.ChannelAudience{}, err
	}
	if ids == nil {
		ids = []string{}
	}
	return store.ChannelAudience{Restricted: restricted != 0, MemberUserIDs: ids}, nil
}

func (s *Store) SetChannelAudience(ctx context.Context, channelID, userID string, audience store.ChannelAudience) (store.ChannelAudience, store.Event, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	defer tx.Rollback()
	workspaceID, err := requireChannelAudienceOwner(ctx, tx, channelID, userID)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	q := storedb.New(tx)
	if _, err = q.LockChannelAudience(ctx, channelID); err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	channel, err := q.GetChannel(ctx, channelID)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	if channel.Name == store.GuestChannelName {
		return store.ChannelAudience{}, store.Event{}, errors.New("the guest channel audience is protected")
	}
	recipients, err := q.AudienceCurrentRecipients(ctx, channelID)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	ids := slices.Clone(audience.MemberUserIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 1000 {
		return store.ChannelAudience{}, store.Event{}, errors.New("at most 1000 channel members are allowed")
	}
	if !audience.Restricted && len(ids) > 0 {
		return store.ChannelAudience{}, store.Event{}, errors.New("workspace audience cannot have an explicit member list")
	}
	for _, id := range ids {
		role, err := memberRoleTx(ctx, tx, workspaceID, id)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ChannelAudience{}, store.Event{}, errors.New("unknown channel audience member")
		}
		if err != nil {
			return store.ChannelAudience{}, store.Event{}, err
		}
		if role == store.WorkspaceRoleGuest {
			return store.ChannelAudience{}, store.Event{}, errors.New("guests remain restricted to the guest channel")
		}
	}
	restricted := int32(0)
	if audience.Restricted {
		restricted = 1
	}
	if err = q.PutChannelAudience(ctx, storedb.PutChannelAudienceParams{ChannelID: channelID, Restricted: restricted}); err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	if err = q.ClearChannelMembers(ctx, channelID); err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	for _, id := range ids {
		if err = q.AddChannelMember(ctx, storedb.AddChannelMemberParams{ChannelID: channelID, WorkspaceID: workspaceID, UserID: id}); err != nil {
			return store.ChannelAudience{}, store.Event{}, err
		}
	}
	audience.MemberUserIDs = ids
	metadata, err := json.Marshal(map[string]any{"restricted": audience.Restricted, "member_count": len(ids)})
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	if err = q.RecordChannelAudienceAudit(ctx, storedb.RecordChannelAudienceAuditParams{ID: newID("aud"), WorkspaceID: workspaceID, ActorUserID: userID, ChannelID: channelID, MetadataJson: string(metadata), CreatedAt: now()}); err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	// The metadata-only invalidation reaches removed members without granting
	// access to any channel payload after the transaction commits.
	currentRecipients, err := q.AudienceCurrentRecipients(ctx, channelID)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	recipients = append(recipients, currentRecipients...)
	recipients = append(recipients, ids...)
	slices.Sort(recipients)
	recipients = slices.Compact(recipients)
	event, err := insertEventWithRecipients(ctx, tx, workspaceID, "", "channel.audience_updated", nil, map[string]string{"channel_id": channelID}, recipients)
	if err != nil {
		return store.ChannelAudience{}, store.Event{}, err
	}
	return audience, event, tx.Commit()
}
