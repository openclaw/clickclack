package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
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
		Scopes:      []string{"bot:write", "uploads:write", "dms:write"},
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
	callers := []struct {
		name, authorID string
		set            func(*http.Request)
	}{
		{"session", owner.ID, func(req *http.Request) { req.Header.Set("X-ClickClack-User", owner.ID) }},
		{"bot", bot.ID, func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+botToken.Token) }},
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
