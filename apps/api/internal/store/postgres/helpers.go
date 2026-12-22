package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/openclaw/clickclack/apps/api/internal/requestmeta"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/internal/sqlstore"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (store.User, error) {
	var user store.User
	var owner sql.NullString
	if err := row.Scan(&user.ID, &user.Kind, &owner, &user.DisplayName, &user.Handle, &user.AvatarURL, &user.CreatedAt); err != nil {
		return store.User{}, err
	}
	user.OwnerUserID = stringFromNull(owner)
	return user, nil
}

var (
	idMu      sync.Mutex
	idEntropy = ulid.Monotonic(rand.Reader, 0)
)

func getMessage(ctx context.Context, db *sql.DB, id string) (store.Message, error) {
	return sqlstore.ScanMessage(db.QueryRowContext(ctx, sqlstore.MessageSelect+` WHERE m.id = $1`, id))
}

func getMessageTx(ctx context.Context, tx *sql.Tx, id string) (store.Message, error) {
	return sqlstore.ScanMessage(tx.QueryRowContext(ctx, sqlstore.MessageSelect+` WHERE m.id = $1`, id))
}

func getMessageByClientNonceTx(ctx context.Context, tx *sql.Tx, authorID, nonce string) (store.Message, error) {
	if nonce == "" {
		return store.Message{}, sql.ErrNoRows
	}
	return sqlstore.ScanMessage(tx.QueryRowContext(ctx, sqlstore.MessageSelect+` WHERE m.author_id = $1 AND m.client_nonce = $2`, authorID, nonce))
}

func sameQuotedMessageID(message store.Message, quotedID string) bool {
	if quotedID == "" {
		return message.QuotedMessageID == nil || *message.QuotedMessageID == ""
	}
	return message.QuotedMessageID != nil && *message.QuotedMessageID == quotedID
}

func resolveProfileAvatarURL(ctx context.Context, q *storedb.Queries, userID, avatarURL string) (string, error) {
	if avatarURL != "" {
		return avatarURL, nil
	}
	email, err := q.GetIdentityEmailForUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return store.ResolveAvatarURL("", email), nil
}

func getThreadState(ctx context.Context, db *sql.DB, rootID string) (store.ThreadState, error) {
	row, err := storedb.New(db).GetThreadState(ctx, rootID)
	if err != nil {
		return store.ThreadState{}, err
	}
	return storeThreadStateFromDB(row), nil
}

func lockMessageSequenceTx(ctx context.Context, tx *sql.Tx, kind, id string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, "clickclack.seq."+kind, id)
	return err
}

func updateThreadState(ctx context.Context, tx *sql.Tx, rootID, authorID, createdAt string) (store.ThreadState, error) {
	q := storedb.New(tx)
	row, err := q.GetThreadState(ctx, rootID)
	if err != nil {
		return store.ThreadState{}, err
	}
	state := storeThreadStateFromDB(row)
	ids := append([]string{authorID}, state.LastReplyAuthorIDs...)
	seen := map[string]bool{}
	compact := make([]string, 0, 3)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		compact = append(compact, id)
		if len(compact) == 3 {
			break
		}
	}
	body, _ := json.Marshal(compact)
	if err := q.UpdateThreadState(ctx, storedb.UpdateThreadStateParams{
		LastReplyAt:            sqlText(createdAt),
		LastReplyAuthorIdsJson: string(body),
		RootMessageID:          rootID,
	}); err != nil {
		return store.ThreadState{}, err
	}
	row, err = q.GetThreadState(ctx, rootID)
	if err != nil {
		return store.ThreadState{}, err
	}
	return storeThreadStateFromDB(row), nil
}

func insertEvent(ctx context.Context, tx *sql.Tx, workspaceID, channelID, eventType string, seq *int64, payload any) (store.Event, error) {
	return insertEventWithRecipients(ctx, tx, workspaceID, channelID, eventType, seq, payload, nil)
}

func insertEventWithRecipients(ctx context.Context, tx *sql.Tx, workspaceID, channelID, eventType string, seq *int64, payload any, recipientUserIDs []string) (store.Event, error) {
	return insertEventWithRecipientsAndMentions(ctx, tx, workspaceID, channelID, eventType, seq, payload, recipientUserIDs, nil)
}

