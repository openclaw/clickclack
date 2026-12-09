# Channel audiences

Workspace channels keep their existing audience after migration. No membership
list is inferred from read receipts, bots, notifications, or historic activity.
An absent audience record means the existing workspace audience, including the
existing guest-channel restrictions. Channel `kind` does not grant access.

A workspace owner can configure a restricted channel with
`PUT /api/channels/{id}/audience`:

```json
{"restricted":true,"member_user_ids":["usr_alice","usr_bot"]}
```

Both fields are required. The list replaces membership atomically, accepts at
most 1,000 distinct current workspace members, and applies equally to humans and
bots. An empty list closes content access to everyone. Owners can still inspect
and repair the audience with `GET /api/channels/{id}/audience`; they do not receive
implicit content access. Moderators, ordinary members, guests and bots cannot
manage audiences. Bot tokens cannot call these management endpoints.

Guests keep their existing waiting-room restriction and cannot be granted access
to other channels. The reserved guest channel cannot have its audience changed.
Restore workspace visibility with `{"restricted":false,"member_user_ids":[]}`.
The owner controls this widening explicitly. Every change has an audit record.

Restricted membership gates channel discovery, history, threads, posts, reactions,
pins, read receipts, routes, ephemeral events, durable replay, search and uploads.
A shared upload remains accessible through another visible attachment. Existing
workspace-level event subscriptions do not receive restricted channel events;
they are not channel members. Notification recipients must have content access,
and queued web push delivery checks it again before sending.

Revocation applies to subsequent authorized reads and writes, including existing
WebSocket connections. `channel.audience_updated` is a private, metadata-only
workspace event to former and current channel members and workspace owners, naming the channel ID but no
content or member list. Clients must clear cached channel views and reload their
channel list. The bundled client does so. Reconnect/replay rechecks current access.
Already delivered data and in-flight authorized requests cannot be recalled.
Removing workspace membership cascades explicit channel membership, so rejoining
a workspace does not restore a previous restricted grant.

Workspace owners remain administrators of storage, backups, exports and audience
configuration. This is a collaboration access boundary, not protection against
the server operator. Channels are created with workspace visibility first; owners
must restrict them before posting sensitive content. Atomic private-channel
creation and audience-management UI are follow-up work.
