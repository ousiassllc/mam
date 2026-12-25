/**
 * The enlarged view of the input images (spec/components/gentest-screen.md): one image of the thumbnails in a modal <dialog>, with its place
 * among them ("2 / 5") and buttons and the arrow keys to the one before and after (no loop). A click on the image, Esc, the close button or a
 * click on the scrim (components/scrim) closes it, and the focus goes back to the thumbnail that opened it. There is no zoom.
 */
export class Lightbox {
  private readonly image: HTMLImageElement;
  private readonly count: HTMLElement;
  private readonly prev: HTMLButtonElement;
  private readonly next: HTMLButtonElement;
  private items: HTMLElement[] = [];
  private index = 0;
  private opener: HTMLElement | null = null;

  constructor(
    private readonly dialog: HTMLDialogElement,
    private readonly rows: () => HTMLElement[],
  ) {
    const q = <T extends HTMLElement>(selector: string) => dialog.querySelector<T>(selector)!;
    this.image = q<HTMLImageElement>('[data-gt-lightbox-image]');
    this.count = q('[data-gt-lightbox-count]');
    this.prev = q<HTMLButtonElement>('[data-gt-lightbox-step="-1"]');
    this.next = q<HTMLButtonElement>('[data-gt-lightbox-step="1"]');
    dialog.addEventListener('click', (e) => {
      const el = e.target as Element;
      if (el.closest('[data-gt-lightbox-close],[data-gt-lightbox-image]')) dialog.close();
      else {
        const step = el.closest<HTMLElement>('[data-gt-lightbox-step]');
        if (step) this.show(this.index + Number(step.dataset.gtLightboxStep));
      }
    });
    dialog.addEventListener('keydown', (e) => {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      e.preventDefault();
      this.show(this.index + (e.key === 'ArrowLeft' ? -1 : 1));
    });
    dialog.addEventListener('close', () => this.opener?.focus());
  }

  /** Opens on the image of `row`; `opener` gets the focus back when it closes. */
  open(row: HTMLElement, opener: HTMLElement): void {
    // The rows with an image: an audio input has nothing to enlarge.
    this.items = this.rows().filter((r) => r.querySelector('[data-gt-zoom]'));
    this.opener = opener;
    this.prev.hidden = this.next.hidden = this.items.length < 2;
    this.dialog.showModal();
    this.show(this.items.indexOf(row));
  }

  private show(index: number): void {
    const row = this.items[index];
    if (!row) return; // past an end
    this.index = index;
    this.image.src = row.querySelector('img')!.src;
    this.image.alt = row.querySelector('[data-gt-zoom]')!.getAttribute('data-tooltip') ?? '';
    this.count.textContent = `${index + 1} / ${this.items.length}`;
    const focused = document.activeElement;
    this.prev.disabled = index === 0;
    this.next.disabled = index === this.items.length - 1;
    // A disabled button drops the focus to the page, out of reach of the arrow keys.
    if (focused === this.prev && this.prev.disabled) this.next.focus();
    else if (focused === this.next && this.next.disabled) this.prev.focus();
  }
}
