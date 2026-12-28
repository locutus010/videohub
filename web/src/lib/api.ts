import type { Sort } from './route';

export type VideoDTO = {
  id: number; root: string; dir: string; name: string; size: number; mtime: string;
  duration: number; width: number; height: number;
  videoCodec: string; audioCodec: string; container: string; hdr: string; is4k: boolean;
  rating: number; favorite: boolean; position: number; lastWatched: string | null; watched: boolean;
  tags: string[]; previewState: string; probeError: string; trashed: boolean;
};
export type FolderNode = { name: string; root: string; dir: string; count: number; children: FolderNode[] };
export type AuthState = { authenticated: boolean; setupRequired: boolean };
export type VideoList = { items: VideoDTO[]; total: number };
export type TagCount = { name: string; count: number };
export type Status = {
  scan: {
    running: boolean; lastRun: string | null;
    result: { added: number; updated: number; moved: number; missing: number; errors: number; skippedRoots: string[] } | null;
  };
  previews: { pending: number; done: number; failed: number };
  gpu: boolean;
};
export type Caps = {
  H264: boolean; HEVC: boolean; AV1: boolean; VP9: boolean;
  AAC: boolean; MP3: boolean; Opus: boolean; FLAC: boolean; AC3: boolean; EAC3: boolean; HDR: boolean;
};
export type PlayResponse = {
  mode: 'direct' | 'remux' | 'transcode'; session: string; url: string; tonemap: boolean; hdr: boolean;
};
/** Ergebnis eines Papierkorb-Vorgangs; einzelne Videos können scheitern. */
export type TrashResult = { done: number[]; failed: { id: number; name: string; error: string }[] };
export type VideoQuery = {
  trash?: boolean;
  root?: string; dir?: string; q?: string; tag?: string; minRating?: number;
  favorite?: boolean; recent?: boolean; sort?: Sort; order?: 'asc' | 'desc'; offset?: number; limit?: number;
};

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

const listeners = new Set<() => void>();
/** Registriert einen Handler für abgelaufene Sitzungen (401); gibt die Abmeldefunktion zurück. */
export function onUnauthorized(fn: () => void): () => void {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

const writes = new Set<Promise<unknown>>();
/** Wartet, bis alle gerade laufenden Schreibanfragen beendet sind (erfolgreich oder nicht). */
export async function whenWritesSettled(): Promise<void> {
  await Promise.allSettled([...writes]);
}

type RequestOpts = { auth?: boolean; keepalive?: boolean; timeoutMs?: number };

function request<T>(method: string, path: string, body?: unknown, opts: RequestOpts = {}): Promise<T> {
  const p = send<T>(method, path, body, opts);
  if (method !== 'GET') {
    writes.add(p);
    const done = () => void writes.delete(p);
    p.then(done, done);
  }
  return p;
}

async function send<T>(method: string, path: string, body: unknown, opts: RequestOpts): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    keepalive: opts.keepalive,
    signal: opts.timeoutMs === undefined ? undefined : AbortSignal.timeout(opts.timeoutMs),
  });
  if (res.status === 401 && opts.auth !== false) listeners.forEach((fn) => fn());
  if (!res.ok) {
    let msg = `Fehler ${res.status}`;
    try {
      const j = await res.json();
      if (j?.error) msg = j.error;
    } catch { /* kein JSON */ }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204 || res.status === 202) return undefined as T;
  return (await res.json()) as T;
}

export const getAuth = () => request<AuthState>('GET', '/api/auth');
export const setup = (password: string) => request<void>('POST', '/api/setup', { password });
// Ein 401 beim Anmelden heißt „falsches Passwort“, nicht „Sitzung abgelaufen“.
export const login = (password: string) => request<void>('POST', '/api/login', { password }, { auth: false });
export const logout = () => request<void>('POST', '/api/logout');
export const getFolders = (trash = false) => request<FolderNode[]>('GET', '/api/folders' + (trash ? '?trash=1' : ''));

function videoParams(q: VideoQuery): string {
  const p = new URLSearchParams();
  if (q.root) p.set('root', q.root);
  if (q.dir) p.set('dir', q.dir);
  if (q.q) p.set('q', q.q);
  if (q.tag) p.set('tag', q.tag);
  if (q.minRating) p.set('minRating', String(q.minRating));
  if (q.favorite) p.set('favorite', '1');
  if (q.recent) p.set('recent', '1');
  if (q.trash) p.set('trash', '1');
  if (q.sort) p.set('sort', q.sort);
  if (q.order) p.set('order', q.order);
  if (q.offset) p.set('offset', String(q.offset));
  if (q.limit) p.set('limit', String(q.limit));
  const qs = p.toString();
  return qs ? '?' + qs : '';
}
export const listVideos = (q: VideoQuery = {}) => request<VideoList>('GET', '/api/videos' + videoParams(q));
/** ID und Größe aller Treffer, ohne Seitengrenzen. */
export const listVideoIds = (q: VideoQuery = {}) =>
  request<{ id: number; size: number }[]>('GET', '/api/videos/ids' + videoParams(q));
export const moveToTrash = (ids: number[]) => request<TrashResult>('POST', '/api/trash', { ids });
export const restoreFromTrash = (ids: number[]) => request<TrashResult>('POST', '/api/trash/restore', { ids });
export const deleteForever = (ids: number[]) => request<TrashResult>('POST', '/api/trash/delete', { ids });
export const getVideo = (id: number) => request<VideoDTO>('GET', `/api/videos/${id}`);
export const patchVideo = (id: number, patch: { rating?: number; favorite?: boolean }) =>
  request<VideoDTO>('PATCH', `/api/videos/${id}`, patch);
export const putTags = (id: number, tags: string[]) => request<VideoDTO>('PUT', `/api/videos/${id}/tags`, { tags });
export const saveProgress = (id: number, position: number, duration: number) =>
  // keepalive: die letzte Speicherung beim Schließen des Tabs geht nicht verloren.
  request<void>('POST', `/api/videos/${id}/progress`, { position, duration }, { keepalive: true });
export const getTags = (trash = false) => request<TagCount[]>('GET', '/api/tags' + (trash ? '?trash=1' : ''));
export const getStatus = () => request<Status>('GET', '/api/status');
export const triggerScan = () => request<void>('POST', '/api/scan');
/** Antwortet der Server nicht binnen `timeoutMs`, schlägt die Anfrage mit einem `TimeoutError` fehl. */
export const play = (id: number, caps: Partial<Caps>, force?: 'original' | 'sdr', timeoutMs?: number) =>
  request<PlayResponse>('POST', `/api/play/${id}`, { caps, force: force ?? '' }, { timeoutMs });
export const stopPlay = (session: string) => request<void>('DELETE', `/api/play/${encodeURIComponent(session)}`);
