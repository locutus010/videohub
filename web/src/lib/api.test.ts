import { afterEach, expect, test, vi } from 'vitest';
import { getFolders, listVideos, onUnauthorized, login } from './api';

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
