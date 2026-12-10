<script lang="ts">
  import { onMount } from 'svelte';
  import { getTags } from '../lib/api';

  let { value, onchange }: { value: string[]; onchange: (tags: string[]) => void } = $props();
  let draft = $state('');
  let known = $state<string[]>([]);
  const listId = `tag-suggestions-${Math.random().toString(36).slice(2)}`;

  onMount(async () => {
    try {
      known = (await getTags()).map((t) => t.name);
    } catch { /* ohne Vorschläge weiter */ }
  });

  const has = (t: string) => value.some((v) => v.toLowerCase() === t.toLowerCase());
  const suggestions = $derived(known.filter((t) => !has(t)));

  function add() {
    const t = draft.trim();
    draft = '';
    if (!t || has(t)) return;
    // Schreibweise eines vorhandenen Tags übernehmen.
    const existing = known.find((k) => k.toLowerCase() === t.toLowerCase());
    onchange([...value, existing ?? t]);
  }
  const remove = (t: string) => onchange(value.filter((v) => v !== t));
</script>

<div class="tags">
  {#each value as t (t)}
    <span class="tag">{t}<button type="button" aria-label={`Tag „${t}“ entfernen`} onclick={() => remove(t)}>×</button></span>
  {/each}
  <input type="text" bind:value={draft} list={listId} placeholder="Tag hinzufügen" aria-label="Tag hinzufügen"
    enterkeyhint="done" autocomplete="off"
    onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }} />
  <datalist id={listId}>
    {#each suggestions as s (s)}<option value={s}></option>{/each}
  </datalist>
</div>

<style>
  .tags { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .tag { display: inline-flex; align-items: center; gap: 2px; padding: 2px 4px 2px 9px; border-radius: 999px;
    background: var(--surface-hi); border: 1px solid var(--line); font-size: 12px; }
  .tag button { background: none; border: 0; padding: 0 5px; line-height: 1.2; font-size: 14px; color: var(--text-faint); border-radius: 999px; }
  .tag button:hover { color: var(--text); }
  input { flex: 1 1 140px; min-width: 120px; max-width: 220px; background: transparent; border: 1px dashed var(--line);
    border-radius: 999px; padding: 2px 10px; font-size: 12px; color: var(--text); }
  input:focus { outline: none; border-style: solid; border-color: var(--accent); }
  input::placeholder { color: var(--text-faint); }
</style>
