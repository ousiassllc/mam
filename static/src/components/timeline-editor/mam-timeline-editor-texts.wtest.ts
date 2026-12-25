import { expect, waitUntil } from '@open-wc/testing';
import { stubFetch } from '../testdata/fakes';
import { API, clip, editor, installChrome, timeline } from './timeline-fixtures';

function type(input: HTMLTextAreaElement | HTMLSelectElement, value: string): void {
  input.value = value;
  input.dispatchEvent(new Event('change', { bubbles: true }));
}

describe('mam-timeline-editor text elements', () => {
  let stub: ReturnType<typeof stubFetch>;
  let chrome: ReturnType<typeof installChrome>;
  beforeEach(() => (chrome = installChrome()));
  afterEach(() => {
    stub.restore();
    chrome.restore();
  });

  it('adds a text element, moves a PR notice to the top and saves it', async () => {
    stub = stubFetch({
      [`GET ${API}`]: { body: timeline('e1', [clip('a', 0, 4)]) },
      'PUT /edit-timelines/e1': { status: 200 },
    });
    const el = await editor();
    (el.querySelector('[data-action="add-text"]') as HTMLButtonElement).click();
    await waitUntil(() => el.querySelector('[data-text="0"]') !== null);

    type(el.querySelector('[data-field="text"]') as HTMLTextAreaElement, 'PR\n広告');
    const role = el.querySelector('[data-field="text-role"]') as HTMLSelectElement;
    role.value = 'pr';
    role.dispatchEvent(new Event('change', { bubbles: true }));
    await waitUntil(() => (el.querySelector('[data-field="text-position"]') as HTMLSelectElement).value === 'top');
    (el.querySelector('[data-action="save"]') as HTMLButtonElement).click();
    await waitUntil(() => stub.requests.some((r) => r.method === 'PUT'));

    const sent = (stub.requests.find((r) => r.method === 'PUT')!.body as { clips: Array<Record<string, unknown>> })
      .clips;
    expect(sent[0]!.texts).to.deep.equal([{ role: 'pr', text: 'PR\n広告', position: 'top', align: 'center' }]);
  });
});
