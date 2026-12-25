/**
 * A scrolling box with `data-scroll-reveal` carries `data-scrolling` while it is scrolled and for a moment after, so that the CSS can show
 * its scrollbar only then (static/src/css/scrollbar.css: the rail of the side menu, #1315).
 */

const SELECTOR = '[data-scroll-reveal]';

/** How long the mark stays after the last scroll. */
const IDLE_MS = 800;

/** Installs the mark of every `[data-scroll-reveal]` box, also of the ones a swap brings later. Call it once (main.ts). */
export function installScrollReveal(root: Document = document): void {
  const timers = new WeakMap<Element, number>();
  // A scroll does not bubble: it is heard on the way down (capture).
  root.addEventListener(
    'scroll',
    (event) => {
      const box = event.target;
      if (!(box instanceof Element) || !box.matches(SELECTOR)) return;
      box.toggleAttribute('data-scrolling', true);
      window.clearTimeout(timers.get(box));
      timers.set(
        box,
        window.setTimeout(() => box.removeAttribute('data-scrolling'), IDLE_MS),
      );
    },
    { capture: true, passive: true },
  );
}
