<script lang="ts">
  import { onMount } from 'svelte';
  import { getTags, triggerScan, type TagCount } from '../lib/api';
  import { route, navigate, type Sort } from '../lib/route';
  import { showToast } from '../lib/toast';

  let { total, selecting, onselect }: { total: number | null; selecting: boolean; onselect: () => void } = $props();
  let search = $state('');
  let tags = $state<TagCount[]>([]);
  let timer: ReturnType<typeof setTimeout>;

  const sorts: { value: Sort; label: string }[] = [
    { value: 'name', label: 'Name' },
    { value: 'date', label: 'Datum' },
    { value: 'duration', label: 'Dauer' },
    { value: 'rating', label: 'Bewertung' },
    { value: 'watched', label: 'Zuletzt gesehen' },
  ];

  /** Lädt die Tag-Liste neu (z. B. nach einer Änderung im Player). */
  export function reloadTags() {
    const mine = trash;
    getTags(mine).then((t) => { if (mine === trash) tags = t; }).catch(() => { /* Filter bleibt wie er ist */ });
  }

  onMount(() => () => clearTimeout(timer));

  const trash = $derived($route.trash);
  $effect(() => {
    void trash; // Bibliothek und Papierkorb haben eigene Tag-Listen
    reloadTags();
  });
  const show = (inTrash: boolean) => { if (inTrash !== trash) navigate({ trash: inTrash, video: null }); };

  $effect(() => { search = $route.q; });

  function onsearch() {
    clearTimeout(timer);
    // Der erste Buchstabe erzeugt einen Verlaufseintrag, weitere ersetzen ihn.
    timer = setTimeout(() => navigate({ q: search.trim(), video: null }, $route.q !== ''), 250);
  }

  async function rescan() {
    try {
      await triggerScan();
      showToast('Einlesen gestartet.');
    } catch {
      showToast('Einlesen konnte nicht gestartet werden.');
    }
  }
</script>

<div class="bar" role="search">
  <div class="switch" role="group" aria-label="Bereich">
    <button type="button" aria-pressed={!trash} onclick={() => show(false)}>Bibliothek</button>
    <button type="button" aria-pressed={trash} onclick={() => show(true)}>Papierkorb</button>
  </div>
  <input class="search" type="search" placeholder={$route.view.kind === 'folder' ? 'In diesem Ordner suchen …' : 'Alle Ordner durchsuchen …'} aria-label="Suchen"
    bind:value={search} oninput={onsearch} />
  <select aria-label="Tag" value={$route.tag} onchange={(e) => navigate({ tag: e.currentTarget.value, video: null })}>
    <option value="">Alle Tags</option>
    {#each tags as t (t.name)}<option value={t.name}>{t.name} ({t.count})</option>{/each}
    {#if $route.tag && !tags.some((t) => t.name === $route.tag)}<option value={$route.tag}>{$route.tag}</option>{/if}
  </select>
  <select aria-label="Mindestbewertung" value={String($route.minRating)}
    onchange={(e) => navigate({ minRating: Number(e.currentTarget.value), video: null })}>
    <option value="0">Jede Bewertung</option>
    {#each [1, 2, 3, 4, 5] as n (n)}<option value={String(n)}>ab {n} {n === 1 ? 'Stern' : 'Sternen'}</option>{/each}
  </select>
  <select aria-label="Sortierung" value={$route.sort}
    onchange={(e) => navigate({ sort: e.currentTarget.value as Sort, video: null })}>
    {#each sorts as s (s.value)}<option value={s.value}>{s.label}</option>{/each}
  </select>
  <button type="button" class="dir" aria-label={$route.order === 'asc' ? 'Aufsteigend' : 'Absteigend'}
    title={$route.order === 'asc' ? 'Aufsteigend' : 'Absteigend'}
    onclick={() => navigate({ order: $route.order === 'asc' ? 'desc' : 'asc', video: null })}>
    {$route.order === 'asc' ? '↑' : '↓'}
  </button>
  <button type="button" class="select" aria-pressed={selecting} onclick={onselect}>Auswählen</button>
  <button type="button" class="scan" onclick={rescan}>Neu einlesen</button>
  {#if total !== null}<span class="count">{total} {total === 1 ? 'Video' : 'Videos'}</span>{/if}
</div>

<style>
  /* Bleibt beim Scrollen oben stehen; reicht bis an die Ränder, damit Karten sauber darunter verschwinden. */
  .bar { position: sticky; top: 0; z-index: 5; display: flex; flex-wrap: wrap; align-items: center; gap: 8px;
    margin: 0 calc(-1 * var(--pad)) 10px; padding: 10px var(--pad); background: var(--bg); }
  .search { flex: 1 1 220px; max-width: 360px; }
  input, select, button { background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
    padding: 6px 10px; color: var(--text); }
  input:focus, select:focus { border-color: var(--accent); outline: none; }
  button:hover, select:hover { background: var(--surface-hi); }
  .switch { display: flex; }
  .switch button { color: var(--text-dim); }
  .switch button:first-child { border-radius: var(--radius) 0 0 var(--radius); }
  .switch button:last-child { border-radius: 0 var(--radius) var(--radius) 0; border-left: 0; }
  button[aria-pressed='true'] { background: var(--surface-hi); color: var(--text); }
  .select[aria-pressed='true'] { border-color: var(--accent); }
  .dir { padding: 6px 10px; }
  .scan { color: var(--text-dim); }
  .count { margin-left: auto; color: var(--text-faint); font-size: 13px; }
  @media (max-width: 760px) { /* eine wischbare Zeile, sonst bliebe kaum Platz für die Videos */
    .bar { flex-wrap: nowrap; overflow-x: auto; scrollbar-width: none; }
    .bar > * { flex: none; }
    .search { width: 200px; }
  }
</style>
