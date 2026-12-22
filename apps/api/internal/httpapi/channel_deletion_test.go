package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/sqlite"
	"github.com/openclaw/clickclack/apps/api/internal/uploadstore"
)

func TestChannelDeletion(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "delete.db")
		st, err := sqlite.Open("sqlite://" + file)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		db, err := sql.Open("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		testChannelDeletion(t, st, db)
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		st, dsn := newIsolatedPostgresHTTPTestStore(t)
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		testChannelDeletion(t, st, db)
	})
}

func testChannelDeletion(t *testing.T, st store.Store, db *sql.DB) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); check(err) }
	check(st.Migrate(ctx))
	owner, err := st.EnsureBootstrap(ctx, "Owner", "owner@example.test")
	check(err)
	ws, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "Lab"}, owner.ID)
	check(err)
	storage := &faultInjectedUploadStore{store: uploadstore.NewLocal(t.TempDir()), err: errors.New("offline")}
	srv := New(st, realtime.NewHub(), Options{UploadStorage: storage})
	server := httptest.NewServer(srv.Handler())
	defer server.Close()
	newChannel := func(name string) store.Channel {
		t.Helper()
		ch, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: ws.ID, Name: name, UserID: owner.ID})
		check(err)
		return ch
	}
	archive := func(ch store.Channel) store.Event {
		t.Helper()
		yes := true
		_, event, err := st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: ch.ID, UserID: owner.ID, Archived: &yes})
		check(err)
		return event
	}
	confirm := func(ch store.Channel) store.DeleteChannelInput {
		return store.DeleteChannelInput{ChannelID: ch.ID, ActorUserID: owner.ID, ConfirmChannelID: ch.ID, ConfirmName: ch.Name}
	}
	refuse := func(ch store.Channel) {
		t.Helper()
		if _, _, err := st.DeleteChannel(ctx, confirm(ch)); !errors.Is(err, store.ErrChannelDeletion) {
			t.Fatalf("expected %s protected, got %v", ch.Name, err)
		}
	}
	last := newChannel("only")
	archive(last)
	refuse(last)
	keep := newChannel("keep")
	external := newChannel("external")
	yes, no := true, false
	ref := "mapping"
	_, _, err = st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: external.ID, UserID: owner.ID, ExternalManaged: &yes, Archived: &yes})
	check(err)
	refuse(external)
	_, _, err = st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: external.ID, UserID: owner.ID, ExternalManaged: &no, ExternalRef: &ref})
	check(err)
	refuse(external)
	guest := newChannel("waiting")
	exec("UPDATE channels SET name='guest' WHERE id=$1", guest.ID)
	guest.Name = store.GuestChannelName
	archive(guest)
	refuse(guest)

	people := map[string]store.User{}
	for _, role := range []string{"member", "moderator", "guest", "outsider"} {
		u, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: role, Email: role + "@example.test"})
		check(err)
		if role != "outsider" {
			check(st.AddWorkspaceMember(ctx, ws.ID, u.ID, role))
		}
		people[role] = u
	}
	bot, token, err := st.CreateBot(ctx, store.CreateBotInput{WorkspaceID: ws.ID, OwnerUserID: owner.ID, CreatedBy: owner.ID, DisplayName: "Lab bot", Handle: "lab-bot", Scopes: []string{"channels:write"}})
	check(err)
	people["bot"] = bot
	ch := newChannel("retire")
	refuse(ch)
	post := func(channelID, body string) store.Message {
		t.Helper()
		msg, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channelID, AuthorID: owner.ID, Body: body})
		check(err)
		return msg
	}
	root := post(ch.ID, "uniqueneedle")
	reply, _, _, err := st.CreateThreadReply(ctx, store.CreateThreadReplyInput{RootMessageID: root.ID, AuthorID: owner.ID, Body: "reply"})
	check(err)
	root, err = st.EnsureThreadRouteID(ctx, owner.ID, root.ID)
	check(err)
	quote, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: ch.ID, AuthorID: owner.ID, Body: "quote", QuotedMessageID: &root.ID})
	check(err)
	tomb := post(ch.ID, "tombstone")
	_, _, err = st.DeleteMessage(ctx, store.DeleteMessageInput{MessageID: tomb.ID, UserID: owner.ID})
	check(err)
	_, err = st.AddReaction(ctx, store.CreateReactionInput{MessageID: root.ID, UserID: owner.ID, Emoji: "👍"})
	check(err)
	_, _, err = st.PinMessage(ctx, ch.ID, root.ID, owner.ID)
	check(err)
	_, _, err = st.MarkChannelRead(ctx, ch.ID, owner.ID, 1)
	check(err)
	check(st.UpsertChannelNotificationSettings(ctx, store.ChannelNotificationInput{ChannelID: ch.ID, UserID: owner.ID, Preference: "muted"}))
	_, err = st.SetPersonalFollowup(ctx, root.ID, owner.ID, "thread", true)
	check(err)
	_, err = st.CreateTopic(ctx, store.CreateTopicInput{WorkspaceID: ws.ID, ChannelID: ch.ID, Name: "release", CreatedBy: owner.ID})
	check(err)
	survivor := post(keep.ID, "preserve")
	dm, err := st.CreateDirectConversation(ctx, store.CreateDirectConversationInput{WorkspaceID: ws.ID, UserID: owner.ID, MemberIDs: []string{people["member"].ID}})
	check(err)
	direct, _, err := st.CreateDirectMessage(ctx, store.CreateDirectMessageInput{ConversationID: dm.ID, AuthorID: owner.ID, Body: "direct"})
	check(err)
	attach := func(msg store.Message, u store.Upload) {
		t.Helper()
		_, err := st.AttachUpload(ctx, store.AttachUploadInput{MessageID: msg.ID, UploadID: u.ID, UserID: owner.ID})
		check(err)
	}
	files := map[string]store.Upload{}
	for _, name := range []string{"private", "shared", "dm", "icon", "profile", "linked", "other-space", "absolute-icon", "channel-link", "reference-link", "first", "second", "third", "fourth", "autolink", "angle", "unattached"} {
		u := uploadFileAsUser(t, owner.ID, server.URL+"/api/uploads", ws.ID, name+".txt", "file "+name)
		files[name], err = st.GetUpload(ctx, u.ID, owner.ID)
		check(err)
		if name != "unattached" {
			attach(root, u)
		}
	}
	_, _, err = st.UpdateMessage(ctx, store.UpdateMessageInput{MessageID: quote.ID, UserID: owner.ID, Body: "[link only](/api/uploads/" + files["unattached"].ID + ")"})
	check(err)
	attach(reply, files["private"])
	attach(survivor, files["shared"])
	post(keep.ID, "[../../../api//../uploads/"+files["first"].ID+" /api/uploads/"+files["second"].ID+"]")
	post(keep.ID, "|/docs|/api/uploads/"+files["third"].ID+"|/api/uploads/"+files["fourth"].ID+"|")
	post(keep.ID, "[file]\n\n[file]: </api/uploads/old drafts/../"+files["angle"].ID+">")
	post(keep.ID, "<https://example.test/help><https://example.test/api/uploads/"+files["autolink"].ID+">")
	post(keep.ID, "[home](/home)[link](/old%20folder%2Fchild/../archive\\]\\(2025\\)/../api\\/uploads/"+files["linked"].ID+")")
	post(keep.ID, "[download][/docs]\n\n[/docs]://chat.example/api/uploads/John's-draft|old/&period;&period;/"+files["reference-link"].ID)
	other, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "Other"}, owner.ID)
	check(err)
	room, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: other.ID, Name: "notes", UserID: owner.ID})
	check(err)
	post(room.ID, "[shared](https://example.test/api/%2e/uploads/a/b/../.././"+strings.Replace(files["other-space"].ID, "upl_", "u&#112;l&#95;", 1)+")")
	post(keep.ID, "Bare identifier "+files["private"].ID+" /docs/api/uploads/"+files["private"].ID+" /api/uploads/"+files["private"].ID+".txt")
	target := "https://example.test/api/uploads/" + files["private"].ID + "/../" + files["channel-link"].ID
	_, _, err = st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: keep.ID, UserID: owner.ID, ExternalURL: &target})
	check(err)
	attach(direct, files["dm"])
	exec("UPDATE workspaces SET icon_url=$1 WHERE id=$2", "/api/uploads/"+files["icon"].ID, ws.ID)
	exec("UPDATE workspaces SET icon_url=$1 WHERE id=$2", "https://example.test/api/uploads/"+files["absolute-icon"].ID, other.ID)
	exec("UPDATE users SET avatar_url=$1 WHERE id=$2", "https://example.test/api/uploads/"+files["profile"].ID+"?size=32", owner.ID)
	_, _, err = st.SetChannelAudience(ctx, ch.ID, owner.ID, store.ChannelAudience{Restricted: true, MemberUserIDs: []string{owner.ID, people["member"].ID}})
	check(err)
	removedCursor := archive(ch).Cursor
	endpoint := server.URL + "/api/channels/" + ch.ID
	expectStatusAsUser(t, people["outsider"].ID, "GET", endpoint+"/messages?limit=100", nil, http.StatusNotFound)
	body := func(id, name string) *strings.Reader {
		return strings.NewReader(fmt.Sprintf(`{"confirm_channel_id":%q,"confirm_name":%q}`, id, name))
	}
	for _, u := range people {
		expectStatusAsUser(t, u.ID, "DELETE", endpoint, body(ch.ID, ch.Name), 403)
	}
	expectStatusWithBearer(t, token.Token, "DELETE", endpoint, body(ch.ID, ch.Name), 403)
	expectStatusAsUser(t, owner.ID, "DELETE", endpoint, body(keep.ID, ch.Name), 409)
	expectStatusAsUser(t, owner.ID, "DELETE", endpoint, body(ch.ID, ""), 409)
	_, _, err = st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: ch.ID, UserID: owner.ID, Name: "renamed"})
	check(err)
	expectStatusAsUser(t, owner.ID, "DELETE", endpoint, body(ch.ID, ch.Name), 409)
	ch.Name = "renamed"
	exec("UPDATE messages SET quoted_message_id=$1, quoted_body_snapshot='outside' WHERE id=$2", root.ID, survivor.ID)
	refuse(ch)
	exec("UPDATE messages SET quoted_message_id=NULL, quoted_body_snapshot='' WHERE id=$1", survivor.ID)
	exec("CREATE UNIQUE INDEX block_deletion_audit ON audit_log_entries(workspace_id) WHERE action IN ('channel.audience_updated','channel.deleted')")
	if _, _, err := st.DeleteChannel(ctx, confirm(ch)); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unique") {
		t.Fatalf("missing late audit failure: %v", err)
	}
	exec("DROP INDEX block_deletion_audit")
	_, err = st.GetMessage(ctx, root.ID, owner.ID)
	check(err)
	_, err = st.GetUpload(ctx, files["private"].ID, owner.ID)
	check(err)
	if jobs, err := st.ListPendingUploadCleanups(ctx, 10); err != nil || len(jobs) != 0 {
		t.Fatalf("rollback jobs %v %v", jobs, err)
	}
	search := func(want int) {
		t.Helper()
		page, err := st.SearchMessagePage(ctx, store.SearchPageRequest{WorkspaceID: ws.ID, UserID: owner.ID, Query: "uniqueneedle"})
		check(err)
		if len(page.Results) != want {
			t.Fatalf("got %d search results, want %d", len(page.Results), want)
		}
	}
	search(1)
	_, marker, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: keep.ID, AuthorID: owner.ID, Body: "marker"})
	check(err)
	session, err := st.CreateSession(ctx, owner.ID)
	check(err)
	liveCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	connect := func(cursor string) *websocket.Conn {
		t.Helper()
		path := strings.Replace(server.URL, "http://", "ws://", 1) + "/api/realtime/ws?workspace_id=" + ws.ID + "&after_cursor=" + cursor
		conn, _, err := websocket.Dial(liveCtx, path, &websocket.DialOptions{HTTPHeader: http.Header{"X-ClickClack-User": []string{people["member"].ID}}})
		check(err)
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	live := connect(removedCursor)
	read := func() store.Event {
		t.Helper()
		_, data, err := live.Read(liveCtx)
		check(err)
		var event store.Event
		check(json.Unmarshal(data, &event))
		return event
	}
	for read().Cursor != marker.Cursor {
	}
	storage.failDeletes = true
	req, err := http.NewRequest("DELETE", endpoint, body(ch.ID, ch.Name))
	check(err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+session.Token)
	resp, err := http.DefaultClient.Do(req)
	check(err)
	defer resp.Body.Close()
	var result map[string]any
	check(json.NewDecoder(resp.Body).Decode(&result))
	if resp.StatusCode != 200 || result["deleted"] != true || result["cleanup_pending"] != true {
		t.Fatalf("delete %d %v", resp.StatusCode, result)
	}
	event := read()
	payload, ok := event.Payload.(map[string]any)
	if event.Type != "channel.deleted" || event.ChannelID != "" || !ok || len(payload) != 1 || payload["channel_id"] != ch.ID || event.Cursor <= marker.Cursor {
		t.Fatalf("retirement: %+v", event)
	}
	for _, role := range []string{"guest", "moderator"} {
		rows, err := st.ListEventsAfter(ctx, ws.ID, people[role].ID, marker.Cursor, 10)
		check(err)
		if len(rows) != 0 {
			t.Fatalf("leaked retirement to %s", role)
		}
	}
	_, _, err = connect(removedCursor).Read(liveCtx)
	if websocket.CloseStatus(err) != realtimeResyncRequiredStatus {
		t.Fatalf("missing resync: %v", err)
	}
	expectStatus(t, "GET", server.URL+"/api/uploads/"+files["private"].ID, nil, 404)
	expectStatus(t, "GET", server.URL+"/api/messages/"+root.ID, nil, 404)
	expectStatus(t, "GET", endpoint+"/messages?limit=100", nil, http.StatusNotFound)
	expectStatus(t, "DELETE", endpoint, body(ch.ID, ch.Name), 404)
	jobs, err := st.ListPendingUploadCleanups(ctx, 10)
	check(err)
	if len(jobs) != 1 || jobs[0].StoragePath != files["private"].StoragePath || jobs[0].Attempts != 1 {
		t.Fatalf("unexpected jobs %v", jobs)
	}
	storage.failDeletes = false
	check(srv.CleanupPendingUploadObjects(ctx, 10))
	if _, err := os.Stat(jobs[0].StoragePath); !os.IsNotExist(err) {
		t.Fatalf("file remains: %v", err)
	}
	if jobs, err := st.ListPendingUploadCleanups(ctx, 10); err != nil || len(jobs) > 0 {
		t.Fatalf("jobs after retry %v %v", jobs, err)
	}
	delete(files, "private")
	for _, u := range files {
		_, err = st.GetUpload(ctx, u.ID, owner.ID)
		check(err)
		_, err = os.Stat(u.StoragePath)
		check(err)
	}
	for _, msg := range []store.Message{root, reply, quote, tomb} {
		if _, err := st.GetMessage(ctx, msg.ID, owner.ID); err == nil {
			t.Fatalf("surviving message %s", msg.ID)
		}
	}
	for _, table := range []string{"channel_members", "channel_audiences", "channel_notification_settings", "channel_reads", "topics", "pinned_messages", "events", "messages"} {
		var n int
		check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE channel_id=$1", ch.ID).Scan(&n))
		if n != 0 {
			t.Fatalf("residual %s: %d", table, n)
		}
	}
	for table, key := range map[string]string{"thread_state": "root_message_id", "reactions": "message_id", "personal_followups": "message_id"} {
		var n int
		check(db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE "+key+"=$1", root.ID).Scan(&n))
		if n != 0 {
			t.Fatalf("residual %s: %d", table, n)
		}
	}
	entry, err := st.ListAuditLogEntries(ctx, ws.ID, owner.ID, 10)
	check(err)
	if len(entry) != 2 || entry[1].Action != "channel.audience_updated" {
		t.Fatalf("audit history: %v", entry)
	}
	audit := entry[0]
	if audit.ActorUserID != owner.ID || audit.TargetID != ch.ID || audit.Action != "channel.deleted" || audit.CreatedAt == "" || len(audit.Metadata) != 4 || audit.Metadata["name"] != ch.Name || audit.Metadata["messages"] != float64(4) || audit.Metadata["uploads"] != float64(1) || audit.Metadata["events"].(float64) < 4 {
		t.Fatalf("audit: %+v", audit)
	}
	search(0)
	recreated := newChannel(ch.Name)
	if recreated.RouteID == ch.RouteID {
		t.Fatal("channel route reused")
	}
	for _, route := range []string{ch.RouteID, root.RouteID} {
		if _, err := st.ResolveRouteTarget(ctx, owner.ID, ws.RouteID, route); err == nil {
			t.Fatalf("route resolved %s", route)
		}
	}
	kept, err := st.GetMessage(ctx, survivor.ID, owner.ID)
	check(err)
	if *kept.ChannelSeq != *survivor.ChannelSeq {
		t.Fatal("surviving sequence changed")
	}
	exists, err := st.EventCursorExists(ctx, ws.ID, owner.ID, marker.Cursor)
	check(err)
	if !exists {
		t.Fatal("surviving cursor changed")
	}
	archive(recreated)
	start := make(chan struct{})
	restored := make(chan error, 1)
	go func() {
		<-start
		_, _, err := st.UpdateChannel(ctx, store.UpdateChannelInput{ChannelID: recreated.ID, UserID: owner.ID, Archived: &no})
		restored <- err
	}()
	close(start)
	_, _, deleteErr := st.DeleteChannel(ctx, confirm(recreated))
	restoreErr := <-restored
	if (restoreErr == nil) == (deleteErr == nil) {
		t.Fatalf("restore/delete must have one winner: %v %v", restoreErr, deleteErr)
	}
	if restoreErr == nil && !errors.Is(deleteErr, store.ErrChannelDeletion) {
		t.Fatal(deleteErr)
	}
}
