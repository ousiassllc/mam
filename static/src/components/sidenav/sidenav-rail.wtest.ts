import { expect, nextFrame, waitUntil } from '@open-wc/testing';
import { setViewport } from '@web/test-runner-commands';
import '../../main';

// The folded menu (the rail) in a low window, with the real markup (backend/internal/web/layout_fixture_test.go) and the real
// Tailwind CSS: the vertical scrollbar never cuts an icon, also a native bar as wide as the one of Windows (#1315).
const TESTDATA = '/src/components/testdata/';

/** The width of a classic Windows scrollbar; the app's own is 8px. */
const WIDE_BAR = '*::-webkit-scrollbar { width: 17px !important; }';

describe('side menu rail: the scrollbar never lies on the icons (#1315)', () => {
  let host: HTMLElement;
  let styles: HTMLElement[] = [];

  const nav = () => host.querySelector<HTMLElement>('nav')!;
  const box = () => host.querySelector<HTMLElement>('[data-testid="sidenav-scroll"]')!;

  async function show(fixture: string, folded: boolean): Promise<void> {
    host = document.createElement('div');
    host.innerHTML = `<div class="flex h-screen">${await (await fetch(TESTDATA + fixture)).text()}</div>`;
    host.querySelector('nav')!.dataset.folded = String(folded);
    document.body.append(host);
    document.dispatchEvent(new Event('htmx:load'));
    await nextFrame();
    await nextFrame();
  }

  function expectWholeIcons(barWidth: number): void {
    const scroller = box();
    expect(scroller.scrollHeight, 'the menu fits: there is no scrollbar to test').to.be.greaterThan(
      scroller.clientHeight,
    );
    expect(scroller.offsetWidth - scroller.clientWidth, 'the width of the bar').to.equal(barWidth);
    const left = scroller.getBoundingClientRect().left;
    for (const item of scroller.querySelectorAll<HTMLElement>('[data-testid="sidenav-item"]')) {
      const icon = item.querySelector('svg')!.getBoundingClientRect();
      const link = item.getBoundingClientRect();
      expect(icon.width, `${item.title}: icon width`).to.equal(20);
      expect(icon.left, `${item.title}: cut on the left`).to.be.at.least(Math.max(left, link.left));
      expect(icon.right, `${item.title}: under the scrollbar or cut`).to.be.at.most(
        Math.min(left + scroller.clientWidth, link.right),
      );
    }
    const inner = scroller.querySelector<HTMLElement>('[data-testid="sidenav-mm-scroll"]');
    if (inner) expect(inner.offsetWidth - inner.clientWidth, 'a second bar inside the rail').to.equal(0);
  }

  beforeEach(async function () {
    // The first request waits for the build of the CSS (a few seconds on a busy machine).
    this.timeout(60_000);
    const stylesheet = document.createElement('link');
    stylesheet.rel = 'stylesheet';
    stylesheet.href = '/__tailwind.css';
    const loaded = new Promise<void>((resolve, reject) => {
      stylesheet.onload = () => resolve();
      stylesheet.onerror = () => reject(new Error('the Tailwind CSS could not be built'));
    });
    document.head.append(stylesheet);
    styles = [stylesheet];
    await loaded;
    await setViewport({ width: 1024, height: 300 });
  });

  afterEach(() => {
    host?.remove();
    for (const style of styles) style.remove();
  });

  it('keeps the icon of the button that opens the menu whole', async () => {
    await show('layout-sidenav.html', true);

    const button = nav().querySelector<HTMLElement>('[data-sidenav-toggle]')!;
    const icon = [...button.querySelectorAll('svg')].map((s) => s.getBoundingClientRect()).find((r) => r.width > 0)!;
    const frame = button.getBoundingClientRect();
    expect(icon.width).to.equal(20);
    expect(icon.left).to.be.at.least(frame.left);
    expect(icon.right, 'cut by the button').to.be.at.most(frame.right);
  });

  for (const fixture of ['layout-sidenav.html', 'layout-sidenav-mm.html']) {
    for (const barWidth of [8, 17]) {
      it(`${fixture}: keeps every icon whole beside a ${barWidth}px bar`, async () => {
        if (barWidth === 17) {
          const wide = document.createElement('style');
          wide.textContent = WIDE_BAR;
          document.head.append(wide);
          styles.push(wide);
        }
        await show(fixture, true);

        expectWholeIcons(barWidth);
      });
    }
  }

  it('marks the box of the rail as scrolled only while it is scrolled, so that its bar shows only then', async () => {
    await show('layout-sidenav.html', true);
    expect(box().hasAttribute('data-scrolling'), 'marked at rest').to.be.false;

    box().scrollTop = 40;

    await waitUntil(() => box().hasAttribute('data-scrolling'), 'a scroll does not mark the box');
    await waitUntil(() => !box().hasAttribute('data-scrolling'), 'the mark stays after the scroll', { timeout: 3000 });
  });

  it('drops the height of the second level of the open menu when it is folded', async () => {
    await setViewport({ width: 1024, height: 520 });
    await show('layout-sidenav-mm.html', false);
    const inner = () => host.querySelector<HTMLElement>('[data-testid="sidenav-mm-scroll"]')!;
    await waitUntil(() => inner().style.height !== '', 'the open menu does not size its second level');

    nav().dataset.folded = 'true';

    await waitUntil(() => inner().style.height === '', 'the rail keeps the height of the open menu');
    expect(inner().clientHeight).to.equal(inner().scrollHeight);
  });
});
