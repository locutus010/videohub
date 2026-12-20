export type StallSample = {
  /** Der Player will weiterkommen: Wiedergabe, Spulen oder Laden einer neuen Quelle. */
  active: boolean;
  time: number;
  /** Summe der Puffer-Enden; wächst sie, kommen noch Daten an. */
  buffered: number;
};

/**
 * Erkennt eine Wiedergabe, die ohne Fehlermeldung stehen bleibt (z. B. eine Verbindung, die
 * offen ist, aber nichts mehr liefert). Zählt Prüfungen statt Uhrzeit, damit ein Rechner, der
 * aus dem Standby kommt, nicht sofort als Hänger gilt.
 */
export function createStallDetector() {
  let last: StallSample | null = null;
  let still = 0;
  return {
    /** `true`, sobald `limit` Prüfungen in Folge kein Fortschritt war; danach zählt es neu. */
    check(s: StallSample, limit: number): boolean {
      const stuck = s.active && !!last?.active && s.time === last.time && s.buffered === last.buffered;
      last = s;
      still = stuck ? still + 1 : 0;
      if (still < limit) return false;
      last = null;
      still = 0;
      return true;
    },
  };
}
