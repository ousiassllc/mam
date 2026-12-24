/**
 * The tooltip of the app (spec/components/shared-ui-parts.md §11), in place of the browser's own `title` bubble.
 *
 * - `data-tooltip="文"` is the text of the owner. It shows 400 ms after a mouse rests on the owner, and at once when the
 *   owner gets the keyboard focus (`:focus-visible`). Esc, a press, the focus or the pointer leaving, and the owner going
 *   away hide it. An empty text shows nothing.
 * - `data-tooltip-clip`: the text is the full form of text on the page, so it shows only while that text is cut (the owner,
 *   or its `[data-tooltip-clipped]` child: truncated, or hidden in the folded side menu).
 * - An owner that is not a control and not inside one gets `tabindex="0"`, so that the keyboard reaches it (a cut one only
 *   while it is cut). A focused control (a link, a button, a field through its label) also shows the tooltips inside it,
 *   one line each.
 *
 * One `popover="manual"` per dialog (or the body): in the top layer, so no parent clips it, and inside the modal `<dialog>`
 * of its owner, so that it is not inert there. No buttons or links in it: it only says.
 */
import { place } from '../lib/ui/place';

const OWNER = '[data-tooltip]';
const PANEL = '[data-tooltip-panel]';
const CONTROL = 'a[href], button, input, select, textarea, summary, label';
const HOVER_DELAY = 400;
/** The time the pointer has to get from the owner onto the tooltip (WCAG 1.4.13: it can be hovered). */
const LEAVE_DELAY = 100;

interface Shown {
  anchor: HTMLElement;
  panel: HTMLElement;
  /** The element that was told it is described by the panel; null when its name says the text already. */
  described: Element | null;
  /** Shown by a resting pointer (so the pointer leaving takes it away; one of the keyboard stays). */
  byPointer: boolean;
}

let shown: Shown | null = null;
/** The anchor the pointer is on, waiting out the delay or showing. */
let hovered: HTMLElement | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;
let ids = 0;

const textOf = (el: Element) => el.textContent?.replace(/\s+/g, ' ').trim() ?? '';

function isCut(owner: Element): boolean {
  const el = owner.querySelector('[data-tooltip-clipped]') ?? owner;
  return el.scrollWidth > el.clientWidth;
}

function says(owner: Element): string {
  if (owner.hasAttribute('data-tooltip-clip') && !isCut(owner)) return '';
  return owner.getAttribute('data-tooltip') ?? '';
}

/** What a focused element shows: its own tooltip, or those inside it (inside its label, for a field), by line. */
function onFocus(target: HTMLElement): { anchor: HTMLElement; text: string } | null {
  const own = target.closest<HTMLElement>(OWNER);
  if (own) return { anchor: own, text: says(own) };
  if (!target.matches(CONTROL)) return null;
  const scope = (target as HTMLInputElement).labels?.[0] ?? target;
  const owners = [...(scope.matches(OWNER) ? [scope] : []), ...scope.querySelectorAll<HTMLElement>(OWNER)];
  const lines = owners.flatMap((owner) => {
    const text = says(owner);
    const label = textOf(owner);
    if (!text) return [];
    return [!label || text.includes(label) ? text : `${label}: ${text}`];
  });
  return { anchor: scope as HTMLElement, text: lines.join('\n') };
}

function cancel(): void {
  clearTimeout(timer);
  timer = undefined;
}

function hide(): void {
  cancel();
  if (!shown) return;
  const { panel, described } = shown;
  shown = null;
  if (described) {
    const rest = (described.getAttribute('aria-describedby') ?? '').split(' ').filter((id) => id !== panel.id);
    if (rest.length) described.setAttribute('aria-describedby', rest.join(' '));
    else described.removeAttribute('aria-describedby');
  }
  if (panel.matches(':popover-open')) panel.hidePopover();
}

function panelIn(container: Element): HTMLElement {
  const found = container.querySelector<HTMLElement>(`:scope > ${PANEL}`);
  if (found) return found;
  const panel = document.createElement('div');
  panel.id = `tooltip-${++ids}`;
  panel.popover = 'manual';
  panel.setAttribute('role', 'tooltip');
  panel.dataset.tooltipPanel = '';
  container.append(panel);
  return panel;
}

