export type ProgressSample = { position: number; duration: number };

export type ProgressSaver = {
  /** Legt fest, woher die Position kommt; `known` ist die bereits gespeicherte Position. */
  bind(read: () => ProgressSample | null, known?: number): void;
  playing(): void;
  paused(): void;
  /** Speichert sofort, falls sich die Position geändert hat. */
  flush(): void;
  /** Speichert ein letztes Mal und beendet alles. */
  close(): void;
};

// Kleinere Bewegungen gelten als „unverändert“.
const EPSILON = 0.5;

/**
 * Speichert die Abspielposition alle `intervalMs` während der Wiedergabe sowie sofort bei
 * Pause, Schließen und wenn die Seite verborgen wird – aber nie, wenn sie sich nicht geändert hat.
 */
export function createProgressSaver(
  save: (s: ProgressSample) => unknown,
  intervalMs = 10_000,
): ProgressSaver {
  let read: (() => ProgressSample | null) | null = null;
  let last: number | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;
  let closed = false;

  function flush() {
    if (closed || !read) return;
    const s = read();
    if (!s || !Number.isFinite(s.position) || !Number.isFinite(s.duration) || s.duration <= 0) return;
    if (last !== null && Math.abs(s.position - last) < EPSILON) return;
    const prev = last;
    last = s.position;
    const failed = () => {
      // Beim nächsten Anlass erneut versuchen.
      if (last === s.position) last = prev;
    };
    try {
      Promise.resolve(save({ position: s.position, duration: s.duration })).catch(failed);
    } catch {
      failed();
    }
  }

  function stopTimer() {
    clearInterval(timer);
    timer = undefined;
  }

  const onVisibility = () => {
    if (document.visibilityState === 'hidden') flush();
  };
  document.addEventListener('visibilitychange', onVisibility);

  return {
    bind(r, known) {
      read = r;
      last = known ?? null;
    },
    playing() {
      if (closed || timer !== undefined) return;
      timer = setInterval(flush, intervalMs);
    },
    paused() {
      stopTimer();
      flush();
    },
    flush,
    close() {
      if (closed) return;
      stopTimer();
      flush();
      closed = true;
      document.removeEventListener('visibilitychange', onVisibility);
    },
  };
}
