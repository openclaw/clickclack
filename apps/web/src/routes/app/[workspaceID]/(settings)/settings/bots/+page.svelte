<script lang="ts">
  import {
    activeTokens,
    botLoadErrorMessage,
    deleteBot as deleteBotIdentity,
    isServiceBot,
    listWorkspaceBots,
    listWorkspaceBotTokens,
    removeBotFromWorkspace,
    revokeBotToken,
    expandBotScopes,
    summarizeBotScopes,
    type BotToken,
    type BotWithTokens,
    type CreateBotResponse,
  } from "#lib/bots";
  import { APIError } from "#lib/api";
  import { isWorkspaceManager } from "#lib/permissions";
  import BotCreateForm, {
    type BotCreateDetail,
  } from "../../../../../../components/settings/bots/BotCreateForm.svelte";
  import BotTokenForm from "../../../../../../components/settings/bots/BotTokenForm.svelte";
  import TokenRevealPanel from "../../../../../../components/settings/bots/TokenRevealPanel.svelte";
  import { untrack } from "svelte";

  let { data } = $props();

  let bots = $state<BotWithTokens[]>(untrack(() => data.bots));
  let loadError = $state(untrack(() => data.loadError));
  let refreshing = $state(false);
  let showCreate = $state(false);
  let revealed = $state<{
    bot: BotWithTokens["bot"];
    connect: "code" | "token";
    token?: BotToken;
    tokenName?: string;
    scopes?: string[];
  } | null>(null);
  let expandedBotID = $state<string | null>(null);
  let mintingBotID = $state<string | null>(null);
  let mintingMode = $state<"token" | "code">("token");
  let pendingAction = $state<{ botID: string; kind: "revoke" | "remove" | "delete" } | null>(null);
  let actionError = $state("");
  let scopesExpandedTokenID = $state<string | null>(null);

  function toggleScopeList(tokenID: string) {
    scopesExpandedTokenID = scopesExpandedTokenID === tokenID ? null : tokenID;
  }

  const me = $derived(data.me);
  const workspaceID = $derived(data.workspaceID);
  const workspaceIdentifier = $derived(data.workspaceIdentifier || data.workspaceID);
  const canManage = $derived(isWorkspaceManager(data.workspace?.role));
  const canCreateService = $derived(canManage);

  function ownerBadge(bot: BotWithTokens["bot"]): string {
    if (isServiceBot(bot)) return "Service";
    if (me && bot.owner_user_id === me.id) return "Owned by you";
    return `Owned`;
  }

  function canRotate(bot: BotWithTokens["bot"]): boolean {
    if (isServiceBot(bot)) return canManage;
    return !!me && bot.owner_user_id === me.id;
  }

  function canRemove(): boolean {
    return canManage;
  }

  function canDelete(bot: BotWithTokens["bot"]): boolean {
    if (isServiceBot(bot)) return canManage;
    return !!me && bot.owner_user_id === me.id;
  }

  function toggleExpand(botID: string) {
    expandedBotID = expandedBotID === botID ? null : botID;
  }

  async function refresh() {
    refreshing = true;
    try {
      bots = await listWorkspaceBots(workspaceID);
      loadError = "";
    } catch (err) {
      loadError = botLoadErrorMessage(err);
    } finally {
      refreshing = false;
    }
  }

  async function refreshOneBotTokens(botID: string) {
    try {
      const tokens = await listWorkspaceBotTokens(workspaceID, botID);
      bots = bots.map((b) => (b.bot.id === botID ? { ...b, tokens } : b));
    } catch (err) {
      actionError = botLoadErrorMessage(err);
    }
  }

  function handleCreated(response: CreateBotResponse, detail: BotCreateDetail) {
    showCreate = false;
    revealed = {
      bot: response.bot,
      connect: detail.connect,
      token: response.bot_token,
      tokenName: detail.tokenName,
      scopes: detail.scopes,
    };
    bots = [{ bot: response.bot, tokens: response.bot_token ? [response.bot_token] : [] }, ...bots];
    expandedBotID = response.bot.id;
  }

  function startMinting(botID: string, mode: "token" | "code") {
    actionError = "";
    mintingBotID = botID;
    mintingMode = mode;
  }

  async function handleTokenCreated(bot: BotWithTokens["bot"], token: BotToken) {
    mintingBotID = null;
    revealed = { bot, connect: "token", token };
    await refreshOneBotTokens(bot.id);
  }

  function handleCodeRequested(bot: BotWithTokens["bot"], name: string, scopes: string[]) {
    mintingBotID = null;
    revealed = { bot, connect: "code", tokenName: name, scopes };
  }

  async function revokeOne(bot: BotWithTokens["bot"], token: BotToken) {
    if (!confirm(`Revoke "${token.name || "token"}"? Anything using it will fail immediately.`)) {
      return;
    }
    pendingAction = { botID: bot.id, kind: "revoke" };
    actionError = "";
    try {
      await revokeBotToken(token.id);
      await refreshOneBotTokens(bot.id);
    } catch (err) {
      actionError = botLoadErrorMessage(err);
    } finally {
      pendingAction = null;
    }
  }

  async function removeBot(bot: BotWithTokens["bot"]) {
    const message = `Remove ${botLabel(bot)} from this workspace? Its tokens here will be revoked.`;
    if (!confirm(message)) return;
    pendingAction = { botID: bot.id, kind: "remove" };
    actionError = "";
    try {
      await removeBotFromWorkspace(workspaceID, bot.id);
      bots = bots.filter((b) => b.bot.id !== bot.id);
      if (expandedBotID === bot.id) expandedBotID = null;
    } catch (err) {
      actionError = botLoadErrorMessage(err);
    } finally {
      pendingAction = null;
    }
  }

  async function deleteBotEverywhere(bot: BotWithTokens["bot"]) {
    const label = botLabel(bot);
    const release = bot.handle ? `, and releases ${formatHandle(bot.handle)} for reuse` : "";
    const message = `Delete ${label} everywhere? This permanently retires this bot identity and revokes all of its tokens and integrations in every workspace${release}. Existing messages keep the old identity marked as deleted.`;
    if (!confirm(message)) return;
    pendingAction = { botID: bot.id, kind: "delete" };
    actionError = "";
    try {
      await deleteBotIdentity(bot.id);
      bots = bots.filter((entry) => entry.bot.id !== bot.id);
      if (expandedBotID === bot.id) expandedBotID = null;
      if (revealed?.bot.id === bot.id) revealed = null;
    } catch (err) {
      actionError =
        err instanceof APIError && err.status === 403 ? err.message : botLoadErrorMessage(err);
    } finally {
      pendingAction = null;
    }
  }

  function formatDate(value: string | undefined): string {
    if (!value) return "—";
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) return "—";
    return d.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
  }

  function formatHandle(handle: string): string {
    return handle.startsWith("@") ? handle : `@${handle}`;
  }

  function botLabel(bot: BotWithTokens["bot"]): string {
    return bot.handle ? formatHandle(bot.handle) : bot.display_name || "this bot";
  }

  function initials(name: string): string {
    const parts = name.trim().split(/\s+/).filter(Boolean);
    if (parts.length >= 2) return (parts[0]![0]! + parts[1]![0]!).toUpperCase();
    return name.slice(0, 2).toUpperCase();
  }

  const countLabel = $derived(`${bots.length} ${bots.length === 1 ? "bot" : "bots"}`);
