<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getFolders, logout, type FolderNode, type Status } from '../lib/api';
  import { route, navigate } from '../lib/route';
  import Sidebar from './Sidebar.svelte';
  import StatusBadge from './StatusBadge.svelte';

  let { onloggedout }: { onloggedout: () => void } = $props();
  let folders = $state<FolderNode[]>([]);
  let search = $state($route.q);
  let wasScanning = false;
  let timer: ReturnType<typeof setTimeout>;

  let folderError = $state('');
  async function loadFolders() {
    try {
      folders = await getFolders();
      folderError = '';
    } catch (err) {
      // 401 meldet api.ts und führt zur Anmeldung.
      if (!(err instanceof ApiError && err.status === 401)) folderError = 'Ordner konnten nicht geladen werden.';
    }
  }
  onMount(loadFolders);

  // Nach einem Scan ändert sich der Baum.
  function onstatus(s: Status) {
    if (wasScanning && !s.scan.running) loadFolders();
    wasScanning = s.scan.running;
  }

  // Suche ohne Ordner läuft über alle Ordner; mit Ordner bleibt sie darin.
  function onsearch() {
    clearTimeout(timer);
    timer = setTimeout(() => navigate({ q: search.trim(), video: null }, $route.q !== ''), 250);
  }
  $effect(() => { search = $route.q; });

  async function doLogout() {
    try { await logout(); } catch { /* trotzdem zur Anmeldung */ }
    onloggedout();
  }

  const title = $derived.by(() => {
    const v = $route.view;
    if (v.kind === 'favorites') return ['Favoriten'];
    if (v.kind === 'recent') return ['Zuletzt angesehen'];
    if (v.kind === 'folder') return [v.root, ...(v.dir ? v.dir.split('/') : [])];
    return [$route.q ? `Suche: ${$route.q}` : 'Alle Videos'];
  });
</script>

<div class="shell">
  <header>
    <a class="brand" href="/" onclick={(e) => { e.preventDefault(); navigate({ view: { kind: 'all' }, q: '', video: null }); }}>Videohub</a>
    <input class="search" type="search" placeholder="Suchen …" aria-label="Suchen"
      bind:value={search} oninput={onsearch} />
    <div class="status"><StatusBadge {onstatus} /></div>
    <button class="out" onclick={doLogout}>Abmelden</button>
  </header>
  <aside><Sidebar {folders} error={folderError} /></aside>
  <main>
    <h2>{title.join(' / ')}</h2>
    <div class="placeholder">Die Galerie folgt.</div>
  </main>
</div>

<style>
  .shell { height: 100%; display: grid; grid-template: 52px 1fr / 260px 1fr; }
  header { grid-column: 1 / -1; display: flex; align-items: center; gap: 16px; padding: 0 16px;
    border-bottom: 1px solid var(--line); background: var(--bg-side); }
  .brand { font-size: 17px; font-weight: 300; letter-spacing: 0.05em; color: var(--text); text-decoration: none; width: 228px; flex: none; }
  .search { flex: 0 1 380px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
    padding: 6px 11px; color: var(--text); }
  .search:focus { border-color: var(--accent); outline: none; }
  .status { flex: 1; min-width: 0; }
  .out { background: none; border: 0; color: var(--text-faint); padding: 4px 6px; }
  .out:hover { color: var(--text); }
  aside { background: var(--bg-side); border-right: 1px solid var(--line); overflow-y: auto; }
  main { overflow-y: auto; padding: 20px 28px; }
  h2 { margin: 0 0 20px; font-size: 20px; font-weight: 400; }
  .placeholder { color: var(--text-faint); }
  @media (max-width: 760px) {
    .shell { grid-template: 52px auto 1fr / 1fr; }
    .brand { width: auto; }
    .status { display: none; }
    aside { max-height: 30vh; border-right: 0; border-bottom: 1px solid var(--line); }
  }
</style>
