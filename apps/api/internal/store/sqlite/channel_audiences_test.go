package sqlite

import (
	"context"
	"github.com/openclaw/clickclack/apps/api/internal/store/sqlite/storedb"
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
	"path/filepath"
	"testing"
)

func TestChannelAudiences(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.ChannelAudiences(t, st, func(workspaceID, userID string) error {
		_, err := st.db.ExecContext(context.Background(), "DELETE FROM workspace_members WHERE workspace_id=? AND user_id=?", workspaceID, userID)
		return err
	})
}

func TestChannelAudienceMigrationKeepsExistingAudience(t *testing.T) {
	ctx := context.Background()
	st, err := Open("sqlite://" + filepath.Join(t.TempDir(), "audience-upgrade.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	applySQLiteMigrationsBefore(t, ctx, st, "0047_channel_audiences.sql")
	owner, err := st.EnsureBootstrap(ctx, "Migration owner", "audience-upgrade@example.test")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := st.ListWorkspaces(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := st.q.ListChannels(ctx, storedb.ListChannelsParams{WorkspaceID: ws[0].ID, ReaderUserID: owner.ID})
	if err != nil || len(rows) == 0 {
		t.Fatalf("legacy channels: %v %v", rows, err)
	}
	if err = st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = st.GetChannel(ctx, rows[0].ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	audience, err := st.GetChannelAudience(ctx, rows[0].ID, owner.ID)
	if err != nil || audience.Restricted {
		t.Fatalf("legacy audience changed: %+v %v", audience, err)
	}
}
