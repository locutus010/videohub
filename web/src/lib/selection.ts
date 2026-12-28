import { writable, type Readable } from 'svelte/store';

export type Pickable = { id: number; size: number };

/** Ausgewählte Videos: ID → Dateigröße. */
export type Selection = Readable<ReadonlyMap<number, number>> & {
  toggle: (item: Pickable) => void;
  /** Wählt alles zwischen der zuletzt angeklickten Karte und `item` zusätzlich aus. */
  range: (items: Pickable[], item: Pickable) => void;
  set: (items: Pickable[]) => void;
  clear: () => void;
};

export function createSelection(): Selection {
  const store = writable<ReadonlyMap<number, number>>(new Map());
  let anchor: number | null = null;

  function toggle(item: Pickable) {
    anchor = item.id;
    store.update((old) => {
      const next = new Map(old);
      if (!next.delete(item.id)) next.set(item.id, item.size);
      return next;
    });
  }

  function range(items: Pickable[], item: Pickable) {
    const from = items.findIndex((v) => v.id === anchor);
    const to = items.findIndex((v) => v.id === item.id);
    if (from < 0 || to < 0) return toggle(item);
    anchor = item.id;
    const picked = items.slice(Math.min(from, to), Math.max(from, to) + 1);
    store.update((old) => new Map([...old, ...picked.map((v) => [v.id, v.size] as const)]));
  }

  function set(items: Pickable[]) {
    anchor = null;
    store.set(new Map(items.map((v) => [v.id, v.size])));
  }

  return { subscribe: store.subscribe, toggle, range, set, clear: () => set([]) };
}
