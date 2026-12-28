import { get, writable, type Readable } from 'svelte/store';

const KEY = 'vh.lastPlayed';

function load(): number | null {
  try {
    const n = Number(localStorage.getItem(KEY));
    return Number.isInteger(n) && n > 0 ? n : null;
  } catch { return null; }
}

const store = writable<number | null>(load());

/** Das zuletzt abgespielte Video dieses Browsers; die Übersicht hebt es hervor. */
export const lastPlayed: Readable<number | null> = { subscribe: store.subscribe };

export function markPlayed(id: number): void {
  store.set(id);
  try { localStorage.setItem(KEY, String(id)); } catch { /* voll oder gesperrt */ }
}

/** Nach endgültigem Löschen: die Datenbank kann die ID an ein neues Video vergeben. */
export function forgetPlayed(ids: number[]): void {
  const id = get(store);
  if (id === null || !ids.includes(id)) return;
  store.set(null);
  try { localStorage.removeItem(KEY); } catch { /* gesperrt */ }
}
