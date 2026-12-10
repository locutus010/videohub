import { expect, test } from 'vitest';
import { parseRoute, routeToUrl, type RouteState } from './route';

test('roundtrip folder route', () => {
  const s: RouteState = {
    view: { kind: 'folder', root: 'Filme', dir: 'Urlaub 2024/ä#1' },
    q: 'strand & meer?', tag: 'nacht', minRating: 3, sort: 'date', order: 'desc', video: 12,
  };
  const url = routeToUrl(s);
  expect(url.startsWith('/folder/Filme/Urlaub%202024/')).toBe(true);
  expect(parseRoute(new URL(url, 'http://x'))).toEqual(s);
});

test('roundtrip root folder without subdir', () => {
  const s: RouteState = { view: { kind: 'folder', root: 'Filme', dir: '' }, q: '', tag: '', minRating: 0, sort: 'name', order: 'asc', video: null };
  expect(routeToUrl(s)).toBe('/folder/Filme');
  expect(parseRoute(new URL('http://x/folder/Filme'))).toEqual(s);
});

test('search without folder is all view', () => {
  const r = parseRoute(new URL('http://x/?q=strand'));
  expect(r.view).toEqual({ kind: 'all' });
  expect(r.q).toBe('strand');
});

test('defaults', () => {
  expect(parseRoute(new URL('http://x/'))).toEqual({
    view: { kind: 'all' }, q: '', tag: '', sort: 'name', order: 'asc', minRating: 0, video: null,
  });
});

test('favorites, recent and garbage values', () => {
  expect(parseRoute(new URL('http://x/favorites')).view).toEqual({ kind: 'favorites' });
  expect(parseRoute(new URL('http://x/recent')).view).toEqual({ kind: 'recent' });
  const r = parseRoute(new URL('http://x/?sort=bogus&order=up&minRating=x&video=abc'));
  expect(r).toMatchObject({ sort: 'name', order: 'asc', minRating: 0, video: null });
});

test('folder and search: search wins only without folder', () => {
  const r = parseRoute(new URL('http://x/folder/Filme?q=x'));
  expect(r.view).toEqual({ kind: 'folder', root: 'Filme', dir: '' });
});

test('malformed percent-encoding falls back to all view', () => {
  expect(parseRoute(new URL('http://x/folder/%E0%A4%A')).view).toEqual({ kind: 'all' });
});
