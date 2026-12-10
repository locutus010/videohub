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
