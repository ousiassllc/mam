import { html } from 'lit';
import { live } from 'lit/directives/live.js';
import {
  TEXT_ALIGN_LABEL,
  TEXT_POSITION_LABEL,
  TEXT_ROLE_LABEL,
  type EditClip,
  type EditLimits,
  type TextElement,
} from '../lib/edit-model';
import { LINK_BUTTON } from '../lib/ui/button';
import type { ClipRowView } from './timeline-clip';

const FIELD =
  'rounded-md border border-mute bg-surface px-2 py-1 text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring';

function select<K extends 'role' | 'position' | 'align'>(
  field: K,
  label: string,
  options: Record<TextElement[K], string>,
  value: TextElement[K],
  locked: boolean,
  change: (value: TextElement[K]) => void,
) {
  return html`<label class="flex flex-col gap-1 text-xs text-mute">
    ${label}
    <select data-field="text-${field}" class="text-sm ${FIELD}" ?disabled=${locked} @change=${(e: Event) => change((e.target as HTMLSelectElement).value as TextElement[K])}>
      ${(Object.keys(options) as TextElement[K][]).map((v) => html`<option value=${v} .selected=${live(v === value)}>${options[v]}</option>`)}
    </select>
  </label>`;
}

/** Seconds of a number box: 0 for an empty or unusable one. */
const secondsOf = (e: Event) => {
  const value = Number.parseFloat((e.target as HTMLInputElement).value);
  return value > 0 ? value : 0;
};

/** The text elements of a clip row (PR, product name, price, CTA, body) and the button that adds one. */
export function renderClipTexts(c: EditClip, i: number, limits: EditLimits, view: ClipRowView) {
  const texts = c.texts ?? [];
  const { locked } = view;
  return html`<div class="flex flex-col gap-2 text-xs text-mute" data-texts>
    ${texts.map((t, at) => {
      const name = `テキスト ${at + 1}`;
      const update = (patch: Partial<TextElement>) => view.updateText(i, at, patch);
      return html`<fieldset class="flex flex-wrap items-end gap-3" data-text=${at}>
        <legend class="sr-only">${c.label} の${name}</legend>
        <label class="flex min-w-48 flex-1 flex-col gap-1 text-xs text-mute">
          ${name}（改行可）
          <textarea data-field="text" rows="2" maxlength=${limits.max_text_runes} class="text-sm ${FIELD}" .value=${live(t.text)} ?disabled=${locked} @change=${(e: Event) => update({ text: (e.target as HTMLTextAreaElement).value })}></textarea>
        </label>
        ${select('role', '役割', TEXT_ROLE_LABEL, t.role, locked, (role) => update({ role }))}
        ${select('position', '位置', TEXT_POSITION_LABEL, t.position, locked, (position) => update({ position }))}
        ${select('align', '揃え', TEXT_ALIGN_LABEL, t.align, locked, (align) => update({ align }))}
        <label class="flex flex-col gap-1 text-xs text-mute">
          表示開始（秒）
          <input type="number" data-field="text-start" step="0.1" min="0" class="w-24 text-sm ${FIELD}" .value=${live(String(t.start_seconds ?? 0))} ?disabled=${locked} @change=${(e: Event) => update({ start_seconds: secondsOf(e) })} />
        </label>
        <label class="flex flex-col gap-1 text-xs text-mute">
          表示時間（秒）
          <input type="number" data-field="text-duration" step="0.1" min="0" placeholder="最後まで" class="w-24 text-sm ${FIELD}" .value=${live(t.duration_seconds ? String(t.duration_seconds) : '')} ?disabled=${locked} @change=${(e: Event) => update({ duration_seconds: secondsOf(e) })} />
        </label>
        <button type="button" data-action="remove-text" aria-label="削除: ${c.label} の${name}" class="text-sm ${LINK_BUTTON}" ?disabled=${locked} @click=${() => view.removeText(i, at)}>削除</button>
      </fieldset>`;
    })}
    <button type="button" data-action="add-text" class="self-start text-sm ${LINK_BUTTON}" ?disabled=${locked || texts.length >= limits.max_texts} @click=${() => view.addText(i)}>テキストを追加</button>
  </div>`;
}
