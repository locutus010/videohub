import { expect, test } from 'vitest';
import { get } from 'svelte/store';
import { createSelection } from './selection';

const items = [1, 2, 3, 4, 5].map((id) => ({ id, size: id * 10 }));
const ids = (s: ReturnType<typeof createSelection>) => [...get(s).keys()].sort();

test('toggle adds and removes', () => {
  const s = createSelection();
  s.toggle(items[0]);
  s.toggle(items[2]);
  expect(ids(s)).toEqual([1, 3]);
  s.toggle(items[0]);
  expect(ids(s)).toEqual([3]);
});

test('range selects from the last toggled card, in both directions', () => {
  const s = createSelection();
  s.toggle(items[3]);
  s.range(items, items[1]);
  expect(ids(s)).toEqual([2, 3, 4]);
  s.range(items, items[4]);
  expect(ids(s)).toEqual([2, 3, 4, 5]);
});

test('range without a usable anchor toggles the card', () => {
  const s = createSelection();
  s.range(items, items[2]);
  expect(ids(s)).toEqual([3]);
  s.toggle({ id: 99, size: 1 });
  s.range(items, items[0]); // 99 ist nicht mehr in der Liste
  expect(ids(s)).toEqual([1, 3, 99]);
});

test('set replaces, clear empties and forgets the anchor', () => {
  const s = createSelection();
  s.toggle(items[0]);
  s.set(items.slice(1, 3));
  expect(ids(s)).toEqual([2, 3]);
  expect([...get(s).values()].reduce((a, b) => a + b, 0)).toBe(50);
  s.clear();
  expect(get(s).size).toBe(0);
  s.range(items, items[4]);
  expect(ids(s)).toEqual([5]);
});
