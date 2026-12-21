package postgres

import (
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestMessagePageEdges(t *testing.T) {
	t.Parallel()
	storetest.MessagePageEdges(t, newMigratedPostgresTestStore(t))
}