function show(anchor: HTMLElement, text: string, described: HTMLElement, byPointer = false): void {
  hide();
  if (!text || !anchor.isConnected) return;
  const panel = panelIn(anchor.closest('dialog') ?? document.body);
  panel.textContent = text;
  panel.showPopover();
  place(panel, anchor);
  const name = described.getAttribute('aria-label') ?? textOf(described);
  shown = { anchor, panel, described: name.includes(text) ? null : described, byPointer };
  if (shown.described) {
    const before = described.getAttribute('aria-describedby');
    described.setAttribute('aria-describedby', before ? `${before} ${panel.id}` : panel.id);
  }
}

/** Follows the anchor (scroll, resize, swap); hides when it is gone or out of the window. */
function follow(): void {
  if (!shown) return;
  const { anchor, panel } = shown;
  const at = anchor.getBoundingClientRect();
  if (!anchor.isConnected || (at.width === 0 && at.height === 0) || at.bottom < 0 || at.top > window.innerHeight)
    hide();
  else place(panel, anchor);
}

/** Gives the owners that the keyboard cannot reach their own stop; a cut text only while it is cut. */
const cutWatch = new ResizeObserver((entries) => {
  for (const { target } of entries) {
    // A width of 1px or less is visually hidden text (the folded side menu), not a place to stop.
    tabStop(target as HTMLElement, target.clientWidth > 1 && isCut(target));
  }
});

function tabStop(owner: HTMLElement, on: boolean): void {
  if (on) {
    owner.tabIndex = 0;
    owner.dataset.tooltipTab = '';
  } else if (owner.dataset.tooltipTab !== undefined) {
    owner.removeAttribute('tabindex');
    delete owner.dataset.tooltipTab;
  }
}

function reach(root: ParentNode): void {
  const inside = [...root.querySelectorAll<HTMLElement>(OWNER)];
  if (root instanceof HTMLElement && root.matches(OWNER)) inside.push(root);
  for (const owner of inside) {
    if (!owner.dataset.tooltip || owner.closest(CONTROL)) continue;
    if (owner.hasAttribute('tabindex') && owner.dataset.tooltipTab === undefined) continue;
    if (owner.hasAttribute('data-tooltip-clip')) cutWatch.observe(owner);
    else tabStop(owner, true);
  }
}

/** Installs the tooltips. Call it once (main.ts), before the other listeners of Esc: the tooltip is on top of them all. */
export function installTooltip(root: Document = document): void {
  root.addEventListener('pointerover', (event) => {
    const { target, pointerType } = event as PointerEvent;
    if (pointerType === 'touch') return;
    const el = target as Element;
    // On the tooltip itself: it stays.
    if (shown?.panel.contains(el)) return cancel();
    const owner = el.closest<HTMLElement>(OWNER);
    if (owner === hovered && owner) {
      if (shown?.anchor === owner) cancel();
      return;
    }
    hovered = owner;
    cancel();
    if (owner) {
      if (shown?.byPointer) hide();
      timer = setTimeout(() => show(owner, says(owner), owner, true), HOVER_DELAY);
    } else if (shown?.byPointer) timer = setTimeout(hide, LEAVE_DELAY);
  });
  // The pointer left the window.
  root.addEventListener('pointerout', (event) => {
    if ((event as PointerEvent).relatedTarget) return;
    hovered = null;
    cancel();
    if (shown?.byPointer) timer = setTimeout(hide, LEAVE_DELAY);
  });
  root.addEventListener('focusin', (event) => {
    const target = event.target as HTMLElement;
    if (!target.matches(':focus-visible')) return;
    const found = onFocus(target);
    if (found) show(found.anchor, found.text, target);
  });
  root.addEventListener('focusout', hide);
  root.addEventListener('pointerdown', (event) => {
    if (!shown?.panel.contains(event.target as Node)) hide();
  });
  // A press of Enter or Space on the control does what it does: what the tooltip said may be over.
  root.addEventListener('click', hide);
  root.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || !shown) return;
    // Taken here: an Esc that hides the tooltip does not also close the dialog or the help under it.
    event.preventDefault();
    hide();
  });
  // `close` does not bubble: listen while it goes down.
  root.addEventListener('close', hide, true);
  root.addEventListener('scroll', follow, true);
  window.addEventListener('resize', follow);
  root.addEventListener('htmx:afterSettle', follow);
  root.addEventListener('htmx:load', (event) => reach(event.target as ParentNode));
  root.addEventListener('htmx:historyRestore', () => reach(root));
  if (root.readyState === 'loading') root.addEventListener('DOMContentLoaded', () => reach(root));
  else reach(root);
}
