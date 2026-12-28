<script lang="ts">
  import { onMount, tick } from 'svelte';
  import {
    ApiError, deleteForever, getVideo, listVideoIds, listVideos, moveToTrash, restoreFromTrash, whenWritesSettled,
    type TrashResult, type VideoDTO, type VideoQuery,
  } from '../lib/api';
  import { route, routeToUrl, type RouteState } from '../lib/route';
  import { createGallery, loadScroll, PAGE_SIZE, saveScroll } from '../lib/gallery';
  import { createSelection } from '../lib/selection';
  import { countVideos, formatSize } from '../lib/format';
  import { forgetPlayed, lastPlayed } from '../lib/lastPlayed';
  import { showToast, toast } from '../lib/toast';
  import Toolbar from './Toolbar.svelte';
  import VideoCard from './VideoCard.svelte';
  import SelectionBar from './SelectionBar.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';

  /** `onchanged`: Videos wurden verschoben oder gelöscht, die Ordnerzahlen stimmen nicht mehr. */
  let { onchanged }: { onchanged: () => void } = $props();

  // Der Schlüssel ignoriert `video`, damit das Öffnen eines Videos die Liste nicht verwirft.
  const keyOf = (r: RouteState) => routeToUrl({ ...r, video: null });
  const filterFor = (r: RouteState): VideoQuery => {
    const v = r.view;
    return {
      root: v.kind === 'folder' ? v.root : undefined,
      dir: v.kind === 'folder' ? v.dir : undefined,
      favorite: v.kind === 'favorites',
      recent: v.kind === 'recent',
      q: r.q, tag: r.tag, minRating: r.minRating, sort: r.sort, order: r.order,
      trash: r.trash,
    };
  };
  const queryFor = (r: RouteState) => (offset: number, limit = PAGE_SIZE) => listVideos({ ...filterFor(r), offset, limit });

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
    if ($route.trash && v.kind === 'all' && !$route.q) return 'Papierkorb';
    return $route.trash ? `Papierkorb: ${viewTitle}` : viewTitle;
  });
  const viewTitle = $derived.by(() => {
    const v = $route.view;
    if (v.kind === 'favorites') return 'Favoriten';
    if (v.kind === 'recent') return 'Zuletzt angesehen';
    if (v.kind === 'folder') return [v.root, ...(v.dir ? v.dir.split('/') : [])].join(' / ');
    return $route.q ? `Suche: ${$route.q}` : 'Alle Videos';
  });

  const selection = createSelection();
  let selecting = $state(false);
  let busy = $state(false);
  let confirming = $state(false);
  let problems = $state<{ title: string; lines: string[] } | null>(null);
  const bytes = $derived([...$selection.values()].reduce((a, b) => a + b, 0));

  function stopSelecting() {
    selecting = false;
    selection.clear();
  }

  function pick(e: MouseEvent, v: VideoDTO) {
    if (busy) return;
    if (e.shiftKey) selection.range(g.items, v);
    else selection.toggle(v);
  }

  async function selectAll() {
    const key = currentKey;
    busy = true;
    try {
      const all = await listVideoIds(filterFor($route));
      if (key === currentKey && selecting) selection.set(all);
    } catch {
      showToast('Auswahl konnte nicht geladen werden.');
    } finally {
      busy = false;
    }
  }

  /** Führt einen Papierkorb-Vorgang für die Auswahl aus; `done` und `failed` ergänzen „3 Videos …“. */
  async function apply(op: (ids: number[]) => Promise<TrashResult>, done: string, failed: string) {
    const ids = [...$selection.keys()];
    if (busy || ids.length === 0) return;
    busy = true;
    problems = null;
    try {
      const r = await op(ids);
      gallery.remove(r.done);
      if (op === deleteForever) forgetPlayed(r.done);
      selection.clear();
      if (r.done.length) showToast(`${countVideos(r.done.length)} ${done}.`);
      if (r.failed.length) {
        const lines = r.failed.slice(0, 5).map((f) => `${f.name || `Video ${f.id}`}: ${f.error}`);
        if (r.failed.length > 5) lines.push(`… und ${r.failed.length - 5} weitere`);
        problems = { title: `${countVideos(r.failed.length)} nicht ${failed}:`, lines };
      }
    } catch (err) {
      problems = { title: 'Der Vorgang ist fehlgeschlagen:', lines: [err instanceof ApiError ? err.message : 'Server nicht erreichbar'] };
    } finally {
      busy = false;
      // Auch nach einem Abbruch kann ein Teil schon erledigt sein.
      gallery.refresh();
      toolbar?.reloadTags();
      onchanged();
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape' || e.defaultPrevented || !selecting || busy || confirming || $route.video !== null) return;
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement) return;
    stopSelecting();
  }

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
    // Nie auf Videos wirken, die nicht mehr zu sehen sind.
    selection.clear();
    confirming = false;
    problems = null;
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

