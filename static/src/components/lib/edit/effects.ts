/**
 * The effects of the Edit Timeline the editor changes (domain/editfx): the camera move, the text animation and the end
 * card of a clip, and the look, the overlay and the caption animation of the whole timeline.
 */

export type MotionType = 'push_in' | 'pull_out' | 'pan_left' | 'pan_right';

/** The slow camera move of a clip's picture. */
export interface ClipMotion {
  type: MotionType;
  amount: number;
  easing: 'smooth' | 'linear';
}

export const MOTION_LABEL: Record<MotionType | 'none', string> = {
  none: 'なし',
  push_in: '寄り（push in）',
  pull_out: '引き（pull out）',
  pan_left: '左へパン',
  pan_right: '右へパン',
};

/** How a text appears ('' at once). */
export type TextAnimation = '' | 'fade' | 'slide_up' | 'pop';

export const ANIMATION_LABEL: Record<TextAnimation, string> = {
  '': 'なし',
  fade: 'フェード',
  slide_up: '下から',
  pop: 'ポップ',
};

export interface Look {
  color: number;
  vignette: number;
  glow: number;
  tone: '' | 'warm' | 'cool';
}

export const TONE_LABEL: Record<Look['tone'], string> = { '': '中立', warm: '暖色', cool: '寒色' };

export interface Overlay {
  kind: 'none' | 'light_leak' | 'bokeh' | 'sparkle';
  intensity: number;
}

export const OVERLAY_LABEL: Record<Overlay['kind'], string> = {
  none: 'なし',
  light_leak: '光漏れ',
  bokeh: '玉ボケ',
  sparkle: 'きらめき',
};

/** The strength the server gives an overlay that does not say. */
const DEFAULT_OVERLAY_INTENSITY = 0.3;
/** The amount the server gives a motion that does not say. */
const DEFAULT_MOTION_AMOUNT = 0.1;

/** The `style` of GET /api/v1/projects/:id/edit-timeline. */
export interface TimelineStyle {
  /** The Style Preset the Rough Cut applied ('' for none). */
  preset: string;
  look: Look;
  overlay: Overlay;
  rich_text: boolean;
  caption_animation: TextAnimation;
}

/** The part of the style the editor saves; the rest stays as it is on the server. */
export function stylePayload({ look, overlay, caption_animation }: TimelineStyle) {
  return { look, overlay, caption_animation };
}

/** A clip with the move `type` ('none' takes it away), keeping the amount and the easing of the one it had. */
export function withMotion<C extends { motion?: ClipMotion }>(clip: C, type: MotionType | 'none'): C {
  const { motion, ...rest } = clip;
  if (type === 'none') return rest as C;
  return { ...clip, motion: { amount: DEFAULT_MOTION_AMOUNT, easing: 'smooth', ...motion, type } };
}

/** The animation all text elements of a clip have, or null when they differ. The PR mark is always shown at once, so it does not count. */
export function commonAnimation(texts: { role: string; animation?: TextAnimation }[]): TextAnimation | null {
  const entering = texts.filter((t) => t.role !== 'pr');
  const first = entering[0]?.animation ?? '';
  return entering.every((t) => (t.animation ?? '') === first) ? first : null;
}

/** An overlay of another kind: one that had no strength gets the default. */
export function withOverlayKind(overlay: Overlay, kind: Overlay['kind']): Overlay {
  return { kind, intensity: kind === 'none' ? 0 : overlay.intensity || DEFAULT_OVERLAY_INTENSITY };
}
