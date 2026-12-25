/** The transitions of the Edit Timeline (domain/editfx): their names in the API and on the screen. */

export type TransitionType =
  | 'cut'
  | 'fade'
  | 'fade_black'
  | 'dissolve'
  | 'slide_left'
  | 'slide_right'
  | 'slide_up'
  | 'smooth_left'
  | 'smooth_right'
  | 'fade_white'
  | 'zoom_in'
  | 'hblur'
  | 'cover_left';

export const TRANSITION_LABEL: Record<TransitionType, string> = {
  cut: 'カット',
  fade: 'フェード',
  fade_black: '暗転',
  dissolve: 'ディゾルブ',
  slide_left: 'スライド（左へ）',
  slide_right: 'スライド（右へ）',
  slide_up: 'スライド（上へ）',
  smooth_left: 'なめらか（左へ）',
  smooth_right: 'なめらか（右へ）',
  fade_white: '白転',
  zoom_in: 'ズームイン',
  hblur: '横ブラー',
  cover_left: 'カバー（左へ）',
};
