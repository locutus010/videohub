import { expect, test } from 'vitest';
import { createStallDetector, type StallSample } from './stall';

const playing: StallSample = { active: true, time: 10, buffered: 40 };

test('reports a stall once after `limit` checks without progress, then counts anew', () => {
  const d = createStallDetector();
  expect(d.check(playing, 3)).toBe(false); // erster Stand
  expect(d.check(playing, 3)).toBe(false);
  expect(d.check(playing, 3)).toBe(false);
  expect(d.check(playing, 3)).toBe(true);
  expect(d.check(playing, 3)).toBe(false);
});

test('moving playhead or growing buffer is progress', () => {
  const d = createStallDetector();
  for (let i = 0; i < 10; i++) expect(d.check({ ...playing, time: i }, 2)).toBe(false);
  for (let i = 0; i < 10; i++) expect(d.check({ ...playing, buffered: 50 + i }, 2)).toBe(false);
});

test('inactive playback (paused, ended) never stalls and resets the count', () => {
  const d = createStallDetector();
  d.check(playing, 2);
  d.check(playing, 2);
  for (let i = 0; i < 10; i++) expect(d.check({ ...playing, active: false }, 2)).toBe(false);
  expect(d.check(playing, 2)).toBe(false);
  expect(d.check(playing, 2)).toBe(false);
  expect(d.check(playing, 2)).toBe(true);
});
