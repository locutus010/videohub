import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { hoverController } from './hover';

function makeVideo() {
  const v = document.createElement('video');
  v.play = vi.fn(async () => {});
  v.pause = vi.fn();
  v.load = vi.fn();
  return v;
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

test('hover starts only after delay and only one active', () => {
  const h = hoverController();
  const a = makeVideo();
  const b = makeVideo();
  h.enter(a, '/a.mp4');
  vi.advanceTimersByTime(100);
  expect(a.getAttribute('src')).toBeNull();
  vi.advanceTimersByTime(50);
  expect(a.getAttribute('src')).toBe('/a.mp4');
  expect(a.muted).toBe(true);
  expect(a.loop).toBe(true);
  expect(a.playsInline).toBe(true);
  expect(a.play).toHaveBeenCalled();

  h.enter(b, '/b.mp4');
  vi.advanceTimersByTime(150);
  expect(b.getAttribute('src')).toBe('/b.mp4');
  expect(a.getAttribute('src')).toBeNull();
  expect(a.pause).toHaveBeenCalled();
});

test('leaving before delay cancels start; leaving stops and clears source', () => {
  const h = hoverController();
  const a = makeVideo();
  h.enter(a, '/a.mp4');
  vi.advanceTimersByTime(100);
  h.leave(a);
  vi.advanceTimersByTime(200);
  expect(a.getAttribute('src')).toBeNull();
  h.enter(a, '/a.mp4');
  vi.advanceTimersByTime(150);
  h.leave(a);
  expect(a.pause).toHaveBeenCalled();
  expect(a.getAttribute('src')).toBeNull();
});
