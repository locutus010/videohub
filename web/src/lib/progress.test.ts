import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { createProgressSaver } from './progress';

let pos = 0;
const read = () => ({ position: pos, duration: 300 });

beforeEach(() => {
  vi.useFakeTimers();
  pos = 0;
});
afterEach(() => vi.useRealTimers());

test('progress saves every 10s while playing', () => {
  const save = vi.fn();
  const p = createProgressSaver(save);
  p.bind(read);
  p.playing();
  pos = 10;
  vi.advanceTimersByTime(10_000);
  pos = 20;
  vi.advanceTimersByTime(10_000);
  expect(save).toHaveBeenCalledTimes(2);
  expect(save).toHaveBeenLastCalledWith({ position: 20, duration: 300 });
  p.close();
});

test('progress saves on pause and close, not when unchanged', () => {
  const save = vi.fn();
  const p = createProgressSaver(save);
  p.bind(read, 42);
  pos = 42;
  p.playing();
  vi.advanceTimersByTime(10_000); // Position unverändert seit dem Öffnen
  p.paused();
  expect(save).not.toHaveBeenCalled();

  pos = 50;
  p.paused();
  expect(save).toHaveBeenCalledTimes(1);
  expect(save).toHaveBeenLastCalledWith({ position: 50, duration: 300 });
  vi.advanceTimersByTime(30_000); // pausiert: kein Intervall
  expect(save).toHaveBeenCalledTimes(1);

  p.close();
  expect(save).toHaveBeenCalledTimes(1); // unverändert
  pos = 60;
  p.close(); // schon geschlossen: nichts mehr
  expect(save).toHaveBeenCalledTimes(1);
});

test('close saves a changed position and stops the interval', () => {
  const save = vi.fn();
  const p = createProgressSaver(save);
  p.bind(read);
  p.playing();
  pos = 7;
  p.close();
  expect(save).toHaveBeenCalledWith({ position: 7, duration: 300 });
  pos = 30;
  vi.advanceTimersByTime(30_000);
  expect(save).toHaveBeenCalledTimes(1);
});

test('visibilitychange to hidden saves immediately', () => {
  const save = vi.fn();
  const p = createProgressSaver(save);
  p.bind(read);
  p.playing();
  pos = 3;
  const vis = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
  document.dispatchEvent(new Event('visibilitychange'));
  expect(save).toHaveBeenCalledTimes(1);
  vis.mockRestore();
  p.close();
  document.dispatchEvent(new Event('visibilitychange'));
  expect(save).toHaveBeenCalledTimes(1);
});

test('no save without a known duration; failed saves are retried', async () => {
  let duration = NaN;
  const save = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue(undefined);
  const p = createProgressSaver(save);
  p.bind(() => ({ position: pos, duration }));
  pos = 5;
  p.paused();
  expect(save).not.toHaveBeenCalled();
  duration = 300;
  p.paused();
  await vi.waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  await Promise.resolve();
  p.paused(); // gleiche Position, aber das letzte Speichern schlug fehl
  expect(save).toHaveBeenCalledTimes(2);
  p.close();
});