func insertEventWithRecipientsAndMentions(ctx context.Context, tx *sql.Tx, workspaceID, channelID, eventType string, seq *int64, payload any, recipientUserIDs, mentionedUserIDs []string) (store.Event, error) {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return store.Event{}, err
	}
	recipients := compactStrings(recipientUserIDs)
	mentions := compactStrings(mentionedUserIDs)
	mentionedJSON, err := json.Marshal(mentions)
	if err != nil {
		return store.Event{}, err
	}
	q := storedb.New(tx)
	if channelID != "" {
		if _, err := q.LockEventChannel(ctx, channelID); err != nil {
			return store.Event{}, err
		}
	}
	// Appending finalizes the transaction: domain writes and any other blocking
	// locks must precede it. Acquire FK parent locks before the workspace fence,
	// so a parent FOR UPDATE owner can still append and commit without deadlock.
	if _, err := q.LockEventWorkspace(ctx, workspaceID); err != nil {
		return store.Event{}, err
	}
	slices.Sort(recipients)
	for _, userID := range recipients {
		if _, err := q.LockEventRecipient(ctx, userID); err != nil {
			return store.Event{}, err
		}
	}
	if err := q.LockWorkspaceEventLog(ctx, workspaceID); err != nil {
		return store.Event{}, err
	}
	// Read Committed gives this statement a fresh snapshot after the fence wait.
	frontier, err := q.LatestWorkspaceEventCursor(ctx, workspaceID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return store.Event{}, err
	}
	cursor, err := store.EventCursorAfter(newID("cur"), frontier)
	if err != nil {
		return store.Event{}, err
	}
	event := store.Event{
		ID:               newID("evt"),
		Cursor:           cursor,
		Type:             eventType,
		WorkspaceID:      workspaceID,
		ChannelID:        channelID,
		Seq:              seq,
		CreatedAt:        now(),
		PayloadJSON:      string(payloadJSON),
		Payload:          payload,
		MentionedUserIDs: mentions,
	}
	isPrivate := 0
	if len(recipients) > 0 {
		isPrivate = 1
	}
	if err := q.InsertEvent(ctx, storedb.InsertEventParams{
		ID:               event.ID,
		Cursor:           event.Cursor,
		WorkspaceID:      event.WorkspaceID,
		ChannelID:        sqlOptionalText(event.ChannelID),
		Type:             event.Type,
		Seq:              nullInt64FromPtr(event.Seq),
		PayloadJson:      event.PayloadJSON,
		CreatedAt:        event.CreatedAt,
		IsPrivate:        int64(isPrivate),
		MentionedUserIds: string(mentionedJSON),
	}); err != nil {
		return store.Event{}, err
	}
	for _, userID := range recipients {
		if err := q.InsertEventRecipient(ctx, storedb.InsertEventRecipientParams{EventID: event.ID, UserID: userID}); err != nil {
			return store.Event{}, err
		}
		event.RecipientUserIDs = append(event.RecipientUserIDs, userID)
	}
	return event, nil
}

// eventPayload adds optional client and request correlation metadata to durable
// message creation events without copying message content.
func eventPayload(ctx context.Context, base map[string]string, nonce string) map[string]string {
	correlationID := requestmeta.CorrelationID(ctx)
	if nonce == "" && correlationID == "" {
		return base
	}
	out := make(map[string]string, len(base)+2)
	maps.Copy(out, base)
	if nonce != "" {
		out["nonce"] = nonce
	}
	if correlationID != "" {
		out["correlation_id"] = correlationID
	}
	return out
}

func newID(prefix string) string {
	idMu.Lock()
	id := ulid.MustNew(ulid.Timestamp(time.Now()), idEntropy)
	idMu.Unlock()
	return prefix + "_" + strings.ToLower(id.String())
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func slug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = slugRE.ReplaceAllString(value, "-")
	return strings.Trim(value, "-")
}

func isReservedWorkspaceSlug(value string) bool {
	return value == "clickclack" || value == "guests"
}