</script>

<div class="ws-bots-page">
  <header class="ws-page__header">
    <h1 class="ws-page__h1">Bots &amp; agents</h1>
    <p class="ws-page__lead">
      Bots are workspace members backed by tokens. Plug a token into OpenClaw to give an agent a
      presence in this workspace.
    </p>
  </header>

  <div class="ws-bots__toolbar">
    <div class="ws-bots__count">{countLabel}</div>
    <div class="ws-bots__toolbar-actions">
      <button type="button" class="ws-btn" onclick={refresh} disabled={refreshing} title="Refresh">
        {refreshing ? "Refreshing…" : "Refresh"}
      </button>
      {#if me}
        <button
          type="button"
          class="ws-btn ws-btn--primary"
          onclick={() => {
            showCreate = true;
            revealed = null;
          }}
          disabled={showCreate}
        >
          <svg
            viewBox="0 0 24 24"
            width="14"
            height="14"
            fill="none"
            stroke="currentColor"
            stroke-width="2.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M12 5v14M5 12h14" />
          </svg>
          Add bot
        </button>
      {/if}
    </div>
  </div>

  {#if loadError}
    <div class="ws-settings__error">{loadError}</div>
  {/if}

  {#if revealed && me}
    {#key revealed}
      <TokenRevealPanel
        connect={revealed.connect}
        token={revealed.token}
        {workspaceID}
        tokenName={revealed.tokenName}
        scopes={revealed.scopes}
        botHandle={revealed.bot.handle}
        botUserID={revealed.bot.id}
        workspace={workspaceIdentifier}
        onDismiss={() => {
          const botID = revealed?.bot.id;
          const wasCode = revealed?.connect === "code";
          revealed = null;
          // A claimed code mints a token in the background; refresh so the
          // row's token count reflects reality.
          if (wasCode && botID) void refreshOneBotTokens(botID);
        }}
      />
    {/key}
  {/if}

  {#if showCreate && me}
    <div class="ws-bots__panel">
      <BotCreateForm
        {workspaceID}
        currentUserID={me.id}
        {canCreateService}
        onCreated={handleCreated}
        onCancel={() => (showCreate = false)}
      />
    </div>
  {/if}

  {#if actionError}
    <div class="ws-settings__error">{actionError}</div>
  {/if}

  {#if bots.length === 0 && !loadError}
    <div class="ws-bots__empty">No bots yet. Add one to plug an agent into this workspace.</div>
  {:else}
    <div class="ws-bots__list">
      {#each bots as entry (entry.bot.id)}
        {@const bot = entry.bot}
        {@const tokens = activeTokens(entry.tokens)}
        {@const expanded = expandedBotID === bot.id}
        {@const acting = pendingAction?.botID === bot.id}
        {@const minting = mintingBotID === bot.id}
        <div class="ws-bots__row" class:is-expanded={expanded}>
          <button
            type="button"
            class="ws-bots__row-main"
            aria-expanded={expanded}
            onclick={() => toggleExpand(bot.id)}
          >
            <span
              class="ws-members__avatar ws-members__avatar--{isServiceBot(bot) ? 'human' : 'bot'}"
              aria-hidden="true"
            >
              {#if bot.avatar_url}
                <img src={bot.avatar_url} alt="" />
              {:else}
                {initials(bot.display_name || bot.handle || "?")}
              {/if}
            </span>
            <div class="ws-bots__row-text">
              <div class="ws-bots__row-name">{bot.display_name || bot.handle}</div>
              <div class="ws-bots__row-meta">
                {#if bot.handle}
                  <code class="ws-members__handle">{formatHandle(bot.handle)}</code>
                  <span class="ws-members__dot" aria-hidden="true">·</span>
                {/if}
                <span>Created {formatDate(bot.created_at)}</span>
                <span class="ws-members__dot" aria-hidden="true">·</span>
                <span>{tokens.length} active {tokens.length === 1 ? "token" : "tokens"}</span>
              </div>
            </div>
            <span
              class="ws-bots__owner-pill ws-bots__owner-pill--{isServiceBot(bot)
                ? 'service'
                : 'user'}"
            >
              {ownerBadge(bot)}
            </span>
            <span class="ws-bots__chevron" aria-hidden="true">
              <svg
                viewBox="0 0 24 24"
                width="16"
                height="16"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <polyline points={expanded ? "18 15 12 9 6 15" : "6 9 12 15 18 9"} />
              </svg>
            </span>
          </button>

          {#if expanded}
            <div class="ws-bots__detail">
              <div class="ws-bots__detail-header">
                <div>
                  <h4 class="ws-bots__detail-title">Tokens</h4>
                  <p class="ws-bots__detail-hint">
                    Each token authenticates one OpenClaw process. Rotate to mint a new one; revoke
                    to cut off whatever is using it.
                  </p>
                </div>
                <div class="ws-bots__detail-actions">
                  {#if canRotate(bot)}
                    <button
                      type="button"
                      class="ws-btn"
                      onclick={() => startMinting(bot.id, "code")}
                      disabled={acting || minting}
                    >
                      New setup code
                    </button>
                    <button
                      type="button"
                      class="ws-btn"
                      onclick={() => startMinting(bot.id, "token")}
                      disabled={acting || minting}
                    >
                      Mint new token
                    </button>
                  {/if}
                  {#if canRemove()}
                    <button
                      type="button"
                      class="ws-btn ws-btn--danger"
                      onclick={() => removeBot(bot)}
                      disabled={acting}
                    >
                      {acting && pendingAction?.kind === "remove"
                        ? "Removing…"
                        : "Remove from workspace"}
                    </button>
                  {/if}
                  {#if canDelete(bot)}
                    <button
                      type="button"
                      class="ws-btn ws-btn--danger"
                      onclick={() => deleteBotEverywhere(bot)}
                      disabled={acting}
                    >
                      {acting && pendingAction?.kind === "delete" ? "Deleting…" : "Delete bot"}
                    </button>
                  {/if}
                </div>
              </div>

              {#if minting}
                <div class="ws-bots__token-form-panel">
                  <BotTokenForm
                    {workspaceID}
                    botUserID={bot.id}
                    mode={mintingMode}
                    onCreated={(token) => handleTokenCreated(bot, token)}
                    onCode={(name, scopes) => handleCodeRequested(bot, name, scopes)}
                    onCancel={() => (mintingBotID = null)}
                  />
                </div>
              {/if}

              {#if tokens.length === 0}
                <p class="ws-bots__detail-empty">
                  No active tokens. Mint one to get this bot online.
                </p>
              {:else}
                <ul class="ws-bots__token-list">
                  {#each tokens as token (token.id)}
                    <li class="ws-bots__token-row">
                      <div class="ws-bots__token-main">
                        <div class="ws-bots__token-name">{token.name || "token"}</div>
                        <div class="ws-bots__token-meta">
                          Created {formatDate(token.created_at)}
                          {#if token.last_used_at}
                            · last used {formatDate(token.last_used_at)}
                          {/if}
                        </div>
                        {#if token.scopes?.length}
                          {@const summary = summarizeBotScopes(token.scopes)}
                          {@const fullScopes = expandBotScopes(token.scopes)}
                          <div class="ws-bots__scope-row">
                            {#if summary.bundleLabel}
                              <span class="ws-bots__scope-chip ws-bots__scope-chip--bundle">
                                {summary.bundleLabel}
                              </span>
                            {/if}
                            {#each summary.extras as scope (scope)}
                              <span class="ws-bots__scope-chip">{scope}</span>
                            {/each}
                            {#if summary.bundle}
                              <button
                                type="button"
                                class="ws-bots__scope-toggle"
                                aria-expanded={scopesExpandedTokenID === token.id}
                                aria-controls="ws-bots-scopes-{token.id}"
                                onclick={() => toggleScopeList(token.id)}
                              >
                                {scopesExpandedTokenID === token.id
                                  ? "Hide scopes"
                                  : `All ${fullScopes.length} scopes`}
                              </button>
                            {/if}
                          </div>
                          {#if summary.bundle && scopesExpandedTokenID === token.id}
                            <div class="ws-bots__scope-row" id="ws-bots-scopes-{token.id}">
                              {#each fullScopes as scope (scope)}
                                <span class="ws-bots__scope-chip">{scope}</span>
                              {/each}
                            </div>
                          {/if}
                        {/if}
                      </div>
                      {#if canRotate(bot)}
                        <button
                          type="button"
                          class="ws-btn ws-btn--danger"
                          onclick={() => revokeOne(bot, token)}
                          disabled={acting}
                        >
                          Revoke
                        </button>
                      {/if}
                    </li>
                  {/each}
                </ul>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
