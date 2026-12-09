package storetest

import (
	"context"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func PersonalFollowups(t *testing.T, st store.Store) {
	t.Helper()
	ctx := context.Background()
	owner, err := st.EnsureBootstrap(ctx, "Followup owner", "followup-owner@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil || len(workspaces) == 0 {
		t.Fatalf("workspaces: %v %v", workspaces, err)
	}
	workspace := workspaces[0]
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil || len(channels) == 0 {
		t.Fatalf("channels: %v %v", channels, err)
	}
	channel := channels[0]
	root, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channel.ID, AuthorID: owner.ID, Body: "decision"})
	if err != nil {
		t.Fatal(err)
	}
	reply, _, _, err := st.CreateThreadReply(ctx, store.CreateThreadReplyInput{RootMessageID: root.ID, AuthorID: owner.ID, Body: "discuss"})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"message", "thread"} {
		for range 2 {
			event, err := st.SetPersonalFollowup(ctx, root.ID, owner.ID, scope, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(event.RecipientUserIDs) != 1 || event.RecipientUserIDs[0] != owner.ID {
				t.Fatalf("non-private event: %+v", event)
			}
		}
	}
	if _, err := st.SetPersonalFollowup(ctx, reply.ID, owner.ID, "thread", true); err == nil {
		t.Fatal("reply accepted as thread root")
	}
	if _, err := st.SetPersonalFollowup(ctx, root.ID, owner.ID, "invalid", true); err == nil {
		t.Fatal("invalid scope accepted")
	}
	if _, _, err := st.MarkChannelRead(ctx, channel.ID, owner.ID, 1000); err != nil {
		t.Fatal(err)
	}
	page, err := st.ListPersonalFollowups(ctx, workspace.ID, owner.ID, "")
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("reading or retries changed marks: %+v %v", page, err)
	}
	if _, err := st.SetPersonalFollowup(ctx, root.ID, owner.ID, "message", false); err != nil {
		t.Fatal(err)
	}
	page, err = st.ListPersonalFollowups(ctx, workspace.ID, owner.ID, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Scope != "thread" {
		t.Fatalf("scope clearing: %+v %v", page, err)
	}
	for _, role := range []string{"owner", "moderator", "member", "guest", "bot"} {
		var u store.User
		if role == "bot" {
			u, _, err = st.CreateBot(ctx, store.CreateBotInput{WorkspaceID: workspace.ID, OwnerUserID: owner.ID, CreatedBy: owner.ID, DisplayName: "Followup bot", Handle: "followup-bot", SkipInitialToken: true})
		} else {
			u, err = st.CreateUser(ctx, store.CreateUserInput{DisplayName: role, Email: role + "-followup@example.test"})
			if err == nil {
				err = st.AddWorkspaceMember(ctx, workspace.ID, u.ID, role)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		page, err := st.ListPersonalFollowups(ctx, workspace.ID, u.ID, "")
		if err != nil || len(page.Items) != 0 {
			t.Fatalf("%s read another account's marks: %+v %v", role, page, err)
		}
		_, err = st.SetPersonalFollowup(ctx, root.ID, u.ID, "message", true)
		if role == "guest" {
			if err == nil {
				t.Fatal("guest marked inaccessible channel")
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s mark: %v", role, err)
		}
	}
	outsider, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Outsider", Email: "outsider-followup@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetPersonalFollowup(ctx, root.ID, outsider.ID, "message", true); err == nil {
		t.Fatal("outsider marked channel")
	}
	if _, err = st.ListPersonalFollowups(ctx, workspace.ID, outsider.ID, ""); err == nil {
		t.Fatal("outsider listed marks")
	}
	if _, _, err = st.DeleteMessage(ctx, store.DeleteMessageInput{MessageID: root.ID, UserID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = st.SetPersonalFollowup(ctx, root.ID, owner.ID, "thread", true); err == nil {
		t.Fatal("deleted message accepted a new mark")
	}
	page, err = st.ListPersonalFollowups(ctx, workspace.ID, owner.ID, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Message.DeletedAt == nil {
		t.Fatalf("tombstone missing: %+v %v", page, err)
	}
	if _, err = st.SetPersonalFollowup(ctx, root.ID, owner.ID, "thread", false); err != nil {
		t.Fatal(err)
	}
	page, err = st.ListPersonalFollowups(ctx, workspace.ID, owner.ID, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("clear: %+v %v", page, err)
	}
}
