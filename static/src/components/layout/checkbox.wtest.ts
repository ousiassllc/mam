import { expect } from '@open-wc/testing';

// Guide §4 "フォーム" (#1268): a checkbox is 18px, `--r-sm` (4px) with a 1px --mute edge, and checked it is filled with --accent; disabled is .5. Drawn
// with the real Tailwind CSS (web-test-runner.config.mjs builds it from src/css/app.css). The box of a card that is drawn as a button (sr-only) stays hidden.
describe('the checkbox (guide §4, #1268)', () => {
  let host: HTMLElement;
  let stylesheet: HTMLLinkElement;

  beforeEach(async function () {
    this.timeout(60_000); // the first request waits for the build of the CSS
    stylesheet = document.createElement('link');
    stylesheet.rel = 'stylesheet';
    stylesheet.href = '/__tailwind.css';
    const loaded = new Promise<void>((resolve, reject) => {
      stylesheet.onload = () => resolve();
      stylesheet.onerror = () => reject(new Error('the Tailwind CSS could not be built'));
    });
    document.head.append(stylesheet);
    await loaded;
    host = document.createElement('div');
    host.className = 'p-4';
    host.innerHTML = `
      <input id="off" type="checkbox"/>
      <input id="on" type="checkbox" checked/>
      <input id="disabled" type="checkbox" disabled/>
      <input id="card" type="checkbox" class="peer sr-only"/>`;
    document.body.append(host);
  });

  afterEach(() => {
    document.documentElement.removeAttribute('data-theme');
    host.remove();
    stylesheet.remove();
  });

  const style = (id: string) => getComputedStyle(host.querySelector<HTMLElement>(`#${id}`)!);
  const token = (name: string) => {
    const probe = document.createElement('span');
    probe.style.color = `var(${name})`;
    host.append(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return color;
  };

  it('is 18px with the small corner and the --mute edge', () => {
    const off = style('off');
    expect(off.width).to.equal('18px');
    expect(off.height).to.equal('18px');
    expect(off.borderTopWidth).to.equal('1px');
    expect(off.borderTopColor).to.equal(token('--mute'));
    expect(off.borderTopLeftRadius).to.equal('4px');
    expect(off.appearance).to.equal('none');
  });

  it('is filled with --accent when checked', () => {
    expect(style('on').backgroundColor).to.equal(token('--accent'));
    expect(style('on').borderTopColor).to.equal(token('--accent'));
    expect(style('off').backgroundColor).to.equal(token('--field'));
  });

  it('is half opacity and not-allowed when disabled', () => {
    expect(style('disabled').opacity).to.equal('0.5');
    expect(style('disabled').cursor).to.equal('not-allowed');
  });

  it('leaves the hidden box of a card hidden (the utility wins)', () => {
    expect(style('card').width).to.equal('1px');
    expect(style('card').height).to.equal('1px');
    expect(style('card').position).to.equal('absolute');
  });

  it('draws the tick only when checked, in both themes', () => {
    const tick = (id: string) => getComputedStyle(host.querySelector<HTMLElement>(`#${id}`)!, '::before');
    for (const theme of ['light', 'dark']) {
      document.documentElement.dataset.theme = theme;
      expect(tick('on').transform, theme).to.equal('matrix(1, 0, 0, 1, 0, 0)'); // scale(1)
      expect(tick('off').transform, theme).to.equal('matrix(0, 0, 0, 0, 0, 0)'); // scale(0): no tick
      expect(tick('on').backgroundColor, theme).to.equal(token('--bone'));
      expect(style('on').backgroundColor, theme).to.equal(token('--accent'));
      expect(style('off').borderTopColor, theme).to.equal(token('--mute'));
    }
  });
});
