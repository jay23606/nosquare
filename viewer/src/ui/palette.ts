import { dict, type Lang } from '../i18n.ts';
import type { Model } from '../model.ts';
import { swatch } from './detail.ts';
import { h, icon, type IconName } from './dom.ts';

export interface Command {
  label: string;
  icon: IconName;
  run: () => void;
  keys?: string;
  /** Further words it is found by. */
  words?: string;
}
interface Entry {
  label: string;
  sub: string;
  text: string;
  mark: () => Node;
  run: () => void;
  rank: number;
  keys?: string;
}

const fold = (s: string) => s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replace(/ß/g, 'ss');

/** Command palette: every object of the building and every command, one search field. */
export class Palette {
  readonly dialog: HTMLDialogElement;
  private readonly input: HTMLInputElement;
  private readonly list: HTMLElement;
  private entries: Entry[] = [];
  private shown: Entry[] = [];
  private active = 0;

  constructor(private lang: Lang) {
    this.input = h('input', { type: 'text', role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'palette-list', 'aria-autocomplete': 'list', spellcheck: 'false', autocomplete: 'off', oninput: () => this.filter() });
    this.list = h('div', { id: 'palette-list', role: 'listbox', class: 'palette-list' });
    this.dialog = h('dialog', { class: 'palette', onclick: (e: MouseEvent) => e.target === this.dialog && this.dialog.close(), onkeydown: (e: KeyboardEvent) => this.key(e) },
      h('div', { class: 'palette-field' }, icon('search', 18), this.input, h('kbd', {}, 'Esc')), this.list);
  }

  open(model: Model, lang: Lang, commands: Command[], select: (id: string) => void) {
    this.lang = lang;
    const t = dict[lang];
    this.input.placeholder = t.searchPlaceholder;
    this.input.setAttribute('aria-label', t.search);
    this.entries = commands.map((c) => ({ label: c.label, sub: t.commands, text: fold(`${c.label} ${c.words ?? ''}`), mark: () => icon(c.icon), run: c.run, rank: 1, keys: c.keys }));
    const rank: Record<string, number> = { room: 0, node: 2, element: 2, stair: 2, roof: 2, opening: 3, wall: 4, segment: 5, slab: 6 };
    for (const e of model.entities.values()) {
      const label = model.label(e.id, lang);
      const storey = model.storeyName(e.storey, lang);
      const where = e.kind === 'room' ? storey : [e.system && model.name(e.system, lang), e.kind === 'node' ? model.roomName(e.data.room, lang) : '', storey].filter(Boolean).join(' · ');
      this.entries.push({
        label, sub: where, rank: rank[e.kind] ?? 7,
        text: fold(`${label} ${model.typeName(e.type, lang)} ${where} ${e.system ? model.typeName(e.system.type, lang) : ''} ${e.id}`),
        mark: () => (e.kind === 'room' ? icon('top') : h('span', { class: 'swatch', style: `background:${swatch(model, e.id)}` })),
        run: () => select(e.id),
      });
    }
    this.input.value = '';
    this.filter();
    this.dialog.showModal();
    this.input.focus();
  }

  private filter() {
    const words = fold(this.input.value).split(/\s+/).filter(Boolean);
    const score = (e: Entry) => {
      const label = fold(e.label);
      return words.reduce((s, w) => s + (label.startsWith(w) ? 0 : label.includes(` ${w}`) ? 1 : label.includes(w) ? 2 : 4), 0) * 10 + e.rank;
    };
    this.shown = this.entries
      .filter((e) => (words.length ? words.every((w) => e.text.includes(w)) : e.rank <= 1))
      .map((e) => ({ e, s: score(e) }))
      .sort((a, b) => a.s - b.s)
      .slice(0, 60)
      .map((x) => x.e);
    this.active = 0;
    this.list.replaceChildren(
      ...(this.shown.length
        ? this.shown.map((e, i) =>
            h('div', { role: 'option', id: `opt-${i}`, class: 'option', 'aria-selected': 'false', onclick: () => this.choose(i), onpointermove: () => this.mark(i, false) },
              e.mark(), h('span', { class: 'grow' }, e.label), h('small', {}, e.sub), e.keys ? h('kbd', {}, e.keys) : null))
        : [h('p', { class: 'muted empty' }, dict[this.lang].noResults)]),
    );
    this.mark(0);
  }
  private mark(i: number, scroll = true) {
    const options = this.list.querySelectorAll('.option');
    options[this.active]?.setAttribute('aria-selected', 'false');
    this.active = i;
    const el = options[i];
    if (!el) return this.input.removeAttribute('aria-activedescendant');
    el.setAttribute('aria-selected', 'true');
    this.input.setAttribute('aria-activedescendant', `opt-${i}`);
    if (scroll) el.scrollIntoView({ block: 'nearest' });
  }
  private choose(i: number) {
    const e = this.shown[i];
    this.dialog.close();
    e?.run();
  }
  private key(e: KeyboardEvent) {
    e.stopPropagation();
    const step = { ArrowDown: 1, ArrowUp: -1, PageDown: 8, PageUp: -8 }[e.key];
    if (step) {
      e.preventDefault();
      this.mark(Math.min(this.shown.length - 1, Math.max(0, this.active + step)));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      this.choose(this.active);
    }
  }
}
