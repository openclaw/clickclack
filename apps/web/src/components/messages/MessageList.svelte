<script lang="ts" module>
  export type MessageListState = {
    atBottom: boolean;
    anchorMessageID?: string;
    anchorPixelOffset?: number;
  };

  export type MessageListViewportState = {
    atBottom: boolean;
    nearOlder: boolean;
    nearNewer: boolean;
  };

  export type MessageListHandle = {
    scrollToBottom: () => Promise<void>;
    scrollToMessage: (id: string) => boolean;
    scrollToDivider: (fallbackToAround?: boolean) => boolean;
    captureState: () => MessageListState | null;
    isFollowing: () => boolean;
    isNearBottom: (tolerancePx?: number) => boolean;
  };
</script>

<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { Virtualizer, type VirtualizerHandle } from "virtua/svelte";
  import { ACTIVITY_KEY_SEPARATOR } from "../../lib/chat/agent-progress";
  import { groupMessages, type MessageGroup as Group } from "../../lib/chat/messages";
  import { channelDisplayTitle } from "../../lib/chat/channels";
  import { dmTitle } from "../../lib/chat/people";
  import type { MessageEdit, MessageEditController } from "../../lib/messageEditing.svelte";
  import type { ReactionController } from "../../lib/reactions.svelte";
  import type { Channel, DirectConversation, Message, Topic, Upload, User } from "../../lib/types";
  import HistoryLoader from "./HistoryLoader.svelte";
  import MessageGroup from "./MessageGroup.svelte";

  type Item =
    | { kind: "loader"; id: string; direction: "older" | "newer"; rows: number }
    | { kind: "day"; id: string; label: string }
    | { kind: "group"; id: string; group: Group }
    | { kind: "divider"; id: string };

  type Props = {
    messages: Message[];
    viewKey: string;
    loading?: boolean;
    unreadCount?: number;
    unreadBoundarySeq?: number;
    unreadBoundaryLoaded?: boolean;
    unreadSince?: string;
    hasOlder?: boolean;
    hasNewer?: boolean;
    loadingOlder?: boolean;
    loadingNewer?: boolean;
    prepending?: boolean;
    restoreState?: MessageListState;
    selectedDirect?: DirectConversation;
    selectedChannel?: Channel;
    selectedThreadID?: string;
    currentUserID?: string;
    mentionPeople?: User[];
    mentionAttentionUserID?: string;
    reactionController: ReactionController;
    reactionsDisabled?: boolean;
    canDeleteAnyMessage?: boolean;
    deletingMessageIDs?: ReadonlySet<string>;
    onListRef: (handle: MessageListHandle | null) => void;
    onActivateMessageComposer: () => void;
    onInlineImagePointerUp: (event: PointerEvent) => void;
    onOpenProfile: (profile?: Message["author"]) => void;
    onReply: (message: Message, context: "channel" | "dm") => void;
    onOpenThread: (message: Message) => void;
    onJumpToQuote: (message: Message) => void;
    onOpenImage: (url: string, title: string) => void;
    onOpenArtifact: (upload: Upload) => void;
    onLoadOlder?: () => void;
    onLoadNewer?: (source?: "scroll" | "wheel") => void;
    onJumpToUnread?: () => void;
    onHistorySettled?: (state: MessageListViewportState) => void;
    onReachedBottom?: () => void;
    onMarkRead?: (readThroughSeq?: number) => void;
    onRetry?: (message: Message) => void;
    onDiscard?: (message: Message) => void;
    onDeleteMessage?: (message: Message) => void;
    channelID?: string;
    pinnedMessageIDs?: ReadonlySet<string>;
    onTogglePin?: (message: Message, pinned: boolean) => Promise<void>;
    onCopyLink?: (message: Message) => Promise<string>;
    editController?: MessageEditController;
    editScope?: string;
    onMessageEdited?: (message: MessageEdit) => void;
    topics?: Topic[];
    onSelectTopic?: (topicID: string) => void;
  };

  let {
    messages,
    viewKey,
    loading = false,
    unreadCount = 0,
    unreadBoundarySeq = 0,
    unreadBoundaryLoaded = false,
    unreadSince = "",
    hasOlder = false,
    hasNewer = false,
    loadingOlder = false,
    loadingNewer = false,
    prepending = false,
    restoreState,
    selectedDirect,
    selectedChannel,
    selectedThreadID,
    currentUserID,
    mentionPeople = [],
    mentionAttentionUserID,
    reactionController,
    reactionsDisabled = false,
    canDeleteAnyMessage = false,
    deletingMessageIDs = new Set<string>(),
    onListRef,
    onActivateMessageComposer,
    onInlineImagePointerUp,
    onOpenProfile,
    onReply,
    onOpenThread,
    onJumpToQuote,
    onOpenImage,
    onOpenArtifact,
    onLoadOlder,
    onLoadNewer,
    onJumpToUnread,
    onHistorySettled,
    onReachedBottom,
    onMarkRead,
    onRetry,
    onDiscard,
    onDeleteMessage,
    channelID = "",
    pinnedMessageIDs = new Set<string>(),
    onTogglePin,
    onCopyLink,
    editController,
    editScope = "",
    onMessageEdited,
    topics = [],
    onSelectTopic = () => {},
  }: Props = $props();

  // Sub-pixel tolerance — matches virtua's official chat example (FIXME comment
  // in their source notes devicePixelRatio rounding can prevent reaching exactly 0).
  const ANCHOR_THRESHOLD_PX = 1.5;
  const OLDER_LOAD_THRESHOLD_PX = 160;
  const NEWER_LOAD_THRESHOLD_PX = 260;
  const UNREAD_EXIT_MS = 180;

  let virtualizer: VirtualizerHandle | undefined = $state();
  let scrollEl: HTMLDivElement | undefined = $state();
  let historyLoaderEl: HTMLDivElement | undefined = $state();
  let historyLoaderHeight = $state(0);
  let viewportHeight = $state(0);
  let replyContext = $derived(selectedDirect ? "dm" : "channel");
  let dismissedUnreadViewKey = $state("");
  let dismissedUnreadBoundarySeq = $state(-1);
  let dismissedUnreadCount = $state(0);
  let targetUnreadCount = $derived(
    dismissedUnreadViewKey === viewKey &&
      dismissedUnreadBoundarySeq === unreadBoundarySeq &&
      unreadCount <= dismissedUnreadCount
      ? 0
      : unreadCount,
  );
  let displayUnreadViewKey = $state("");
  let displayUnreadCount = $state(0);
  let unreadClearing = $state(false);
  let unreadExitTimer: number | undefined;
  let dividerUnreadCount = $derived(targetUnreadCount > 0 ? targetUnreadCount : displayUnreadCount);

  function clearUnreadExitTimer() {
    if (!unreadExitTimer) return;
    window.clearTimeout(unreadExitTimer);
    unreadExitTimer = undefined;
  }

  $effect(() => {
    if (displayUnreadViewKey && displayUnreadViewKey !== viewKey) {
      clearUnreadExitTimer();
      displayUnreadCount = 0;
      displayUnreadViewKey = "";
      unreadClearing = false;
      return;
    }

    if (targetUnreadCount > 0) {
      clearUnreadExitTimer();
      displayUnreadViewKey = viewKey;
      displayUnreadCount = targetUnreadCount;
      unreadClearing = false;
      return;
    }

    if (displayUnreadCount > 0 && !unreadClearing) {
      unreadClearing = true;
      unreadExitTimer = window.setTimeout(() => {
        unreadExitTimer = undefined;
        if (targetUnreadCount > 0) return;
        displayUnreadCount = 0;
        displayUnreadViewKey = "";
        unreadClearing = false;
      }, UNREAD_EXIT_MS);
    }
  });

  onDestroy(clearUnreadExitTimer);
  let listSpansUnreadBoundary = $derived.by(() => {
    const targetSeq = unreadBoundarySeq + 1;
    if (dividerUnreadCount <= 0 || targetSeq <= 0) return false;
    let oldestSeq = Number.POSITIVE_INFINITY;
    let newestSeq = 0;
    for (const message of messages) {
      if (message.parent_message_id) continue;
      const seq = message.channel_seq || 0;
      if (seq <= 0) continue;
      oldestSeq = Math.min(oldestSeq, seq);
      newestSeq = Math.max(newestSeq, seq);
    }
    return oldestSeq <= targetSeq && newestSeq >= targetSeq;
  });
  let canUseUnreadDivider = $derived(unreadBoundaryLoaded && listSpansUnreadBoundary);

  let items = $derived.by<Item[]>(() => {
    const out: Item[] = [];
    let inserted = false;
    const crosses = (m: Message): boolean => {
      if (!canUseUnreadDivider) return false;
      if (m.parent_message_id) return false;
      if (m.author?.id === currentUserID || m.author_id === currentUserID) return false;
      return dividerUnreadCount > 0 && (m.channel_seq || 0) > unreadBoundarySeq;
    };
    for (const group of groupMessages(messages)) {
      let splitIdx = -1;
      if (!inserted) {
        for (let i = 0; i < group.messages.length; i++) {
          if (crosses(group.messages[i])) {
            splitIdx = i;
            break;
          }
        }
      }
      if (group.dayLabel) {
        out.push({ kind: "day", id: `day-${group.key}`, label: group.dayLabel });
      }
      if (splitIdx === -1) {
        out.push({ kind: "group", id: group.key, group });
      } else if (splitIdx === 0) {
        out.push({ kind: "divider", id: `div-${group.key}` });
        out.push({ kind: "group", id: group.key, group });
        inserted = true;
      } else {
        const before: Group = {
          ...group,
          key: `${group.key}-pre`,
          messages: group.messages.slice(0, splitIdx),
        };
        const after: Group = {
          ...group,
          key: `${group.key}-post`,
          dayLabel: null,
          messages: group.messages.slice(splitIdx),
          timestamp: group.messages[splitIdx].created_at,
        };
        out.push({ kind: "group", id: before.key, group: before });
        out.push({ kind: "divider", id: `div-${group.key}` });
        out.push({ kind: "group", id: after.key, group: after });
        inserted = true;
      }
    }
    if (loadingNewer) out.push({ kind: "loader", id: "loader-newer", direction: "newer", rows: 3 });
    return out;
  });

  // shouldStickToBottom mirrors virtua's chat example: a ref-style flag updated
  // synchronously in onscroll using the live offset/scrollSize. The items effect
  // reads this flag, so appends preserve the previous user-driven value instead
  // of guessing from post-mutation layout.
  let shouldStickToBottom = true;
  // Same-turn agent activity folds into one keyed synthetic row. Appending an
  // activity row changes that row's height without changing items.length, so
  // keep a separate revision for layout-affecting preamble content.
  let preambleLayoutRevision = $derived.by(() =>
    messages
      .map((message) => {
        const block = message.preamble_block;
        if (!block) return "";
        const content = block.items
          .map((item) =>
            item.type === "commentary"
              ? [item.id, item.body].join(ACTIVITY_KEY_SEPARATOR)
              : [item.id, item.name, item.detail || "", item.full].join(ACTIVITY_KEY_SEPARATOR),
          )
          .join("\u0001");
        return [message.id, block.final ? "final" : "live", content].join(ACTIVITY_KEY_SEPARATOR);
      })
      .filter(Boolean)
      .join("\u0002"),
  );
  // Reactive mirror for the FAB visibility only. Never gates programmatic scroll.
  let atBottom = $state(true);
  let revealed = $state(false);
  let lastViewKey: string | undefined;
  let lastItemCount = 0;
  let lastMessageID = "";
  let lastPreambleLayoutRevision = "";
  let lastRestoreState: MessageListState | undefined;
  // A proxied snapshot keeps its identity when a parent stores it in $state.
  let capturedScrollState = $state<MessageListState>();
  let capturedScrollGeneration = 0;
  let pendingRestore = false;
  let suppressPagination = false;
  let newerEdgeConsumed = false;
  let wasLoadingNewer = false;
  let suppressPaginationGeneration = 0;
  let scrollCommandGeneration = 0;

  function beginScrollCommand(cancelPendingRestore = true): number {
    if (cancelPendingRestore) {
      pendingRestore = false;
      revealed = true;
    }
    scrollCommandGeneration += 1;
    return scrollCommandGeneration;
  }

  function isCurrentScrollCommand(key: string, generation: number): boolean {
    return isCurrentView(key) && generation === scrollCommandGeneration;
  }

  function suppressProgrammaticPagination(frames = 2) {
    const generation = ++suppressPaginationGeneration;
    suppressPagination = true;
    const release = (remaining: number) => {
      requestAnimationFrame(() => {
        if (generation !== suppressPaginationGeneration) return;
        if (remaining <= 1) {
          suppressPagination = false;
          return;
        }
        release(remaining - 1);
      });
    };
    release(frames);
  }

  function virtuaBottomDistance(): number {
    if (!virtualizer) return 0;
    const scrollSize = virtualizer.getScrollSize() + historyLoaderHeight;
    return Math.max(0, scrollSize - virtualizer.getScrollOffset() - virtualizer.getViewportSize());
  }

  function checkAtBottom(): boolean {
    if (!virtualizer) return true;
    return virtuaBottomDistance() <= ANCHOR_THRESHOLD_PX;
  }

  function checkNearBottom(tolerancePx = ANCHOR_THRESHOLD_PX): boolean {
    if (!virtualizer) return true;
    return virtuaBottomDistance() <= tolerancePx;
  }

  function viewportState(): MessageListViewportState {
    if (!virtualizer) return { atBottom: true, nearOlder: false, nearNewer: false };
    const distance = virtuaBottomDistance();
    return {
      atBottom: checkAtBottom(),
      nearOlder: virtualizer.getScrollOffset() - historyLoaderHeight <= OLDER_LOAD_THRESHOLD_PX,
      nearNewer: distance <= NEWER_LOAD_THRESHOLD_PX,
    };
  }

  function emitHistorySettled() {
    onHistorySettled?.(viewportState());
  }

  function notifyReachedBottom(settledFollow = false) {
    // A late list snapshot can add unread UI while following awaits layout.
    if (hasNewer || (!settledFollow && targetUnreadCount > 0)) return;
    onReachedBottom?.();
  }

  $effect(() => {
    if (loadingNewer) {
      wasLoadingNewer = true;
      return;
    }
    if (!wasLoadingNewer) return;
    wasLoadingNewer = false;
    newerEdgeConsumed = false;
  });

  async function scrollToBottom() {
    if (!virtualizer || items.length === 0) return;
    shouldStickToBottom = !hasNewer;
    await scrollLastItemIntoView(beginScrollCommand());
  }

  async function scrollLastItemIntoView(generation = beginScrollCommand()) {
    if (!virtualizer || !scrollEl || items.length === 0) return;
    const key = viewKey;
    if (document.activeElement === scrollEl) scrollEl.blur();
    let previousScrollSize = -1;
    // Re-pin until virtua measures the keyed item's final size. All seeks write
    // the viewport directly: virtua's imperative API retains resize callbacks
    // that outlive this owner's command generation.
    for (let attempt = 0; attempt < 6; attempt += 1) {
      await tick();
      if (!virtualizer || !scrollEl || !isCurrentScrollCommand(key, generation)) return;
      shouldStickToBottom = !hasNewer;
      suppressProgrammaticPagination(2);
      scrollEl.scrollTop = scrollEl.scrollHeight;
      await nextFrame();
      if (!virtualizer || !isCurrentScrollCommand(key, generation)) return;
      const scrollSize = virtualizer.getScrollSize();
      const measurementStable =
        previousScrollSize >= 0 && Math.abs(scrollSize - previousScrollSize) <= ANCHOR_THRESHOLD_PX;
      previousScrollSize = scrollSize;
      if (measurementStable && checkAtBottom()) break;
    }
    revealed = true;
    shouldStickToBottom = !hasNewer;
    if (checkAtBottom()) {
      atBottom = true;
      notifyReachedBottom(true);
    }
    emitHistorySettled();
  }

  $effect(() => {
    if (!scrollEl) return;
    const el = scrollEl;
    const interruptScroll = () => {
      const generation = beginScrollCommand();
      suppressPagination = false;
      // Cancellation still releases pagination after the browser applies user input.
      void emitSettledAfterFrames(viewKey, generation);
    };
    const onWheel = (event: WheelEvent) => {
      if (event.defaultPrevented || event.ctrlKey || event.deltaY === 0) return;
      interruptScroll();
      if (event.deltaY > 0 && hasNewer && checkAtBottom()) {
        newerEdgeConsumed = true;
        onLoadNewer?.("wheel");
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target;
      if (
        event.defaultPrevented ||
        !(target instanceof HTMLElement) ||
        target.isContentEditable ||
        target.closest("input, textarea, select") ||
        (event.key === " " && target.closest("button, [role=button]"))
      )
        return;
      if (["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", " "].includes(event.key)) {
        interruptScroll();
      }
    };
    const onTouchMove = (event: TouchEvent) => {
      if (!event.defaultPrevented && event.touches.length === 1) interruptScroll();
    };
    const onPointerDown = (event: PointerEvent) => {
      // Native scrollbar presses target the scrollport, not a message child.
      if (event.target === el && event.button === 0) interruptScroll();
    };
    el.addEventListener("wheel", onWheel, { passive: true });
    el.addEventListener("keydown", onKeyDown);
    el.addEventListener("touchmove", onTouchMove, { passive: true });
    el.addEventListener("pointerdown", onPointerDown);
    return () => {
      el.removeEventListener("wheel", onWheel);
      el.removeEventListener("keydown", onKeyDown);
      el.removeEventListener("touchmove", onTouchMove);
      el.removeEventListener("pointerdown", onPointerDown);
    };
  });

  function findMessageIndex(messageID: string): number {
    return items.findIndex(
      (it) => it.kind === "group" && it.group.messages.some((m) => m.id === messageID),
    );
  }

  // History loader: render it only while an older page is actively being
  // fetched/settled. Keeping an idle block above the virtualizer changes the
  // effective start offset after restore and can make bottom land short.
  const SKELETON_ROW_PX = 52;
  let skeletonRows = $derived.by(() => {
    if (!hasOlder || loading || !prepending) return 0;
    const target = Math.max(viewportHeight, 480);
    return Math.max(4, Math.ceil(target / SKELETON_ROW_PX));
  });

  $effect(() => {
    if (!scrollEl) return;
    const measure = () => {
      if (scrollEl) viewportHeight = scrollEl.clientHeight;
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(scrollEl);
    return () => ro.disconnect();
  });

  let prevSkeletonHeight = 0;
  $effect(() => {
    if (!historyLoaderEl || !scrollEl) {
      historyLoaderHeight = 0;
      prevSkeletonHeight = 0;
      return;
    }
    const el = historyLoaderEl;
    const apply = () => {
      const next = el.offsetHeight;
      const prev = prevSkeletonHeight;
      historyLoaderHeight = next;
      prevSkeletonHeight = next;
      // Skip the first measurement; initial mount is handled by restoration.
      if (prev > 0 && next !== prev) {
        const delta = next - prev;
        if (scrollEl && scrollEl.scrollTop > 0) scrollEl.scrollTop += delta;
      }
    };
    apply();
    const ro = new ResizeObserver(apply);
    ro.observe(el);
    return () => {
      ro.disconnect();
      historyLoaderHeight = 0;
      prevSkeletonHeight = 0;
    };
  });

  function findDividerIndex(): number {
    return items.findIndex((it) => it.kind === "divider");
  }

  function maxLoadedSeq(): number {
    let seq = 0;
    for (const message of messages) {
      seq = Math.max(seq, message.channel_seq || 0);
    }
    return seq;
  }

  function markUnreadRead() {
    dismissedUnreadViewKey = viewKey;
    dismissedUnreadBoundarySeq = unreadBoundarySeq;
    dismissedUnreadCount = unreadCount;
    onMarkRead?.(maxLoadedSeq());
  }

  function nextFrame(): Promise<void> {
    return new Promise((resolve) => requestAnimationFrame(() => resolve()));
  }

  function isCurrentView(key: string): boolean {
    return key === viewKey && key === lastViewKey;
  }

  async function settleVirtualTarget(
    key: string,
    generation: number,
    indexForTarget: () => number,
    selector: string,
    pixelOffset = 0,
  ): Promise<boolean> {
    suppressProgrammaticPagination(3);
    for (let attempt = 0; attempt < 24; attempt++) {
      if (!isCurrentScrollCommand(key, generation)) return false;
      if (!virtualizer || !scrollEl) return false;
      const target = scrollEl.querySelector<HTMLElement>(selector);
      if (target) {
        const delta =
          target.getBoundingClientRect().top - scrollEl.getBoundingClientRect().top - pixelOffset;
        if (Math.abs(delta) <= ANCHOR_THRESHOLD_PX) return true;
        scrollEl.scrollTop += delta;
      } else {
        const idx = indexForTarget();
        if (idx < 0) return false;
        scrollEl.scrollTop = historyLoaderHeight + virtualizer.getItemOffset(idx);
      }
      await nextFrame();
    }
    return false;
  }

  function scrollToTarget(
    indexForTarget: () => number,
    selector: string,
    onUnsettled?: () => void,
  ): boolean {
    if (!virtualizer || indexForTarget() < 0) return false;
    shouldStickToBottom = false;
    const key = viewKey;
    const generation = beginScrollCommand();
    void settleVirtualTarget(key, generation, indexForTarget, selector).then(async (settled) => {
      if (!isCurrentScrollCommand(key, generation)) return;
      emitHistorySettled();
      // Settling can remove the history loader above the target.
      await tick();
      if (!isCurrentScrollCommand(key, generation)) return;
      if (settled) settled = await settleVirtualTarget(key, generation, indexForTarget, selector);
      if (!settled && isCurrentScrollCommand(key, generation)) onUnsettled?.();
    });
    return true;
  }

  function scrollToMessage(messageID: string): boolean {
    return scrollToTarget(
      () => findMessageIndex(messageID),
      `[data-message-id="${CSS.escape(messageID)}"]`,
    );
  }

  function scrollToDivider(fallbackToAround = true): boolean {
    return scrollToTarget(
      findDividerIndex,
      "[data-unread-divider='true']",
      fallbackToAround ? onJumpToUnread : undefined,
    );
  }

  function jumpToUnreadBoundary() {
    if (canUseUnreadDivider && scrollToDivider(false)) return;
    if (onJumpToUnread) {
      onJumpToUnread();
      return;
    }
  }

  function captureState(): MessageListState | null {
    if (!virtualizer || !scrollEl) return null;
    capturedScrollState = { atBottom: checkAtBottom() };
    capturedScrollGeneration = scrollCommandGeneration;
    if (!capturedScrollState.atBottom) {
      const top = scrollEl.getBoundingClientRect().top;
      for (const row of scrollEl.querySelectorAll<HTMLElement>("[data-message-id]")) {
        const bounds = row.getBoundingClientRect();
        if (bounds.bottom <= top) continue;
        capturedScrollState.anchorMessageID = row.dataset.messageId;
        capturedScrollState.anchorPixelOffset = bounds.top - top;
        break;
      }
    }
    return capturedScrollState;
  }

  $effect(() => {
    onListRef({
      scrollToBottom,
      scrollToMessage,
      scrollToDivider,
      captureState,
      isFollowing: () => shouldStickToBottom,
      isNearBottom: (tolerancePx?: number) => checkNearBottom(tolerancePx),
    });
    return () => onListRef(null);
  });

  // Drive scroll on data change. Mirrors the official chat example's
  // useEffect([items]): if shouldStickToBottom, pin to last index. The flag is
  // the source of truth — last user scroll set it, item-append doesn't move it.
  $effect(() => {
    const key = viewKey;
    const count = items.length;
    const layoutRevision = preambleLayoutRevision;
    // Ordinary messages can grow an existing group without adding a virtual item.
    const newestMessageID = messages.at(-1)?.id || "";
    const newestMessageChanged = newestMessageID !== lastMessageID;
    lastMessageID = newestMessageID;

    if (key !== lastViewKey) {
      lastViewKey = key;
      lastItemCount = count;
      lastPreambleLayoutRevision = layoutRevision;
      lastRestoreState = restoreState;
      capturedScrollState = undefined;
      shouldStickToBottom = true;
      atBottom = true;
      revealed = false;
      newerEdgeConsumed = false;
      pendingRestore = true;
      void runRestore(key, restoreState, true);
      return;
    }

    const target = restoreState;
    const restoreChanged = target && target !== lastRestoreState;
    if (restoreChanged) {
      // Only the first admission of a capture yields to intervening input.
      const interrupted =
        target === capturedScrollState && capturedScrollGeneration !== scrollCommandGeneration;
      capturedScrollState = undefined;
      lastRestoreState = target;
      if (!interrupted && (target.atBottom || target.anchorMessageID)) {
        lastItemCount = count;
        lastPreambleLayoutRevision = layoutRevision;
        pendingRestore = true;
        void runRestore(key, target, target.atBottom);
        return;
      }
      if (interrupted && !shouldStickToBottom && virtualizer) {
        handleScroll(virtualizer.getScrollOffset());
      }
    }

    const dataChanged =
      restoreChanged ||
      count !== lastItemCount ||
      newestMessageChanged ||
      layoutRevision !== lastPreambleLayoutRevision;
    if (dataChanged && shouldStickToBottom && !hasNewer && !pendingRestore) {
      void scrollLastItemIntoView();
    } else if (dataChanged && !pendingRestore) {
      void emitSettledAfterFrames(key);
    }
    lastItemCount = count;
    lastPreambleLayoutRevision = layoutRevision;
  });

  async function emitSettledAfterFrames(key: string, generation = scrollCommandGeneration) {
    await tick();
    await nextFrame();
    if (isCurrentScrollCommand(key, generation)) emitHistorySettled();
  }

  async function runRestore(
    key: string,
    target: MessageListState | undefined,
    fallbackToBottom: boolean,
  ) {
    const generation = beginScrollCommand(false);
    const anchorID = target && !target.atBottom ? target.anchorMessageID : undefined;
    const settleAnchor = anchorID
      ? () =>
          settleVirtualTarget(
            key,
            generation,
            () => findMessageIndex(anchorID),
            `[data-message-id="${CSS.escape(anchorID)}"]`,
            target?.anchorPixelOffset ?? 0,
          )
      : undefined;
    let restoredToUnreadDivider = false;
    await tick();
    await nextFrame();
    if (!isCurrentScrollCommand(key, generation)) return;
    if (settleAnchor) {
      const restored = await settleAnchor();
      if (!isCurrentScrollCommand(key, generation)) return;
      if (!restored && fallbackToBottom) await scrollLastItemIntoView(generation);
      else shouldStickToBottom = false;
    } else {
      const dividerIdx = items.findIndex((it) => it.kind === "divider");
      if (dividerIdx >= 0 && virtualizer) {
        restoredToUnreadDivider = true;
        await settleVirtualTarget(
          key,
          generation,
          () => findDividerIndex(),
          "[data-unread-divider='true']",
        );
        shouldStickToBottom = false;
      } else {
        await scrollLastItemIntoView(generation);
      }
    }
    await nextFrame();
    if (!isCurrentScrollCommand(key, generation)) return;
    pendingRestore = false;
    revealed = true;
    atBottom = checkAtBottom();
    shouldStickToBottom = atBottom && !hasNewer;
    if (!restoredToUnreadDivider) {
      if (atBottom) notifyReachedBottom();
      if (virtualizer) handleScroll(virtualizer.getScrollOffset());
    }
    emitHistorySettled();
    if (settleAnchor) {
      // Removing the history loader changes the row's viewport position.
      await tick();
      if (isCurrentScrollCommand(key, generation)) await settleAnchor();
    }
  }

  function handleScroll(offset: number) {
    if (!virtualizer || (pendingRestore && !revealed)) return;
    const distance = virtuaBottomDistance();
    const sticky = checkAtBottom();
    const nearNewer = sticky || distance <= NEWER_LOAD_THRESHOLD_PX;
    shouldStickToBottom = sticky && !hasNewer;
    atBottom = sticky;
    if (!hasNewer) newerEdgeConsumed = false;
    if (!sticky && hasOlder && offset - historyLoaderHeight <= OLDER_LOAD_THRESHOLD_PX)
      onLoadOlder?.();
    if (!suppressPagination && hasNewer && nearNewer && !newerEdgeConsumed) {
      newerEdgeConsumed = true;
      onLoadNewer?.("scroll");
    }
    if (sticky && !suppressPagination) notifyReachedBottom();
  }
</script>

<div
  class="messages"
  class:is-revealing={loading || (!revealed && messages.length > 0)}
  role="log"
  aria-live="polite"
  onpointerdown={onActivateMessageComposer}
  onpointerup={onInlineImagePointerUp}
>
  {#if !loading && messages.length === 0}
    <div class="empty">
      <div class="empty-icon">
        {#if selectedDirect}@{:else}#{/if}
      </div>
      <strong>
        {#if selectedDirect}
          This is the start of your conversation with {dmTitle(selectedDirect, currentUserID)}.
        {:else if selectedChannel}
          Welcome to #{channelDisplayTitle(selectedChannel)}!
        {:else}
          Pick a channel to get started.
        {/if}
      </strong>
      <span>
        Send a message in Markdown — code fences, lists, links all work. Threads open from any
        message.
      </span>
    </div>
  {:else if messages.length > 0}
    <div class="messages-scroll" bind:this={scrollEl} tabindex="-1">
      <div class="messages-spacer"></div>
      {#if skeletonRows > 0}
        <div
          class="messages-history-pad"
          bind:this={historyLoaderEl}
          aria-hidden={loadingOlder ? "false" : "true"}
        >
          <HistoryLoader direction="older" rows={skeletonRows} />
        </div>
      {/if}
      <!-- Keep revealed controls clickable while virtua debounces scroll-end. -->
      <Virtualizer
        bind:this={virtualizer}
        data={items}
        getKey={(item: Item) => item.id}
        itemProps={() =>
          loading || !revealed ? undefined : { style: { "pointer-events": "auto" } }
        }
        scrollRef={scrollEl}
        shift={prepending}
        startMargin={historyLoaderHeight}
        onscroll={handleScroll}
      >
        {#snippet children(item: Item, _index: number)}
          {#if item.kind === "loader"}
            <HistoryLoader direction={item.direction} rows={item.rows} />
          {:else if item.kind === "day"}
            <div class="day-divider"><span>{item.label}</span></div>
          {:else if item.kind === "divider"}
            <div
              class="new-messages-divider"
              class:is-clearing={unreadClearing}
              data-unread-divider="true"
              role="separator"
              aria-label="New messages"
            >
              <span>New</span>
            </div>
          {:else if item.kind === "group"}
            <MessageGroup
              group={item.group}
              {currentUserID}
              {reactionController}
              {reactionsDisabled}
              {selectedThreadID}
              {mentionPeople}
              {mentionAttentionUserID}
              {replyContext}
              {canDeleteAnyMessage}
              {deletingMessageIDs}
              {editController}
              {editScope}
              {onMessageEdited}
              {onOpenProfile}
              {onReply}
              {onOpenThread}
              {onJumpToQuote}
              {onOpenImage}
              {onOpenArtifact}
              {onRetry}
              {onDiscard}
              {onDeleteMessage}
              {topics}
              {onSelectTopic}
              {channelID}
              {pinnedMessageIDs}
              {onTogglePin}
              {onCopyLink}
            />
          {/if}
        {/snippet}
      </Virtualizer>
    </div>
  {/if}
  {#if !loading && messages.length > 0 && displayUnreadCount > 0}
    <div
      class="unread-bar"
      class:is-clearing={unreadClearing}
      role="status"
      aria-hidden={unreadClearing ? "true" : undefined}
    >
      <button
        type="button"
        class="unread-bar__jump"
        disabled={unreadClearing}
        onclick={jumpToUnreadBoundary}
        aria-label={`Jump to ${displayUnreadCount > 0 ? displayUnreadCount : ""} new message${displayUnreadCount === 1 ? "" : "s"}`.replace(
          /  +/g,
          " ",
        )}
      >
        <span class="unread-bar__label">
          {displayUnreadCount > 99 ? "99+" : displayUnreadCount} new message{displayUnreadCount ===
          1
            ? ""
            : "s"}{unreadSince ? ` since ${unreadSince}` : ""}
        </span>
      </button>
      <button
        type="button"
        class="unread-bar__mark"
        disabled={unreadClearing}
        onclick={markUnreadRead}
        aria-label="Mark as read"
      >
        <span>Mark read</span>
      </button>
    </div>
  {/if}
</div>
