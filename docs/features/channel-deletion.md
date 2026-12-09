# Permanent channel deletion contract

Permanent channel deletion is not available yet. Until this contract has an
implementation and passing SQLite, PostgreSQL and connected-client proofs, use
channel archiving. Do not purge a running server's database manually.

The first implementation will delete one archived channel. It will not change
`DELETE /api/messages/{id}`: individual message deletion keeps cursor-stable
tombstones. Individual message purge requires its own retention decision.

## Authority and confirmation

Only a signed-in human workspace owner may permanently delete a channel. Bot
tokens, moderators, ordinary members, guests and outsiders must be refused.
The request must explicitly confirm the immutable channel ID and current channel
name. Require the channel to be archived first so a mistaken deletion cannot
silently race active conversation. Recheck all conditions in the deletion
transaction. A stale name or unarchived channel must fail without side effects.

Protect the reserved guest channel, the workspace's last channel, and externally
managed channels. The owner must retire an external integration's channel mapping
before the channel becomes eligible. Refuse unsupported references rather than
leaving an integration pointed at a deleted room.

## Content and retention

Delete channel messages (including replies and tombstones), thread state,
reactions, pins, read cursors, notification preferences, explicit membership,
channel-scoped topics and channel route IDs in one transaction. Remove channel
content from search and delete durable events that contain its content. Do not
renumber any surviving message sequence or event cursor. A deleted route must
never resolve to a newly created channel with the same name.

Retain a metadata-only workspace audit record with actor ID, channel ID, former
name, deletion time and counts. It must contain no message bodies, filenames,
quote snapshots or event payloads. Existing audit records retain their normal
workspace lifetime. The API is not a guarantee of erasure from backups, browser
caches, exports, already sent notifications or external integration systems.

Quote snapshots within the deleted channel disappear with their messages.
Before deletion, verify that no cross-channel quote snapshot can survive; the
current quote contract limits quotes to their source channel or thread. Any
future cross-channel quoting must define redaction before deletion is enabled.

## Upload cleanup

Delete an upload only if the deleted channel is its last reference. Preserve
uploads used by another channel, a DM, a workspace icon or a profile. Unattached
uploads remain governed by their existing retention policy; do not guess that
they belonged to the deleted channel.

Write cleanup jobs for exclusively referenced uploads in the same database
transaction, using the existing pending-upload-cleanup mechanism. Commit before
deleting local files or remote objects. Storage failures must leave a retryable
job and must not restore the channel or delete shared objects. The final response
must distinguish committed channel deletion from pending physical cleanup.

## Connected clients and replay

Commit a metadata-only `channel.deleted` event to the workspace event stream. Its
payload identifies only the retired channel. Deliver it to affected connected
members without requiring access to a channel that no longer exists. Clients
must remove the sidebar entry and cached channel history, close its thread,
discard channel drafts and subscriptions, and navigate to an accessible channel
or an empty workspace view. A stale browser request must not repopulate the view.

Requests for deleted content and uploads must fail after deletion. A reconnect
whose previous cursor was purged must use the existing invalid-cursor recovery
path and refresh its authoritative channel list. Test live retirement and
reconnect recovery; a SQL cascade alone is not completion.

## Required proof

Run the same contract tests against SQLite and PostgreSQL: all six actor roles,
wrong and stale confirmation, protected channels, rollback, shared uploads,
retry after storage failure, search and route retirement, audit redaction,
concurrent writes, active clients and replay after cursor removal. Verify the
bundled client on synthetic data, including pending requests and thread views.
Only then expose the permanent-deletion endpoint and owner UI.
