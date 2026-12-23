/** <nosquare-demo>: loads the viewer on demand and lets the links next to it change the view. */
interface Viewer extends HTMLElement {
  view: string;
  stats?: { frames: number };
}

class NosquareDemo extends HTMLElement {
  private viewer: Viewer | null = null;
  private loading: Promise<Viewer> | null = null;

  connectedCallback() {
    const button = this.querySelector<HTMLButtonElement>('.open')!;
    button.addEventListener('click', () => this.show());
    for (const link of this.links()) {
      link.addEventListener('click', (e) => {
        if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return; // open the full view in a new tab as usual
        e.preventDefault();
        this.show(link.dataset.view, link);
      });
    }
    // The viewer follows the light and dark switch of the page.
    new MutationObserver(() => this.viewer?.setAttribute('theme', this.theme())).observe(document.documentElement, { attributeFilter: ['data-theme'] });
    if (this.dataset.auto !== undefined && this.mayLoadAlone()) {
      const seen = new IntersectionObserver((entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        seen.disconnect();
        this.show();
      }, { threshold: 0.4 });
      seen.observe(this);
    }
  }

  private links = () => [...this.querySelectorAll<HTMLAnchorElement>('.views li a')];
  private theme = () => (document.documentElement.dataset.theme === 'light' ? 'light' : 'dark');

  /** Not on phones: there the view would catch the finger that wants to scroll on. */
  private mayLoadAlone() {
    const saver = (navigator as { connection?: { saveData?: boolean } }).connection?.saveData;
    return matchMedia('(hover: hover) and (pointer: fine)').matches && !saver;
  }

  private async show(view?: string, link?: HTMLAnchorElement) {
    if (link) {
      for (const other of this.links()) other.toggleAttribute('aria-current', false);
      link.setAttribute('aria-current', 'true');
      this.querySelector('.text')!.textContent = link.dataset.text ?? '';
      this.setFull(link.href);
    }
    const viewer = await (this.loading ??= this.load(view ?? ''));
    if (view !== undefined && viewer.view !== view) viewer.view = view;
    requestAnimationFrame(() => this.showValves(viewer));
  }

  /** The panel of a tap is longer than the box: start it at the answer. */
  private showValves(viewer: Viewer) {
    const panel = viewer.shadowRoot?.querySelector('.detail-body');
    const answer = [...(panel?.querySelectorAll('section') ?? [])].find((s) => s.querySelector('h3')?.textContent?.startsWith('Shut off with'));
    if (!panel || !answer) return;
    const header = panel.querySelector('header')?.getBoundingClientRect().height ?? 0;
    panel.scrollTop += answer.getBoundingClientRect().top - panel.getBoundingClientRect().top - header;
  }

  private setFull(href: string) {
    this.querySelector<HTMLAnchorElement>('.full')!.href = href;
  }

  private async load(view: string): Promise<Viewer> {
    const button = this.querySelector<HTMLButtonElement>('.open')!;
    const label = button.querySelector('.label')!;
    button.disabled = true;
    label.textContent = 'Loading';
    try {
      await import(/* @vite-ignore */ this.dataset.script!);
    } catch (error) {
      button.disabled = false;
      label.textContent = 'Loading failed, try again';
      this.loading = null;
      throw error;
    }
    const viewer = document.createElement('nosquare-viewer') as Viewer;
    viewer.setAttribute('embed', '');
    viewer.setAttribute('lang', 'en');
    viewer.setAttribute('theme', this.theme());
    if (view) viewer.setAttribute('view', view);
    viewer.setAttribute('src', this.dataset.src!);
    const ready = new Promise<void>((resolve, reject) => {
      viewer.addEventListener('nosquare-ready', () => resolve(), { once: true });
      viewer.addEventListener('nosquare-error', () => reject(new Error('the building could not be loaded')), { once: true });
    });
    viewer.addEventListener('nosquare-view', (e) => {
      const full = new URL(this.querySelector<HTMLAnchorElement>('.full')!.href);
      full.hash = (e as CustomEvent<{ view: string }>).detail.view;
      this.setFull(full.href);
    });
    this.querySelector('.stage')!.prepend(viewer);
    await ready;
    this.viewer = viewer;
    viewer.setAttribute('theme', this.theme());
    this.querySelector('.poster')!.remove();
    button.remove();
    return viewer;
  }
}
customElements.define('nosquare-demo', NosquareDemo);
