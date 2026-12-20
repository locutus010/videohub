import { afterEach, expect, test, vi } from 'vitest';
import { getFolders, getVideo, listVideos, onUnauthorized, login, patchVideo, play, saveProgress, whenWritesSettled } from './api';

afterEach(() => vi.unstubAllGlobals());

test('api 401 emits unauthorized', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{"error":"x"}', { status: 401 })));
  const seen = vi.fn();
  const off = onUnauthorized(seen);
  await expect(getFolders()).rejects.toThrow();
  expect(seen).toHaveBeenCalledOnce();
  off();
});

test('login 401 (wrong password) does not emit unauthorized', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{"error":"Falsches Passwort"}', { status: 401 })));
  const seen = vi.fn();
  const off = onUnauthorized(seen);
  await expect(login('x')).rejects.toThrow('Falsches Passwort');
  expect(seen).not.toHaveBeenCalled();
  off();
});

test('listVideos builds query string', async () => {
  const f = vi.fn(async () => new Response('{"items":[],"total":0}'));
  vi.stubGlobal('fetch', f);
  await listVideos({ root: 'Filme', dir: 'a b', q: 'x&y', sort: 'date', order: 'desc', favorite: true, offset: 60 });
  const url = (f.mock.calls as unknown as [string][])[0][0];
  expect(url).toBe('/api/videos?root=Filme&dir=a+b&q=x%26y&favorite=1&sort=date&order=desc&offset=60');
});

test('whenWritesSettled waits for running writes, not for reads', async () => {
  const releases: (() => void)[] = [];
  vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>((res) => releases.push(() => res(new Response(null, { status: 204 }))))));
  const read = getVideo(1).catch(() => {});
  const write = saveProgress(1, 10, 100);
  const write2 = patchVideo(1, { rating: 3 }).catch(() => {});
  let settled = false;
  const s = whenWritesSettled().then(() => (settled = true));
  await Promise.resolve();
  releases[1]();
  await write;
  await new Promise((r) => setTimeout(r));
  expect(settled).toBe(false);
  releases[2]();
  await write2;
  await s;
  expect(settled).toBe(true);
  releases[0]();
  await read;
  await whenWritesSettled(); // nichts offen: sofort erledigt
});

test('saveProgress survives closing the tab (keepalive)', async () => {
  const f = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal('fetch', f);
  await saveProgress(3, 12.5, 100);
  const [url, init] = (f.mock.calls as unknown as [string, RequestInit][])[0];
  expect(url).toBe('/api/videos/3/progress');
  expect(init).toMatchObject({ method: 'POST', keepalive: true, body: '{"position":12.5,"duration":100}' });
  await getVideo(3).catch(() => {});
  expect((f.mock.calls as unknown as [string, RequestInit][])[1][1].keepalive).toBeFalsy();
});

test('play gives up when the server never answers', async () => {
  vi.stubGlobal('fetch', vi.fn((_url: string, init: RequestInit) => new Promise((_, reject) => {
    init.signal?.addEventListener('abort', () => reject(init.signal?.reason));
  })));
  await expect(play(1, {}, undefined, 20)).rejects.toMatchObject({ name: 'TimeoutError' });
});
