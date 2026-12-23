import type { PropertyInfo, Props } from './contract.ts';
import { dict, type Lang } from './i18n.ts';
import type { Entity, Model } from './model.ts';
import type { Format } from './units.ts';

/** Values of objects that could have the property but do not say so, and those too rare for a colour of their own. */
export const UNKNOWN = '?';
export const REST = '…';
/** Readable next to each other with the usual kinds of colour blindness; none is the colour of the selection. */
const COLORS = ['#0f9d8a', '#e69f00', '#7b52ab', '#d1495b', '#8cb23f', '#4aa3df', '#a0693a', '#e58ac0'];
const UNKNOWN_COLOR = '#8b8b94';
const REST_COLOR = '#c9c9cf';

export const propsOf = (e: Entity): Props => (e.data as { props?: Props }).props ?? {};

/** Used by the geometry itself and shown elsewhere in the panel. */
export const isInternal = (model: Model, key: string) => key.startsWith('core.') && !model.geo.properties[key];

/** Properties somewhere in the building, also those only known to be unknown: registered ones first, then those of the owner. */
export function propertyKeys(model: Model): string[] {
  const found = new Set<string>();
  for (const e of model.entities.values()) {
    for (const [key, value] of Object.entries(propsOf(e))) if ((typeof value !== 'object' || value === null) && !isInternal(model, key)) found.add(key);
  }
  return [...found].sort((a, b) => Number(!model.geo.properties[a]) - Number(!model.geo.properties[b]) || a.localeCompare(b));
}

export function propertyName(model: Model, key: string, lang: Lang): string {
  const names = model.geo.properties[key]?.names;
  return names?.[lang] ?? names?.en ?? key.replace(/^[^.]*\./, '').replaceAll('_', ' ');
}

export function propertyText(info: PropertyInfo | undefined, value: unknown, lang: Lang, format: Format): string {
  if (value === null || value === undefined) return dict[lang].notRecorded;
  if (typeof value === 'boolean') return value ? dict[lang].yes : dict[lang].no;
  if (typeof value === 'number') {
    const digits = Math.min(3, String(value).split('.')[1]?.length ?? 0);
    return format.number(value, digits) + (info?.unit ? ` ${info.unit}` : '');
  }
  if (typeof value === 'object') return JSON.stringify(value);
  const names = info?.choices?.[String(value)];
  return names?.[lang] ?? names?.en ?? String(value);
}

export interface Bucket {
  /** As written in the link. */
  id: string;
  color: string;
  count: number;
  value: unknown;
}

/** The objects of a building by the value of one property. */
export class PropertyColors {
  readonly buckets: Bucket[] = [];
  private readonly byEntity = new Map<string, Bucket>();

  constructor(model: Model, key: string) {
    const fits = new Set(model.geo.properties[key]?.for);
    const values = new Map<string, { value: unknown; ids: string[] }>();
    for (const e of model.entities.values()) {
      const value = propsOf(e)[key];
      const known = value !== undefined && value !== null && typeof value !== 'object';
      if (!known && value === undefined && ![e.type, e.kind, model.geo.types[e.type]?.category ?? ''].some((x) => fits.has(x))) continue;
      const id = known ? String(value) : UNKNOWN;
      const entry = values.get(id) ?? { value: known ? value : null, ids: [] };
      entry.ids.push(e.id);
      values.set(id, entry);
    }
    const add = (id: string, color: string, value: unknown, ids: string[]) => {
      if (!ids.length) return;
      const bucket = { id, color, count: ids.length, value };
      this.buckets.push(bucket);
      for (const e of ids) this.byEntity.set(e, bucket);
    };
    const frequent = [...values].filter(([id]) => id !== UNKNOWN).sort((a, b) => b[1].ids.length - a[1].ids.length || a[0].localeCompare(b[0]));
    const own = frequent.slice(0, COLORS.length);
    if (typeof own[0]?.[1].value === 'number') own.sort((a, b) => Number(a[0]) - Number(b[0]));
    own.forEach(([id, x], i) => add(id, COLORS[i], x.value, x.ids));
    add(REST, REST_COLOR, null, frequent.slice(COLORS.length).flatMap(([, x]) => x.ids));
    add(UNKNOWN, UNKNOWN_COLOR, null, values.get(UNKNOWN)?.ids ?? []);
  }

  of(e: Entity): Bucket | undefined {
    return this.byEntity.get(e.id);
  }
}
