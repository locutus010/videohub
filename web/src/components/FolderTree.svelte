<script lang="ts">
  import type { FolderNode } from '../lib/api';
  import { route, navigate, routeToUrl } from '../lib/route';
  import FolderTree from './FolderTree.svelte';

  let { nodes, depth = 0 }: { nodes: FolderNode[]; depth?: number } = $props();
  let open = $state<Record<string, boolean>>({});

  const key = (n: FolderNode) => n.root + '\0' + n.dir;
  const isCurrent = (n: FolderNode) =>
    $route.view.kind === 'folder' && $route.view.root === n.root && $route.view.dir === n.dir;
  // Ein Ordner ist offen, wenn er per Klick geöffnet wurde oder die Ansicht darin liegt.
  const inside = (n: FolderNode) =>
    $route.view.kind === 'folder' && $route.view.root === n.root &&
    ($route.view.dir === n.dir || $route.view.dir.startsWith(n.dir ? n.dir + '/' : ''));
  const isOpen = (n: FolderNode) => open[key(n)] ?? inside(n);

  function go(e: MouseEvent, n: FolderNode) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    navigate({ view: { kind: 'folder', root: n.root, dir: n.dir }, q: '', video: null });
  }
  const href = (n: FolderNode) =>
    routeToUrl({ ...$route, view: { kind: 'folder', root: n.root, dir: n.dir }, q: '', video: null });
</script>

<ul role={depth === 0 ? 'tree' : 'group'}>
  {#each nodes as n (key(n))}
    <li role="treeitem" aria-selected={isCurrent(n)} aria-expanded={n.children.length ? isOpen(n) : undefined}>
      <div class="row" class:current={isCurrent(n)} style:padding-left="{8 + depth * 14}px">
        {#if n.children.length}
          <button class="twist" aria-label={isOpen(n) ? 'Zuklappen' : 'Aufklappen'}
            onclick={() => (open[key(n)] = !isOpen(n))}>
            <svg viewBox="0 0 8 8" width="8" height="8" class:turned={isOpen(n)}><path d="M2 1l4 3-4 3z" fill="currentColor" /></svg>
          </button>
        {:else}
          <span class="twist"></span>
        {/if}
        <a href={href(n)} onclick={(e) => go(e, n)}>
          <span class="name">{n.name}</span>
          {#if n.count > 0}<span class="count">{n.count}</span>{/if}
        </a>
      </div>
      {#if n.children.length && isOpen(n)}
        <FolderTree nodes={n.children} depth={depth + 1} />
      {/if}
    </li>
  {/each}
</ul>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  .row { display: flex; align-items: center; border-radius: var(--radius); }
  .row:hover { background: var(--surface); }
  .row.current { background: var(--surface-hi); }
  .row.current .name { color: var(--text); }
  .twist { flex: none; width: 20px; height: 26px; display: grid; place-items: center; background: none; border: 0; padding: 0; color: var(--text-faint); }
  svg { transition: transform 0.12s; }
  svg.turned { transform: rotate(90deg); }
  a { flex: 1; min-width: 0; display: flex; justify-content: space-between; gap: 8px; align-items: baseline;
    padding: 4px 8px 4px 2px; color: var(--text-dim); text-decoration: none; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .count { font-size: 12px; color: var(--text-faint); font-variant-numeric: tabular-nums; }
</style>
