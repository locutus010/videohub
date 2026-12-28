import { writable, type Readable } from 'svelte/store';

export type Sort = 'name' | 'date' | 'duration' | 'rating' | 'watched';
export type View =
  | { kind: 'folder'; root: string; dir: string }
  | { kind: 'all' }
  | { kind: 'favorites' }
  | { kind: 'recent' };
export type RouteState = {
  view: View; q: string; tag: string; minRating: number; sort: Sort; order: 'asc' | 'desc'; video: number | null;
  /** Papierkorb statt Bibliothek; gilt für jede Ansicht. */
  trash: boolean;
};

const SORTS: Sort[] = ['name', 'date', 'duration', 'rating', 'watched'];

/** Standardsortierung einer Ansicht: „Zuletzt angesehen“ zeigt das neueste zuerst. */
export function defaultSort(view: View): { sort: Sort; order: 'asc' | 'desc' } {
  return view.kind === 'recent' ? { sort: 'watched', order: 'desc' } : { sort: 'name', order: 'asc' };
}

/** Zustandsänderung für einen Ansichtswechsel; beim Betreten oder Verlassen von
 * „Zuletzt angesehen“ gilt wieder die Standardsortierung der Zielansicht. */
export function viewChange(current: RouteState, view: View): Partial<RouteState> {
  const patch: Partial<RouteState> = { view, q: '', video: null };
  if ((current.view.kind === 'recent') !== (view.kind === 'recent')) Object.assign(patch, defaultSort(view));
  return patch;
}

export function parseRoute(url: URL): RouteState {
  const p = url.searchParams;
  let view: View = { kind: 'all' };
  const path = url.pathname;
  if (path === '/favorites') view = { kind: 'favorites' };
  else if (path === '/recent') view = { kind: 'recent' };
  else if (path.startsWith('/folder/')) {
    let parts: string[] = [];
    try {
      parts = path.slice('/folder/'.length).split('/').filter(Boolean).map(decodeURIComponent);
    } catch { /* ungültige Kodierung: Ansicht „Alle“ */ }
    if (parts.length > 0) view = { kind: 'folder', root: parts[0], dir: parts.slice(1).join('/') };
  }
  const sort = p.get('sort') as Sort;
  const order = p.get('order');
  const def = defaultSort(view);
  const rating = Number(p.get('minRating'));
  const video = Number(p.get('video'));
  return {
    view,
    q: p.get('q') ?? '',
    tag: p.get('tag') ?? '',
    minRating: Number.isInteger(rating) && rating >= 1 && rating <= 5 ? rating : 0,
    sort: SORTS.includes(sort) ? sort : def.sort,
    order: order === 'desc' || order === 'asc' ? order : def.order,
    video: p.get('video') !== null && Number.isInteger(video) && video > 0 ? video : null,
    trash: p.get('trash') === '1',
  };
}

export function routeToUrl(s: RouteState): string {
  let path = '/';
  const v = s.view;
  if (v.kind === 'favorites') path = '/favorites';
  else if (v.kind === 'recent') path = '/recent';
  else if (v.kind === 'folder') {
    const segs = [v.root, ...(v.dir ? v.dir.split('/') : [])];
    path = '/folder/' + segs.map(encodeURIComponent).join('/');
  }
  const p = new URLSearchParams();
  if (s.q) p.set('q', s.q);
  if (s.tag) p.set('tag', s.tag);
  if (s.minRating) p.set('minRating', String(s.minRating));
  const def = defaultSort(v);
  if (s.sort !== def.sort) p.set('sort', s.sort);
  if (s.order !== def.order) p.set('order', s.order);
  if (s.trash) p.set('trash', '1');
  if (s.video !== null) p.set('video', String(s.video));
  const qs = p.toString();
  return qs ? `${path}?${qs}` : path;
}

const store = writable<RouteState>(parseRoute(new URL(window.location.href)));
export const route: Readable<RouteState> = { subscribe: store.subscribe };

let current = parseRoute(new URL(window.location.href));
store.subscribe((s) => (current = s));

window.addEventListener('popstate', () => store.set(parseRoute(new URL(window.location.href))));

/** Ändert den Zustand; eine Suche ohne Ordner läuft über alle Ordner. */
export function navigate(patch: Partial<RouteState>, replace = false): void {
  const next = { ...current, ...patch };
  const url = routeToUrl(next);
  if (replace) history.replaceState(null, '', url);
  else history.pushState(null, '', url);
  store.set(parseRoute(new URL(url, window.location.origin)));
}
