import { expect } from '@open-wc/testing';
import '../../main';

// A scrolling box with data-scroll-fade carries data-fade-end while there is more below what it shows (scroll-fade.css draws the fade from it; the test page has no stylesheet, so the attribute is what is checked).
describe('the bottom fade of a scrolling box (data-scroll-fade)', () => {
  let box: HTMLElement;
  const settle = () =>
    new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));

  const mount = async (height: number) => {
    box = document.createElement('div');
    box.setAttribute('data-scroll-fade', '');
    box.style.cssText = `height:${height}px;overflow-y:auto`;
    box.innerHTML = `<ul style="margin:0;padding:0;list-style:none">${'<li style="height:40px"></li>'.repeat(10)}</ul>`;
    document.body.append(box);
    document.dispatchEvent(new CustomEvent('htmx:load'));
    await settle();
  };

  afterEach(() => box.remove());

  it('fades while cut at the bottom, and not when the content fits', async () => {
    await mount(300);
    expect(box.hasAttribute('data-fade-end')).to.equal(true);

    box.style.height = '500px';
    await settle();
    expect(box.hasAttribute('data-fade-end')).to.equal(false);
  });

  it('loses the fade when scrolled to the end', async () => {
    await mount(300);
    box.scrollTop = box.scrollHeight;
    await settle();
    expect(box.hasAttribute('data-fade-end')).to.equal(false);
  });
});
