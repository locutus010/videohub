<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import {
    getVideo, patchVideo, play, putTags, saveProgress, stopPlay,
    type PlayResponse, type VideoDTO,
  } from '../lib/api';
  import { detectCaps } from '../lib/caps';
  import { createProgressSaver } from '../lib/progress';
  import { optimisticField } from '../lib/optimistic';
  import { createRecovery, playTimeout, resumePosition, retryDelay, startPosition } from '../lib/recovery';
  import { createStallDetector } from '../lib/stall';
  import { showToast } from '../lib/toast';
  import Stars from './Stars.svelte';
  import FavoriteButton from './FavoriteButton.svelte';
  import TagEditor from './TagEditor.svelte';

  type Force = 'original' | 'sdr';
  // <hlsjs-video> verhält sich wie ein <video> und hat zusätzlich `source`.
  type MediaEl = HTMLElementTagNameMap['hlsjs-video'];

  let { id, onclose }: { id: number; onclose: () => void } = $props();

  let video = $state<VideoDTO | null>(null);
  let resp = $state<PlayResponse | null>(null);
  let force = $state<Force | undefined>(undefined);
  let loadError = $state('');
  let switching = $state(false);
  // Seitenleiste mit Bewertung, Tags und Details; der Zustand bleibt über Videos hinweg erhalten.
  const PANEL_KEY = 'vh.playerPanel';
  let panelOpen = $state(localStorage.getItem(PANEL_KEY) === '1');
  function togglePanel() {
    panelOpen = !panelOpen;
    localStorage.setItem(PANEL_KEY, panelOpen ? '1' : '0');
  }
  let media = $state<MediaEl>();
  let skin = $state<HTMLElement>();
  let dialog = $state<HTMLElement>();

  let rating = $state(0);
  let favorite = $state(false);
  let tags = $state<string[]>([]);

  let session = '';
  let closed = false;
  let loadSeq = 0;
  let pendingSeek: number | null = null; // Position, an der nach dem Laden fortgesetzt wird
  let resumePlaying = false;
  let wantsPlaying = false; // letzte Absicht des Nutzers (play/pause)
  let awaitingMetadata = false; // neue Quelle gesetzt, aber noch nichts davon angekommen
  let directLoads = 0;
  let timeouts = 0; // Anforderungen in Folge, auf die der Server nicht rechtzeitig geantwortet hat
  const recovery = createRecovery();
  const opener = document.activeElement as HTMLElement | null;

  const saver = createProgressSaver(({ position, duration }) => saveProgress(id, position, duration));

  // Während eines (Neu-)Ladens gilt die Zielposition, nicht die 0 des neuen Streams.
  function sample() {
    if (!media) return null;
    const duration = Number.isFinite(media.duration) && media.duration > 0 ? media.duration : (video?.duration ?? 0);
    return { position: resumePosition(pendingSeek, media.currentTime), duration };
  }

  const failed = () => showToast('Änderung konnte nicht gespeichert werden.');
  const setRating = optimisticField(() => rating, (v) => (rating = v), (v) => patchVideo(id, { rating: v }), failed);
  const setFavorite = optimisticField(() => favorite, (v) => (favorite = v), (v) => patchVideo(id, { favorite: v }), failed);
  const setTags = optimisticField(() => tags, (v) => (tags = v), (v) => putTags(id, v), failed);

  onMount(async () => {
    // Fokus auf die Ebene selbst (nicht auf „Schließen“), damit die Leertaste pausiert statt schließt.
    dialog?.focus();
    try {
      const [v] = await Promise.all([getVideo(id), import('../lib/player')]);
      if (closed) return;
      video = v;
      rating = v.rating;
      favorite = v.favorite;
      tags = v.tags ?? [];
      await tick(); // Player-Elemente rendern
      saver.bind(sample, v.position);
      wantsPlaying = true; // Öffnen heißt abspielen – auch wenn die erste Quelle gleich ausfällt
      const at = startPosition(v);
      pendingSeek = at > 0 ? at : null; // gilt auch für einen neuen Versuch, falls die Anforderung hängt
      await load(at, true);
    } catch (e) {
      if (closed) return;
      if (media && isTimeout(e)) sourceFailed();
      else loadError = 'Das Video kann nicht abgespielt werden.';
    }
  });

  const isTimeout = (e: unknown) => e instanceof DOMException && e.name === 'TimeoutError';

  /** Fordert (erneut) eine Abspielquelle an und setzt bei `at` fort. */
  async function load(at: number, autoplay: boolean, timeoutMs = playTimeout(timeouts)) {
    const seq = ++loadSeq;
    const r = await play(id, detectCaps(), force, timeoutMs).catch((e) => {
      if (isTimeout(e)) timeouts++;
      throw e;
    });
    timeouts = 0;
    if (closed || seq !== loadSeq) {
      if (closed && r.session) stopPlay(r.session).catch(() => {});
      return;
    }
    session = r.session;
    resp = r;
    loadError = '';
    if (!media) return;
    pendingSeek = at > 0 ? at : null;
    resumePlaying = autoplay;
    awaitingMetadata = true;
    // Direkt: Datei; sonst HLS über hls.js. `type` wählt nur den Weg, die Datei-URL hat keine Endung.
    // `startPosition` lässt hls.js gleich beim Ziel laden statt erst Segment 0 anzufordern
    // (bei einer Umwandlung spart das einen ffmpeg-Start).
    // Die Datei-URL ist immer gleich; der Player lädt aber nur bei geänderter URL neu, und der
    // Browser soll nicht auf der alten, womöglich toten Verbindung weiterwarten. Daher die Nummer.
    media.source = r.mode === 'direct'
      ? { src: directLoads++ ? `${r.url}?neu=${directLoads}` : r.url, type: 'video/mp4' }
      : { src: r.url, type: 'application/vnd.apple.mpegurl', engine: { hlsJs: { startPosition: at > 0 ? at : -1 } } };
  }

  function onloadedmetadata() {
    if (!media) return;
    if (pendingSeek !== null) media.currentTime = pendingSeek;
    pendingSeek = null;
    awaitingMetadata = false;
    switching = false;
    if (resumePlaying) media.play().catch(() => { /* Autoplay blockiert: Nutzer startet selbst */ });
    resumePlaying = false;
  }

  // Die HLS-Sitzung endet nach 60 s ohne Anfrage (z. B. lange Pause). Dann liefert der Server 404:
  // neu anfordern (gleiches `force`) und an derselben Stelle weitermachen. Fällt auch die neue
  // Quelle aus, zählt das als Fehlversuch; nach drei Versuchen wird der Fehler angezeigt.
  function sourceFailed() {
    if (!media || closed) return;
    switch (recovery.fail()) {
      case 'ignore':
        return;
      case 'give-up':
        switching = false;
        awaitingMetadata = false;
        loadError = 'Wiedergabe fehlgeschlagen.';
        return;
      case 'retry':
        retry().then(
          () => recovery.requested(),
          () => {
            recovery.requested();
            sourceFailed();
          },
        );
    }
  }

  async function retry() {
    const delay = retryDelay(recovery.attempts);
    if (delay) await new Promise((r) => setTimeout(r, delay));
    if (media && !closed) await load(resumePosition(pendingSeek, media.currentTime), wantsPlaying);
  }

  // Eine Verbindung kann offen bleiben und trotzdem nichts mehr liefern (Standby, WLAN-Wechsel,
  // Proxy). Der Browser meldet dann keinen Fehler und wartet endlos. Kommt die Wiedergabe so lange
  // nicht voran, wird die Quelle neu angefordert. hls.js hat eigene Zeitlimits und Wiederholungen
  // (zusammen etwa 50 s), die zuerst greifen sollen.
  const STALL_DIRECT = 20, STALL_HLS = 60; // Prüfungen im Sekundentakt
  const stall = createStallDetector();
  const stallTimer = setInterval(() => {
    if (!media || !resp) return;
    let buffered = 0;
    const ranges = media.buffered;
    for (let i = 0; i < (ranges?.length ?? 0); i++) buffered += ranges!.end(i);
    const active = !loadError && !media.ended && (awaitingMetadata || media.seeking || !media.paused);
    if (stall.check({ active, time: media.currentTime, buffered }, resp.mode === 'direct' ? STALL_DIRECT : STALL_HLS)) sourceFailed();
  }, 1000);

  type HlsErrorData = { type: string; fatal: boolean; url?: string; frag?: { url?: string }; response?: { code: number } };
  type HlsLike = { on(event: string, fn: (event: string, data: HlsErrorData) => void): void };
  const hooked = new WeakSet<object>();
  // hls.js wiederholt 404 bei Segmenten mit wachsender Wartezeit, bevor es aufgibt; eine verlorene
  // Sitzung kommt aber nicht wieder. Daher sofort beim ersten 404 der aktuellen Sitzung neu anfordern.
  function onloadstart() {
    const engine = media?.engine as unknown as Partial<HlsLike> | null | undefined;
    if (!engine || typeof engine.on !== 'function' || hooked.has(engine)) return;
    hooked.add(engine);
    engine.on('hlsError', (_e, data) => {
      const url = data.url ?? data.frag?.url ?? '';
      if (data.type === 'networkError' && data.response?.code === 404 && session && url.includes(`/api/hls/${session}/`)) sourceFailed();
    });
  }

  function onerror() {
    if (!media || closed || !resp) return;
    if (media.error?.code === MediaError.MEDIA_ERR_NETWORK) {
      sourceFailed();
      return;
    }
    switching = false;
    awaitingMetadata = false;
    loadError = 'Wiedergabe fehlgeschlagen.';
  }

  // Daten an der aktuellen Position sind da: die Quelle funktioniert wieder.
  const oncanplay = () => recovery.recovered();

  function onplay() {
    wantsPlaying = true;
    saver.playing();
  }
  function onpause() {
    wantsPlaying = false;
    saver.paused();
  }

  async function switchForce(f: Force) {
    if (!media || f === currentForce) return;
    force = f;
    switching = true;
    try {
      await load(resumePosition(pendingSeek, media.currentTime), !media.paused, playTimeout(3));
    } catch {
      switching = false;
      showToast('Umschalten nicht möglich.');
    }
  }
  const currentForce = $derived<Force>(force ?? (resp?.tonemap ? 'sdr' : 'original'));

  onDestroy(() => {
    closed = true;
    clearInterval(stallTimer);
    saver.close();
    if (session) stopPlay(session).catch(() => {});
    if (media) {
      media.pause();
      media.source = null;
    }
    if (opener?.isConnected) opener.focus({ preventScroll: true });
  });

  function isTyping(t: EventTarget | null): boolean {
    return t instanceof HTMLElement && !!t.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"])');
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || isTyping(e.target)) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      if (panelOpen) togglePanel();
      else onclose();
      return;
    }
    if (e.key === 'i' || e.key === 'I') {
      e.preventDefault();
      togglePanel();
      return;
    }
    // Im Player selbst gelten die gleichen Tasten der Skin.
    const t = e.target as Node | null;
    if (!media || (t && skin?.contains(t))) return;
    switch (e.key) {
      case ' ':
        if (t instanceof HTMLButtonElement) return; // Leertaste löst den Knopf aus
        if (media.paused) media.play().catch(() => {});
        else media.pause();
        break;
      case 'ArrowLeft':
        media.currentTime = Math.max(0, media.currentTime - 10);
        break;
      case 'ArrowRight':
        media.currentTime = Math.min(media.duration || Infinity, media.currentTime + 10);
        break;
      case 'ArrowUp':
        media.volume = Math.min(1, media.volume + 0.1);
        media.muted = false;
        break;
      case 'ArrowDown':
        media.volume = Math.max(0, media.volume - 0.1);
        break;
      case 'f':
      case 'F':
        if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
        else skin?.requestFullscreen().catch(() => {});
        break;
      default:
        return;
    }
    e.preventDefault();
  }

  const where = $derived(video ? [video.root, video.dir].filter(Boolean).join(' / ') : '');
  const MODES = { direct: 'Direkt', remux: 'Umverpackt (Remux)', transcode: 'Umgewandelt' } as const;

  function size(bytes: number): string {
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let n = bytes, i = 0;
    while (n >= 1000 && i < units.length - 1) { n /= 1000; i++; }
    return `${n.toLocaleString('de-DE', { maximumFractionDigits: i >= 3 ? 2 : 1 })} ${units[i]}`;
  }
  const details = $derived.by(() => {
    if (!video) return [];
    const v = video;
    const rows: [string, string][] = [
      ['Auflösung', v.width && v.height ? `${v.width} × ${v.height}` : '–'],
      ['Video', v.videoCodec || '–'],
      ['Audio', v.audioCodec || '–'],
      ['Container', v.container || '–'],
      ['HDR', v.hdr ? v.hdr.toUpperCase() : 'Nein'],
      ['Größe', size(v.size)],
    ];
    if (resp) rows.push(['Abspielart', MODES[resp.mode] + (resp.tonemap ? ', HDR → SDR' : '')]);
    return rows;
  });

  // Seitenverhältnis des Videos, damit es das Fenster maximal ausfüllt.
  const aspect = $derived(video && video.width > 0 && video.height > 0 ? video.width / video.height : 16 / 9);
