import { expect, test } from 'vitest';
import { countVideos, formatSize } from './format';

test('formatSize uses decimal units and German numbers', () => {
  expect(formatSize(0)).toBe('0 B');
  expect(formatSize(1500)).toBe('1,5 KB');
  expect(formatSize(12_340_000_000)).toBe('12,34 GB');
});

test('countVideos', () => {
  expect(countVideos(1)).toBe('1 Video');
  expect(countVideos(1200)).toBe('1.200 Videos');
});
