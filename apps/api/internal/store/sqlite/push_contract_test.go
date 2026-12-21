package sqlite

import (
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestPushSubscriptionsUpsertAndCap(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionsUpsertAndCap(t, newTestStore(t))
}

func TestPushSubscriptionMovedToAnotherAccountStartsFresh(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionMovedToAnotherAccountStartsFresh(t, newTestStore(t))
}

func TestPushSubscriptionsRejectBadInput(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionsRejectBadInput(t, newTestStore(t))
}

func TestPushSubscriptionsCascadeWithTheUser(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PushSubscriptionsCascadeWithTheUser(t, st, st.db)
}

func TestPushNotificationRecipientsSeparatePushoverAndWebPush(t *testing.T) {
	t.Parallel()
	storetest.PushNotificationRecipientsSeparatePushoverAndWebPush(t, newTestStore(t))
}

func TestPushSubscriptionDeliveryFollowsTheSessionAndBackoff(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionDeliveryFollowsTheSessionAndBackoff(t, newTestStore(t))
}

func TestPushSubscriptionDeliveryIsRereadBeforeSending(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PushSubscriptionDeliveryIsRereadBeforeSending(t, st, st.db)
}

func TestMarkPushSubscriptionFailureIgnoresUnknownRows(t *testing.T) {
	t.Parallel()
	storetest.MarkPushSubscriptionFailureIgnoresUnknownRows(t, newTestStore(t))
}

func TestPushSubscriptionKeepsTheKeyItRegisteredUnder(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionKeepsTheKeyItRegisteredUnder(t, newTestStore(t))
}

func TestPushSubscriptionFailingSinceMarksTheStartOfARun(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PushSubscriptionFailingSinceMarksTheStartOfARun(t, st, st.db)
}

func TestPrunePushSubscriptionsNeedsRefusalsThroughTheWeek(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PrunePushSubscriptionsNeedsRefusalsThroughTheWeek(t, st, st.db)
}

func TestPrunePushSubscriptionsJudgesARunFromTheLastRegistration(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PrunePushSubscriptionsJudgesARunFromTheLastRegistration(t, st, st.db)
}

func TestPrunePushSubscriptionsRemovesOnlyDeadDevices(t *testing.T) {
	t.Parallel()
	st := newTestStore(t)
	storetest.PrunePushSubscriptionsRemovesOnlyDeadDevices(t, st, st.db)
}
