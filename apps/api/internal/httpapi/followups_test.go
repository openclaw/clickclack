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

func TestPersonalFollowupsHTTP(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newEmptyHTTPStore(t)
	owner, err := st.EnsureBootstrap(ctx, "Owner", "followups-http@example.test")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, ws[0].ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	msg, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channels[0].ID, AuthorID: owner.ID, Body: "remember"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{}).Handler())
	t.Cleanup(server.Close)
	url := server.URL + "/api/messages/" + msg.ID + "/followup"
	expectStatus(t, http.MethodPut, url, strings.NewReader(`{"scope":"message","marked":true}`), http.StatusOK)
	page := getJSON[store.FollowupPage](t, server.URL+"/api/workspaces/"+ws[0].ID+"/followups")
	if len(page.Items) != 1 || page.Items[0].Message.ID != msg.ID {
		t.Fatalf("unexpected page: %+v", page)
	}
	expectStatus(t, http.MethodPut, url, strings.NewReader(`{"scope":"message"}`), http.StatusBadRequest)
	expectStatus(t, http.MethodPut, url, strings.NewReader(`{"scope":"invalid","marked":true}`), http.StatusBadRequest)
	expectStatus(t, http.MethodPut, url, strings.NewReader(`{`), http.StatusBadRequest)
	expectStatus(t, http.MethodPut, url, strings.NewReader(`{"scope":"message","marked":false}`), http.StatusOK)
}
