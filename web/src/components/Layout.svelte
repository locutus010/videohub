<script lang="ts">
  import { ApiError, getFolders, logout, type FolderNode, type Status } from '../lib/api';
  import { route, navigate, viewChange } from '../lib/route';
  import { markPlayed } from '../lib/lastPlayed';
  import { statusChanges } from '../lib/status';
  import Sidebar from './Sidebar.svelte';
  import Gallery from './Gallery.svelte';
  import StatusBadge from './StatusBadge.svelte';
  import PlayerOverlay from './PlayerOverlay.svelte';

  let { onloggedout }: { onloggedout: () => void } = $props();
  let folders = $state<FolderNode[]>([]);
  let lastStatus: Status | null = null;
  let gallery = $state<Gallery>();

  let folderError = $state('');
  let folderSeq = 0;
  async function loadFolders() {
    const seq = ++folderSeq;
    try {
      const loaded = await getFolders(trash);
      if (seq !== folderSeq) return; // inzwischen umgeschaltet
      folders = loaded;
      folderError = '';
    } catch (err) {
      // 401 meldet api.ts und führt zur Anmeldung.
      if (!(err instanceof ApiError && err.status === 401)) folderError = 'Ordner konnten nicht geladen werden.';
    }
  }
  const trash = $derived($route.trash);
  $effect(() => {
    void trash; // der Baum zählt entweder die Bibliothek oder den Papierkorb
    loadFolders();
  });

  // Nach einem Scan ändern sich Baum und Liste; fertige Vorschauen ersetzen Platzhalter.
  function onstatus(s: Status) {
    const changed = statusChanges(lastStatus, s);
    lastStatus = s;
    if (changed.library) {
      loadFolders();
      gallery?.libraryChanged();
    } else if (changed.previews) {
      gallery?.previewsProgressed();
    }
  }

  // Wurde das Video aus der Galerie geöffnet, führt Schließen per Verlauf zurück (wie „Zurück“);
  // bei direkt aufgerufener Adresse wird der Eintrag ersetzt, statt die Seite zu verlassen.
  let openedInApp = false;
  let lastVideo: number | null = $route.video;
  $effect(() => {
    const v = $route.video;
    if (v !== null && lastVideo === null) openedInApp = true;
    if (v === null) openedInApp = false;
    else markPlayed(v); // Öffnen heißt abspielen
    if (lastVideo !== null && v !== lastVideo) gallery?.videoClosed(lastVideo);
    lastVideo = v;
  });
  function closeVideo() {
    if (openedInApp) history.back();
    else navigate({ video: null }, true);
  }

  async function doLogout() {
    try { await logout(); } catch { /* trotzdem zur Anmeldung */ }
    onloggedout();
  }

</script>

<div class="shell">
  <header>
    <a class="brand" href="/" onclick={(e) => { e.preventDefault(); navigate({ ...viewChange($route, { kind: 'all' }), trash: false }); }}>Videohub</a>
    <div class="status"><StatusBadge {onstatus} /></div>
    <button class="out" onclick={doLogout}>Abmelden</button>
  </header>
  <aside><Sidebar {folders} {trash} error={folderError} /></aside>
  <main>
    <Gallery bind:this={gallery} onchanged={loadFolders} />
  </main>
</div>
{#if $route.video !== null}
  {#key $route.video}
    <PlayerOverlay id={$route.video} onclose={closeVideo} />
  {/key}
{/if}

<style>
  .shell { height: 100%; display: grid; grid-template: 52px 1fr / 260px 1fr; }
  header { grid-column: 1 / -1; display: flex; align-items: center; gap: 16px; padding: 0 16px;
    border-bottom: 1px solid var(--line); background: var(--bg-side); }
  .brand { font-size: 17px; font-weight: 300; letter-spacing: 0.05em; color: var(--text); text-decoration: none; width: 228px; flex: none; }
  .status { flex: 1; min-width: 0; }
  .out { background: none; border: 0; color: var(--text-faint); padding: 4px 6px; }
  .out:hover { color: var(--text); }
  aside { background: var(--bg-side); border-right: 1px solid var(--line); overflow-y: auto; }
  /* Oben kein Innenabstand: dort haftet die Werkzeugleiste der Galerie. `scroll-padding` hält
     per Tastatur angesprungene Karten unter ihr sichtbar. */
  main { --pad: 28px; overflow-y: auto; padding: 0 var(--pad) 20px; scroll-padding-top: 110px; }
  @media (max-width: 760px) {
    .shell { grid-template: 52px auto 1fr / 1fr; }
    .brand { width: auto; }
    .status { display: none; }
    aside { max-height: 30vh; border-right: 0; border-bottom: 1px solid var(--line); }
  }
</style>
