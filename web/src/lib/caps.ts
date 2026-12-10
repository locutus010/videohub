import type { Caps } from './api';

/** Feste MSE-Typen, mit denen die Fähigkeiten des Browsers abgefragt werden. */
export const CODEC_TYPES = {
  H264: 'video/mp4; codecs="avc1.640028"',
  HEVC: 'video/mp4; codecs="hvc1.1.6.L153.B0"',
  AV1: 'video/mp4; codecs="av01.0.12M.10"',
  VP9: 'video/mp4; codecs="vp09.00.40.08"',
  AAC: 'audio/mp4; codecs="mp4a.40.2"',
  MP3: 'audio/mp4; codecs="mp3"',
  Opus: 'audio/mp4; codecs="opus"',
  FLAC: 'audio/mp4; codecs="flac"',
  AC3: 'audio/mp4; codecs="ac-3"',
  EAC3: 'audio/mp4; codecs="ec-3"',
} as const satisfies Record<Exclude<keyof Caps, 'HDR'>, string>;

/** Ermittelt, was der Browser abspielen kann (gleiche Feldnamen wie Go-`Caps`). */
export function detectCaps(): Caps {
  const ms = globalThis.MediaSource as typeof MediaSource | undefined;
  const has = (t: string) => {
    try {
      return !!ms?.isTypeSupported(t);
    } catch {
      return false;
    }
  };
  const caps = Object.fromEntries(
    Object.entries(CODEC_TYPES).map(([k, t]) => [k, has(t)]),
  ) as Omit<Caps, 'HDR'>;
  const hdrScreen = typeof matchMedia === 'function' && matchMedia('(dynamic-range: high)').matches;
  return { ...caps, HDR: hdrScreen && (caps.HEVC || caps.AV1) };
}
