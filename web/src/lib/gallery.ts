import { writable, type Readable } from 'svelte/store';
import type { VideoDTO } from './api';

export const PAGE_SIZE = 60;
/** Höchstes Limit, das der Server je Anfrage erlaubt. */
const MAX_LIMIT = 200;

export type FetchPage = (offset: number, limit?: number) => Promise<{ items: VideoDTO[]; total: number }>;
export type GalleryState = { items: VideoDTO[]; total: number; loading: boolean; error: string };
export type Gallery = Readable<GalleryState> & {
  loadMore: () => Promise<void>;
  /** Verwirft Liste und laufende Antworten; optional mit neuer Abfrage. */
  reset: (fetchPage?: FetchPage) => void;
  /** Lädt die bereits geladenen Einträge (mindestens eine Seite) still neu; die Länge bleibt, die Scrollposition damit auch. */
  refresh: () => Promise<void>;
  /** Wie refresh, aber nur, wenn ein geladener Eintrag noch auf seine Vorschau wartet. */
  refreshPending: () => Promise<void>;
  /** Ersetzt den geladenen Eintrag mit derselben ID. */
  patch: (video: VideoDTO) => void;
  /** Entfernt Einträge sofort aus der Liste (verschoben oder gelöscht). */
  remove: (ids: number[]) => void;
};

const EMPTY: GalleryState = { items: [], total: 0, loading: false, error: '' };

export function createGallery(initial: FetchPage): Gallery {
  const store = writable<GalleryState>({ ...EMPTY });
  let state: GalleryState = { ...EMPTY };
  let fetchPage = initial;
  let generation = 0;
  let inflight: Promise<void> | null = null;
  let runs = 0; // Nummer des zuletzt gestarteten Ladevorgangs (inflight)
  let loaded = false;

  const set = (s: GalleryState) => store.set((state = s));

  function loadMore(): Promise<void> {
    if (inflight) return inflight;
    if (loaded && state.items.length >= state.total) return Promise.resolve();
    const gen = generation;
    const mine = ++runs;
    set({ ...state, loading: true, error: '' });
    const run = (async () => {
      try {
        const page = await fetchPage(state.items.length);
        if (gen !== generation) return; // veraltete Antwort
        loaded = true;
        set({ items: [...state.items, ...page.items], total: page.total, loading: false, error: '' });
        // Eine leere Seite vor dem Ende darf nicht endlos nachladen.
        if (page.items.length === 0) set({ ...state, total: state.items.length });
      } catch (err) {
        if (gen !== generation) return;
        set({ ...state, loading: false, error: err instanceof Error ? err.message : 'Fehler beim Laden' });
      } finally {
        if (runs === mine) inflight = null;
      }
    })();
    inflight = run;
    return run;
  }

  function refresh(): Promise<void> {
    const before = inflight ?? Promise.resolve();
    const gen = generation;
    const mine = ++runs;
    const run = (async () => {
      await before;
      if (gen !== generation) return;
      const want = Math.max(state.items.length, PAGE_SIZE);
      const items: VideoDTO[] = [];
      let total = 0;
      try {
        while (items.length < want) {
          const page = await fetchPage(items.length, Math.min(MAX_LIMIT, want - items.length));
          if (gen !== generation) return;
          items.push(...page.items);
          total = page.items.length === 0 ? items.length : page.total;
          if (page.items.length === 0 || items.length >= page.total) break;
        }
      } catch {
        return; // Die bisherige Liste bleibt; der nächste Anlass versucht es erneut.
      } finally {
        if (runs === mine) inflight = null;
      }
      loaded = true;
      set({ items, total, loading: false, error: '' });
    })();
    inflight = run;
    return run;
  }

  function refreshPending(): Promise<void> {
    if (!state.items.some((v) => v.previewState === 'pending')) return Promise.resolve();
    return refresh();
  }

  function patch(video: VideoDTO) {
    if (!state.items.some((v) => v.id === video.id)) return;
    set({ ...state, items: state.items.map((v) => (v.id === video.id ? video : v)) });
  }

  function remove(ids: number[]) {
    const gone = new Set(ids);
    set({ ...state, items: state.items.filter((v) => !gone.has(v.id)), total: Math.max(0, state.total - gone.size) });
  }

  function reset(next?: FetchPage) {
    generation++;
    inflight = null;
    loaded = false;
    if (next) fetchPage = next;
    set({ ...EMPTY });
  }

  return { subscribe: store.subscribe, loadMore, reset, refresh, refreshPending, patch, remove };
}

const SCROLL_PREFIX = 'vh-scroll:';

export function saveScroll(key: string, top: number): void {
  try { sessionStorage.setItem(SCROLL_PREFIX + key, String(Math.round(top))); } catch { /* voll oder gesperrt */ }
}

export function loadScroll(key: string): number {
  try {
    const n = Number(sessionStorage.getItem(SCROLL_PREFIX + key));
    return Number.isFinite(n) && n > 0 ? n : 0;
  } catch { return 0; }
}
