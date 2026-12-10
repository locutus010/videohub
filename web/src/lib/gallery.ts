import { writable, type Readable } from 'svelte/store';
import type { VideoDTO } from './api';

export const PAGE_SIZE = 60;

export type FetchPage = (offset: number) => Promise<{ items: VideoDTO[]; total: number }>;
export type GalleryState = { items: VideoDTO[]; total: number; loading: boolean; error: string };
export type Gallery = Readable<GalleryState> & {
  loadMore: () => Promise<void>;
  /** Verwirft Liste und laufende Antworten; optional mit neuer Abfrage. */
  reset: (fetchPage?: FetchPage) => void;
};

const EMPTY: GalleryState = { items: [], total: 0, loading: false, error: '' };

export function createGallery(initial: FetchPage): Gallery {
  const store = writable<GalleryState>({ ...EMPTY });
  let state: GalleryState = { ...EMPTY };
  let fetchPage = initial;
  let generation = 0;
  let inflight: Promise<void> | null = null;
  let loaded = false;

  const set = (s: GalleryState) => store.set((state = s));

  function loadMore(): Promise<void> {
    if (inflight) return inflight;
    if (loaded && state.items.length >= state.total) return Promise.resolve();
    const gen = generation;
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
        if (gen === generation) inflight = null;
      }
    })();
    inflight = run;
    return run;
  }

  function reset(next?: FetchPage) {
    generation++;
    inflight = null;
    loaded = false;
    if (next) fetchPage = next;
    set({ ...EMPTY });
  }

  return { subscribe: store.subscribe, loadMore, reset };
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
