<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { getVideo, listVideos, whenWritesSettled } from '../lib/api';
  import { route, routeToUrl, type RouteState } from '../lib/route';
  import { createGallery, loadScroll, PAGE_SIZE, saveScroll } from '../lib/gallery';
  import { toast } from '../lib/toast';
  import Toolbar from './Toolbar.svelte';
  import VideoCard from './VideoCard.svelte';

  // Der Schlüssel ignoriert `video`, damit das Öffnen eines Videos die Liste nicht verwirft.
  const keyOf = (r: RouteState) => routeToUrl({ ...r, video: null });
  const queryFor = (r: RouteState) => (offset: number, limit = PAGE_SIZE) => {
    const v = r.view;
    return listVideos({
      root: v.kind === 'folder' ? v.root : undefined,
      dir: v.kind === 'folder' ? v.dir : undefined,
      favorite: v.kind === 'favorites',
      recent: v.kind === 'recent',
      q: r.q, tag: r.tag, minRating: r.minRating, sort: r.sort, order: r.order,
      offset, limit,
    });
  };

  const gallery = createGallery(queryFor($route));
  let toolbar = $state<Toolbar>();

  /** Der Bestand hat sich geändert (Scan beendet): geladene Einträge still neu laden. */
  export function libraryChanged() {
    gallery.refresh();
  }

  /** Weitere Vorschauen sind fertig: wartende Karten aktualisieren. */
  export function previewsProgressed() {
    gallery.refreshPending();
  }

  /** Der Player für `id` wurde geschlossen: Bewertung, Favorit, Fortschritt und Tags übernehmen. */
  export async function videoClosed(id: number) {
    await tick(); // der Player speichert beim Abbauen
    await whenWritesSettled();
    toolbar?.reloadTags();
    // In „Zuletzt angesehen“ ändert sich die Reihenfolge, sonst genügt die eine Karte.
    if ($route.view.kind === 'recent') {
      gallery.refresh();
      return;
    }
    try {
      gallery.patch(await getVideo(id));
    } catch { /* Karte bleibt wie sie ist */ }
  }
  let currentKey = keyOf($route);
  let root = $state<HTMLElement>();
  let sentinel = $state<HTMLElement>();
  let scroller: HTMLElement | null = null;
  let restoring = false;
  let raf = 0;

  let currentLoaded = $state(false);
  const g = $derived($gallery);
  const settled = $derived(g.total > 0 || (!g.loading && !g.error && currentLoaded));

  const title = $derived.by(() => {
    const v = $route.view;
    if (v.kind === 'favorites') return 'Favoriten';
    if (v.kind === 'recent') return 'Zuletzt angesehen';
    if (v.kind === 'folder') return [v.root, ...(v.dir ? v.dir.split('/') : [])].join(' / ');
    return $route.q ? `Suche: ${$route.q}` : 'Alle Videos';
  });

  // Lädt die erste Seite und stellt die gespeicherte Position `target` wieder her.
  // `restoring` bleibt gesetzt, damit weder Scroll-Ereignisse noch der Sentinel dazwischenfunken.
  async function start(key: string, target: number) {
    restoring = true;
    currentLoaded = false;
    if (scroller) scroller.scrollTop = 0;
    await gallery.loadMore();
    await tick();
    if (key !== currentKey) return; // ein neuerer Start ist zuständig
    currentLoaded = true;
    // So viele Seiten nachladen, bis die gespeicherte Position erreichbar ist.
    while (scroller && target > 0 && key === currentKey && scroller.scrollHeight - scroller.clientHeight < target) {
      const before = $gallery.items.length;
      await gallery.loadMore();
      await tick();
      if ($gallery.items.length === before) break;
    }
    if (key !== currentKey) return;
    if (scroller && target > 0) scroller.scrollTop = target;
    restoring = false;
    fillViewport();
  }

  $effect(() => {
    const key = keyOf($route);
    if (key === currentKey) return;
    // Ziel zuerst lesen: das Zurücksetzen der Position löst ein Scroll-Ereignis aus.
    const target = loadScroll(key);
    restoring = true;
    cancelAnimationFrame(raf);
    raf = 0;
    currentKey = key;
    gallery.reset(queryFor($route));
    start(key, target);
  });

  onMount(() => {
    scroller = root?.closest('main') ?? null;
    const onscroll = () => {
      if (restoring || raf) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        if (scroller && !restoring) saveScroll(currentKey, scroller.scrollTop);
      });
    };
    scroller?.addEventListener('scroll', onscroll, { passive: true });
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting) && !restoring) gallery.loadMore();
    }, { root: scroller, rootMargin: '600px 0px' });
    if (sentinel) io.observe(sentinel);
    start(currentKey, loadScroll(currentKey));
    return () => {
      scroller?.removeEventListener('scroll', onscroll);
      cancelAnimationFrame(raf);
      io.disconnect();
    };
  });

  // Lädt nach, solange der Sentinel noch in Reichweite ist (z. B. nach einer Seite oder nach dem Wiederherstellen).
  function fillViewport() {
    if (!sentinel || !scroller || restoring || $gallery.error) return;
    const r = sentinel.getBoundingClientRect();
    const s = scroller.getBoundingClientRect();
    if (r.top < s.bottom + 600 && $gallery.items.length < $gallery.total) gallery.loadMore();
  }
  $effect(() => {
    void g.items.length;
    void g.error;
    fillViewport();
  });
</script>

<section bind:this={root}>
  <h2>{title}</h2>
  <Toolbar bind:this={toolbar} total={currentLoaded || g.total ? g.total : null} />
  {#if g.error}
    <p class="msg err" role="alert">
      {g.error} <button type="button" onclick={() => gallery.loadMore()}>Erneut versuchen</button>
    </p>
  {/if}
  <div class="grid">
    {#each g.items as v (v.id)}
      <VideoCard video={v} />
    {/each}
  </div>
  {#if settled && !g.loading && !g.error && g.items.length === 0}
    <p class="msg">Keine Videos gefunden. Passe Suche oder Filter an.</p>
  {/if}
  {#if g.loading}<p class="msg" aria-live="polite">Lädt …</p>{/if}
  <div bind:this={sentinel} class="sentinel"></div>
</section>
{#if $toast}<div class="toast" role="status">{$toast}</div>{/if}

<style>
  h2 { margin: 0 0 14px; font-size: 20px; font-weight: 400; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 22px 18px; }
  .msg { color: var(--text-faint); margin: 24px 0; }
  .err { color: var(--danger); }
  .err button { margin-left: 8px; background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius); padding: 3px 10px; }
  .sentinel { height: 1px; }
  .toast { position: fixed; left: 50%; bottom: 24px; transform: translateX(-50%); z-index: 50;
    background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius);
    padding: 8px 16px; box-shadow: 0 6px 24px rgb(0 0 0 / 0.4); }
</style>
