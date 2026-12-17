const MEDIA_FOCUS_EVENT = "ech0:media-focus";
const LIVE_PHOTO_STOP_EVENT = "ech0:live-photo-stop";

/** Pauses every playing audio and video, optionally sparing one element. */
function pauseAllMedia(except?: HTMLMediaElement): void {
  for (const media of document.querySelectorAll<HTMLMediaElement>("audio, video")) {
    if (media !== except && !media.paused) media.pause();
  }
}

/**
 * Gives one audible media element the floor: every other media element pauses
 * and sound-playing Live Photos return to their still.
 */
export function claimMediaFocus(owner: HTMLMediaElement): void {
  document.dispatchEvent(new CustomEvent<HTMLMediaElement>(MEDIA_FOCUS_EVENT, { detail: owner }));
  pauseAllMedia(owner);
}

/** Subscribes to audible media taking focus; returns the cleanup function. */
export function onMediaFocus(callback: (owner: HTMLMediaElement) => void): () => void {
  const listener = (event: Event) => {
    const owner = (event as CustomEvent<unknown>).detail;
    if (owner instanceof HTMLMediaElement) callback(owner);
  };
  document.addEventListener(MEDIA_FOCUS_EVENT, listener);
  return () => document.removeEventListener(MEDIA_FOCUS_EVENT, listener);
}

/** Stops every Live Photo, e.g. when the viewer opens, swaps slides or closes. */
export function stopAllLivePhotos(): void {
  document.dispatchEvent(new Event(LIVE_PHOTO_STOP_EVENT));
}

/** Subscribes to the global stop signal; returns the cleanup function. */
export function onStopAllLivePhotos(callback: () => void): () => void {
  document.addEventListener(LIVE_PHOTO_STOP_EVENT, callback);
  return () => document.removeEventListener(LIVE_PHOTO_STOP_EVENT, callback);
}
