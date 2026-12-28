<script lang="ts">
  import { onMount } from 'svelte';

  let { title, text, confirm, onconfirm, oncancel }: {
    title: string; text: string; confirm: string; onconfirm: () => void; oncancel: () => void;
  } = $props();
  let dialog = $state<HTMLDialogElement>();

  // showModal sperrt den Rest der Seite, hält den Fokus im Dialog und liefert Esc als „cancel“.
  onMount(() => dialog?.showModal());
</script>

<dialog bind:this={dialog} aria-labelledby="confirm-title" aria-describedby="confirm-text"
  oncancel={(e) => { e.preventDefault(); oncancel(); }}>
  <h2 id="confirm-title">{title}</h2>
  <p id="confirm-text">{text}</p>
  <div class="row">
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" autofocus onclick={oncancel}>Abbrechen</button>
    <button type="button" class="danger" onclick={onconfirm}>{confirm}</button>
  </div>
</dialog>

<style>
  dialog { width: min(420px, calc(100vw - 32px)); padding: 20px; background: var(--surface); color: var(--text);
    border: 1px solid var(--line); border-radius: var(--radius); box-shadow: 0 12px 48px rgb(0 0 0 / 0.5); }
  dialog::backdrop { background: rgb(0 0 0 / 0.6); }
  h2 { margin: 0 0 8px; font-size: 17px; font-weight: 500; }
  p { margin: 0 0 20px; color: var(--text-dim); }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
  button { background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius); padding: 7px 14px; }
  .danger { background: var(--danger); border-color: var(--danger); color: var(--accent-ink); font-weight: 600; }
</style>
