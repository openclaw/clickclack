# Personal follow-ups

Personal follow-ups track channel messages and threads that need attention without
rewinding read receipts. They belong to the signed-in human or bot account, never
to the workspace. Other members cannot read or clear your marks.

`PUT /api/messages/{message_id}/followup` with
`{"scope":"message","marked":true}` marks a single message. Use `scope: "thread"`
on a root message to mark its whole thread. Marking is idempotent. Set `marked`
to `false` to clear that scope explicitly. Message and thread marks are independent.
Reading a channel, opening a thread, reconnecting, editing or replying does not
clear either mark. Existing channel and DM receipts remain monotonic.

`GET /api/workspaces/{workspace_id}/followups` returns the account's marks across
currently accessible channels. Each item includes its message, scope and creation
time. Lists scan at most 100 marks per page; use the opaque `next_cursor` as
`before` until it is absent (even when a page is empty after access filtering).
Deleted messages already marked remain as tombstones so the reminder can be
cleared; new marks on deleted messages are rejected. Lost channel or workspace
access hides marks immediately. Restored access reveals uncleared marks again.
`followup.updated` is a private durable event delivered only to the account that
changed its marks. Bot requests need `messages:read` and are restricted to their
token's workspace. Direct messages are not part of this first channel-only API.

Use **Follow up on message** or **Follow up on thread** in the message actions
menu, then open **Follow-ups** in the sidebar to find saved items across channels.
Open an item to return to its conversation; select **Done** to clear that mark.
The list refreshes when another connected client changes your marks.

This is the first inbox step. Automatic per-thread unread tracking remains
follow-up work; unread threads are not marked automatically.

The list is ordered by message ID and then scope, descending. Its cursor must be
passed back unchanged. It never advances channel receipts or clears a mark as a
side effect of listing.
