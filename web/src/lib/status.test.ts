import { expect, test } from 'vitest';
import { statusChanges } from './status';
import type { Status } from './api';

const st = (running: boolean, lastRun: string | null, done = 0, failed = 0): Status => ({
  scan: { running, lastRun, result: null }, previews: { pending: 0, done, failed }, gpu: false,
});

test('first status triggers nothing', () => {
  expect(statusChanges(null, st(false, '2026-01-01T00:00:00Z', 3))).toEqual({ library: false, previews: false });
});

test('scan finished: running to idle', () => {
  expect(statusChanges(st(true, null), st(false, '2026-01-01T00:00:00Z')).library).toBe(true);
  expect(statusChanges(st(true, null), st(true, null)).library).toBe(false);
});

test('scan finished between two polls (never seen running)', () => {
  expect(statusChanges(st(false, '2026-01-01T00:00:00Z'), st(false, '2026-01-01T00:05:00Z')).library).toBe(true);
  expect(statusChanges(st(false, null), st(false, '2026-01-01T00:05:00Z')).library).toBe(true);
  expect(statusChanges(st(false, '2026-01-01T00:00:00Z'), st(false, '2026-01-01T00:00:00Z')).library).toBe(false);
});

test('previews progressed when done or failed changes', () => {
  expect(statusChanges(st(false, null, 3, 0), st(false, null, 4, 0)).previews).toBe(true);
  expect(statusChanges(st(false, null, 3, 0), st(false, null, 3, 1)).previews).toBe(true);
  expect(statusChanges(st(false, null, 3, 1), st(false, null, 3, 1)).previews).toBe(false);
});
