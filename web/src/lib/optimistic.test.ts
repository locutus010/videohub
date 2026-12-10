import { expect, test, vi } from 'vitest';
import { optimisticField } from './optimistic';

function setup(save: (v: number) => Promise<unknown>) {
  let value = 2;
  const onFail = vi.fn();
  const set = optimisticField(() => value, (v) => (value = v), save, onFail);
  return { set, get: () => value, onFail };
}

test('applies immediately and keeps value on success', async () => {
  const s = setup(async () => {});
  const p = s.set(4);
  expect(s.get()).toBe(4);
  await p;
  expect(s.get()).toBe(4);
  expect(s.onFail).not.toHaveBeenCalled();
});

test('rolls back on failure and reports', async () => {
  const s = setup(async () => { throw new Error('x'); });
  await s.set(4);
  expect(s.get()).toBe(2);
  expect(s.onFail).toHaveBeenCalledTimes(1);
});

test('older failure does not clobber a newer edit', async () => {
  let rejectFirst!: () => void;
  const save = vi.fn((v: number) =>
    v === 4 ? new Promise((_, rej) => (rejectFirst = () => rej(new Error('x')))) : Promise.resolve());
  const s = setup(save);
  const first = s.set(4);
  const second = s.set(5);
  await second;
  rejectFirst();
  await first;
  expect(s.get()).toBe(5);
  expect(s.onFail).not.toHaveBeenCalled();
});

test('newest failure rolls back to last confirmed value', async () => {
  let rejectSecond!: () => void;
  const save = vi.fn((v: number) =>
    v === 5 ? new Promise((_, rej) => (rejectSecond = () => rej(new Error('x')))) : Promise.resolve());
  const s = setup(save);
  const first = s.set(4);
  const second = s.set(5);
  await first;
  rejectSecond();
  await second;
  expect(s.get()).toBe(4);
});
