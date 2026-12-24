import { expect, waitUntil } from '@open-wc/testing';
import { sendKeys, sendMouse } from '@web/test-runner-commands';
import htmx from 'htmx.org';
import '../../main';

describe('tooltip (spec/components/shared-ui-parts.md §11)', () => {
  let host: HTMLElement;
  const q = <T extends HTMLElement = HTMLElement>(sel: string) => host.querySelector<T>(sel)!;
  const open = () => document.querySelector<HTMLElement>('[data-tooltip-panel]:popover-open');
  const shows = (text: string) =>
    waitUntil(() => open()?.textContent === text, `the tooltip does not say ${text}: ${open()?.textContent}`);
  const gone = () => waitUntil(() => !open(), 'the tooltip stayed');
  const pause = (ms: number) => new Promise((done) => setTimeout(done, ms));

  function centre(el: Element): [number, number] {
    const r = el.getBoundingClientRect();
    return [Math.round(r.left + r.width / 2), Math.round(r.top + r.height / 2)];
  }
  const hover = (sel: string) => sendMouse({ type: 'move', position: centre(q(sel)) });
  async function tabTo(sel: string) {
    q('#start').focus();
    for (let i = 0; i < 12 && document.activeElement !== q(sel); i++) await sendKeys({ press: 'Tab' });
    expect(document.activeElement === q(sel), `Tab does not reach ${sel}`).to.equal(true);
  }

  beforeEach(async () => {
    host = document.createElement('div');
    host.style.padding = '40px';
    host.innerHTML = `
      <button type="button" id="start">先頭</button>
      <button type="button" id="icon" aria-label="更新" data-tooltip="更新">↻</button>
      <button type="button" id="save" aria-label="保存" data-tooltip="ZIP で保存します">↓</button>
      <p><span id="note" data-tooltip="この実行のバッチ">ID 12</span></p>
      <a id="long" href="#x" style="display:block;width:6rem"><span data-tooltip="とても長いプロジェクトの名前です" data-tooltip-clip style="display:block;overflow:hidden;white-space:nowrap">とても長いプロジェクトの名前です</span></a>
      <a id="short" href="#y" data-tooltip="短い" data-tooltip-clip><span data-tooltip-clipped style="display:block">短い</span></a>
      <label id="pick"><input id="box" type="checkbox"/><span data-tooltip="パラメータ数">14B</span><span data-tooltip="動画の種類: 画像から">I2V</span></label>
      <p id="full" data-tooltip="全部見えている" data-tooltip-clip>全部見えている</p>
      <p style="margin-top:200px" id="away">本文</p>`;
    document.body.append(host);
    htmx.process(host);
    htmx.trigger(host, 'htmx:load');
    await sendMouse({ type: 'move', position: [1, 1] });
  });
  afterEach(async () => {
    await sendMouse({ type: 'move', position: [1, 1] });
    (document.activeElement as HTMLElement | null)?.blur();
    host.remove();
    await gone();
  });

  it('shows after the pointer has rested on the owner for 400ms, not before, and goes when it leaves', async () => {
    const from = performance.now();
    await hover('#icon');
    await pause(100);
    expect(open(), 'shown without the delay').to.equal(null);
    await shows('更新');
    expect(performance.now() - from).to.be.at.least(400);
    expect(open()!.getAttribute('role')).to.equal('tooltip');
    expect(open()!.getBoundingClientRect().top).to.be.at.least(q('#icon').getBoundingClientRect().bottom);

    await hover('#away');
    await gone();
  });

  it('stays while the pointer is on the tooltip itself', async () => {
    await hover('#icon');
    await shows('更新');

    await sendMouse({ type: 'move', position: centre(open()!) });
    await pause(250);

    expect(open()?.textContent).to.equal('更新');
  });

  it('shows at once on keyboard focus, and hides on blur and on Esc', async () => {
    await tabTo('#icon');
    expect(open()?.textContent, 'no delay for the keyboard').to.equal('更新');

    await sendKeys({ press: 'Tab' });
    expect(open()?.textContent).to.equal('ZIP で保存します');

    await sendKeys({ press: 'Escape' });
    await gone();

    await sendKeys({ down: 'Shift' });
    await sendKeys({ press: 'Tab' });
    await sendKeys({ up: 'Shift' });
    q('#icon').blur();
    await gone();
  });

  it('describes the owner only when its name does not say the text', async () => {
    await tabTo('#icon');
    expect(q('#icon').hasAttribute('aria-describedby')).to.equal(false);

    await sendKeys({ press: 'Tab' });
    expect(q('#save').getAttribute('aria-describedby')).to.equal(open()!.id);

    q('#save').blur();
    expect(q('#save').hasAttribute('aria-describedby')).to.equal(false);
  });

  it('gives an owner that is no control a tab stop', async () => {
    await tabTo('#note');
    expect(open()?.textContent).to.equal('この実行のバッチ');
  });

  it('shows a cut name on the focus of its link, and nothing for a text that is all visible', async () => {
    await tabTo('#long');
    expect(open()?.textContent).to.equal('とても長いプロジェクトの名前です');

    await sendKeys({ press: 'Tab' });
    expect(document.activeElement === q('#short')).to.equal(true);
    expect(open()).to.equal(null);
    expect(q('#full').hasAttribute('tabindex'), 'nothing to stop at').to.equal(false);
  });

  it('shows the tooltips inside the label of a focused field, a line each', async () => {
    await tabTo('#box');
    expect(open()?.textContent).to.equal('14B: パラメータ数\nI2V: 動画の種類: 画像から');
  });

  it('is inside the modal dialog of its owner, and Esc hides the tooltip before the dialog', async () => {
    host.insertAdjacentHTML(
      'beforeend',
      '<dialog id="d"><button type="button" id="first">閉じる</button><button type="button" id="in" aria-label="取り除く" data-tooltip="取り除く">×</button></dialog>',
    );
    const dialog = q<HTMLDialogElement>('#d');
    dialog.showModal();
    await sendKeys({ press: 'Tab' });
    expect(document.activeElement === q('#in')).to.equal(true);

    expect(open()?.textContent).to.equal('取り除く');
    expect(dialog.contains(open())).to.equal(true);
    const r = open()!.getBoundingClientRect();
    expect(open()!.contains(document.elementFromPoint(r.left + 3, r.top + 3))).to.equal(true);

    await sendKeys({ press: 'Escape' });
    await gone();
    expect(dialog.open).to.equal(true);
    dialog.close();
  });

  it('hides when a swap takes its owner away, and works on the swapped content', async () => {
    host.insertAdjacentHTML('beforeend', '<div id="region"></div>');
    await hover('#icon');
    await shows('更新');

    htmx.swap(host, '<span id="fresh" data-tooltip="入れ替え後">新</span>', {
      swapStyle: 'innerHTML',
      swapDelay: 0,
      settleDelay: 0,
    });

    await gone();
    await waitUntil(() => q('#fresh').tabIndex === 0, 'the swapped owner has no tab stop');
  });
});
