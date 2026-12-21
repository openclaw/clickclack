package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func TestMessageRoutesAnswerUnknownAndHiddenMessagesWithNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newEmptyHTTPStore(t)
	owner, err := st.EnsureBootstrap(ctx, "Owner", "message-not-found@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	workspace := workspaces[0]
	peer, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Peer", Email: "peer@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	outsider, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Outsider", Email: "outsider@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{peer.ID, outsider.ID} {
		if err := st.AddWorkspaceMember(ctx, workspace.ID, id, store.WorkspaceRoleMember); err != nil {
			t.Fatal(err)
		}
	}
	dm, err := st.CreateDirectConversation(ctx, store.CreateDirectConversationInput{WorkspaceID: workspace.ID, UserID: owner.ID, MemberIDs: []string{peer.ID}})
	if err != nil {
		t.Fatal(err)
	}
	private, _, err := st.CreateDirectMessage(ctx, store.CreateDirectMessageInput{ConversationID: dm.ID, AuthorID: owner.ID, Body: "private"})
	if err != nil {
		t.Fatal(err)
	}
	bot, botToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: workspace.ID,
		OwnerUserID: owner.ID,
		DisplayName: "Reader Bot",
		Scopes:      []string{"bot:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, bot.ID, "bot"); err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	channelID := channels[0].ID
	restricted, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channelID, AuthorID: owner.ID, Body: "restricted"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetChannelAudience(ctx, channelID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{owner.ID}}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{}).Handler())
	t.Cleanup(server.Close)

	routes := []struct{ method, suffix, body string }{
		{http.MethodGet, "", ""},
		{http.MethodPatch, "", `{"body":"edit"}`},
		{http.MethodDelete, "", ""},
		{http.MethodPost, "/route", ""},
		{http.MethodGet, "/thread", ""},
		{http.MethodPost, "/thread/replies", `{"body":"reply"}`},
		{http.MethodPost, "/reactions", `{"emoji":"ok"}`},
		{http.MethodDelete, "/reactions/ok", ""},
		{http.MethodPut, "/followup", `{"scope":"message","marked":true}`},
		{http.MethodPost, "/attachments", `{"upload_id":"upl_missing"}`},
	}
	callers := []struct {
		name string
		set  func(*http.Request)
	}{
		{"session", func(req *http.Request) { req.Header.Set("X-ClickClack-User", outsider.ID) }},
		{"bot", func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+botToken.Token) }},
	}
	for _, caller := range callers {
		for _, messageID := range []string{"msg_missing", private.ID, restricted.ID} {
			for _, route := range routes {
				endpoint := server.URL + "/api/messages/" + messageID + route.suffix
				req, err := http.NewRequest(route.method, endpoint, strings.NewReader(route.body))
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
				if resp.StatusCode != http.StatusNotFound || strings.TrimSpace(string(payload)) != `{"error":"message not found"}` {
					t.Errorf("%s %s %s: got %d %s", caller.name, route.method, endpoint, resp.StatusCode, payload)
				}
			}
		}
	}
}
