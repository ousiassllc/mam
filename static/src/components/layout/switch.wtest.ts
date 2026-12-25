import { expect } from '@open-wc/testing';
import { sendKeys } from '@web/test-runner-commands';

// #1220: a switch is a 36×20 fully round track with a 14px thumb; off is --accent-soft with a --border edge, on is --accent with a --bone thumb at the right,
// disabled is .4. It stays a checkbox (Space toggles it, the form posts it) and checkbox.css does not draw it. Drawn with the real Tailwind CSS.
describe('the switch (#1220)', () => {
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
    host = document.createElement('form');
    host.className = 'p-4';
    host.innerHTML = `
      <input id="off" type="checkbox" role="switch" name="translate" value="1"/>
      <input id="on" type="checkbox" role="switch" checked/>
      <input id="disabled" type="checkbox" role="switch" disabled/>`;
    document.body.append(host);
  });

  afterEach(() => {
    document.documentElement.removeAttribute('data-theme');
    host.remove();
    stylesheet.remove();
  });

  const input = (id: string) => host.querySelector<HTMLInputElement>(`#${id}`)!;
  const style = (id: string) => getComputedStyle(input(id));
  const thumb = (id: string) => getComputedStyle(input(id), '::before');
  const token = (name: string) => {
    const probe = document.createElement('span');
    probe.style.color = `var(${name})`;
    host.append(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return color;
  };

  it('is a 36×20 round track with a 14px thumb', () => {
    const off = style('off');
    expect([off.width, off.height]).to.deep.equal(['36px', '20px']);
    expect(Number.parseFloat(off.borderTopLeftRadius)).to.be.at.least(10);
    expect([thumb('off').width, thumb('off').height]).to.deep.equal(['14px', '14px']);
    expect(off.appearance).to.equal('none');
  });

  it('takes its colours and the side of the thumb from the state, in both themes', () => {
    for (const theme of ['light', 'dark']) {
      document.documentElement.dataset.theme = theme;
      expect(style('off').backgroundColor, theme).to.equal(token('--accent-soft'));
      expect(style('off').borderTopColor, theme).to.equal(token('--border'));
      expect(style('on').backgroundColor, theme).to.equal(token('--accent'));
      expect(thumb('on').backgroundColor, theme).to.equal(token('--bone'));
      expect(thumb('off').left, theme).to.equal('2px');
      expect(thumb('on').left, theme).to.equal('18px');
    }
  });

  it('is .4 and not-allowed when disabled', () => {
    expect(style('disabled').opacity).to.equal('0.4');
    expect(style('disabled').cursor).to.equal('not-allowed');
  });

  it('is toggled by Space and posts its name and value', async () => {
    input('off').focus();
    await sendKeys({ press: 'Space' });
    expect(input('off').checked).to.equal(true);
    expect(new FormData(host as HTMLFormElement).get('translate')).to.equal('1');
  });
});
