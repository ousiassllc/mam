import { html, nothing } from 'lit';
import { live } from 'lit/directives/live.js';
import { BADGE_TONE } from '../lib/ui/badge';
import { LINK_BUTTON } from '../lib/ui/button';
import { CLIP_KIND_LABEL, type EditClip, type TextElement } from '../lib/edit-model';
import type { MotionType, TextAnimation } from '../lib/edit/effects';
import { TRANSITION_LABEL, type TransitionType } from '../lib/edit/transition';
import { icon } from '../lib/ui/icon';
import { renderClipEffects } from './timeline-effects';
import { renderClipTexts } from './timeline-texts';
import type { EditTimelineBody } from './timeline-api';

const RING = 'focus-visible:focus-ring';
/** The digits of a number that lines up (W7): seconds, lengths. */
const NUM = 'font-mono tabular-nums';
/** The arrow-up / arrow-down buttons (W4): `atoms.IconButton` with a target of 24px or more (WCAG 2.5.8). */
const ICON_BUTTON = `inline-flex min-h-6 min-w-6 items-center justify-center rounded-md text-mute transition-colors hover:text-ink disabled:opacity-40 motion-reduce:transition-none ${RING}`;

/** What a clip row shows and does: the editor owns the clips, the drag and the requests; the row only renders. */
export interface ClipRowView {
  locked: boolean;
  /** A clip is dragged over this row. */
  over: boolean;
  /** This row is the one dragged. */
  dragging: boolean;
  /** The number of clips (the last one cannot be moved down, the only one cannot be left out). */
  count: number;
  /** The caption text a refused edit left in the box, or null. */
  captionDraft: string | null;
  dragStart(i: number, e: DragEvent): void;
  dragOver(i: number, e: DragEvent): void;
  drop(i: number): void;
  dragEnd(): void;
  move(from: number, to: number): void;
  remove(i: number): void;
  trim(i: number, field: 'in' | 'out', input: HTMLInputElement): void;
  transition(i: number, type: TransitionType, raw?: string): void;
  caption(i: number, input: HTMLTextAreaElement): void;
  addText(i: number): void;
  updateText(i: number, at: number, patch: Partial<TextElement>): void;
  removeText(i: number, at: number): void;
  motion(i: number, type: MotionType | 'none'): void;
  animation(i: number, animation: TextAnimation): void;
  endCard(i: number, on: boolean): void;
}

/** The key of a row: the clip itself, so that the DOM (and the focus in it) moves with the clip when the clips are reordered. */
export const clipKey = (c: EditClip): string => c.shot_id;

