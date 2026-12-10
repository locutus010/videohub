<script lang="ts">
  import { patchVideo, type VideoDTO } from '../lib/api';
  import { navigate } from '../lib/route';
  import { hover } from '../lib/hover';
  import { showToast } from '../lib/toast';
  import Stars from './Stars.svelte';
  import FavoriteButton from './FavoriteButton.svelte';

  let { video }: { video: VideoDTO } = $props();

  // Überschreibbare Ableitungen: Änderungen erscheinen sofort, Fehler setzen zurück.
  let rating = $derived(video.rating);
  let favorite = $derived(video.favorite);
  let hovering = $state(false);
  let clip = $state<HTMLVideoElement>();

  const ready = $derived(video.previewState === 'done');
  const progress = $derived(video.position > 0 && video.duration > 0 ? Math.min(100, (video.position / video.duration) * 100) : 0);
  const where = $derived([video.root, video.dir].filter(Boolean).join(' / '));

  function fmt(sec: number): string {
    const s = Math.max(0, Math.round(sec));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
    const mm = h ? String(m).padStart(2, '0') : String(m);
    return `${h ? h + ':' : ''}${mm}:${String(r).padStart(2, '0')}`;
  }

  async function update(patch: { rating?: number; favorite?: boolean }, undo: () => void) {
    try {
      await patchVideo(video.id, patch);
    } catch {
      undo();
      showToast('Änderung konnte nicht gespeichert werden.');
    }
  }
  function setRating(n: number) {
    const old = rating;
    rating = n;
    update({ rating: n }, () => (rating = old));
  }
  function setFavorite(v: boolean) {
    const old = favorite;
    favorite = v;
    update({ favorite: v }, () => (favorite = old));
  }

  function enter() {
    hovering = true;
    if (ready && clip) hover.enter(clip, `/api/videos/${video.id}/hover.mp4`);
  }
  function leave() {
    hovering = false;
    if (clip) hover.leave(clip);
  }
  const open = () => navigate({ video: video.id });
</script>

<article class="card" class:hovering>
  <button type="button" class="thumb" onclick={open} onmouseenter={enter} onmouseleave={leave}
    onfocus={enter} onblur={leave} aria-label={`${video.name} abspielen`}>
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
    {#if video.duration > 0}<span class="dur">{fmt(video.duration)}</span>{/if}
    {#if progress > 0}<span class="bar" style:width={progress + '%'} class:done={video.watched}></span>{/if}
  </button>
  <div class="meta">
    <h3 title={video.name}>{video.name}</h3>
    {#if where}<p class="where" title={where}>{where}</p>{/if}
    <div class="row">
      <Stars value={rating} onchange={setRating} />
      <FavoriteButton value={favorite} onchange={setFavorite} />
    </div>
  </div>
</article>

<style>
  .card { min-width: 0; }
  .thumb { position: relative; display: block; width: 100%; aspect-ratio: 16 / 9; padding: 0; overflow: hidden;
    background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
  .thumb:hover, .thumb:focus-visible { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); }
  img, video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  video { opacity: 0; transition: opacity 0.15s; background: #000; }
  video.live { opacity: 1; }
  .ph { position: absolute; inset: 0; display: grid; place-items: center; padding: 8px; text-align: center;
    font-size: 12px; color: var(--text-faint); }
  .ph.failed { color: var(--warn); }
  .marks { position: absolute; left: 6px; top: 6px; display: flex; gap: 4px; }
  .mark, .dur { font-size: 11px; font-weight: 600; line-height: 1; padding: 3px 5px; border-radius: 3px;
    background: rgb(12 14 17 / 0.78); color: var(--text); font-variant-numeric: tabular-nums; }
  .mark { color: var(--accent); }
  .dur { position: absolute; right: 6px; bottom: 8px; font-weight: 500; }
  .bar { position: absolute; left: 0; bottom: 0; height: 3px; background: var(--accent); }
  .bar.done { background: var(--text-faint); }
  .meta { padding: 8px 2px 0; }
  h3 { margin: 0; font-size: 13px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .where { margin: 0; font-size: 12px; color: var(--text-faint); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .row { display: flex; align-items: center; justify-content: space-between; margin-top: 2px; }
</style>
