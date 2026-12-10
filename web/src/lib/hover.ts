export type HoverController = {
  enter: (video: HTMLVideoElement, src: string) => void;
  leave: (video: HTMLVideoElement) => void;
};

/** Spielt höchstens ein Hover-Video gleichzeitig, erst nach `delayMs` Verweilen. */
export function hoverController(delayMs = 150): HoverController {
  let active: HTMLVideoElement | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let pending: HTMLVideoElement | null = null;

  function stop(video: HTMLVideoElement) {
    video.pause();
    video.removeAttribute('src');
    video.load();
    if (active === video) active = null;
  }

  function leave(video: HTMLVideoElement) {
    if (pending === video) {
      clearTimeout(timer);
      pending = null;
    }
    if (active === video) stop(video);
  }

  function enter(video: HTMLVideoElement, src: string) {
    clearTimeout(timer);
    pending = video;
    timer = setTimeout(() => {
      pending = null;
      if (!video.isConnected) return;
      if (active && active !== video) stop(active);
      video.muted = true;
      video.loop = true;
      video.playsInline = true;
      video.setAttribute('src', src);
      active = video;
      video.play()?.catch(() => { /* z. B. noch nicht erzeugt (404) */ });
    }, delayMs);
  }

  return { enter, leave };
}

export const hover = hoverController();
