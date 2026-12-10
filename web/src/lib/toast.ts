import { writable } from 'svelte/store';

const store = writable('');
export const toast = { subscribe: store.subscribe };
let timer: ReturnType<typeof setTimeout>;

/** Zeigt kurz einen Hinweis. */
export function showToast(message: string, ms = 3500): void {
  clearTimeout(timer);
  store.set(message);
  timer = setTimeout(() => store.set(''), ms);
}
