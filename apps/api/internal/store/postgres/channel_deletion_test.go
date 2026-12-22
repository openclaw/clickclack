package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func TestChannelDeletionWaitsForUploadLinks(t *testing.T) {
	for _, kind := range []string{"avatar", "message", "channel", "workspace icon"} {
		t.Run(kind, func(t *testing.T) {
			f := newEventOrderFixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			ch, _, err := f.st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: f.workspace.ID, UserID: f.owner.ID, Name: "retire"})
			if err != nil {
				t.Fatal(err)
			}
			reservation, err := f.st.ReserveUploadQuota(ctx, f.workspace.ID, f.owner.ID, "pending-link", 1)
			if err != nil {
				t.Fatal(err)
			}
			upload, err := f.st.CreateReservedUpload(ctx, reservation.ID, store.CreateUploadInput{
				WorkspaceID: f.workspace.ID, OwnerID: f.owner.ID, Nonce: "pending-link",
				Filename: "file.txt", ContentType: "text/plain", ByteSize: 1, StoragePath: "file",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err = f.st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: f.owner.ID, Body: "original", UploadID: upload.ID}); err != nil {
				t.Fatal(err)
			}
			archived := true
			if _, _, err = f.st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: ch.ID, UserID: f.owner.ID, Archived: &archived}); err != nil {
				t.Fatal(err)
			}
			survivor, _, err := f.st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: f.channel.ID, AuthorID: f.owner.ID, Body: "shared"})
			if err != nil {
				t.Fatal(err)
			}
			tx := mustBeginPostgresTx(t, ctx, f.st.db)
			link := "https://example.test/api/uploads/./" + strings.Replace(upload.ID, "upl_", "upl%5f", 1)
			blocked := "LockChannelUploads"
			switch kind {
			case "workspace icon":
				blocked = "ChannelDeletionOwner"
				_, err = tx.ExecContext(ctx, "UPDATE workspaces SET icon_url=$1 WHERE id=$2", "/api/uploads/"+upload.ID, f.workspace.ID)
			case "avatar":
				_, err = tx.ExecContext(ctx, "UPDATE users SET avatar_url=$1 WHERE id=$2", link, f.owner.ID)
			case "channel":
				_, err = tx.ExecContext(ctx, "UPDATE channels SET external_url=$1 WHERE id=$2", link, f.channel.ID)
			case "message":
				_, err = tx.ExecContext(ctx, "UPDATE messages SET body=$1 WHERE id=$2", "[file]("+link+")", survivor.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, _, err := f.st.DeleteChannel(ctx, store.DeleteChannelInput{ChannelID: ch.ID, ActorUserID: f.owner.ID, ConfirmChannelID: ch.ID, ConfirmName: ch.Name})
				done <- err
			}()
			waitForBlockedPostgresQuery(t, ctx, f.st.db, blocked)
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if _, err := f.st.GetUpload(ctx, upload.ID, f.owner.ID); err != nil {
				t.Fatal(err)
			}
			if jobs, err := f.st.ListPendingUploadCleanups(ctx, 10); err != nil || len(jobs) != 0 {
				t.Fatalf("shared file cleanup: %v %v", jobs, err)
			}
		})
	}
}

func TestChannelDeletionWaitsForEditingMessage(t *testing.T) {
	f := newEventOrderFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ch, _, err := f.st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: f.workspace.ID, UserID: f.owner.ID, Name: "retiring"})
	if err != nil {
		t.Fatal(err)
	}
	msg, _, err := f.st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: f.owner.ID, Body: "original"})
	if err != nil {
		t.Fatal(err)
	}
	archived := true
	if _, _, err = f.st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: ch.ID, UserID: f.owner.ID, Archived: &archived}); err != nil {
		t.Fatal(err)
	}

	blocker := mustBeginPostgresTx(t, ctx, f.st.db)
	if _, err := blocker.ExecContext(ctx, "SELECT id FROM messages WHERE id=$1 FOR UPDATE", msg.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.st.PinMessage(ctx, f.channel.ID, msg.ID, f.owner.ID); err == nil || err.Error() != "message is not in this channel" {
		t.Fatalf("mismatched pin should reject without locking the other channel's message: %v", err)
	}
	edited := make(chan error, 1)
	go func() {
		_, _, err := f.st.UpdateMessage(ctx, store.UpdateMessageInput{MessageID: msg.ID, UserID: f.owner.ID, Body: "revised"})
		edited <- err
	}()
	waitForBlockedPostgresQuery(t, ctx, f.st.db, "UpdateMessageBody")
	deleted := make(chan error, 1)
	go func() {
		_, _, err := f.st.DeleteChannel(ctx, store.DeleteChannelInput{ChannelID: ch.ID, ActorUserID: f.owner.ID, ConfirmChannelID: ch.ID, ConfirmName: ch.Name})
		deleted <- err
	}()
	waitForBlockedPostgresQuery(t, ctx, f.st.db, "LockChannelForUpdate")
	if err := blocker.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := f.st.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM events WHERE channel_id=$1", ch.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("residual channel events %d: %v", remaining, err)
	}
}
