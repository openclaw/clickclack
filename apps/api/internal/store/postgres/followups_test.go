package postgres

import (
	"context"
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
	"testing"
)

func TestPersonalFollowups(t *testing.T) {
	t.Parallel()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	storetest.PersonalFollowups(t, st)
}
