import { expect, test, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';
import { createGallery, PAGE_SIZE, saveScroll, loadScroll } from './gallery';
import type { VideoDTO } from './api';

const vid = (id: number) => ({ id, name: `v${id}` }) as VideoDTO;
const TOTAL = 130;
function pager(total = TOTAL) {
  return vi.fn(async (offset: number) => ({
    items: Array.from({ length: Math.max(0, Math.min(PAGE_SIZE, total - offset)) }, (_, i) => vid(offset + i + 1)),
    total,
  }));
}

beforeEach(() => sessionStorage.clear());

test('loadMore appends and stops at total', async () => {
  const fetchPage = pager();
  const g = createGallery(fetchPage);
  await g.loadMore();
  await g.loadMore();
  await g.loadMore();
  expect(get(g).items).toHaveLength(130);
  expect(get(g).total).toBe(130);
  expect(fetchPage.mock.calls.map((c) => c[0])).toEqual([0, 60, 120]);
  await g.loadMore();
  expect(fetchPage).toHaveBeenCalledTimes(3);
});

test('concurrent loadMore fetches once', async () => {
  const fetchPage = pager();
  const g = createGallery(fetchPage);
  await Promise.all([g.loadMore(), g.loadMore(), g.loadMore()]);
  expect(fetchPage).toHaveBeenCalledTimes(1);
  expect(get(g).items).toHaveLength(60);
});

test('stale response after route change is dropped', async () => {
  let release!: () => void;
  const gate = new Promise<void>((r) => (release = r));
  const slow = vi.fn(async () => { await gate; return { items: [vid(999)], total: 1 }; });
  const g = createGallery(slow);
  const pending = g.loadMore();
  g.reset(pager(5));
  const fresh = g.loadMore();
  release();
  await Promise.all([pending, fresh]);
  expect(get(g).items.map((v) => v.id)).toEqual([1, 2, 3, 4, 5]);
  expect(get(g).loading).toBe(false);
});

test('failed page sets error and allows retry', async () => {
  const f = vi.fn().mockRejectedValueOnce(new Error('kaputt')).mockResolvedValueOnce({ items: [vid(1)], total: 1 });
  const g = createGallery(f);
  await g.loadMore();
  expect(get(g).error).toBe('kaputt');
  await g.loadMore();
  expect(get(g).error).toBe('');
  expect(get(g).items).toHaveLength(1);
});

test('scroll position is stored per route key', () => {
  saveScroll('/folder/A', 420);
  expect(loadScroll('/folder/A')).toBe(420);
  expect(loadScroll('/folder/B')).toBe(0);
});

// Liefert die Liste `rows()` seitenweise und beachtet das Limit.
function listPager(rows: () => VideoDTO[]) {
  return vi.fn(async (offset: number, limit = PAGE_SIZE) => {
    const all = rows();
    return { items: all.slice(offset, offset + limit), total: all.length };
  });
}
const many = (n: number, extra: Partial<VideoDTO> = {}) =>
  Array.from({ length: n }, (_, i) => ({ ...vid(i + 1), ...extra }) as VideoDTO);

test('patch replaces the matching item only', async () => {
  const g = createGallery(listPager(() => many(3)));
  await g.loadMore();
  g.patch({ ...vid(2), rating: 4, favorite: true, position: 30 } as VideoDTO);
  expect(get(g).items.map((v) => v.rating)).toEqual([undefined, 4, undefined]);
  expect(get(g).items[1]).toMatchObject({ id: 2, favorite: true, position: 30 });
  g.patch({ ...vid(99), rating: 5 } as VideoDTO); // nicht geladen: nichts passiert
  expect(get(g).items.map((v) => v.id)).toEqual([1, 2, 3]);
});

test('refresh reloads all loaded items in place without loading state', async () => {
  let rows = many(130, { previewState: 'pending' });
  const fetchPage = listPager(() => rows);
  const g = createGallery(fetchPage);
  await g.loadMore();
  await g.loadMore();
  expect(get(g).items).toHaveLength(120);
  rows = many(131, { previewState: 'done' });
  const states: boolean[] = [];
  const unsub = g.subscribe((s) => states.push(s.loading));
  await g.refresh();
  unsub();
  expect(states).not.toContain(true);
  expect(get(g).items).toHaveLength(120);
  expect(get(g).items.every((v) => v.previewState === 'done')).toBe(true);
  expect(get(g).total).toBe(131);
  // Bis zu 200 auf einmal statt seitenweise.
  expect(fetchPage.mock.calls.slice(2)).toEqual([[0, 120]]);
});

test('refresh of an empty list loads the first page (fresh install after first scan)', async () => {
  let rows: VideoDTO[] = [];
  const g = createGallery(listPager(() => rows));
  await g.loadMore();
  expect(get(g).total).toBe(0);
  rows = many(70);
  await g.refresh();
  expect(get(g).items).toHaveLength(PAGE_SIZE);
  expect(get(g).total).toBe(70);
  await g.loadMore();
  expect(get(g).items).toHaveLength(70);
});

test('refresh waits for a running loadMore and is dropped after reset', async () => {
  const rows = many(130);
  const g = createGallery(listPager(() => rows));
  const first = g.loadMore();
  const r = g.refresh();
  await Promise.all([first, r]);
  expect(get(g).items.map((v) => v.id)).toEqual(rows.slice(0, 60).map((v) => v.id));

  let release!: () => void;
  const gate = new Promise<void>((res) => (release = res));
  const slow = vi.fn(async () => { await gate; return { items: [vid(999)], total: 1 }; });
  const g2 = createGallery(slow);
  const late = g2.refresh();
  g2.reset(listPager(() => many(2)));
  await g2.loadMore();
  release();
  await late;
  expect(get(g2).items.map((v) => v.id)).toEqual([1, 2]);
});

test('refresh failure keeps the current list', async () => {
  const f = vi.fn().mockResolvedValueOnce({ items: [vid(1)], total: 1 }).mockRejectedValueOnce(new Error('weg'));
  const g = createGallery(f);
  await g.loadMore();
  await g.refresh();
  expect(get(g)).toMatchObject({ items: [vid(1)], total: 1, error: '' });
});

test('refreshPending only fetches while a loaded item awaits its preview', async () => {
  let rows = many(3, { previewState: 'done' });
  const fetchPage = listPager(() => rows);
  const g = createGallery(fetchPage);
  await g.loadMore();
  await g.refreshPending();
  expect(fetchPage).toHaveBeenCalledTimes(1);
  rows = [...rows.slice(0, 2), { ...vid(3), previewState: 'pending' } as VideoDTO];
  await g.refresh();
  rows = many(3, { previewState: 'done' });
  await g.refreshPending();
  expect(fetchPage).toHaveBeenCalledTimes(3);
  expect(get(g).items[2].previewState).toBe('done');
});

test('remove drops cards and lowers the total', async () => {
  const g = createGallery(pager());
  await g.loadMore();
  g.remove([2, 5, 999]);
  expect(get(g).items).toHaveLength(58);
  expect(get(g).items.some((v) => v.id === 2 || v.id === 5)).toBe(false);
  expect(get(g).total).toBe(127);
});
