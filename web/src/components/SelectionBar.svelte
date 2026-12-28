<script lang="ts">
  import { countVideos, formatSize } from '../lib/format';

  let { count, bytes, total, trash, busy, onall, onnone, ontrash, onrestore, ondelete, onclose }: {
    count: number; bytes: number; total: number; trash: boolean; busy: boolean;
    onall: () => void; onnone: () => void; ontrash: () => void; onrestore: () => void; ondelete: () => void; onclose: () => void;
  } = $props();
  const idle = $derived(count > 0 && !busy);
</script>

<div class="bar" role="toolbar" aria-label="Auswahl">
  <span class="count" aria-live="polite">
    {count === 0 ? 'Nichts ausgewählt' : `${countVideos(count)} ausgewählt, ${formatSize(bytes)}`}
  </span>
  <button type="button" onclick={onall} disabled={busy || total === 0 || count >= total}>Alle</button>
  <button type="button" onclick={onnone} disabled={!idle}>Keine</button>
  {#if trash}
    <button type="button" class="main" onclick={onrestore} disabled={!idle}>Wiederherstellen</button>
    <button type="button" class="danger" onclick={ondelete} disabled={!idle}>Endgültig löschen …</button>
  {:else}
    <button type="button" class="main" onclick={ontrash} disabled={!idle}>In den Papierkorb</button>
  {/if}
  <button type="button" onclick={onclose} disabled={busy}>Fertig</button>
</div>

<style>
  .bar { position: fixed; left: 50%; bottom: 20px; transform: translateX(-50%); z-index: 20;
    display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 8px;
    width: max-content; max-width: calc(100vw - 24px); padding: 10px 12px; background: var(--surface-hi);
    border: 1px solid var(--line); border-radius: var(--radius); box-shadow: 0 6px 24px rgb(0 0 0 / 0.4); }
  .count { margin: 0 8px 0 4px; font-variant-numeric: tabular-nums; }
  button { background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); padding: 6px 12px; color: var(--text); }
  button:hover:enabled { border-color: var(--text-faint); }
  button:disabled { opacity: 0.45; cursor: default; }
  .main { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .danger { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 45%, var(--line)); }
</style>
