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
		Scopes:      []string{"bot:write", "uploads:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{UploadDir: t.TempDir()}).Handler())
	t.Cleanup(server.Close)

	channel := "/api/channels/" + channels[0].ID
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
		for _, route := range []struct {
			method, path, body string
			status             int
			message            string
		}{
			{http.MethodPost, channel + "/pins", `{"message_id":"msg_missing"}`, http.StatusNotFound, "message not found"},
			{http.MethodDelete, channel + "/pins/msg_missing", "", http.StatusNotFound, "pinned message not found"},
			{http.MethodDelete, channel + "/pins/" + message.ID, "", http.StatusNotFound, "pinned message not found"},
			{http.MethodPost, channel + "/messages", `{"body":"hello","topic_id":"top_missing"}`, http.StatusBadRequest, "topic is unavailable"},
			{http.MethodPost, channel + "/messages", `{"body":"hello","upload_id":"upl_missing"}`, http.StatusForbidden, "upload not found"},
			{http.MethodPost, "/api/messages/" + message.ID + "/attachments", `{"upload_id":"upl_missing"}`, http.StatusForbidden, "upload not found"},
			{http.MethodGet, "/api/messages/by-nonce?nonce=unused&workspace_id=" + workspace.ID, "", http.StatusNotFound, "message not found"},
			{http.MethodGet, "/api/uploads/upl_missing", "", http.StatusNotFound, "upload not found"},
			{http.MethodGet, "/api/uploads/by-nonce?nonce=unused&workspace_id=" + workspace.ID, "", http.StatusNotFound, "upload not found"},
		} {
			req, err := http.NewRequest(route.method, server.URL+route.path, strings.NewReader(route.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			caller.set(req)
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
				t.Errorf("%s %s %s: got %d %s, want %d %s", caller.name, route.method, route.path, resp.StatusCode, got, route.status, route.message)
			}
		}
	}
}