<svelte:window {onkeydown} />

<section bind:this={root} class:selecting>
  <h2>{title}</h2>
  <Toolbar bind:this={toolbar} total={currentLoaded || g.total ? g.total : null} {selecting}
    onselect={() => (selecting ? stopSelecting() : (selecting = true))} />
  {#if g.error}
    <p class="msg err" role="alert">
      {g.error} <button type="button" onclick={() => gallery.loadMore()}>Erneut versuchen</button>
    </p>
  {/if}
  {#if problems}
    <div class="problems" role="alert">
      <p>{problems.title}</p>
      <ul>{#each problems.lines as line, i (i)}<li>{line}</li>{/each}</ul>
      <button type="button" onclick={() => (problems = null)}>Ausblenden</button>
    </div>
  {/if}
  <div class="grid">
    {#each g.items as v (v.id)}
      <VideoCard video={v} {selecting} selected={$selection.has(v.id)}
        played={$lastPlayed === v.id} onpick={(e) => pick(e, v)} />
    {/each}
  </div>
  {#if settled && !g.loading && !g.error && g.items.length === 0}
    <p class="msg">{$route.trash ? 'Hier liegt nichts im Papierkorb.' : 'Keine Videos gefunden. Passe Suche oder Filter an.'}</p>
  {/if}
  {#if g.loading}<p class="msg" aria-live="polite">Lädt …</p>{/if}
  <div bind:this={sentinel} class="sentinel"></div>
</section>
{#if selecting}
  <SelectionBar count={$selection.size} {bytes} total={g.total} trash={$route.trash} {busy}
    onall={selectAll} onnone={() => selection.clear()} onclose={stopSelecting}
    ontrash={() => apply(moveToTrash, 'in den Papierkorb verschoben', 'verschoben')}
    onrestore={() => apply(restoreFromTrash, 'wiederhergestellt', 'wiederhergestellt')}
    ondelete={() => (confirming = true)} />
{/if}
{#if confirming}
  <ConfirmDialog title={`${countVideos($selection.size)} endgültig löschen?`} confirm="Endgültig löschen"
    text={($selection.size === 1 ? `Die Datei (${formatSize(bytes)}) wird` : `Die Dateien (zusammen ${formatSize(bytes)}) werden`)
      + ' samt Bewertung, Tags und Vorschau gelöscht. Das lässt sich nicht rückgängig machen.'}
    oncancel={() => (confirming = false)}
    onconfirm={() => { confirming = false; apply(deleteForever, 'endgültig gelöscht', 'gelöscht'); }} />
{/if}
{#if $toast}<div class="toast" class:raised={selecting} role="status">{$toast}</div>{/if}

<style>
  h2 { margin: 0; padding: 20px 0 4px; font-size: 20px; font-weight: 400; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 22px 18px; }
  .msg { color: var(--text-faint); margin: 24px 0; }
  .err { color: var(--danger); }
  .err button { margin-left: 8px; background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius); padding: 3px 10px; }
  .sentinel { height: 1px; }
  .selecting { padding-bottom: 90px; } /* Platz für die Auswahlleiste */
  .problems { margin: 0 0 20px; padding: 12px 14px; border-radius: var(--radius); background: var(--surface);
    border: 1px solid color-mix(in srgb, var(--danger) 45%, var(--line)); }
  .problems p { margin: 0; color: var(--danger); }
  .problems ul { margin: 6px 0 10px; padding-left: 18px; color: var(--text-dim); overflow-wrap: anywhere; }
  .problems button { background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius); padding: 3px 10px; }
  .toast.raised { bottom: 84px; }
  @media (max-width: 760px) { /* die Leiste bricht hier um */
    .selecting { padding-bottom: 170px; }
    .toast.raised { bottom: 170px; }
  }
  .toast { position: fixed; left: 50%; bottom: 24px; transform: translateX(-50%); z-index: 50;
    background: var(--surface-hi); border: 1px solid var(--line); border-radius: var(--radius);
    padding: 8px 16px; box-shadow: 0 6px 24px rgb(0 0 0 / 0.4); }
</style>
