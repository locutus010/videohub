<script lang="ts">
  import type { FolderNode } from '../lib/api';
  import { route, navigate, routeToUrl, viewChange, type View } from '../lib/route';
  import FolderTree from './FolderTree.svelte';

  let { folders, trash = false, error = '' }: { folders: FolderNode[]; trash?: boolean; error?: string } = $props();

  const entries: { label: string; view: View }[] = [
    { label: 'Alle', view: { kind: 'all' } },
    { label: 'Favoriten', view: { kind: 'favorites' } },
    { label: 'Zuletzt angesehen', view: { kind: 'recent' } },
  ];

  function go(e: MouseEvent, view: View) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    navigate(viewChange($route, view));
  }
</script>

<nav aria-label="Bibliothek">
  <ul class="fixed">
    {#each entries as e (e.label)}
      <li>
        <a href={routeToUrl({ ...$route, ...viewChange($route, e.view) })}
          class:current={$route.view.kind === e.view.kind} onclick={(ev) => go(ev, e.view)}>{e.label}</a>
      </li>
    {/each}
  </ul>
  <hr />
  {#if error}
    <p class="empty err" role="alert">{error}</p>
  {/if}
  {#if folders.length}
    <FolderTree nodes={folders} />
  {:else if !error && trash}
    <p class="empty">Der Papierkorb ist leer.</p>
  {:else if !error}
    <p class="empty">Noch keine Ordner. Lege Videos in einen Unterordner von VH_MEDIA_ROOT.</p>
  {/if}
</nav>

<style>
  nav { padding: 14px 8px; }
  ul.fixed { list-style: none; margin: 0; padding: 0; }
  a { display: block; padding: 5px 10px; border-radius: var(--radius); color: var(--text-dim); text-decoration: none; }
  a:hover { background: var(--surface); }
  a.current { background: var(--surface-hi); color: var(--text); }
  hr { border: 0; border-top: 1px solid var(--line); margin: 12px 8px; }
  .err { color: var(--danger); margin-bottom: 8px; }
  .empty { margin: 0 10px; color: var(--text-faint); font-size: 13px; }
</style>
