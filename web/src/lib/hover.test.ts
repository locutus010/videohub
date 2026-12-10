import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { hoverController } from './hover';

function makeVideo() {
  const v = document.createElement('video');
  v.play = vi.fn(async () => {});
  v.pause = vi.fn();
  v.load = vi.fn();
  document.body.appendChild(v);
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

test('detached element never starts; unmount cleanup via leave cancels pending start', () => {
  const h = hoverController();
  const a = makeVideo();
  document.body.appendChild(a);
  h.enter(a, '/a.mp4');
  a.remove();
  vi.advanceTimersByTime(200);
  expect(a.getAttribute('src')).toBeNull();
  expect(a.play).not.toHaveBeenCalled();

  const b = makeVideo();
  document.body.appendChild(b);
  h.enter(b, '/b.mp4');
  h.leave(b);
  vi.advanceTimersByTime(200);
  expect(b.getAttribute('src')).toBeNull();
});

test('active video removed from the DOM is released when the next one starts', () => {
  const h = hoverController();
  const a = makeVideo();
  const b = makeVideo();
  document.body.append(a, b);
  h.enter(a, '/a.mp4');
  vi.advanceTimersByTime(150);
  a.remove();
  h.enter(b, '/b.mp4');
  vi.advanceTimersByTime(150);
  expect(a.pause).toHaveBeenCalled();
  expect(b.getAttribute('src')).toBe('/b.mp4');
});
