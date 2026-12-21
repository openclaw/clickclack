package sqlstore

import (
	"database/sql"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

const MessageSelect = `SELECT m.id, COALESCE(m.route_id, ''), m.workspace_id, COALESCE(m.channel_id, ''), COALESCE(m.direct_conversation_id, ''), m.author_id, m.parent_message_id, m.thread_root_id, COALESCE(m.topic_id, ''), m.channel_seq, m.thread_seq,
		       m.body, m.body_format, m.created_at, m.edited_at, m.deleted_at,
		       u.id, u.kind, u.owner_user_id, u.display_name, u.handle, u.avatar_url, u.created_at,
		       author_tombstone.former_handle, author_tombstone.deleted_at,
		       m.quoted_message_id, m.quoted_body_snapshot, m.quoted_author_id,
		       qu.id, qu.kind, qu.owner_user_id, qu.display_name, qu.handle, qu.avatar_url, qu.created_at,
		       quoted_tombstone.former_handle, quoted_tombstone.deleted_at,
		       m.client_nonce, m.kind, COALESCE(m.turn_id, '')
		FROM messages m
		JOIN users u ON u.id = m.author_id
		LEFT JOIN bot_tombstones author_tombstone ON author_tombstone.bot_user_id = u.id
		LEFT JOIN users qu ON qu.id = m.quoted_author_id
		LEFT JOIN bot_tombstones quoted_tombstone ON quoted_tombstone.bot_user_id = qu.id`

type scanner interface {
	Scan(...any) error
}

func ScanMessage(row scanner) (store.Message, error) {
	var m store.Message
	var author store.User
	var ownerID, formerHandle sql.NullString
	var quoteID, quoteKind, quoteOwner, quoteName, quoteHandle, quoteAvatar, quoteCreated, quoteFormer sql.NullString
	var quoteDeleted *string
	err := row.Scan(
		&m.ID, &m.RouteID, &m.WorkspaceID, &m.ChannelID, &m.DirectConversationID, &m.AuthorID,
		&m.ParentMessageID, &m.ThreadRootID, &m.TopicID, &m.ChannelSeq, &m.ThreadSeq,
		&m.Body, &m.BodyFormat, &m.CreatedAt, &m.EditedAt, &m.DeletedAt,
		&author.ID, &author.Kind, &ownerID, &author.DisplayName, &author.Handle, &author.AvatarURL, &author.CreatedAt,
		&formerHandle, &author.DeletedAt,
		&m.QuotedMessageID, &m.QuotedBodySnapshot, &m.QuotedAuthorID,
		&quoteID, &quoteKind, &quoteOwner, &quoteName, &quoteHandle, &quoteAvatar, &quoteCreated,
		&quoteFormer, &quoteDeleted, &m.Nonce, &m.Kind, &m.TurnID,
	)
	if err != nil {
		return store.Message{}, err
	}
	author.OwnerUserID = ownerID.String
	author.FormerHandle = formerHandle.String
	m.Author = &author
	if quoteID.Valid {
		m.QuotedAuthor = &store.User{
			ID: quoteID.String, Kind: quoteKind.String, OwnerUserID: quoteOwner.String,
			DisplayName: quoteName.String, Handle: quoteHandle.String, AvatarURL: quoteAvatar.String,
			CreatedAt: quoteCreated.String, FormerHandle: quoteFormer.String, DeletedAt: quoteDeleted,
		}
	}
	return m, nil
}

func ScanSearchPageRow(row *sql.Rows) (store.SearchPageEntry, string, error) {
	var result store.SearchPageEntry
	hit := &result.Hit
	var ownerID, formerHandle sql.NullString
	var snippet string
	err := row.Scan(
		&hit.ID, &hit.WorkspaceID, &hit.ChannelID, &hit.ChannelName, &hit.DirectConversationID,
		&hit.Author.ID, &hit.Author.Kind, &ownerID, &hit.Author.DisplayName, &hit.Author.Handle,
		&hit.Author.AvatarURL, &hit.Author.CreatedAt, &formerHandle, &hit.Author.DeletedAt,
		&hit.ParentMessageID, &hit.ThreadRootID, &hit.ChannelSeq, &hit.ThreadSeq,
		&hit.CreatedAt, &result.CursorCreatedAt, &hit.EditedAt, &hit.ReplyCount,
		&hit.LastReplyAt, &result.Rank, &snippet,
	)
	if err != nil {
		return store.SearchPageEntry{}, "", err
	}
	hit.Author.OwnerUserID = ownerID.String
	hit.Author.FormerHandle = formerHandle.String
	return result, snippet, nil
}
