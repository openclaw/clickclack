package storetest

import (
	"fmt"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func MessagePageEdges(t *testing.T, st store.Store) {
	t.Helper()
	ctx := t.Context()
	user, err := st.EnsureBootstrap(ctx, "Reader", "reader@example.test")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := st.EnsureDefaultWorkspaceMember(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	ch, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: ws.ID, UserID: user.ID, Name: "paging", Kind: "public"})
	if err != nil {
		t.Fatal(err)
	}
	for seq := 1; seq <= 6; seq++ {
		if _, _, err := st.CreateMessage(ctx, store.CreateMessageInput{AuthorID: user.ID, ChannelID: ch.ID, Body: fmt.Sprint(seq)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		around, first, last int64
		limit               int
	}{
		{0, 1, 4, 4},
		{3, 2, 5, 4},
		{6, 3, 6, 4},
		{7, 3, 6, 4},
		{4, 4, 4, 1},
	} {
		page, err := st.ListMessages(ctx, ch.ID, user.ID, store.MessagePageRequest{AroundSeq: &tc.around, Limit: tc.limit})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Messages) != tc.limit || page.OldestSeq != tc.first || page.NewestSeq != tc.last ||
			page.HasOlder != (tc.first > 1) || page.HasNewer != (tc.last < 6) {
			t.Fatalf("around %d, limit %d: unexpected page %+v", tc.around, tc.limit, page)
		}
		for i, message := range page.Messages {
			if message.Body != fmt.Sprint(tc.first+int64(i)) {
				t.Fatalf("around %d: row %d contained %q", tc.around, i, message.Body)
			}
		}
	}
}
