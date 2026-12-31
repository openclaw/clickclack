package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func TestDirectConversationRoutesNameTheMissingConversationOrMember(t *testing.T) {
	t.Parallel()
	t.Run("SQLite", func(t *testing.T) {
		testDirectConversationNotFound(t, newEmptyHTTPStore(t))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		st, _ := newIsolatedPostgresHTTPTestStore(t)
		if err := st.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		testDirectConversationNotFound(t, st)
	})
}

func testDirectConversationNotFound(t *testing.T, st store.Store) {
	ctx := t.Context()
	owner, err := st.EnsureBootstrap(ctx, "Owner", "dm-not-found@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	workspace := workspaces[0]
	users := map[string]store.User{}
	for _, name := range []string{"member", "peer", "restricted", "elsewhere"} {
		user, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: name, Email: name + "@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		if name != "elsewhere" {
			if err := st.AddWorkspaceMember(ctx, workspace.ID, user.ID, store.WorkspaceRoleMember); err != nil {
				t.Fatal(err)
			}
		}
		users[name] = user
	}
	bot, botToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: workspace.ID,
		OwnerUserID: owner.ID,
		DisplayName: "Direct Bot",
		Scopes:      []string{"dms:read", "dms:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	createDM := func(userID string, memberIDs ...string) string {
		t.Helper()
		dm, err := st.CreateDirectConversation(ctx, store.CreateDirectConversationInput{WorkspaceID: workspace.ID, UserID: userID, MemberIDs: memberIDs})
		if err != nil {
			t.Fatal(err)
		}
		return dm.ID
	}
	private := createDM(owner.ID, users["peer"].ID)
	timedOut := createDM(owner.ID, users["restricted"].ID)
	timeoutUntil := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	if _, _, err := st.UpdateMemberModeration(ctx, store.UpdateMemberModerationInput{WorkspaceID: workspace.ID, ActorUserID: owner.ID, TargetUserID: users["restricted"].ID, Role: store.WorkspaceRoleGuest, TimeoutUntil: &timeoutUntil}); err != nil {
		t.Fatal(err)
	}
	shared := createDM(owner.ID, users["member"].ID, bot.ID)
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{}).Handler())
	t.Cleanup(server.Close)

	call := func(method, path, body string, set func(*http.Request)) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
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
	routes := []struct {
		method, suffix, body string
		sessionOnly          bool
		status               int
	}{
		{http.MethodGet, "", "", false, http.StatusOK},
		{http.MethodGet, "/messages", "", false, http.StatusOK},
		{http.MethodPost, "/messages", `{"body":"hello"}`, false, http.StatusCreated},
		{http.MethodPost, "/read", `{"seq":1}`, false, http.StatusOK},
		{http.MethodDelete, "", "", true, http.StatusOK},
		{http.MethodPost, "/open", "", true, http.StatusOK},
	}
	for _, caller := range []struct {
		name string
		bot  bool
		set  func(*http.Request)
	}{
		{"session", false, func(req *http.Request) { req.Header.Set("X-ClickClack-User", users["member"].ID) }},
		{"bot", true, func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+botToken.Token) }},
	} {
		for _, route := range routes {
			if caller.bot && route.sessionOnly {
				continue
			}
			for _, id := range []string{"dm_missing", private} {
				status, payload := call(route.method, "/api/dms/"+id+route.suffix, route.body, caller.set)
				if status != http.StatusNotFound || payload != `{"error":"direct conversation not found"}` {
					t.Errorf("%s %s /api/dms/%s%s: got %d %s", caller.name, route.method, id, route.suffix, status, payload)
				}
			}
			if status, payload := call(route.method, "/api/dms/"+shared+route.suffix, route.body, caller.set); status != route.status {
				t.Errorf("%s %s visible conversation%s: got %d %s, want %d", caller.name, route.method, route.suffix, status, payload, route.status)
			}
		}
		for _, id := range []string{"usr_missing", users["elsewhere"].ID} {
			status, payload := call(http.MethodPost, "/api/dms", `{"workspace_id":"`+workspace.ID+`","member_ids":["`+id+`"]}`, caller.set)
			if status != http.StatusBadRequest || payload != `{"error":"direct conversation members must belong to this workspace"}` {
				t.Errorf("%s POST /api/dms with %s: got %d %s", caller.name, id, status, payload)
			}
		}
	}
	status, payload := call(http.MethodPost, "/api/dms/"+timedOut+"/messages", `{"body":"hello"}`, func(req *http.Request) { req.Header.Set("X-ClickClack-User", users["restricted"].ID) })
	if status != http.StatusForbidden || !strings.Contains(payload, "member is timed out until") {
		t.Errorf("timed-out guest send: got %d %s", status, payload)
	}
}
