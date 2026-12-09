package postgres

import (
	"context"
	"database/sql"
	"errors"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

func (s *Store) SetPersonalFollowup(ctx context.Context, messageID, userID, scope string, marked bool) (store.Event, error) {
	if scope != "message" && scope != "thread" {
		return store.Event{}, errors.New("scope must be message or thread")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Event{}, err
	}
	defer tx.Rollback()
	msg, err := getMessageTx(ctx, tx, messageID)
	if err != nil {
		return store.Event{}, err
	}
	if err = requireMessageAccessTx(ctx, tx, msg, userID); err != nil {
		return store.Event{}, err
	}
	if msg.ChannelID == "" {
		return store.Event{}, errors.New("follow-up requires a channel message")
	}
	if scope == "thread" && msg.ParentMessageID != nil {
		return store.Event{}, errors.New("thread follow-up requires a root message")
	}
	if marked && msg.DeletedAt != nil {
		return store.Event{}, errors.New("deleted messages cannot be marked for follow-up")
	}
	q := s.q.WithTx(tx)
	if marked {
		err = q.PutPersonalFollowup(ctx, storedb.PutPersonalFollowupParams{UserID: userID, MessageID: messageID, Scope: scope, CreatedAt: now()})
	} else {
		err = q.DeletePersonalFollowup(ctx, storedb.DeletePersonalFollowupParams{UserID: userID, MessageID: messageID, Scope: scope})
	}
	if err != nil {
		return store.Event{}, err
	}
	event, err := insertEventWithRecipients(ctx, tx, msg.WorkspaceID, msg.ChannelID, "followup.updated", nil, map[string]any{"message_id": messageID, "scope": scope, "marked": marked}, []string{userID})
	if err != nil {
		return store.Event{}, err
	}
	return event, tx.Commit()
}

func (s *Store) ListPersonalFollowups(ctx context.Context, workspaceID, userID, before string) (store.FollowupPage, error) {
	if err := s.requireMembership(ctx, workspaceID, userID); err != nil {
		return store.FollowupPage{}, err
	}
	rows, err := s.q.ListPersonalFollowups(ctx, storedb.ListPersonalFollowupsParams{UserID: userID, WorkspaceID: workspaceID, BeforeMessageID: before})
	if err != nil {
		return store.FollowupPage{}, err
	}
	page := store.FollowupPage{Items: []store.PersonalFollowup{}}
	if len(rows) > 100 {
		rows = rows[:100]
		last := rows[len(rows)-1]
		page.NextCursor = last.MessageID + ":" + last.Scope
	}
	for _, row := range rows {
		msg, err := s.GetMessage(ctx, row.MessageID, userID)
		if err != nil {
			// Membership and content authorization are checked on every list, so
			// remembered entries never grant continued access after revocation.
			if errors.Is(err, store.ErrNotWorkspaceMember) || errors.Is(err, store.ErrModerationRestricted) || errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return store.FollowupPage{}, err
		}
		page.Items = append(page.Items, store.PersonalFollowup{Message: msg, Scope: row.Scope, CreatedAt: row.CreatedAt})
	}
	return page, nil
}
