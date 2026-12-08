import { expect } from '@open-wc/testing';
import { choose, markCurrent, syncCloseGround } from './model-pick';

// #1011: a model is chosen in the picker by a tap on its card; the card sets the values it carries (data-mp-values) in the hidden inputs of the field and the field then
// shows the card. The card of the model that is in the field looks chosen in the picker.
describe('the model picker puts the model of a card into its field (#1011)', () => {
  let host: HTMLElement;

  const FIELD = `<div data-model-pick-field>
    <input type="hidden" name="primary.provider" value="openai" data-mp-from="provider">
    <input type="hidden" name="primary.model" value="gpt-5" data-mp-from="model">
    <button type="button"><span data-mp-current><span data-testid="shown">gpt-5</span></span></button>
  </div>`;
  const card = (provider: string, model: string) =>
    `<button type="button" data-mp-choose data-mp-values='${JSON.stringify({ provider, model })}' class="border-border bg-card"><span data-testid="name">${model}</span></button>`;

  const field = () => host.querySelector<HTMLElement>('[data-model-pick-field]')!;
  const value = (name: string) => host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!.value;

  beforeEach(() => {
    host = document.createElement('div');
    host.innerHTML = `${FIELD}<div id="body">${card('openai', 'gpt-5')}${card('anthropic', 'claude-x')}</div>`;
    document.body.append(host);
  });

  afterEach(() => host.remove());

  it('sets every input of the field from the card, shows the card and tells the form it changed', () => {
    let changed = 0;
    field().addEventListener('change', () => changed++);

    const [, second] = [...host.querySelectorAll<HTMLElement>('[data-mp-choose]')] as [HTMLElement, HTMLElement];
    choose(second, field());

    expect(value('primary.provider')).to.equal('anthropic');
    expect(value('primary.model')).to.equal('claude-x');
    expect(host.querySelector('[data-mp-current]')!.textContent).to.equal('claude-x');
    expect(changed).to.equal(1);
  });

  it('marks only the card of the model that is in the field, and looks chosen', () => {
    const cards = [...host.querySelectorAll<HTMLElement>('[data-mp-choose]')] as [HTMLElement, HTMLElement];

    markCurrent(host.querySelector('#body')!, field());

    expect(cards[0].getAttribute('aria-pressed')).to.equal('true');
    expect(cards[0].classList.contains('border-accent')).to.equal(true);
    expect(cards[0].classList.contains('border-border')).to.equal(false);
    expect(cards[1].getAttribute('aria-pressed')).to.equal('false');
    expect(cards[1].classList.contains('border-border')).to.equal(true);
  });
});

// The close button sticks to the top of the scrolling dialog; it gets the glass only while a card or the bar really lies under it.
describe('the close button of the picker has a ground only while content passes under it', () => {
  let dlg: HTMLDialogElement;
  const close = () => dlg.querySelector<HTMLElement>('[data-mp-close]')!;

  beforeEach(() => {
    dlg = document.createElement('dialog');
    dlg.setAttribute('open', '');
    dlg.style.cssText = 'position:fixed;top:0;left:0;margin:0;padding:0;width:400px;height:300px;overflow-y:auto;';
    dlg.innerHTML = `
      <div style="position:sticky;top:0;height:0"><button type="button" data-mp-close style="position:absolute;right:12px;top:12px;width:28px;height:28px"></button></div>
      <div style="padding:24px">
        <h2 style="height:28px;padding-right:32px;margin:0">title</h2>
        <div data-model-pick-bar style="height:40px;margin-top:16px"></div>
        <ul data-mp-cards style="margin:16px 0 0;padding:0;list-style:none">
          ${'<li style="height:100px;margin-bottom:12px"></li>'.repeat(6)}
        </ul>
      </div>`;
    document.body.append(dlg);
  });

  afterEach(() => dlg.remove());

  it('has none at the top: only the empty padding and the title (which stops short of it) are there', () => {
    syncCloseGround(dlg);
    expect(close().dataset.under).to.equal('false');
  });

  it('has it once the bar or a card has been scrolled up under the button', () => {
    dlg.scrollTop = 80;
    syncCloseGround(dlg);
    expect(close().dataset.under).to.equal('true');

    dlg.scrollTop = 300;
    syncCloseGround(dlg);
    expect(close().dataset.under).to.equal('true');
  });
});