export function renderClipRow(c: EditClip, i: number, body: EditTimelineBody, view: ClipRowView) {
  const { locked } = view;
  const t = c.transition;
  return html`<li
    class="flex flex-col gap-2 rounded-lg border bg-card p-3 ${view.over ? 'border-accent' : 'border-border'} ${view.dragging ? 'opacity-50' : ''}"
    data-clip=${c.shot_id}
    draggable=${locked ? 'false' : 'true'}
    @dragstart=${(e: DragEvent) => view.dragStart(i, e)}
    @dragover=${(e: DragEvent) => view.dragOver(i, e)}
    @drop=${(e: DragEvent) => {
      e.preventDefault();
      view.drop(i);
    }}
    @dragend=${() => view.dragEnd()}
  >
    <div class="flex flex-wrap items-center gap-3">
      <span class="text-xs text-mute">${i + 1}</span>
      ${c.thumbnail_url ? html`<img class="h-10 w-auto rounded-md" src=${c.thumbnail_url} alt="" />` : nothing}
      <div class="min-w-40 flex-1">
        <p class="text-sm">
          ${c.label}${c.kind && c.kind !== 'main' ? html` <span class="rounded-full px-2 py-1 text-xs ${BADGE_TONE.info}" data-kind=${c.kind}>${CLIP_KIND_LABEL[c.kind]}</span>` : nothing}
        </p>
        ${c.objective ? html`<p class="text-xs text-mute">${c.objective}</p>` : nothing}
      </div>
      <span class="text-xs text-mute" data-start><span class=${NUM}>${c.start.toFixed(1)}</span> 秒〜 / <span class=${NUM}>${(c.out_point - c.in_point).toFixed(1)}</span> 秒</span>
      <div class="flex items-center gap-2">
        <button type="button" aria-label="${c.label} を上へ" data-action="up" data-ripple class=${ICON_BUTTON} ?disabled=${locked || i === 0} @click=${() => view.move(i, i - 1)}>${icon('arrow-up')}</button>
        <button type="button" aria-label="${c.label} を下へ" data-action="down" data-ripple class=${ICON_BUTTON} ?disabled=${locked || i === view.count - 1} @click=${() => view.move(i, i + 1)}>${icon('arrow-down')}</button>
        <button type="button" aria-label="外す: ${c.label}" data-action="remove" class=${LINK_BUTTON} ?disabled=${locked || view.count <= 1} @click=${() => view.remove(i)}>外す</button>
      </div>
    </div>
    <div class="flex flex-wrap items-end gap-3 text-xs text-mute">
      <label class="flex flex-col gap-1 text-xs text-mute">
        開始（秒）
        <input type="number" data-field="in" step="0.1" min="0" class="w-24 rounded-md border border-mute bg-surface px-2 py-1 text-sm text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring" .value=${live(String(c.in_point))} ?disabled=${locked} @change=${(e: Event) => view.trim(i, 'in', e.target as HTMLInputElement)} />
      </label>
      <label class="flex flex-col gap-1 text-xs text-mute">
        終了（秒）
        <input type="number" data-field="out" step="0.1" min="0" class="w-24 rounded-md border border-mute bg-surface px-2 py-1 text-sm text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring" .value=${live(String(c.out_point))} ?disabled=${locked} @change=${(e: Event) => view.trim(i, 'out', e.target as HTMLInputElement)} />
      </label>
      ${c.source_seconds ? html`<span>Take の長さ <span class=${NUM}>${c.source_seconds.toFixed(1)}</span> 秒</span>` : nothing}
      ${
        i === 0
          ? nothing
          : html`<label class="flex flex-col gap-1 text-xs text-mute">
              前のクリップからの切り替え
              <select data-field="transition" class="rounded-md border border-mute bg-surface px-2 py-1 text-sm text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring" ?disabled=${locked} @change=${(e: Event) => view.transition(i, (e.target as HTMLSelectElement).value as TransitionType)}>
                ${body.transitions.map((v) => html`<option value=${v} .selected=${live(v === t.type)}>${TRANSITION_LABEL[v] ?? v}</option>`)}
              </select>
            </label>
            ${
              t.type === 'cut'
                ? nothing
                : html`<label class="flex flex-col gap-1 text-xs text-mute">
                  長さ（秒）
                  <input type="number" data-field="transition-seconds" step="0.05" min="0.1" max=${body.limits.max_transition_seconds} class="w-24 rounded-md border border-mute bg-surface px-2 py-1 text-sm text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring" .value=${live(String(t.seconds))} ?disabled=${locked} @change=${(e: Event) => view.transition(i, t.type, (e.target as HTMLInputElement).value)} />
                </label>`
            }`
      }
    </div>
    <label class="flex flex-col gap-1 text-xs text-mute">
      字幕（Caption）
      <textarea
        data-field="caption"
        rows="2"
        maxlength=${body.limits.max_caption_runes * 2}
        placeholder="この区間に重ねる文字。空なら字幕なし"
        class="rounded-md border border-mute bg-surface px-2 py-1 text-sm text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring"
        .value=${live(view.captionDraft ?? c.caption ?? '')}
        ?disabled=${locked}
        @change=${(e: Event) => view.caption(i, e.target as HTMLTextAreaElement)}
      ></textarea>
    </label>
    ${renderClipEffects(c, i, view)}
    ${renderClipTexts(c, i, body.limits, view)}
  </li>`;
}
