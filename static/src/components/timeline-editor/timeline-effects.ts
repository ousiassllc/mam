import { html } from 'lit';
import { live } from 'lit/directives/live.js';
import type { EditClip } from '../lib/edit-model';
import {
  ANIMATION_LABEL,
  commonAnimation,
  MOTION_LABEL,
  OVERLAY_LABEL,
  TONE_LABEL,
  withOverlayKind,
  type Look,
  type MotionType,
  type Overlay,
  type TextAnimation,
  type TimelineStyle,
} from '../lib/edit/effects';
import type { ClipRowView } from './timeline-clip';

const FIELD =
  'rounded-md border border-mute bg-surface px-2 py-1 text-ink disabled:cursor-not-allowed disabled:opacity-50 focus-visible:focus-ring';

function select<V extends string>(
  field: string,
  label: string,
  options: Partial<Record<V, string>>,
  value: V,
  disabled: boolean,
  change: (value: V) => void,
) {
  return html`<label class="flex flex-col gap-1 text-xs text-mute">
    ${label}
    <select data-field=${field} class="text-sm ${FIELD}" ?disabled=${disabled} @change=${(e: Event) => change((e.target as HTMLSelectElement).value as V)}>
      ${(Object.keys(options) as V[]).map((v) => html`<option value=${v} .selected=${live(v === value)}>${options[v]}</option>`)}
    </select>
  </label>`;
}

/** A strength from 0 to 1. */
function share(field: string, label: string, value: number, disabled: boolean, change: (value: number) => void) {
  return html`<label class="flex flex-col gap-1 text-xs text-mute">
    ${label}（0〜1）
    <input type="number" data-field=${field} step="0.05" min="0" max="1" class="w-24 text-sm ${FIELD}" .value=${live(String(value))} ?disabled=${disabled} @change=${(
      e: Event,
    ) => {
      const n = Number.parseFloat((e.target as HTMLInputElement).value);
      change(Number.isFinite(n) ? Math.min(Math.max(n, 0), 1) : 0);
    }} />
  </label>`;
}

/** The effects of a clip row: its camera move, how its text elements appear and whether it is the end card. */
export function renderClipEffects(c: EditClip, i: number, view: ClipRowView) {
  const { locked } = view;
  const texts = c.texts ?? [];
  const animation = commonAnimation(texts);
  // Text elements that differ are shown as such and stay until one animation is chosen for all.
  const animations: Partial<Record<TextAnimation | 'mixed', string>> =
    animation === null ? { mixed: '（要素ごとに異なる）', ...ANIMATION_LABEL } : ANIMATION_LABEL;
  return html`<div class="flex flex-wrap items-end gap-3" data-effects>
    ${select<MotionType | 'none'>('motion', 'モーション', MOTION_LABEL, c.motion?.type ?? 'none', locked, (type) => view.motion(i, type))}
    ${select<TextAnimation | 'mixed'>(
      'text-animation',
      'テキストの登場',
      animations,
      animation ?? 'mixed',
      locked || texts.length === 0,
      (v) => {
        if (v !== 'mixed') view.animation(i, v);
      },
    )}
    <label class="flex items-center gap-2 text-xs text-mute">
      <input type="checkbox" data-field="end-card" class="focus-visible:focus-ring" .checked=${live(c.end_card ?? false)} ?disabled=${locked} @change=${(e: Event) => view.endCard(i, (e.target as HTMLInputElement).checked)} />
      エンドカード
    </label>
  </div>`;
}

/** The look, the overlay and the caption animation of the whole timeline. */
export function renderStyleControls(style: TimelineStyle, locked: boolean, change: (next: TimelineStyle) => void) {
  const { look, overlay } = style;
  const setLook = (patch: Partial<Look>) => change({ ...style, look: { ...look, ...patch } });
  const setOverlay = (next: Overlay) => change({ ...style, overlay: next });
  return html`<fieldset class="flex flex-wrap items-end gap-3 rounded-lg border border-border bg-card p-3" data-style>
    <legend class="text-xs text-mute">全体の演出${style.preset ? `（プリセット: ${style.preset}）` : ''}</legend>
    ${share('look-color', 'ルックの色', look.color, locked, (color) => setLook({ color }))}
    ${select('look-tone', '色味', TONE_LABEL, look.tone, locked || look.color === 0, (tone) => setLook({ tone }))}
    ${share('look-vignette', '周辺減光', look.vignette, locked, (vignette) => setLook({ vignette }))}
    ${share('look-glow', 'グロウ', look.glow, locked, (glow) => setLook({ glow }))}
    ${select('overlay-kind', 'オーバーレイ', OVERLAY_LABEL, overlay.kind, locked, (kind) => setOverlay(withOverlayKind(overlay, kind)))}
    ${share('overlay-intensity', 'オーバーレイの強さ', overlay.intensity, locked || overlay.kind === 'none', (intensity) => setOverlay({ ...overlay, intensity }))}
    ${select('caption-animation', '字幕の登場', ANIMATION_LABEL, style.caption_animation, locked, (caption_animation) => change({ ...style, caption_animation }))}
  </fieldset>`;
}
