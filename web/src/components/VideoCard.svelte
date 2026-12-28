<script lang="ts">
  import { onDestroy } from 'svelte';
  import { patchVideo, type VideoDTO } from '../lib/api';
  import { navigate } from '../lib/route';
  import { hover } from '../lib/hover';
  import { showToast } from '../lib/toast';
  import { optimisticField } from '../lib/optimistic';
  import { qualityLabel } from '../lib/quality';
  import Stars from './Stars.svelte';
  import FavoriteButton from './FavoriteButton.svelte';

  let { video, selecting = false, selected = false, played = false, onpick }: {
    video: VideoDTO; selecting?: boolean; selected?: boolean;
    /** Zuletzt abgespielt: blauer Rahmen. */
    played?: boolean; onpick?: (e: MouseEvent) => void;
  } = $props();

  // Überschreibbare Ableitungen: Änderungen erscheinen sofort, Fehler setzen zurück.
  let rating = $derived(video.rating);
  let favorite = $derived(video.favorite);
  let hovering = $state(false);
  let clip = $state<HTMLVideoElement>();

  const ready = $derived(video.previewState === 'done');
  const progress = $derived(video.position > 0 && video.duration > 0 ? Math.min(100, (video.position / video.duration) * 100) : 0);
  const quality = $derived(qualityLabel(video.width, video.height));
  const where = $derived([video.root, video.dir].filter(Boolean).join(' / '));

  function fmt(sec: number): string {
    const s = Math.max(0, Math.round(sec));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
    const mm = h ? String(m).padStart(2, '0') : String(m);
    return `${h ? h + ':' : ''}${mm}:${String(r).padStart(2, '0')}`;
  }

  const failed = () => showToast('Änderung konnte nicht gespeichert werden.');
  const setRating = optimisticField(() => rating, (v) => (rating = v), (v) => patchVideo(video.id, { rating: v }), failed);
  const setFavorite = optimisticField(() => favorite, (v) => (favorite = v), (v) => patchVideo(video.id, { favorite: v }), failed);

  function enter() {
    hovering = true;
    if (ready && clip) hover.enter(clip, `/api/videos/${video.id}/hover.mp4`);
  }
  function leave() {
    hovering = false;
    if (clip) hover.leave(clip);
  }
  onDestroy(() => { if (clip) hover.leave(clip); });
  const open = () => navigate({ video: video.id });
</script>

<article class="card" class:hovering class:selected class:played>
  {#if selecting}
    <!-- Liegt über der ganzen Karte: Klicks wählen aus, statt abzuspielen oder zu bewerten. -->
    <button type="button" class="pick" aria-pressed={selected} aria-label={`${video.name} auswählen`} onclick={onpick}
      onmouseenter={enter} onmouseleave={leave} onfocus={enter} onblur={leave}>
      <span class="check" aria-hidden="true">
        {#if selected}<svg viewBox="0 0 24 24" width="16" height="16"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>{/if}
      </span>
    </button>
  {/if}
  <button type="button" class="thumb" inert={selecting} onclick={open} onmouseenter={enter} onmouseleave={leave}
    onfocus={enter} onblur={leave} aria-label={`${video.name} abspielen${played ? ' (zuletzt abgespielt)' : ''}`}>
    {#if ready}
      <img src={`/api/videos/${video.id}/thumb.jpg`} alt="" loading="lazy" decoding="async" width="480" height="270" />
    {:else}
      <span class="ph" class:failed={video.previewState === 'failed'}>
        {video.previewState === 'failed' ? 'Keine Vorschau' : 'Vorschau wird erstellt …'}
      </span>
    {/if}
    {#if ready}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video bind:this={clip} muted loop playsinline preload="none" class:live={hovering}></video>
    {/if}
    <span class="marks">
      {#if video.is4k}<span class="mark">4K</span>{/if}
      {#if video.hdr}<span class="mark">HDR</span>{/if}
    </span>
    {#if quality || video.duration > 0}
      <span class="br">
        {#if quality}<span class="q">{quality}</span>{/if}
        {#if video.duration > 0}<span class="dur">{fmt(video.duration)}</span>{/if}
      </span>
    {/if}
    {#if progress > 0}<span class="bar" style:width={progress + '%'} class:done={video.watched}></span>{/if}
  </button>
  <div class="meta" inert={selecting}>
    <h3 title={video.name}>{video.name}</h3>
    {#if where}<p class="where" title={where}>{where}</p>{/if}
    <div class="row">
      <Stars value={rating} onchange={setRating} />
      <FavoriteButton value={favorite} onchange={setFavorite} />
    </div>
  </div>
</article>

<style>
  .card { position: relative; min-width: 0; }
  .pick { position: absolute; inset: -6px; z-index: 1; padding: 0; background: none; border: 2px solid transparent;
    border-radius: calc(var(--radius) + 4px); user-select: none; }
  .pick:hover { border-color: var(--line); }
  .selected .pick { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 12%, transparent); }
  .check { position: absolute; right: 12px; top: 12px; width: 24px; height: 24px; display: grid; place-items: center;
    border: 2px solid var(--text); border-radius: 50%; background: rgb(12 14 17 / 0.6); }
  .selected .check { background: var(--accent); border-color: var(--accent); }
  .check svg { fill: none; stroke: var(--accent-ink); stroke-width: 3; stroke-linecap: round; stroke-linejoin: round; }
  .thumb { position: relative; display: block; width: 100%; aspect-ratio: 16 / 9; padding: 0; overflow: hidden;
    background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
  .thumb:hover, .thumb:focus-visible { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); }
  /* Außen herum, damit das Bild nicht verdeckt wird; kräftiger als die Farbe für Auswahl und Fokus. */
  .played .thumb { border-color: var(--played); box-shadow: 0 0 0 3px var(--played); }
  .played .thumb:focus-visible { outline-offset: 5px; }
  img, video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  video { opacity: 0; transition: opacity 0.15s; background: #000; }
  video.live { opacity: 1; }
  .ph { position: absolute; inset: 0; display: grid; place-items: center; padding: 8px; text-align: center;
    font-size: 12px; color: var(--text-faint); }
  .ph.failed { color: var(--warn); }
  .marks { position: absolute; left: 6px; top: 6px; display: flex; gap: 4px; }
  .mark, .dur, .q { font-size: 11px; font-weight: 600; line-height: 1; padding: 3px 5px; border-radius: 3px;
    background: rgb(12 14 17 / 0.78); color: var(--text); font-variant-numeric: tabular-nums; }
  .mark { color: var(--accent); }
  .br { position: absolute; right: 6px; bottom: 8px; display: flex; gap: 4px; }
  .dur, .q { font-weight: 500; }
  .q { color: var(--text-dim); }
  .bar { position: absolute; left: 0; bottom: 0; height: 3px; background: var(--accent); }
  .bar.done { background: var(--text-faint); }
  .meta { padding: 8px 2px 0; }
  h3 { margin: 0; font-size: 13px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .where { margin: 0; font-size: 12px; color: var(--text-faint); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .row { display: flex; align-items: center; justify-content: space-between; margin-top: 2px; }
</style>