</script>

<svelte:window {onkeydown} />

<div bind:this={dialog} class="overlay" class:panel-open={panelOpen && !!video} tabindex="-1" role="dialog" aria-modal="true" aria-label={video?.name ?? 'Video'}>
  <button type="button" class="close" onclick={onclose} aria-label="Schließen (Esc)">
    <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
  </button>
  {#if video}
    <button type="button" class="close details" onclick={togglePanel} aria-pressed={panelOpen}
      aria-label="Details, Bewertung und Tags (i)" title="Details, Bewertung und Tags (i)">
      <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
        <path d="M3.5 12.6V4.5a1 1 0 0 1 1-1h8.1l8 8a1.4 1.4 0 0 1 0 2l-7.1 7.1a1.4 1.4 0 0 1-2 0z" /><circle cx="8.2" cy="8.2" r="1.4" />
      </svg>
    </button>
  {/if}

  <div class="stage" style:--ar={aspect}>
    {#if video}
      <media-i18n lang="de">
        <video-player>
          <video-skin bind:this={skin} class="skin">
            <hlsjs-video bind:this={media} playsinline preload="auto"
              onloadstart={onloadstart} onloadedmetadata={onloadedmetadata} onerror={onerror} oncanplay={oncanplay} onplay={onplay} onpause={onpause}>
              <track kind="metadata" label="thumbnails" src={`/api/videos/${id}/sprite.vtt`} default />
            </hlsjs-video>
          </video-skin>
        </video-player>
      </media-i18n>
    {:else}
      <div class="skin placeholder" aria-hidden="true"></div>
    {/if}
    {#if loadError}<p class="err" role="alert">{loadError}</p>{/if}
  </div>

  {#if video}
    <section class="info" aria-label="Details" inert={!panelOpen}>
      <div class="main">
        <h2>{video.name}</h2>
        {#if where}<p class="where">{where}</p>{/if}
        <div class="row">
          <Stars value={rating} onchange={setRating} />
          <FavoriteButton value={favorite} onchange={setFavorite} />
          {#if resp?.hdr}
            <div class="seg" role="group" aria-label="Dynamikumfang">
              <button type="button" aria-pressed={currentForce === 'original'} disabled={switching}
                onclick={() => switchForce('original')}>Original</button>
              <button type="button" aria-pressed={currentForce === 'sdr'} disabled={switching}
                onclick={() => switchForce('sdr')}>SDR</button>
            </div>
          {/if}
        </div>
        <TagEditor value={tags} onchange={setTags} />
      </div>
      <dl class="tech">
        {#each details as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}
      </dl>
    </section>
  {/if}
</div>

<style>
  .overlay:focus { outline: none; }
  .overlay { position: fixed; inset: 0; z-index: 40; overflow: hidden; background: #000;
    animation: in 0.16s ease-out; --panel: min(400px, 100vw); }
  @keyframes in { from { opacity: 0; } }
  .close { position: fixed; top: 12px; right: 16px; z-index: 1; display: grid; place-items: center;
    width: 36px; height: 36px; border-radius: 50%; border: 1px solid var(--line); background: var(--surface); color: var(--text-dim); }
  .close:hover { color: var(--text); border-color: var(--text-faint); }
  .close { z-index: 3; }
  .details { right: auto; left: 16px; }
  .details[aria-pressed='true'] { color: var(--accent); border-color: var(--accent); }
  .close svg { stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; fill: none; }
  /* Die Bühne füllt das ganze Fenster; das Video wird im eigenen Seitenverhältnis
     so groß wie möglich skaliert. Bewertung, Tags und Details stecken in einer
     Seitenleiste (Knopf oder Taste i); ist sie offen, rückt das Video zur Seite. */
  .stage { position: absolute; inset: 0; display: grid; place-items: center; background: #000;
    transition: right 0.18s ease-out; }
  .panel-open .stage { right: var(--panel); }
  .skin { display: block; width: min(100%, calc(100dvh * var(--ar))); aspect-ratio: var(--ar); max-height: 100dvh; background: #000;
    --media-accent-color: var(--accent); --media-accent-text-color: var(--accent-ink);
    --media-border-radius: var(--radius); --media-font-family: var(--font); --media-focus-ring-color: var(--accent); }
  .placeholder { border-radius: var(--radius); }
  .err { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); margin: 0; padding: 8px 14px;
    border-radius: var(--radius); background: var(--surface-hi); border: 1px solid var(--line); color: var(--danger); }
  .info { position: absolute; top: 0; right: 0; bottom: 0; z-index: 2; width: var(--panel); overflow-y: auto;
    display: grid; grid-template-columns: 1fr; gap: 20px; align-content: start; padding: 64px 20px 24px;
    background: var(--surface); border-left: 1px solid var(--line);
    transform: translateX(100%); transition: transform 0.18s ease-out; }
  .panel-open .info { transform: none; }
  .main { min-width: 0; display: grid; gap: 8px; align-content: start; }
  h2 { margin: 0; font-size: 19px; font-weight: 400; overflow-wrap: anywhere; }
  .where { margin: -6px 0 0; color: var(--text-faint); font-size: 13px; overflow-wrap: anywhere; }
  .row { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
  .seg { display: inline-flex; margin-left: 8px; border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
  .seg button { background: none; border: 0; padding: 3px 12px; font-size: 12px; color: var(--text-dim); }
  .seg button + button { border-left: 1px solid var(--line); }
  .seg button[aria-pressed='true'] { background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .seg button:disabled { cursor: progress; }
  .tech { margin: 0; display: grid; grid-template-columns: auto auto; gap: 3px 18px; align-content: start;
    font-size: 12px; font-variant-numeric: tabular-nums; }
  dt { color: var(--text-faint); }
  dd { margin: 0; color: var(--text-dim); }
  @media (max-width: 760px) {
    /* Schmal: die Leiste liegt über dem Video statt es zu verschieben. */
    .panel-open .stage { right: 0; }
    .info { padding: 64px 14px 24px; }
  }
</style>
