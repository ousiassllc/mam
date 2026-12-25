/** Where a popover goes: by what opens it, inside the window (the "?" help and the tooltip). */

const GAP = 6;
const EDGE = 8;

/**
 * Puts the open `panel` by `anchor`: under it, left edges aligned, shifted left to fit the width; flipped above it when there
 * is no room below; as a last resort at the bottom of the window.
 */
export function place(panel: HTMLElement, anchor: HTMLElement): void {
  const width = document.documentElement.clientWidth;
  const height = window.innerHeight;
  const at = anchor.getBoundingClientRect();
  const w = panel.offsetWidth;
  const h = panel.offsetHeight;
  const left = Math.max(EDGE, Math.min(at.left, width - w - EDGE));
  let top = at.bottom + GAP;
  if (top + h > height - EDGE) {
    const above = at.top - GAP - h;
    top = above >= EDGE ? above : Math.max(EDGE, height - h - EDGE);
  }
  panel.style.left = `${left}px`;
  panel.style.top = `${top}px`;
}
