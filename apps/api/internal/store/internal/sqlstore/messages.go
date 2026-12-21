package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

type MessageScope struct {
	db    *sql.DB
	where string
	args  []any
}

func ChannelMessages(db *sql.DB, channelID, topicID string) MessageScope {
	scope := MessageScope{db, "m.channel_id = $1 AND m.parent_message_id IS NULL", []any{channelID}}
	if topicID != "" {
		scope.where += " AND m.topic_id = $2"
		scope.args = append(scope.args, strings.TrimSpace(topicID))
	}
	return scope
}

func DirectMessages(db *sql.DB, conversationID string) MessageScope {
	return MessageScope{db, "m.direct_conversation_id = $1 AND m.parent_message_id IS NULL", []any{conversationID}}
}

func (s MessageScope) Messages(ctx context.Context, req store.MessagePageRequest) ([]store.Message, error) {
	req, err := store.NormalizeMessagePageRequest(req)
	if err != nil {
		return nil, err
	}
	switch {
	case req.AfterSeq != nil:
		return s.query(ctx, ">", req.AfterSeq, "ASC", req.Limit)
	case req.AroundSeq != nil:
		left, err := s.query(ctx, "<=", req.AroundSeq, "DESC", req.Limit)
		if err != nil {
			return nil, err
		}
		takeLeft := min(len(left), (req.Limit+1)/2)
		right, err := s.query(ctx, ">", req.AroundSeq, "ASC", req.Limit-takeLeft)
		if err != nil {
			return nil, err
		}
		left = left[:min(len(left), req.Limit-len(right))]
		slices.Reverse(left)
		return append(left, right...), nil
	default:
		messages, err := s.query(ctx, "<", req.BeforeSeq, "DESC", req.Limit)
		slices.Reverse(messages)
		return messages, err
	}
}

func (s MessageScope) query(ctx context.Context, op string, cursor *int64, order string, limit int) ([]store.Message, error) {
	where := s.where
	args := slices.Clone(s.args)
	if cursor != nil {
		args = append(args, *cursor)
		where += fmt.Sprintf(" AND m.channel_seq %s $%d", op, len(args))
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, MessageSelect+" WHERE "+where+" ORDER BY m.channel_seq "+order+" LIMIT $"+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []store.Message{}
	for rows.Next() {
		message, err := ScanMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (s MessageScope) Page(ctx context.Context, messages []store.Message) (store.MessagePage, error) {
	page := store.MessagePage{Messages: messages}
	if len(messages) == 0 {
		return page, nil
	}
	if seq := messages[0].ChannelSeq; seq != nil {
		page.OldestSeq = *seq
	}
	if seq := messages[len(messages)-1].ChannelSeq; seq != nil {
		page.NewestSeq = *seq
	}
	var err error
	page.HasOlder, err = s.hasMessage(ctx, "<", page.OldestSeq)
	if err != nil {
		return store.MessagePage{}, err
	}
	page.HasNewer, err = s.hasMessage(ctx, ">", page.NewestSeq)
	if err != nil {
		return store.MessagePage{}, err
	}
	return page, nil
}

func (s MessageScope) hasMessage(ctx context.Context, op string, cursor int64) (bool, error) {
	args := append(slices.Clone(s.args), cursor)
	query := fmt.Sprintf("SELECT 1 FROM messages m WHERE %s AND m.channel_seq %s $%d LIMIT 1", s.where, op, len(args))
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}
