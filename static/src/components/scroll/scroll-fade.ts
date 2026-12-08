/**
 * The bottom fade of a scrolling box (`data-scroll-fade`; static/src/css/scroll-fade.css): the box carries `data-fade-end` while
 * there is more below what it shows, and loses it when it fits whole or is scrolled to its end. The CSS draws the fade from that
 * attribute alone.
 *
 * The state is read on a scroll, when the box or its content changes size (a window that gets lower, a list that grows) and when
 * htmx brings new content (the side menu is drawn again with the page).
 */

const SELECTOR = '[data-scroll-fade]';

/** The slack of a fractional scroll position (zoom, high-density screens). */
const END_SLACK = 1;

/** Whether a box has more to scroll to below what it shows. */
export function hasMoreBelow(box: Pick<HTMLElement, 'scrollTop' | 'clientHeight' | 'scrollHeight'>): boolean {
  return box.scrollHeight - box.clientHeight - box.scrollTop > END_SLACK;
}

function sync(box: HTMLElement): void {
  box.toggleAttribute('data-fade-end', hasMoreBelow(box));
}

/** Installs the fade of every `[data-scroll-fade]` box. Call it once (main.ts). */
export function installScrollFade(root: Document = document): void {
  const watched = new WeakSet<Element>();
  const resized = new ResizeObserver((entries) => {
    for (const entry of entries) {
      const box = entry.target.closest<HTMLElement>(SELECTOR);
      if (box) sync(box);
    }
  });

  const scan = () => {
    for (const box of root.querySelectorAll<HTMLElement>(SELECTOR)) {
      if (!watched.has(box)) {
        watched.add(box);
        resized.observe(box);
        for (const child of box.children) resized.observe(child);
      }
      sync(box);
    }
  };

  // scroll does not bubble: it is heard on the way down.
  root.addEventListener(
    'scroll',
    (event) => {
      const box = event.target;
      if (box instanceof HTMLElement && box.matches(SELECTOR)) sync(box);
    },
    true,
  );
  root.addEventListener('htmx:load', scan);
  if (root.readyState === 'loading') root.addEventListener('DOMContentLoaded', scan);
  else scan();
}
