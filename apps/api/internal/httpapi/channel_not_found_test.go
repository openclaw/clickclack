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

func TestChannelRoutesAnswerUnknownAndHiddenChannelsWithNotFound(t *testing.T) {
	t.Parallel()
	t.Run("SQLite", func(t *testing.T) {
		testChannelNotFound(t, newEmptyHTTPStore(t))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		st, _ := newIsolatedPostgresHTTPTestStore(t)
		if err := st.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		testChannelNotFound(t, st)
	})
}

func testChannelNotFound(t *testing.T, st store.Store) {
	ctx := t.Context()
	owner, err := st.EnsureBootstrap(ctx, "Owner", "channel-not-found@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	workspace := workspaces[0]
	member, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Member", Email: "member@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, member.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	bot, botToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: workspace.ID,
		OwnerUserID: owner.ID,
		DisplayName: "Channel Bot",
		Scopes:      []string{"bot:write", "channels:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	otherWorkspace, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "Other Workspace"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	hidden, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: otherWorkspace.ID, UserID: owner.ID, Name: "hidden"})
	if err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{}).Handler())
	t.Cleanup(server.Close)

	routes := []struct {
		method, prefix, suffix, body string
		sessionOnly                  bool
	}{
		{http.MethodGet, "/api/channels/", "/audience", "", true},
		{http.MethodPut, "/api/channels/", "/audience", `{"restricted":false,"member_user_ids":[]}`, true},
		{http.MethodPatch, "/api/channels/", "", `{"name":"renamed"}`, false},
		{http.MethodGet, "/api/channels/", "/messages", "", false},
		{http.MethodPost, "/api/channels/", "/messages", `{"body":"hello"}`, false},
		{http.MethodGet, "/api/channels/", "/notification-settings", "", false},
		{http.MethodPatch, "/api/channels/", "/notification-settings", `{"preference":"all"}`, false},
		{http.MethodGet, "/api/channels/", "/pins", "", false},
		{http.MethodPost, "/api/channels/", "/pins", `{"message_id":"msg_missing"}`, false},
		{http.MethodDelete, "/api/channels/", "/pins/msg_missing", "", false},
		{http.MethodPost, "/api/channels/", "/read", `{"seq":1}`, false},
		{http.MethodPost, "/api/hooks/mattermost/", "", `{"text":"hello"}`, false},
		{http.MethodPost, "/api/hooks/slash/", "?text=hello", "", false},
	}
	callers := []struct {
		name string
		bot  bool
		set  func(*http.Request)
	}{
		{"session", false, func(req *http.Request) { req.Header.Set("X-ClickClack-User", member.ID) }},
		{"bot", true, func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+botToken.Token) }},
	}
	call := func(method, endpoint, body string, set func(*http.Request)) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, endpoint, strings.NewReader(body))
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
		return resp.StatusCode, strings.TrimSpace(string(payload))
	}
	expectStatusAsUser(t, owner.ID, http.MethodPut, server.URL+"/api/channels/"+channels[0].ID+"/audience", strings.NewReader(`{"restricted":true,"member_user_ids":["usr_missing"]}`), http.StatusBadRequest)
	for _, caller := range callers {
		for _, channelID := range []string{"chn_missing", hidden.ID} {
			for _, route := range routes {
				if caller.bot && route.sessionOnly {
					continue
				}
				endpoint := server.URL + route.prefix + channelID + route.suffix
				status, payload := call(route.method, endpoint, route.body, caller.set)
				if status != http.StatusNotFound || payload != `{"error":"channel not found"}` {
					t.Errorf("%s %s %s: got %d %s", caller.name, route.method, endpoint, status, payload)
				}
			}
		}
		status, payload := call(http.MethodGet, server.URL+"/api/channels/"+channels[0].ID+"/messages", "", caller.set)
		if status != http.StatusOK {
			t.Errorf("%s GET messages on a visible channel: got %d %s", caller.name, status, payload)
		}
	}
}
