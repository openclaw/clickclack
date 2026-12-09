package sqlite

import (
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
	"testing"
)

func TestPersonalFollowups(t *testing.T) {
	t.Parallel()
	storetest.PersonalFollowups(t, newTestStore(t))
}
