package sqlite

import (
	"context"
	"fmt"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/internal/sqlstore"
	"github.com/openclaw/clickclack/apps/api/internal/store/sqlite/storedb"
)

func (s *Store) listMessagePage(ctx context.Context, scope sqlstore.MessageScope, userID string, req store.MessagePageRequest) (store.MessagePage, error) {
	messages, err := scope.Messages(ctx, req)
	if err != nil {
		return store.MessagePage{}, err
	}
	messages, err = s.hydrateAttachments(ctx, messages)
	if err != nil {
		return store.MessagePage{}, err
	}
	messages, err = s.hydrateThreadStates(ctx, messages)
	if err != nil {
		return store.MessagePage{}, err
	}
	messages, err = s.hydrateReactions(ctx, userID, messages)
	if err != nil {
		return store.MessagePage{}, err
	}
	return scope.Page(ctx, messages)
}

func (s *Store) hydrateReactions(ctx context.Context, userID string, messages []store.Message) ([]store.Message, error) {
	ids := make([]string, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	if len(ids) == 0 {
		return messages, nil
	}

	rows, err := s.q.ListReactionsForMessages(ctx, storedb.ListReactionsForMessagesParams{
		UserID:     userID,
		MessageIds: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("load reactions: %w", err)
	}

	reactionsByMsg := make(map[string][]store.ReactionSummary, len(ids))
	for _, row := range rows {
		reactionsByMsg[row.MessageID] = append(reactionsByMsg[row.MessageID], store.ReactionSummary{
			Emoji:       row.Emoji,
			Count:       row.ReactionCount,
			ReactedByMe: row.ReactedByMe != 0,
		})
	}

	for i := range messages {
		messages[i].Reactions = reactionsByMsg[messages[i].ID]
		if messages[i].Reactions == nil {
			messages[i].Reactions = []store.ReactionSummary{}
		}
	}
	return messages, nil
}

func (s *Store) hydrateThreadStates(ctx context.Context, messages []store.Message) ([]store.Message, error) {
	rootIDs := make([]string, 0, len(messages))
	for _, message := range messages {
		if message.ParentMessageID == nil {
			rootIDs = append(rootIDs, message.ID)
		}
	}
	if len(rootIDs) == 0 {
		return messages, nil
	}
	rows, err := storedb.New(s.db).ListThreadStates(ctx, rootIDs)
	if err != nil {
		return nil, err
	}
	states := make(map[string]store.ThreadState, len(rootIDs))
	for _, row := range rows {
		states[row.RootMessageID] = storeThreadStateFromDB(row)
	}
	for i := range messages {
		if messages[i].ParentMessageID != nil {
			continue
		}
		state, ok := states[messages[i].ID]
		if !ok {
			state = store.ThreadState{RootMessageID: messages[i].ID}
		}
		messages[i].ThreadState = &state
	}
	return messages, nil
}
