import { expect, test } from 'vitest';
import { parseRoute, routeToUrl, viewChange, type RouteState } from './route';

test('roundtrip folder route', () => {
  const s: RouteState = {
    view: { kind: 'folder', root: 'Filme', dir: 'Urlaub 2024/ä#1' },
    q: 'strand & meer?', tag: 'nacht', minRating: 3, sort: 'date', order: 'desc', video: 12, trash: true,
  };
  const url = routeToUrl(s);
  expect(url.startsWith('/folder/Filme/Urlaub%202024/')).toBe(true);
  expect(parseRoute(new URL(url, 'http://x'))).toEqual(s);
});

test('roundtrip root folder without subdir', () => {
  const s: RouteState = { view: { kind: 'folder', root: 'Filme', dir: '' }, q: '', tag: '', minRating: 0, sort: 'name', order: 'asc', video: null, trash: false };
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
    view: { kind: 'all' }, q: '', tag: '', sort: 'name', order: 'asc', minRating: 0, video: null, trash: false,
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

test('recent view defaults to last watched, newest first', () => {
  const r = parseRoute(new URL('http://x/recent'));
  expect(r).toMatchObject({ sort: 'watched', order: 'desc' });
  expect(routeToUrl(r)).toBe('/recent');
  const byName = parseRoute(new URL('http://x/recent?sort=name&order=asc'));
  expect(byName).toMatchObject({ sort: 'name', order: 'asc' });
  expect(parseRoute(new URL(routeToUrl(byName), 'http://x'))).toEqual(byName);
});

test('viewChange resets sorting when entering or leaving recent', () => {
  const all = parseRoute(new URL('http://x/?sort=date&order=desc'));
  expect(viewChange(all, { kind: 'recent' })).toEqual({ view: { kind: 'recent' }, q: '', video: null, sort: 'watched', order: 'desc' });
  expect(viewChange(all, { kind: 'favorites' })).toEqual({ view: { kind: 'favorites' }, q: '', video: null });
  const recent = parseRoute(new URL('http://x/recent'));
  expect(viewChange(recent, { kind: 'folder', root: 'A', dir: '' }))
    .toEqual({ view: { kind: 'folder', root: 'A', dir: '' }, q: '', video: null, sort: 'name', order: 'asc' });
});

test('trash is independent of the view and survives a view change', () => {
  const r = parseRoute(new URL('http://x/favorites?trash=1'));
  expect(r).toMatchObject({ view: { kind: 'favorites' }, trash: true });
  expect(routeToUrl(r)).toBe('/favorites?trash=1');
  expect(routeToUrl({ ...r, ...viewChange(r, { kind: 'folder', root: 'A', dir: '' }) })).toBe('/folder/A?trash=1');
});
