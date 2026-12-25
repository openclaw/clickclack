<script lang="ts">
  import { api, readableAPIError } from "../../lib/api";
  import type { Message } from "../../lib/types";
  let { message, menu = true }: { message: Message; menu?: boolean } = $props();
  let busy = $state(false);
  let saved = $state("");
  let error = $state("");

  async function mark(scope: "message" | "thread") {
    if (busy) return;
    busy = true;
    error = "";
    try {
      const id = scope === "thread" ? message.thread_root_id : message.id;
      await api(`/api/messages/${encodeURIComponent(id)}/followup`, {
        method: "PUT",
        body: JSON.stringify({ scope, marked: true }),
      });
      saved = scope;
      window.dispatchEvent(new Event("clickclack:followups-changed"));
    } catch (err) {
      error = readableAPIError(err, "Could not save follow-up");
    } finally {
      busy = false;
    }
  }
</script>

<button
  type="button"
  role={menu ? "menuitem" : undefined}
  disabled={busy}
  onclick={() => void mark("message")}
>
  {saved === "message" ? "Message saved for follow-up" : "Follow up on message"}
</button>
<button
  type="button"
  role={menu ? "menuitem" : undefined}
  disabled={busy}
  onclick={() => void mark("thread")}
>
  {saved === "thread" ? "Thread saved for follow-up" : "Follow up on thread"}
</button>
{#if error}<span role="status">{error}</span>{/if}
