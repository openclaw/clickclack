<script lang="ts">
  import { onMount } from "svelte";
  import { api, readableAPIError } from "../../lib/api";
  import type { Channel, Message } from "../../lib/types";
  type Item = { message: Message; scope: "message" | "thread"; created_at: string };
  let {
    workspaceID,
    userID,
    channels,
    onOpen,
  }: {
    workspaceID: string;
    userID: string;
    channels: Channel[];
    onOpen: (message: Message, scope: "message" | "thread") => Promise<void>;
  } = $props();
  let dialog: HTMLDialogElement;
  let items = $state<Item[]>([]);
  let next = $state("");
  let error = $state("");
  let busy = $state(false);
  let serial = 0;

  $effect(() => {
    void workspaceID;
    void userID;
    serial++;
    items = [];
    next = "";
    error = "";
    busy = false;
    dialog?.close();
  });

  async function load(append = false) {
    const request = ++serial;
    const workspace = workspaceID;
    const user = userID;
    busy = true;
    error = "";
    try {
      const page = await api<{ items: Item[]; next_cursor?: string }>(
        `/api/workspaces/${encodeURIComponent(workspace)}/followups?before=${encodeURIComponent(append ? next : "")}`,
      );
      if (request !== serial || workspace !== workspaceID || user !== userID) return;
      items = append ? [...items, ...page.items] : page.items;
      next = page.next_cursor || "";
    } catch (err) {
      if (request === serial) error = readableAPIError(err, "Could not load follow-ups");
    } finally {
      if (request === serial) busy = false;
    }
  }

  async function clear(item: Item) {
    const workspace = workspaceID;
    const user = userID;
    try {
      await api(`/api/messages/${encodeURIComponent(item.message.id)}/followup`, {
        method: "PUT",
        body: JSON.stringify({ scope: item.scope, marked: false }),
      });
      if (workspace === workspaceID && user === userID) await load();
    } catch (err) {
      if (workspace === workspaceID && user === userID)
        error = readableAPIError(err, "Could not clear follow-up");
    }
  }

  async function open(item: Item) {
    const workspace = workspaceID;
    const user = userID;
    try {
      await onOpen(item.message, item.scope);
      if (workspace === workspaceID && user === userID) dialog.close();
    } catch (err) {
      if (workspace === workspaceID && user === userID)
        error = readableAPIError(err, "Could not open follow-up");
    }
  }

  function show() {
    dialog.showModal();
    void load();
  }
  onMount(() => {
    const refresh = () => {
      if (dialog.open) void load();
    };
    const revoke = () => {
      serial++;
      items = [];
      next = "";
      error = "";
      busy = false;
      dialog.close();
    };
    window.addEventListener("clickclack:followups-changed", refresh);
    window.addEventListener("clickclack:audience-changed", revoke);
    return () => {
      window.removeEventListener("clickclack:followups-changed", refresh);
      window.removeEventListener("clickclack:audience-changed", revoke);
    };
  });
</script>

<button class="nav-item inbox-trigger" type="button" onclick={show}>Follow-ups</button>
<dialog bind:this={dialog} aria-label="Personal follow-ups">
  <header>
    <h2>Follow-ups</h2>
    <button type="button" onclick={() => dialog.close()}>Close</button>
  </header>
  <p>Saved messages and threads across your channels. Clear them when you are done.</p>
  {#if error}<p role="alert">{error}</p>{/if}
  {#if busy}<p role="status">Loading…</p>{/if}
  {#if !busy && !error && items.length === 0}<p>No follow-ups saved.</p>{/if}
  <ul>
    {#each items as item (`${item.message.id}:${item.scope}`)}
      <li>
        <button class="followup-link" type="button" onclick={() => void open(item)}>
          <small>
            {item.scope === "thread" ? "Thread" : "Message"} · #{channels.find(
              (channel) => channel.id === item.message.channel_id,
            )?.name || "channel"}
          </small>
          <span>
            {item.message.deleted_at ? "Deleted message" : item.message.body || "Attachment"}
          </span>
        </button>
        <button
          type="button"
          aria-label={`Clear ${item.scope} follow-up`}
          onclick={() => void clear(item)}
        >
          Done
        </button>
      </li>
    {/each}
  </ul>
  {#if next}
    <button type="button" disabled={busy} onclick={() => void load(true)}>Load more</button>
  {/if}
</dialog>

<style>
  .inbox-trigger {
    margin: 0.5rem 0.75rem;
    width: calc(100% - 1.5rem);
    text-align: left;
  }
  dialog button {
    font: inherit;
    color: var(--text);
    background: var(--panel-2);
    border: 1px solid var(--line);
    border-radius: 6px;
    padding: 0.45rem 0.65rem;
    cursor: pointer;
  }
  dialog button:hover {
    background: var(--hover-strong);
  }
  dialog button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  dialog button:disabled {
    opacity: 0.55;
    cursor: default;
  }
  dialog > p {
    color: var(--muted);
    font-size: 0.9rem;
  }
  dialog {
    max-width: min(40rem, 90vw);
    width: 90vw;
    max-height: 80vh;
    border: 1px solid var(--line);
    border-radius: 12px;
    padding: 1.25rem;
    color: var(--text);
    background: var(--panel);
  }
  dialog::backdrop {
    background: #0006;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }
  h2 {
    margin: 0;
  }
  ul {
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 1rem;
    border-top: 1px solid var(--line);
    padding: 0.75rem 0;
  }
  .followup-link {
    display: grid;
    gap: 0.3rem;
    text-align: left;
    min-width: 0;
    flex: 1;
    background: transparent;
    border-color: transparent;
  }
  .followup-link span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  small {
    opacity: 0.7;
  }
</style>
