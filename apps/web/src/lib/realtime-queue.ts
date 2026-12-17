export type RealtimeQueueEvent = {
  cursor?: string;
};

export type RealtimeQueueOptions<Event extends RealtimeQueueEvent> = {
  onEvent: (event: Event) => void | Promise<void>;
  persistCursor: (cursor: string) => void;
  onError?: (error: unknown) => void;
  onFailure?: () => void;
  isActive?: () => boolean;
  maxPendingEvents?: number;
};

export type RealtimeQueue<Event extends RealtimeQueueEvent> = {
  enqueue(event: Event): void;
  stop(): void;
  whenIdle(): Promise<void>;
};

// The server emits at most 5,000 replay events plus a 32-event live hub burst.
// Keep headroom above that recoverable maximum while bounding sustained live load.
const defaultMaxPendingEvents = 8192;

export function createRealtimeQueue<Event extends RealtimeQueueEvent>(
  options: RealtimeQueueOptions<Event>,
): RealtimeQueue<Event> {
  const isActive = options.isActive ?? (() => true);
  const maxPendingEvents = Math.ceil(options.maxPendingEvents ?? defaultMaxPendingEvents);
  const pending: Array<Event | undefined> = [];
  let head = 0;
  let size = 0;
  const idleResolvers: Array<() => void> = [];
  let stopped = false;
  let draining = false;

  function slot(offset: number) {
    const index = head + offset;
    return index >= maxPendingEvents ? index - maxPendingEvents : index;
  }

  function clearPending() {
    pending.length = 0;
    head = 0;
    size = 0;
  }

  function active(): boolean {
    if (stopped) return false;
    try {
      return isActive();
    } catch {
      return false;
    }
  }

  function resolveIdle() {
    if (draining || size > 0) return;
    for (const resolve of idleResolvers.splice(0)) resolve();
  }

  function fail(error: unknown) {
    if (!active()) return;
    stopped = true;
    clearPending();
    try {
      options.onError?.(error);
    } catch {
      // Error reporting must not turn a handled event failure into an unhandled rejection.
    }
    try {
      options.onFailure?.();
    } catch {
      // The queue is already stopped; reconnect cleanup is best-effort from here.
    }
    resolveIdle();
  }

  async function drain() {
    draining = true;
    while (active() && size > 0) {
      const event = pending[head]!;
      pending[head] = undefined;
      size -= 1;
      head = size === 0 ? 0 : slot(1);
      try {
        await options.onEvent(event);
        if (!active()) break;
        if (event.cursor) options.persistCursor(event.cursor);
      } catch (error) {
        fail(error);
        break;
      }
    }
    if (size > 0) clearPending();
    draining = false;
    resolveIdle();
  }

  return {
    enqueue(event) {
      if (!active()) return;
      if (size >= maxPendingEvents) {
        fail(new Error("Realtime event queue overflowed; reconnecting to recover"));
        return;
      }
      pending[slot(size)] = event;
      size += 1;
      if (!draining) void drain();
    },
    stop() {
      stopped = true;
      clearPending();
      resolveIdle();
    },
    whenIdle() {
      if (!draining && size === 0) return Promise.resolve();
      return new Promise<void>((resolve) => idleResolvers.push(resolve));
    },
  };
}
