package postgres

import (
	"context"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
	"testing"
)

func TestChannelAudiences(t *testing.T) {
	t.Parallel()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	storetest.ChannelAudiences(t, st, func(workspaceID, userID string) error {
		_, err := st.db.ExecContext(context.Background(), "DELETE FROM workspace_members WHERE workspace_id=$1 AND user_id=$2", workspaceID, userID)
		return err
	})
}

func TestChannelAudienceMigrationKeepsExistingAudience(t *testing.T) {
	ctx := context.Background()
	st := newIsolatedPostgresTestStore(t)
	applyPostgresMigrationsBefore(t, ctx, st, "0040_channel_audiences.sql")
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
