package storetest

import (
	"context"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func ChannelAudiences(t *testing.T, st store.Store, removeMember func(string, string) error) {
	t.Helper()
	ctx := context.Background()
	owner, err := st.EnsureBootstrap(ctx, "Audience owner", "audience-owner@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil || len(workspaces) == 0 {
		t.Fatalf("workspaces: %v %v", workspaces, err)
	}
	ws := workspaces[0]
	ch, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: ws.ID, UserID: owner.ID, Name: "restricted-test"})
	if err != nil {
		t.Fatal(err)
	}
	root, event, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: owner.ID, Body: "confidentialneedle"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.CreateThreadReply(ctx, store.CreateThreadReplyInput{RootMessageID: root.ID, AuthorID: owner.ID, Body: "reply"}); err != nil {
		t.Fatal(err)
	}
	reservation, err := st.ReserveUploadQuota(ctx, ws.ID, owner.ID, "audience-upload", 1)
	if err != nil {
		t.Fatal(err)
	}
	upload, err := st.CreateReservedUpload(ctx, reservation.ID, store.CreateUploadInput{WorkspaceID: ws.ID, OwnerID: owner.ID, Nonce: "audience-upload", Filename: "private.txt", ContentType: "text/plain", ByteSize: 1, StoragePath: "audience-private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AttachUpload(ctx, store.AttachUploadInput{MessageID: root.ID, UploadID: upload.ID, UserID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	people := map[string]store.User{"owner": owner}
	for _, role := range []string{"moderator", "member", "guest"} {
		user, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: role, Email: role + "-audience@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		if err = st.AddWorkspaceMember(ctx, ws.ID, user.ID, role); err != nil {
			t.Fatal(err)
		}
		people[role] = user
	}
	bot, _, err := st.CreateBot(ctx, store.CreateBotInput{WorkspaceID: ws.ID, OwnerUserID: owner.ID, CreatedBy: owner.ID, DisplayName: "Audience bot", Handle: "audience-bot", SkipInitialToken: true})
	if err != nil {
		t.Fatal(err)
	}
	people["bot"] = bot
	outsider, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Outsider", Email: "outsider-audience@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	people["outsider"] = outsider
	check := func(role string, allowed bool) {
		t.Helper()
		id := people[role].ID
		_, err := st.GetChannel(ctx, ch.ID, id)
		if (err == nil) != allowed {
			t.Fatalf("%s GetChannel allowed=%v err=%v", role, allowed, err)
		}
		_, err = st.GetMessage(ctx, root.ID, id)
		if (err == nil) != allowed {
			t.Fatalf("%s GetMessage allowed=%v err=%v", role, allowed, err)
		}
		_, err = st.ListMessages(ctx, ch.ID, id, store.MessagePageRequest{})
		if (err == nil) != allowed {
			t.Fatalf("%s ListMessages allowed=%v err=%v", role, allowed, err)
		}
		_, err = st.GetThreadPage(ctx, root.ID, id, store.ThreadPageRequest{})
		if (err == nil) != allowed {
			t.Fatalf("%s GetThread allowed=%v err=%v", role, allowed, err)
		}
		_, err = st.GetUpload(ctx, upload.ID, id)
		if (err == nil) != allowed {
			t.Fatalf("%s GetUpload allowed=%v err=%v", role, allowed, err)
		}
		_, _, err = st.MarkChannelRead(ctx, ch.ID, id, 1)
		if (err == nil) != allowed {
			t.Fatalf("%s read receipt allowed=%v err=%v", role, allowed, err)
		}
		err = st.CanPublishEphemeral(ctx, ws.ID, ch.ID, "", id)
		if (err == nil) != allowed {
			t.Fatalf("%s ephemeral allowed=%v err=%v", role, allowed, err)
		}
		if role == "outsider" {
			return
		}
		listed, err := st.ListChannels(ctx, ws.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range listed {
			if c.ID == ch.ID {
				found = true
			}
		}
		if found != allowed {
			t.Fatalf("%s channel discovery allowed=%v found=%v", role, allowed, found)
		}
		search, err := st.SearchMessagePage(ctx, store.SearchPageRequest{WorkspaceID: ws.ID, UserID: id, Query: "confidentialneedle"})
		if err != nil && role != "guest" {
			t.Fatal(err)
		}
		if (len(search.Results) > 0) != allowed {
			t.Fatalf("%s search leaked or hid message: %+v %v", role, search, err)
		}
		events, err := st.ListEventsAfter(ctx, ws.ID, id, "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		found = false
		for _, e := range events {
			if e.ID == event.ID {
				found = true
			}
		}
		if found != allowed {
			t.Fatalf("%s event replay allowed=%v found=%v", role, allowed, found)
		}
	}
	for _, role := range []string{"owner", "moderator", "member", "bot", "guest", "outsider"} {
		check(role, role != "guest" && role != "outsider")
	}
	initial, err := st.GetChannelAudience(ctx, ch.ID, owner.ID)
	if err != nil || initial.Restricted {
		t.Fatalf("existing channels must remain workspace-visible: %+v %v", initial, err)
	}
	set := func(ids ...string) {
		t.Helper()
		_, invalidated, err := st.SetChannelAudience(ctx, ch.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: ids})
		if err != nil {
			t.Fatal(err)
		}
		if invalidated.ChannelID != "" || invalidated.Type != "channel.audience_updated" || len(invalidated.RecipientUserIDs) == 0 {
			t.Fatalf("missing revocation invalidation: %+v", invalidated)
		}
	}

	if _, err = st.UpdateCurrentUser(ctx, store.UpdateCurrentUserInput{UserID: people["member"].ID, NotificationSettings: &store.NotificationSettings{PushoverEnabled: true, PushoverUserKey: "abcdefghijklmnopqrstuvwxyz1234"}}); err != nil {
		t.Fatal(err)
	}
	recipients, err := st.ListPushNotificationRecipients(ctx, root.ID, nil)
	if err != nil || len(recipients) != 1 || recipients[0].UserID != people["member"].ID {
		t.Fatalf("visible notification recipients: %+v %v", recipients, err)
	}
	subscription, err := st.CreateEventSubscription(ctx, store.CreateEventSubscriptionInput{WorkspaceID: ws.ID, CreatedBy: owner.ID, CallbackURL: "https://example.test/events", EventTypes: []string{"message.created"}})
	if err != nil {
		t.Fatal(err)
	}
	subscriptions, err := st.ListEventSubscriptionsForEvent(ctx, event)
	if err != nil || len(subscriptions) != 1 || subscriptions[0].ID != subscription.ID {
		t.Fatalf("workspace subscription: %+v %v", subscriptions, err)
	}
	if _, err := st.SetPersonalFollowup(ctx, root.ID, people["member"].ID, "message", true); err != nil {
		t.Fatal(err)
	}
	set(owner.ID)
	marks, err := st.ListPersonalFollowups(ctx, ws.ID, people["member"].ID, "")
	if err != nil || len(marks.Items) != 0 {
		t.Fatalf("revoked channel remained in follow-ups: %+v %v", marks, err)
	}
	recipients, err = st.ListPushNotificationRecipients(ctx, root.ID, nil)
	if err != nil || len(recipients) != 0 {
		t.Fatalf("restricted notification recipients: %+v %v", recipients, err)
	}
	subscriptions, err = st.ListEventSubscriptionsForEvent(ctx, event)
	if err != nil || len(subscriptions) != 0 {
		t.Fatalf("restricted event escaped to workspace webhook: %+v %v", subscriptions, err)
	}
	for _, role := range []string{"moderator", "member", "bot", "guest", "outsider"} {
		check(role, false)
		if _, _, err := st.SetChannelAudience(ctx, ch.ID, people[role].ID, store.ChannelAudience{}); err == nil {
			t.Fatalf("%s changed audience", role)
		}
		if _, err := st.GetChannelAudience(ctx, ch.ID, people[role].ID); err == nil {
			t.Fatalf("%s inspected member list", role)
		}
	}
	for _, role := range []string{"moderator", "member", "bot"} {
		set(owner.ID, people[role].ID)
		check(role, true)
		if _, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: people[role].ID, Body: "allowed"}); err != nil {
			t.Fatalf("%s cannot post: %v", role, err)
		}
		set(owner.ID)
		check(role, false)
		if _, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: people[role].ID, Body: "denied"}); err == nil {
			t.Fatalf("%s posted after revocation", role)
		}
	}
	if err := removeMember(ws.ID, bot.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, ws.ID, bot.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetChannelAudience(ctx, ch.ID, bot.ID, store.ChannelAudience{}); err == nil {
		t.Fatal("bot with owner role changed audience")
	}
	if _, err := st.GetChannelAudience(ctx, ch.ID, bot.ID); err == nil {
		t.Fatal("bot with owner role inspected audience")
	}
	if err := removeMember(ws.ID, bot.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, ws.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	set(people["member"].ID)
	check("owner", false)
	check("member", true)
	if _, _, err := st.SetChannelAudience(ctx, ch.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{outsider.ID}}); err == nil {
		t.Fatal("granted outsider")
	}
	if _, _, err := st.SetChannelAudience(ctx, ch.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{people["guest"].ID}}); err == nil {
		t.Fatal("granted guest")
	}
	if err := removeMember(ws.ID, people["member"].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, ws.ID, people["member"].ID, "member"); err != nil {
		t.Fatal(err)
	}
	check("member", false)
	set(owner.ID)
	publicChannel, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: ws.ID, UserID: owner.ID, Name: "replay-visible"})
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := st.LatestEventCursor(ctx, ws.ID, people["member"].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: owner.ID, Body: "hidden replay event"}); err != nil {
		t.Fatal(err)
	}
	_, visibleEvent, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: publicChannel.ID, AuthorID: owner.ID, Body: "visible replay event"})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := st.ListEventsAfter(ctx, ws.ID, people["member"].ID, cursor, 1)
	if err != nil || len(replayed) != 1 || replayed[0].ID != visibleEvent.ID {
		t.Fatalf("restricted event consumed replay page: %+v %v", replayed, err)
	}
	if _, _, err := st.SetChannelAudience(ctx, ch.ID, owner.ID, store.ChannelAudience{}); err != nil {
		t.Fatal(err)
	}
	check("owner", true)
	check("bot", true)
}
