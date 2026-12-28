import { beforeEach, expect, test, vi } from 'vitest';
import { get } from 'svelte/store';

// Frisch laden, wie nach einem Neuladen der Seite.
async function load() {
  vi.resetModules();
  return import('./lastPlayed');
}

beforeEach(() => localStorage.clear());

test('ohne Wiedergabe ist nichts markiert', async () => {
  const { lastPlayed } = await load();
  expect(get(lastPlayed)).toBeNull();
});

test('nur das zuletzt abgespielte Video ist markiert', async () => {
  const { lastPlayed, markPlayed } = await load();
  markPlayed(3);
  markPlayed(7);
  expect(get(lastPlayed)).toBe(7);
});

test('die Markierung übersteht ein Neuladen', async () => {
  (await load()).markPlayed(7);
  expect(get((await load()).lastPlayed)).toBe(7);
});

test('ungültig gespeicherte Werte werden ignoriert', async () => {
  for (const v of ['', 'x', '0', '-2', '1.5']) {
    localStorage.setItem('vh.lastPlayed', v);
    expect(get((await load()).lastPlayed)).toBeNull();
  }
});

test('gesperrter Speicher verhindert die Markierung nicht', async () => {
  const { lastPlayed, markPlayed } = await load();
  const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('voll'); });
  markPlayed(5);
  spy.mockRestore();
  expect(get(lastPlayed)).toBe(5);
});

test('endgültig gelöschte Videos verlieren die Markierung', async () => {
  const { lastPlayed, markPlayed, forgetPlayed } = await load();
  markPlayed(7);
  forgetPlayed([1, 2]);
  expect(get(lastPlayed)).toBe(7);
  forgetPlayed([2, 7]);
  expect(get(lastPlayed)).toBeNull();
  expect(get((await load()).lastPlayed)).toBeNull();
});
