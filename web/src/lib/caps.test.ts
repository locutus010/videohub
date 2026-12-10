import { afterEach, expect, test, vi } from 'vitest';
import { CODEC_TYPES, detectCaps } from './caps';

afterEach(() => vi.unstubAllGlobals());

function stub(supported: string[], hdrScreen = false) {
  vi.stubGlobal('MediaSource', { isTypeSupported: (t: string) => supported.includes(t) });
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: hdrScreen && q === '(dynamic-range: high)' }));
}

test('detectCaps maps isTypeSupported', () => {
  stub([CODEC_TYPES.H264, CODEC_TYPES.AAC], true);
  expect(detectCaps()).toEqual({
    H264: true, HEVC: false, AV1: false, VP9: false,
    AAC: true, MP3: false, Opus: false, FLAC: false, AC3: false, EAC3: false, HDR: false,
  });
});

test('detectCaps uses the fixed codec strings', () => {
  const asked: string[] = [];
  vi.stubGlobal('MediaSource', { isTypeSupported: (t: string) => (asked.push(t), false) });
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  detectCaps();
  for (const codec of ['avc1.640028', 'hvc1.1.6.L153.B0', 'av01.0.12M.10', 'vp09.00.40.08', 'mp4a.40.2', 'mp3', 'opus', 'flac', 'ac-3', 'ec-3']) {
    expect(asked.some((t) => t.includes(`codecs="${codec}"`))).toBe(true);
  }
});

test('HDR needs an HDR screen and HEVC or AV1', () => {
  stub([CODEC_TYPES.H264, CODEC_TYPES.HEVC], true);
  expect(detectCaps().HDR).toBe(true);
  stub([CODEC_TYPES.AV1], true);
  expect(detectCaps().HDR).toBe(true);
  stub([CODEC_TYPES.HEVC], false);
  expect(detectCaps().HDR).toBe(false);
});

test('without MediaSource nothing is supported', () => {
  vi.stubGlobal('MediaSource', undefined);
  vi.stubGlobal('matchMedia', () => ({ matches: true }));
  expect(Object.values(detectCaps()).every((v) => v === false)).toBe(true);
});
