// Gängige Bildhöhen, absteigend. Ein Video bekommt die größte Stufe, die es
// (mit etwas Toleranz für krumme Encoder-Maße) erreicht.
const STEPS = [2160, 1440, 1080, 720, 576, 480, 360, 240];

/**
 * Kurzer Qualitätshinweis wie „1080p“. Gemessen wird an der kurzen Seite,
 * aber mindestens an dem, was die lange Seite bei 16:9 ergäbe – so zählt ein
 * 1920×800-Kinoformat als 1080p und ein Hochformat-Video wie ein Querformat.
 */
export function qualityLabel(width: number, height: number): string {
  if (!(width > 0 && height > 0)) return '';
  const long = Math.max(width, height);
  const short = Math.min(width, height);
  const eff = Math.max(short, Math.round((long * 9) / 16));
  const step = STEPS.find((s) => eff >= s * 0.9) ?? STEPS[STEPS.length - 1];
  return `${step}p`;
}
