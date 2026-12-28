/** Dateigröße in Dezimaleinheiten, z. B. „12,34 GB“. */
export function formatSize(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let n = bytes, i = 0;
  while (n >= 1000 && i < units.length - 1) { n /= 1000; i++; }
  return `${n.toLocaleString('de-DE', { maximumFractionDigits: i >= 3 ? 2 : 1 })} ${units[i]}`;
}

export const countVideos = (n: number) => `${n.toLocaleString('de-DE')} ${n === 1 ? 'Video' : 'Videos'}`;
