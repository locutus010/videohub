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
