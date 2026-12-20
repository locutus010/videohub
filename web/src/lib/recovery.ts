export type RecoveryAction = 'retry' | 'ignore' | 'give-up';

export type Recovery = {
  /**
   * Die aktuelle Quelle ist ausgefallen (verlorene HLS-Sitzung, Netzwerkfehler, abgelehntes POST).
   * `retry`: neu anfordern; `ignore`: eine Anforderung läuft schon; `give-up`: Fehler anzeigen.
   */
  fail(): RecoveryAction;
  /** Die Anforderung ist beendet (neue Quelle gesetzt oder POST fehlgeschlagen). */
  requested(): void;
  /** Wiedergabe läuft wieder (Daten an der Position geladen): Versuche zurücksetzen. */
  recovered(): void;
  readonly attempts: number;
};

/**
 * Regel für das Wiederherstellen der Wiedergabe: höchstens `maxAttempts` Versuche ohne
 * zwischenzeitlichen Erfolg. Fehler, die während einer laufenden Anforderung eintreffen,
 * gehören zur alten Quelle und zählen nicht; ein Fehler der neuen Quelle ist ein
 * fehlgeschlagener Versuch.
 */
export function createRecovery(maxAttempts = 3): Recovery {
  let attempts = 0;
  let requesting = false;
  return {
    fail() {
      if (requesting) return 'ignore';
      if (attempts >= maxAttempts) return 'give-up';
      attempts++;
      requesting = true;
      return 'retry';
    },
    requested() {
      requesting = false;
    },
    recovered() {
      attempts = 0;
    },
    get attempts() {
      return attempts;
    },
  };
}

/** Während eines (Neu-)Ladens gilt die Zielposition, nicht die Zeit des halb geladenen Streams. */
export const resumePosition = (pendingSeek: number | null, currentTime: number): number => pendingSeek ?? currentTime;

/** Startposition beim Öffnen: die gespeicherte Position – auch bei gesehenen Videos, denn ab 90 % setzt der Server sie auf 0. */
export function startPosition(v: { position: number; watched: boolean }): number {
  return v.position > 0 ? v.position : 0;
}

/** Wartezeit vor dem n-ten Versuch (ab 1): sofort, dann länger, damit eine kurze Störung vorübergeht. */
export const retryDelay = (attempt: number): number => [0, 2000, 5000][Math.min(Math.max(attempt, 1), 3) - 1];

/**
 * Zeitlimit für die Anforderung einer Abspielquelle nach `timeouts` Zeitüberschreitungen in Folge. Es wächst, weil
 * der Server bei Dateien ohne Index (TS, MPG) vor der Antwort die ganze Datei liest: Das darf
 * Minuten dauern, eine tote Verbindung soll aber schon beim ersten Mal nach kurzer Zeit auffallen.
 */
export const playTimeout = (timeouts: number): number => [20_000, 60_000, 180_000, 600_000][Math.min(timeouts, 3)];
