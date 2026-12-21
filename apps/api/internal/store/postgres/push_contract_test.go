package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestPushSubscriptionsUpsertAndCap(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionsUpsertAndCap(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionMovedToAnotherAccountStartsFresh(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionMovedToAnotherAccountStartsFresh(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionsRejectBadInput(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionsRejectBadInput(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionsCascadeWithTheUser(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PushSubscriptionsCascadeWithTheUser(t, st, st.db)
}

func TestPushNotificationRecipientsSeparatePushoverAndWebPush(t *testing.T) {
	t.Parallel()
	storetest.PushNotificationRecipientsSeparatePushoverAndWebPush(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionDeliveryFollowsTheSessionAndBackoff(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionDeliveryFollowsTheSessionAndBackoff(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionDeliveryIsRereadBeforeSending(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PushSubscriptionDeliveryIsRereadBeforeSending(t, st, st.db)
}

func TestMarkPushSubscriptionFailureIgnoresUnknownRows(t *testing.T) {
	t.Parallel()
	storetest.MarkPushSubscriptionFailureIgnoresUnknownRows(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionKeepsTheKeyItRegisteredUnder(t *testing.T) {
	t.Parallel()
	storetest.PushSubscriptionKeepsTheKeyItRegisteredUnder(t, newMigratedPostgresTestStore(t))
}

func TestPushSubscriptionFailingSinceMarksTheStartOfARun(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PushSubscriptionFailingSinceMarksTheStartOfARun(t, st, st.db)
}

func TestPrunePushSubscriptionsNeedsRefusalsThroughTheWeek(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PrunePushSubscriptionsNeedsRefusalsThroughTheWeek(t, st, st.db)
}

func TestPrunePushSubscriptionsJudgesARunFromTheLastRegistration(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PrunePushSubscriptionsJudgesARunFromTheLastRegistration(t, st, st.db)
}

func TestPrunePushSubscriptionsRemovesOnlyDeadDevices(t *testing.T) {
	t.Parallel()
	st := newMigratedPostgresTestStore(t)
	storetest.PrunePushSubscriptionsRemovesOnlyDeadDevices(t, st, st.db)
}

func newMigratedPostgresTestStore(t *testing.T) *Store {
	t.Helper()
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestListMentionedUserIDsResolvesLikePosting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newMigratedPostgresTestStore(t)
	owner, err := st.EnsureBootstrap(ctx, "Owner", "mention-lookup-owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.EnsureDefaultWorkspaceMember(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Member", Email: "mention-lookup-member@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateUserProfile(ctx, store.UpdateUserProfileInput{UserID: member.ID, DisplayName: member.DisplayName, Handle: "lookup"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, member.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	channels, err := st.ListChannels(ctx, workspace.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const text = "@lookup and @nobody, see this"
	_, event, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channels[0].ID, AuthorID: owner.ID, Body: text})
	if err != nil {
		t.Fatal(err)
	}
	mentioned, err := st.ListMentionedUserIDs(ctx, workspace.ID, text)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(mentioned, ",") != member.ID || strings.Join(event.MentionedUserIDs, ",") != member.ID {
		t.Fatalf("the lookup found %v and posting recorded %v, want only %s", mentioned, event.MentionedUserIDs, member.ID)
	}
	if none, err := st.ListMentionedUserIDs(ctx, workspace.ID, "no one in particular"); err != nil || len(none) != 0 {
		t.Fatalf("a body with no mention resolved %v: %v", none, err)
	}
}
