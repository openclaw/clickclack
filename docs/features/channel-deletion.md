# Permanent channel deletion

A signed-in human workspace owner can delete one archived channel. In
**Channel settings**, select **Delete channel**, type the current channel name
(without `#`) and immutable channel ID, then select **Delete permanently**.
There is no undo. Archive the channel instead if you may need its history.

## API and safeguards

Send the internal ID in both the path and the confirmation. Use `name`, even
when the channel has a different display title.

```http
DELETE /api/channels/chn_example
Content-Type: application/json

{"confirm_channel_id":"chn_example","confirm_name":"launch-room"}
```

The server rechecks the owner's role, the archived state and both confirmation
values inside the deletion transaction. Bot tokens, moderators, members, guests
and outsiders cannot delete channels. A stale name, wrong ID, active channel or
protected channel returns HTTP 409 without changing the channel.

The reserved guest channel and the workspace's last channel are protected.
Retire any external integration mapping first. Clear `external_managed` and
`external_ref` only after the integration has stopped using the channel.

## Content and retention

The transaction removes roots, replies, tombstones, quote snapshots, thread
state, reactions, pins, personal follow-ups, read cursors, notification settings,
explicit membership, channel topics, search entries and channel events. An
outside message quoting this channel blocks deletion. Cross-channel quotes
would need a redaction policy before that restriction could change.

Surviving message sequences and event cursors stay unchanged. Old channel and
thread links stop working, even if someone creates another channel with the
same name. Individual message deletion still keeps cursor-stable tombstones.

The workspace audit log retains the actor ID, channel ID, former name, deletion
time and counts of messages, events and exclusive uploads. It stores no message
bodies, filenames, quote snapshots or event payloads. Existing audit records
keep their normal lifetime. Deletion cannot recall backups, browser caches,
exports, notifications already sent or copies held by external systems.

## Upload cleanup

Only uploads whose last reference was in this channel are removed. Attachments
and upload links in other channels or DMs protect the file, as do workspace
icons and profile avatars. Cleanup recognizes the `/api/uploads/{id}` path in
surviving messages, quotes, channel links and avatars, including absolute links.
Because a server can have multiple public names, any host and literal examples
of that path count as references. For text with relative path segments like
`../`, cleanup conservatively protects upload IDs at the end of paths in that
text. This can keep an extra file. Bare IDs do not count.
A link alone grants no new access.
Only an attachment in the deleted channel can establish ownership for cleanup.
A pasted URL cannot authorize deletion of an otherwise unattached file, even
when its last attachment was removed earlier. Those files keep their existing
retention policy.

PostgreSQL migration 0041 coordinates message, channel and avatar links with deletion.
Writes that reference an upload take a shared key lock on it, so deletion waits
for those transactions before checking references. SQLite already serializes
these writes with its immediate transaction.

The transaction removes exclusive upload metadata and records pending cleanup
jobs. Physical deletion starts after commit. HTTP 200 with
`{"deleted":true,"cleanup_pending":false}` means cleanup completed. If
`cleanup_pending` is true, the channel and exclusive uploads are already
inaccessible. The pending jobs can retry local file or object storage cleanup
without repeating the deletion.

## Connected clients and replay

A private workspace event, `channel.deleted`, reaches the former audience and
workspace owners. Its payload contains only `{"channel_id":"chn_example"}`.
A client must discard that channel's sidebar entry, history, drafts, subscriptions
and thread view, ignore stale responses and navigate to an accessible
conversation or empty workspace. Embedded views close their connection.

When deletion removes a replay cursor, the socket closes with code `4001`.
Refresh the authoritative channel list and active view using the existing
[realtime recovery flow](realtime.md). If a previously visible channel is
missing, the list cannot tell a deletion from a loss of access. The app clears
that channel’s local drafts in either case to prevent sending them elsewhere.
Drafts and edits from surviving conversations stay intact.

## Verification

`TestChannelDeletion` runs the same HTTP, database, storage failure, concurrency
and WebSocket cases against SQLite and PostgreSQL with
`CLICKCLACK_POSTGRES_TEST_DSN` set. The Playwright tests in
`tests/e2e/channel-deletion.spec.ts` exercise the bundled client with synthetic
channels, including a connected thread, embeds and a delayed history response.
