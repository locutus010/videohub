/**
 * Optimistische Änderung eines Feldes: der neue Wert gilt sofort. Schlägt das Speichern fehl,
 * wird nur zurückgesetzt, wenn keine neuere Änderung begonnen hat – und zwar auf den
 * zuletzt bestätigten Wert.
 */
export function optimisticField<T>(
  read: () => T,
  write: (v: T) => void,
  save: (v: T) => Promise<unknown>,
  onFail: () => void,
): (v: T) => Promise<void> {
  let seq = 0;
  let pending = 0;
  let confirmed: T;
  return async (v) => {
    if (pending === 0) confirmed = read();
    const mine = ++seq;
    pending++;
    write(v);
    try {
      await save(v);
      confirmed = v;
    } catch {
      if (mine === seq) {
        write(confirmed);
        onFail();
      }
    } finally {
      pending--;
    }
  };
}
