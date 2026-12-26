import { expect, waitUntil } from '@open-wc/testing';
import './mam-timeline-editor';
import { stubFetch } from '../testdata/fakes';
import { API, editor, installChrome, three, timeline } from './timeline-fixtures';

describe('<mam-timeline-editor> effects', () => {
  let chrome: ReturnType<typeof installChrome>;
  beforeEach(() => (chrome = installChrome()));
  afterEach(() => chrome.restore());

  it('saves the motion, text animation, end card, look and overlay the user chose', async () => {
    const clips = three();
    clips[0] = {
      ...clips[0]!,
      texts: [
        { role: 'pr', text: 'PR', position: 'top', align: 'center' },
        { role: 'body', text: 'a', position: 'bottom', align: 'center' },
      ],
    };
    const body = timeline('v1', clips, {
      style: {
        preset: 'clean',
        look: { color: 0.3, vignette: 0, glow: 0, tone: '' },
        overlay: { kind: 'none', intensity: 0 },
        rich_text: true,
        caption_animation: 'fade',
      },
    });
    const fetch = stubFetch({ [`GET ${API}`]: { body }, 'PUT /edit-timelines/v1': { status: 204 } });
    try {
      const el = await editor();
      const set = async (selector: string, value: string) => {
        const field = el.querySelector<HTMLInputElement | HTMLSelectElement>(selector)!;
        field.value = value;
        field.dispatchEvent(new Event('change'));
        await el.updateComplete; // a user sees the new value before the next choice
      };
      await set('[data-clip="a"] [data-field="motion"]', 'pan_left');
      await set('[data-clip="a"] [data-field="text-animation"]', 'pop');
      el.querySelector<HTMLInputElement>('[data-clip="c"] [data-field="end-card"]')!.click();
      await set('[data-field="look-vignette"]', '0.5');
      await set('[data-field="overlay-kind"]', 'bokeh');
      await el.updateComplete;
      el.querySelector<HTMLButtonElement>('[data-action="save"]')!.click();
      await waitUntil(() => fetch.requests.some((r) => r.method === 'PUT'), 'nothing was saved');
      const saved = fetch.requests.find((r) => r.method === 'PUT')!.body as {
        style: unknown;
        clips: Record<string, unknown>[];
      };
      expect(saved.style).to.deep.equal({
        look: { color: 0.3, vignette: 0.5, glow: 0, tone: '' },
        overlay: { kind: 'bokeh', intensity: 0.3 },
        caption_animation: 'fade',
      });
      expect(saved.clips[0]!.motion).to.deep.equal({ type: 'pan_left', amount: 0.1, easing: 'smooth' });
      const [pr, body_] = saved.clips[0]!.texts as { animation?: string }[];
      expect(pr!.animation, 'the PR mark is shown at once').to.equal(undefined);
      expect(body_!.animation).to.equal('pop');
      expect(el.querySelector<HTMLSelectElement>('[data-clip="a"] [data-field="text-animation"]')!.value).to.equal(
        'pop',
      );
      expect(saved.clips[2]!.end_card).to.equal(true);
    } finally {
      fetch.restore();
    }
  });
});
