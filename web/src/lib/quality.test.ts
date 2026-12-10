import { describe, expect, it } from 'vitest';
import { qualityLabel } from './quality';

describe('qualityLabel', () => {
  it.each([
    [3840, 2160, '2160p'],
    [2560, 1440, '1440p'],
    [1920, 1080, '1080p'],
    [1920, 800, '1080p'], // Kinoformat mit schwarzen Balken herausgeschnitten
    [1080, 1920, '1080p'], // Hochformat
    [1280, 720, '720p'],
    [720, 576, '576p'],
    [720, 480, '480p'],
    [640, 360, '360p'],
    [320, 240, '240p'],
  ])('%ix%i → %s', (w, h, want) => {
    expect(qualityLabel(w, h)).toBe(want);
  });

  it('liefert nichts ohne Abmessungen', () => {
    expect(qualityLabel(0, 0)).toBe('');
  });
});
