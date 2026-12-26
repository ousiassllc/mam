import {
  addText,
  captionProblem,
  removeText,
  setCaption,
  setTransition,
  setTrim,
  trimProblem,
  updateText,
  type EditClip,
  type EditLimits,
} from '../lib/edit-model';
import { withMotion } from '../lib/edit/effects';
import type { ClipRowView } from './timeline-clip';

/** What the edits of a clip row need of the editor. */
export interface EditHost {
  /** The clips at the time of the edit (an edit can arrive before the row is rendered again). */
  clips(): EditClip[];
  limits: EditLimits;
  /** Takes the edited clips (`clips` itself when nothing changed) and renders again. */
  change(next: EditClip[]): void;
  /** Says why an edit is refused and renders the accepted value again. */
  refuse(clip: EditClip, problem: string): void;
  /** Keeps a refused caption in its box so it can be shortened, until the next edit or load. */
  keepDraft(index: number, text: string): void;
}

/** The edits of the fields of a clip row. */
export function clipEdits(
  host: EditHost,
): Pick<
  ClipRowView,
  'trim' | 'transition' | 'caption' | 'addText' | 'updateText' | 'removeText' | 'motion' | 'animation' | 'endCard'
> {
  const { limits } = host;
  const replace = (index: number, edit: (clip: EditClip) => EditClip) =>
    host.change(host.clips().map((c, i) => (i === index ? edit(c) : c)));
  return {
    trim(index, field, input) {
      const clip = host.clips()[index];
      if (!clip) return;
      const value = Number.parseFloat(input.value);
      const inPoint = field === 'in' ? value : clip.in_point;
      const outPoint = field === 'out' ? value : clip.out_point;
      const problem = trimProblem(clip, inPoint, outPoint, limits);
      if (problem) host.refuse(clip, problem);
      else host.change(setTrim(host.clips(), index, inPoint, outPoint, limits));
    },
    transition(index, type, raw) {
      const clip = host.clips()[index];
      if (!clip) return;
      const seconds = raw !== undefined ? Number.parseFloat(raw) : clip.transition.seconds || 0.5;
      host.change(setTransition(host.clips(), index, type, Number.isFinite(seconds) ? seconds : 0.5, limits));
    },
    caption(index, input) {
      const clip = host.clips()[index];
      if (!clip) return;
      const problem = captionProblem(input.value, limits);
      if (problem) {
        host.keepDraft(index, input.value);
        host.refuse(clip, problem);
        return;
      }
      host.change(setCaption(host.clips(), index, input.value, limits));
    },
    addText: (index) => host.change(addText(host.clips(), index, limits)),
    updateText: (index, at, patch) => host.change(updateText(host.clips(), index, at, patch)),
    removeText: (index, at) => host.change(removeText(host.clips(), index, at)),
    motion: (index, type) => replace(index, (c) => withMotion(c, type)),
    animation: (index, animation) =>
      replace(index, (c) => ({
        ...c,
        texts: (c.texts ?? []).map((text) => {
          if (text.role === 'pr') return text; // the PR mark is on screen from the first frame
          const { animation: _, ...t } = text;
          return animation ? { ...t, animation } : t;
        }),
      })),
    endCard: (index, on) => replace(index, (c) => ({ ...c, end_card: on })),
  };
}
