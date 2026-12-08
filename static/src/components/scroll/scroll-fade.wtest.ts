import { expect } from '@open-wc/testing';
import '../../main';

// A scrolling box with data-scroll-fade carries data-fade-start while there is more above what it shows and data-fade-end while there is more below (scroll-fade.css draws the fades from them; the test page has no stylesheet, so the attributes are what is checked).
describe('the fade of a scrolling box (data-scroll-fade)', () => {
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

  it('has the top fade only once scrolled away from the top, and the bottom one only until the end', async () => {
    await mount(300);
    expect(box.hasAttribute('data-fade-start')).to.equal(false); // at the top: no top fade

    box.scrollTop = 50;
    await settle();
    expect(box.hasAttribute('data-fade-start')).to.equal(true);
    expect(box.hasAttribute('data-fade-end')).to.equal(true); // in the middle: both

    box.scrollTop = box.scrollHeight;
    await settle();
    expect(box.hasAttribute('data-fade-start')).to.equal(true);
    expect(box.hasAttribute('data-fade-end')).to.equal(false); // at the end: the top one only

    box.scrollTop = 0;
    await settle();
    expect(box.hasAttribute('data-fade-start')).to.equal(false);
  });

  describe('data-scroll-peek', () => {
    let frame: HTMLElement;
    const mountPeek = async (frameHeight: number) => {
      frame = document.createElement('div');
      frame.style.cssText = `height:${frameHeight}px`;
      frame.innerHTML = `<div data-scroll-fade data-scroll-peek style="overflow-y:auto;font-size:20px"><ul style="margin:0;padding:0;list-style:none;display:flex;flex-direction:column;gap:8px">${'<li style="height:40px"></li>'.repeat(10)}</ul></div>`;
      document.body.append(frame);
      box = frame.firstElementChild as HTMLElement;
      document.dispatchEvent(new CustomEvent('htmx:load'));
      await settle();
    };
    afterEach(() => frame.remove());

    it('shows whole entries and only the top of the next one, with the fade on that top', async () => {
      await mountPeek(200); // pitch 48, peek 1.4 * 20 = 28: 3 whole entries (144) + 28 = 172 of the 200
      expect(box.getBoundingClientRect().height).to.equal(172);
      expect(box.style.getPropertyValue('--fade-size')).to.equal('28px');
      expect(box.hasAttribute('data-fade-end')).to.equal(true);
    });

    it('follows a frame that gets lower, and lets go when the list fits whole', async () => {
      await mountPeek(200);
      frame.style.height = '250px'; // 4 whole (192) + 28 = 220
      await settle();
      expect(box.getBoundingClientRect().height).to.equal(220);
      frame.style.height = '600px'; // the 10 entries (472) fit
      await settle();
      expect(box.style.height).to.equal('');
      expect(box.hasAttribute('data-fade-end')).to.equal(false);
    });
  });
});
