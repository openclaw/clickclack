package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func TestChannelAudienceHTTPAndLiveAuthorization(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newEmptyHTTPStore(t)
	owner, err := st.EnsureBootstrap(ctx, "Owner", "audience-http@example.test")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	ch, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: ws[0].ID, UserID: owner.ID, Name: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Member", Email: "audience-http-member@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err = st.AddWorkspaceMember(ctx, ws[0].ID, member.ID, "member"); err != nil {
		t.Fatal(err)
	}
	_, event, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: owner.ID, Body: "private"})
	if err != nil {
		t.Fatal(err)
	}
	api := New(st, realtime.NewHub(), Options{})
	server := httptest.NewServer(api.Handler())
	t.Cleanup(server.Close)
	url := server.URL + "/api/channels/" + ch.ID + "/audience"
	expectStatusAsUser(t, member.ID, http.MethodPut, url, strings.NewReader(`{"restricted":false,"member_user_ids":[]}`), http.StatusForbidden)
	expectStatusAsUser(t, owner.ID, http.MethodPut, url, strings.NewReader(`{"member_user_ids":[]}`), http.StatusBadRequest)
	expectStatusAsUser(t, owner.ID, http.MethodPut, url, strings.NewReader(`{"restricted":true}`), http.StatusBadRequest)
	if !api.shouldDeliverEventToActor(ctx, event, member.ID) {
		t.Fatal("workspace event not delivered before restriction")
	}
	expectStatusAsUser(t, owner.ID, http.MethodPut, url, strings.NewReader(`{"restricted":true,"member_user_ids":[]}`), http.StatusOK)
	if api.shouldDeliverEventToActor(ctx, event, member.ID) {
		t.Fatal("existing realtime actor can still receive restricted content")
	}
	expectStatusAsUser(t, member.ID, http.MethodGet, server.URL+"/api/channels/"+ch.ID+"/messages", nil, http.StatusForbidden)
	audience := getJSONAsUser[store.ChannelAudience](t, owner.ID, url)
	if !audience.Restricted || len(audience.MemberUserIDs) != 0 {
		t.Fatalf("audience: %+v", audience)
	}
	expectStatusAsUser(t, owner.ID, http.MethodPut, url, strings.NewReader(`{"restricted":false,"member_user_ids":[]}`), http.StatusOK)
	if !api.shouldDeliverEventToActor(ctx, event, member.ID) {
		t.Fatal("restored audience not applied to same realtime actor")
	}
}
