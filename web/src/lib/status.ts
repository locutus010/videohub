import type { Status } from './api';

/**
 * Vergleicht zwei aufeinanderfolgende Statusabfragen. `library`: ein Scan ist fertig geworden –
 * auch einer, der komplett zwischen zwei Abfragen lief (dann ändert sich nur lastRun).
 * `previews`: weitere Vorschauen sind fertig oder fehlgeschlagen.
 */
export function statusChanges(prev: Status | null, next: Status): { library: boolean; previews: boolean } {
  if (!prev) return { library: false, previews: false };
  const library = (prev.scan.running && !next.scan.running) || (!next.scan.running && next.scan.lastRun !== prev.scan.lastRun);
  const previews = next.previews.done + next.previews.failed !== prev.previews.done + prev.previews.failed;
  return { library, previews };
}
