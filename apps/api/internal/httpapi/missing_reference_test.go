package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestMessageRoutesNameTheMissingReference(t *testing.T) {
	t.Parallel()
	t.Run("SQLite", func(t *testing.T) {
		testMissingMessageReferences(t, newEmptyHTTPStore(t))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		st, _ := newIsolatedPostgresHTTPTestStore(t)
		if err := st.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		testMissingMessageReferences(t, st)
	})
}

func testMissingMessageReferences(t *testing.T, st store.Store) {
	ctx := t.Context()
	owner, err := st.EnsureBootstrap(ctx, "Owner", "missing-reference@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	workspace := workspaces[0]
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	bot, botToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: workspace.ID,
		OwnerUserID: owner.ID,
		DisplayName: "Reference Bot",
		Scopes:      []string{"messages:read", "messages:write", "uploads:write", "dms:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	outsider, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Outsider", Email: "missing-reference-outsider@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, outsider.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "Other"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, other.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	otherChannel, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: other.ID, UserID: owner.ID, Name: "other"})
	if err != nil {
		t.Fatal(err)
	}
	otherMessage, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: otherChannel.ID, AuthorID: owner.ID, Body: "outside token"})
	if err != nil {
		t.Fatal(err)
	}
	otherTopic, err := st.CreateTopic(ctx, store.CreateTopicInput{WorkspaceID: other.ID, CreatedBy: owner.ID, Name: "other"})
	if err != nil {
		t.Fatal(err)
	}
	var restrictedTopic store.Topic
	elsewhere := map[string]string{}
	for _, name := range []string{"readable", "restricted"} {
		channel, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: workspace.ID, UserID: owner.ID, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channel.ID, AuthorID: owner.ID, Body: name})
		if err != nil {
			t.Fatal(err)
		}
		elsewhere[name] = message.ID
		if name == "restricted" {
			restrictedTopic, err = st.CreateTopic(ctx, store.CreateTopicInput{WorkspaceID: workspace.ID, ChannelID: channel.ID, CreatedBy: owner.ID, Name: "private"})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := st.SetChannelAudience(ctx, channel.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{owner.ID}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	dm, err := st.CreateDirectConversation(ctx, store.CreateDirectConversationInput{WorkspaceID: workspace.ID, UserID: owner.ID, MemberIDs: []string{bot.ID}})
	if err != nil {
		t.Fatal(err)
	}
	private, _, err := st.CreateDirectMessage(ctx, store.CreateDirectMessageInput{ConversationID: dm.ID, AuthorID: owner.ID, Body: "private"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{UploadDir: t.TempDir()}).Handler())
	t.Cleanup(server.Close)

	channel := "/api/channels/" + channels[0].ID
	type missingRoute struct {
		method, path, body string
		status             int
		message            string
	}
	check := func(caller string, route missingRoute, set func(*http.Request)) {
		t.Helper()
		req, err := http.NewRequest(route.method, server.URL+route.path, strings.NewReader(route.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		set(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		payload, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(payload)); resp.StatusCode != route.status || got != `{"error":"`+route.message+`"}` {
			t.Errorf("%s %s %s %s: got %d %s, want %d %s", caller, route.method, route.path, route.body, resp.StatusCode, got, route.status, route.message)
		}
	}
	asOutsider := func(req *http.Request) { req.Header.Set("X-ClickClack-User", outsider.ID) }
	for _, target := range []struct {
		id         string
		status     int
		pin, unpin string
	}{
		{"msg_missing", http.StatusNotFound, "message not found", "pinned message not found"},
		{elsewhere["restricted"], http.StatusNotFound, "message not found", "pinned message not found"},
		{private.ID, http.StatusNotFound, "message not found", "pinned message not found"},
		{elsewhere["readable"], http.StatusBadRequest, "message is not in this channel", "message is not in this channel"},
	} {
		check("outsider", missingRoute{http.MethodPost, channel + "/pins", `{"message_id":"` + target.id + `"}`, target.status, target.pin}, asOutsider)
		check("outsider", missingRoute{http.MethodDelete, channel + "/pins/" + target.id, "", target.status, target.unpin}, asOutsider)
	}
	if err := st.AddWorkspaceMember(ctx, other.ID, outsider.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	previous, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: otherChannel.ID, AuthorID: outsider.ID, Body: "before restriction"})
	if err != nil {
		t.Fatal(err)
	}
	previousFile, err := storetest.CreateUpload(ctx, st, store.CreateUploadInput{WorkspaceID: other.ID, OwnerID: outsider.ID, Filename: "note.txt", ContentType: "text/plain", ByteSize: 4, StoragePath: t.TempDir() + "/note", Nonce: "previous"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AttachUpload(ctx, store.AttachUploadInput{MessageID: previous.ID, UploadID: previousFile.ID, UserID: outsider.ID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetChannelAudience(ctx, otherChannel.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{owner.ID, bot.ID}}); err != nil {
		t.Fatal(err)
	}
	for _, route := range []missingRoute{
		{http.MethodGet, "/api/uploads/by-nonce?nonce=previous&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
		{http.MethodPost, "/api/uploads?nonce=previous&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
	} {
		check("revoked access", route, asOutsider)
	}
	asBot := func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+botToken.Token) }
	for _, id := range []string{"msg_missing", private.ID, otherMessage.ID, elsewhere["restricted"]} {
		check("scoped bot", missingRoute{http.MethodPost, channel + "/pins", `{"message_id":"` + id + `"}`, http.StatusNotFound, "message not found"}, asBot)
		check("scoped bot", missingRoute{http.MethodDelete, channel + "/pins/" + id, "", http.StatusNotFound, "pinned message not found"}, asBot)
	}
	for _, id := range []string{otherTopic.ID, restrictedTopic.ID} {
		check("scoped bot", missingRoute{http.MethodPost, channel + "/messages", `{"body":"hello","topic_id":"` + id + `"}`, http.StatusBadRequest, "topic is unavailable"}, asBot)
	}
	if _, _, err := st.CreateDirectMessage(ctx, store.CreateDirectMessageInput{ConversationID: dm.ID, AuthorID: bot.ID, Body: "sent", Nonce: "used"}); err != nil {
		t.Fatal(err)
	}
	ownDM, _, err := st.CreateDirectMessage(ctx, store.CreateDirectMessageInput{ConversationID: dm.ID, AuthorID: bot.ID, Body: "attached"})
	if err != nil {
		t.Fatal(err)
	}
	hiddenUpload, err := storetest.CreateUpload(ctx, st, store.CreateUploadInput{WorkspaceID: workspace.ID, OwnerID: bot.ID, Filename: "dm.txt", ContentType: "text/plain", ByteSize: 4, StoragePath: t.TempDir() + "/dm", Nonce: "bot-file"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AttachUpload(ctx, store.AttachUploadInput{MessageID: ownDM.ID, UploadID: hiddenUpload.ID, UserID: bot.ID}); err != nil {
		t.Fatal(err)
	}
	for _, route := range []missingRoute{
		{http.MethodGet, "/api/uploads/by-nonce?nonce=bot-file&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
		{http.MethodPost, "/api/uploads?nonce=bot-file&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
	} {
		check("hidden attachment", route, asBot)
	}
	for _, variant := range []string{"owner only", "direct", "other workspace"} {
		ws, author := workspace.ID, owner.ID
		if variant == "other workspace" {
			ws, author = other.ID, bot.ID
		}
		upload, err := storetest.CreateUpload(ctx, st, store.CreateUploadInput{WorkspaceID: ws, OwnerID: author, Filename: "example.txt", ContentType: "text/plain", ByteSize: 4, StoragePath: t.TempDir() + "/file"})
		if err != nil {
			t.Fatal(err)
		}
		if variant == "direct" {
			if _, err := st.AttachUpload(ctx, store.AttachUploadInput{MessageID: private.ID, UploadID: upload.ID, UserID: owner.ID}); err != nil {
				t.Fatal(err)
			}
		}
		check(variant, missingRoute{http.MethodPost, channel + "/messages", `{"body":"retry","nonce":"used","upload_id":"` + upload.ID + `"}`, http.StatusForbidden, "upload not found"}, asBot)
		check(variant, missingRoute{http.MethodGet, "/api/uploads/" + upload.ID, "", http.StatusNotFound, "upload not found"}, asBot)
		check(variant, missingRoute{http.MethodPost, channel + "/messages", `{"body":"hello","upload_id":"` + upload.ID + `"}`, http.StatusForbidden, "upload not found"}, asBot)
	}
	callers := []struct {
		name, authorID string
		set            func(*http.Request)
	}{
		{"session", owner.ID, func(req *http.Request) { req.Header.Set("X-ClickClack-User", owner.ID) }},
		{"bot", bot.ID, asBot},
	}
	for _, caller := range callers {
		message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channels[0].ID, AuthorID: caller.authorID, Body: "hello"})
		if err != nil {
			t.Fatal(err)
		}
		for _, route := range []missingRoute{
			{http.MethodPost, channel + "/pins", `{"message_id":"msg_missing"}`, http.StatusNotFound, "message not found"},
			{http.MethodDelete, channel + "/pins/msg_missing", "", http.StatusNotFound, "pinned message not found"},
			{http.MethodDelete, channel + "/pins/" + message.ID, "", http.StatusNotFound, "pinned message not found"},
			{http.MethodPost, channel + "/messages", `{"body":"hello","topic_id":"top_missing"}`, http.StatusBadRequest, "topic is unavailable"},
			{http.MethodPost, channel + "/messages", `{"body":"hello","upload_id":"upl_missing"}`, http.StatusForbidden, "upload not found"},
			{http.MethodPost, "/api/messages/" + message.ID + "/attachments", `{"upload_id":"upl_missing"}`, http.StatusForbidden, "upload not found"},
			{http.MethodPost, "/api/dms/" + dm.ID + "/messages", `{"body":"hello","upload_id":"upl_missing"}`, http.StatusForbidden, "upload not found"},
			{http.MethodGet, "/api/messages/by-nonce?nonce=unused&workspace_id=" + workspace.ID, "", http.StatusNotFound, "message not found"},
			{http.MethodGet, "/api/uploads/upl_missing", "", http.StatusNotFound, "upload not found"},
			{http.MethodGet, "/api/uploads/by-nonce?nonce=unused&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
		} {
			check(caller.name, route, caller.set)
		}
	}
}
