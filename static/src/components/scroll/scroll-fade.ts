/**
 * The fade of a scrolling box (`data-scroll-fade`; static/src/css/scroll-fade.css): the box carries `data-fade-start` while it is scrolled
 * away from its top (there is more above what it shows) and `data-fade-end` while there is more below, and loses each when it fits whole or
 * is at that end. The CSS draws the fades from those attributes alone, the same short fade at each edge.
 *
 * A box with `data-scroll-peek` (a list of entries, in a frame that is its parent and has the height) is also sized by the script: it shows whole entries and the top of
 * the next one (PEEK_EM), and the fade (`--fade-size`) lies on that top alone, never on the text of an entry that shows whole. Without it the edge of the box
 * lands anywhere: in the gap between two entries (no sign of the next one) or across the text of the last (the fade takes its contrast down).
 * Scrolled to the end, the entry at the top is cut by the edge wherever the scroll position falls; the top fade makes that read as "the list continues above" too.
 *
 * The state is read on a scroll, when the box, its frame or its content changes size (a window that gets lower, a list that grows) and when
 * htmx brings new content (the side menu is drawn again with the page).
 */

const SELECTOR = '[data-scroll-fade]';

/** The slack of a fractional scroll position (zoom, high-density screens). */
const EDGE_SLACK = 1;

/** How much of the next entry shows under the last whole one, in em of the box: the top of the entry, with the first part of its text. */
const PEEK_EM = 1.4;

/** Whether a box has more to scroll to above what it shows. */
export function hasMoreAbove(box: Pick<HTMLElement, 'scrollTop'>): boolean {
  return box.scrollTop > EDGE_SLACK;
}

/** Whether a box has more to scroll to below what it shows. */
export function hasMoreBelow(box: Pick<HTMLElement, 'scrollTop' | 'clientHeight' | 'scrollHeight'>): boolean {
  return box.scrollHeight - box.clientHeight - box.scrollTop > EDGE_SLACK;
}

/**
 * The height of a box that shows `k` whole entries (`pitch` is the distance from the top of one to the top of the next) and `peek` of the next, the most that fits in
 * `avail`; null when the box is to have the whole `avail`: the content fits in it, or it has no room for one entry and the peek.
 */
export function snappedHeight(avail: number, content: number, pitch: number, peek: number): number | null {
  if (content <= avail || pitch <= 0) return null;
  const whole = Math.floor((avail - peek) / pitch);
  return whole < 1 ? null : whole * pitch + peek;
}

/** The distance between the tops of the first two entries of the list in the box, or 0 when there are fewer than two. */
function entryPitch(box: HTMLElement): number {
  const first = box.firstElementChild?.children[0];
  const second = box.firstElementChild?.children[1];
  if (!first || !second) return 0;
  return second.getBoundingClientRect().top - first.getBoundingClientRect().top;
}

function size(box: HTMLElement): void {
  const frame = box.parentElement;
  if (!frame) return;
  const peek = PEEK_EM * parseFloat(getComputedStyle(box).fontSize);
  const height = snappedHeight(frame.clientHeight, box.scrollHeight, entryPitch(box), peek);
  box.style.height = height === null ? '' : `${height}px`;
  if (height === null) box.style.removeProperty('--fade-size');
  else box.style.setProperty('--fade-size', `${peek}px`);
}

function sync(box: HTMLElement): void {
  if (box.hasAttribute('data-scroll-peek')) size(box);
  box.toggleAttribute('data-fade-start', hasMoreAbove(box));
  box.toggleAttribute('data-fade-end', hasMoreBelow(box));
}

/** Installs the fade of every `[data-scroll-fade]` box. Call it once (main.ts). */
export function installScrollFade(root: Document = document): void {
  const watched = new WeakSet<Element>();
  const boxOf = new WeakMap<Element, HTMLElement>();
  const resized = new ResizeObserver((entries) => {
    for (const entry of entries) {
      const box = boxOf.get(entry.target);
      if (box) sync(box);
    }
  });
  const watch = (box: HTMLElement, el: Element | null) => {
    if (!el) return;
    boxOf.set(el, box);
    resized.observe(el);
  };

  const scan = () => {
    for (const box of root.querySelectorAll<HTMLElement>(SELECTOR)) {
      if (!watched.has(box)) {
        watched.add(box);
        watch(box, box);
        for (const child of box.children) watch(box, child);
        if (box.hasAttribute('data-scroll-peek')) watch(box, box.parentElement);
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
