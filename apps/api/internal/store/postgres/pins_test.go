package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

func TestPinnedMessagesMigrationUpgradesExistingDatabase(t *testing.T) {
	ctx := context.Background()
	st := newIsolatedPostgresTestStore(t)
	applyPostgresMigrationsBefore(t, ctx, st, "0033_pinned_messages.sql")
	owner, err := st.EnsureBootstrap(ctx, "Pin Upgrade", "postgres-pin-upgrade@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Seed legacy rows directly: current authorization requires the new audience schema.
	channels, err := st.q.ListChannels(ctx, storedb.ListChannelsParams{WorkspaceID: workspaces[0].ID, ReaderUserID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) == 0 {
		t.Fatal("missing legacy channel")
	}
	message := store.Message{ID: "msg_pin_upgrade"}
	if _, err := st.db.ExecContext(ctx, `INSERT INTO messages (id, workspace_id, channel_id, author_id, thread_root_id, channel_seq, body, body_format, created_at) VALUES ($1, $2, $3, $4, $5, 1, $6, 'markdown', $7)`, message.ID, workspaces[0].ID, channels[0].ID, owner.ID, message.ID, "existing message", now()); err != nil {
		t.Fatal(err)
	}

	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PinMessage(ctx, channels[0].ID, message.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	pinned, err := st.ListPinnedMessages(ctx, channels[0].ID, owner.ID, 100)
	if err != nil || len(pinned) != 1 || pinned[0].ID != message.ID {
		t.Fatalf("unexpected upgraded pin list: %#v: %v", pinned, err)
	}
	if _, err := st.UnpinMessage(ctx, channels[0].ID, message.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPinMessageWaitsForConcurrentDelete(t *testing.T) {
	ctx := context.Background()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.EnsureBootstrap(ctx, "Pin Race", "postgres-pin-race@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.EnsureDefaultWorkspaceMember(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil || len(channels) == 0 {
		t.Fatalf("expected a channel, got %v: %v", channels, err)
	}
	message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{
		ChannelID: channels[0].ID, AuthorID: owner.ID, Body: "race target",
	})
	if err != nil {
		t.Fatal(err)
	}

	deleteTx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteTx.Rollback()
	if _, err := deleteTx.ExecContext(ctx, `UPDATE messages SET deleted_at = NOW() WHERE id = $1`, message.ID); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		_, _, pinErr := st.PinMessage(ctx, channels[0].ID, message.ID, owner.ID)
		result <- pinErr
	}()
	select {
	case pinErr := <-result:
		t.Fatalf("pin returned before concurrent delete committed: %v", pinErr)
	case <-time.After(150 * time.Millisecond):
	}
	if err := deleteTx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case pinErr := <-result:
		if pinErr == nil || pinErr.Error() != "deleted messages cannot be pinned" {
			t.Fatalf("expected deleted-message validation after lock release, got %v", pinErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pin did not resume after concurrent delete committed")
	}
	count, err := st.q.CountPinnedMessage(ctx, storedb.CountPinnedMessageParams{
		ChannelID: channels[0].ID,
		MessageID: message.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected no pin rows after concurrent delete, got %d", count)
	}
}

func TestRejectedPinDoesNotWaitForOtherChannel(t *testing.T) {
	f := newEventOrderFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	other, _, err := f.st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: f.workspace.ID, UserID: f.owner.ID, Name: "other"})
	if err != nil {
		t.Fatal(err)
	}
	msg, _, err := f.st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: other.ID, AuthorID: f.owner.ID, Body: "elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	blocker := mustBeginPostgresTx(t, ctx, f.st.db)
	defer blocker.Rollback()
	if _, err := blocker.ExecContext(ctx, "SELECT id FROM channels WHERE id=$1 FOR UPDATE", other.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.st.PinMessage(ctx, f.channel.ID, msg.ID, f.owner.ID); err == nil || err.Error() != "message is not in this channel" {
		t.Fatalf("mismatched pin should reject without waiting for the other channel: %v", err)
	}
}

func TestDeletePinnedMessageRemovesPinAndOrdersEvents(t *testing.T) {
	ctx := context.Background()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.EnsureBootstrap(ctx, "Pin Delete", "postgres-pin-delete@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.EnsureDefaultWorkspaceMember(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil || len(channels) == 0 {
		t.Fatalf("expected a channel, got %v: %v", channels, err)
	}
	message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{
		ChannelID: channels[0].ID, AuthorID: owner.ID, Body: "delete this pin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PinMessage(ctx, channels[0].ID, message.ID, owner.ID); err != nil {
		t.Fatal(err)
	}

	deleted, events, err := st.DeleteMessage(ctx, store.DeleteMessageInput{MessageID: message.ID, UserID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	if deleted.DeletedAt == nil || len(events) != 2 || events[0].Type != "pin.removed" || events[1].Type != "message.deleted" {
		t.Fatalf("unexpected delete result: %#v %#v", deleted, events)
	}
	count, err := st.q.CountPinnedMessage(ctx, storedb.CountPinnedMessageParams{
		ChannelID: channels[0].ID,
		MessageID: message.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected deleted message pin to be removed, got %d rows", count)
	}
}

func TestExportJSONIncludesPinnedMessages(t *testing.T) {
	ctx := context.Background()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.EnsureBootstrap(ctx, "Pin Export", "postgres-pin-export@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.EnsureDefaultWorkspaceMember(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil || len(channels) == 0 {
		t.Fatalf("expected a channel, got %v: %v", channels, err)
	}
	message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{
		ChannelID: channels[0].ID, AuthorID: owner.ID, Body: "export this pin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PinMessage(ctx, channels[0].ID, message.ID, owner.ID); err != nil {
		t.Fatal(err)
	}

	var exported bytes.Buffer
	if err := st.ExportJSON(ctx, &exported); err != nil {
		t.Fatal(err)
	}
	var body map[string][]map[string]any
	if err := json.Unmarshal(exported.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body["pinned_messages"]) != 1 || body["pinned_messages"][0]["message_id"] != message.ID {
		t.Fatalf("expected pinned message in export, got %#v", body["pinned_messages"])
	}
}
