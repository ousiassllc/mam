import { expect, waitUntil } from '@open-wc/testing';
import { sendKeys, sendMouse, setViewport } from '@web/test-runner-commands';
import { installScrim } from '../scrim/scrim';
import { initGentestInputs } from './inputs';

// The enlarged view of an input image (#1222, lightbox.ts), on the same markup and Tailwind CSS as inputs.wtest.ts.
describe('the enlarged view of an input image (spec/components/gentest-screen.md)', () => {
  let host: HTMLElement;
  let stylesheet: HTMLLinkElement;

  const q = <T extends HTMLElement>(s: string) => host.querySelector<T>(s)!;
  const rows = () => [...host.querySelectorAll<HTMLElement>('[data-gt-list] > [data-gt-ref]')];
  const dialog = () => q<HTMLDialogElement>('[data-gt-lightbox]');
  const image = () => q<HTMLImageElement>('[data-gt-lightbox-image]');
  const count = () => q('[data-gt-lightbox-count]').textContent;
  const prev = () => q<HTMLButtonElement>('[data-gt-lightbox-step="-1"]');
  const next = () => q<HTMLButtonElement>('[data-gt-lightbox-step="1"]');
  const thumb = (i: number) => rows()[i]!.querySelector<HTMLButtonElement>('[data-gt-zoom]')!;
  const srcOf = (i: number) => rows()[i]!.querySelector('img')!.src;
  const closed = () => waitUntil(() => !dialog().open, 'the dialog did not close');

  before(() => installScrim());

  beforeEach(async function () {
    this.timeout(60_000);
    stylesheet = document.createElement('link');
    stylesheet.rel = 'stylesheet';
    stylesheet.href = '/__tailwind.css';
    const loaded = new Promise<void>((resolve, reject) => {
      stylesheet.onload = () => resolve();
      stylesheet.onerror = () => reject(new Error('the Tailwind CSS could not be built'));
    });
    document.head.append(stylesheet);
    await loaded;
    await setViewport({ width: 800, height: 900 });
    const html = await (await fetch('/src/components/testdata/layout-gentest-refs.html')).text();
    host = document.createElement('div');
    host.style.padding = '16px';
    host.innerHTML = html;
    document.body.append(host);
    initGentestInputs(host);
  });

  afterEach(() => {
    host.remove();
    stylesheet.remove();
  });

  it('shows the place of the image, moves in the order of the thumbnails and stops at both ends', () => {
    thumb(0).click();
    expect(count()).to.equal('1 / 3');
    expect(q('[data-gt-lightbox-count]').getAttribute('aria-live')).to.equal('polite');
    expect(image().alt, 'the enlarged image is named like its thumbnail').to.equal(
      thumb(0).getAttribute('data-tooltip'),
    );
    expect(image().alt).to.not.equal('');
    expect(prev().disabled).to.equal(true);
    next().click();
    expect(count()).to.equal('2 / 3');
    expect(image().src).to.equal(srcOf(1));
    expect(prev().disabled).to.equal(false);
    next().focus();
    next().click();
    expect(count()).to.equal('3 / 3');
    expect(next().disabled).to.equal(true);
    expect(document.activeElement, 'the focus stays in the dialog when its button is disabled').to.equal(prev());
  });

  it('moves with the arrow keys and does not loop', async () => {
    thumb(1).click();
    await sendKeys({ press: 'ArrowRight' });
    await sendKeys({ press: 'ArrowRight' });
    expect(count()).to.equal('3 / 3');
    await sendKeys({ press: 'ArrowLeft' });
    await sendKeys({ press: 'ArrowLeft' });
    await sendKeys({ press: 'ArrowLeft' });
    expect(count()).to.equal('1 / 3');
    expect(image().src).to.equal(srcOf(0));
  });

  it('has no buttons for one image', () => {
    rows()[2]!.querySelector<HTMLButtonElement>('[data-gt-remove]')!.click();
    rows()[1]!.querySelector<HTMLButtonElement>('[data-gt-remove]')!.click();
    thumb(0).click();
    expect(count()).to.equal('1 / 1');
    expect(prev().checkVisibility()).to.equal(false);
    expect(next().checkVisibility()).to.equal(false);
  });

  for (const [way, close] of [
    ['the close button', () => q<HTMLButtonElement>('[data-gt-lightbox-close]').click()],
    ['a click on the image', () => image().click()],
    ['Esc', () => sendKeys({ press: 'Escape' })],
    ['a click outside', () => sendMouse({ type: 'click', position: [2, 2] })],
  ] as const) {
    it(`closes by ${way} and gives the focus back to the thumbnail that opened it`, async () => {
      thumb(1).click();
      next().click();
      await close();
      await closed();
      await waitUntil(() => document.activeElement === thumb(1), 'the focus did not return');
    });
  }

  it('keeps a large image wholly inside the screen', async () => {
    await setViewport({ width: 600, height: 400 });
    const canvas = document.createElement('canvas');
    canvas.width = 3000;
    canvas.height = 4000;
    rows()[0]!.querySelector('img')!.src = canvas.toDataURL();
    thumb(0).click();
    await image().decode();
    const box = image().getBoundingClientRect();
    expect(box.height).to.be.greaterThan(100);
    expect(box.bottom).to.be.at.most(400);
    expect(box.right).to.be.at.most(600);
    expect(dialog().scrollHeight).to.be.at.most(dialog().clientHeight);
  });
});
