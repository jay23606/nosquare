import type { Quantity } from './contract.ts';
import type { Lang } from './i18n.ts';

export type Unit = 'm' | 'cm';

export class Format {
  constructor(readonly unit: Unit, readonly lang: Lang) {}
  number(value: number, digits: number): string {
    return new Intl.NumberFormat(this.lang, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false }).format(value);
  }
  /** Length in mm as text, millimetre exact. */
  length(mm: number): string {
    return this.unit === 'm' ? `${this.number(mm / 1000, 3)} m` : `${this.number(mm / 10, 1)} cm`;
  }
  /** Length of a line: metres with one decimal, whatever the unit of the dimensions is. */
  meters(mm: number): string {
    return `${this.number(mm / 1000, 1)} m`;
  }
  /** Several lengths with one unit, e.g. width × depth × height. */
  lengths(mm: number[]): string {
    return mm.map((v) => (this.unit === 'm' ? this.number(v / 1000, 3) : this.number(v / 10, 1))).join(' × ') + ` ${this.unit}`;
  }
  /** Short form for labels in the drawing: to the centimetre. */
  short(mm: number): string {
    return this.unit === 'm' ? this.number(mm / 1000, 2) : this.number(mm / 10, 0);
  }
  sigma(mm: number): string {
    return this.unit === 'm' ? `± ${this.number(mm / 1000, 3)} m` : `± ${this.number(mm / 10, 1)} cm`;
  }
  quantity(q: Quantity | null, kind: 'length' | 'area' = 'length'): string {
    if (!q || q.value === null) return '–';
    if (kind === 'area') return `${this.number(q.value, 2)} m²${q.sigma ? ` ± ${this.number(q.sigma, 2)}` : ''}`;
    return `${this.length(q.value)}${q.sigma ? ` ${this.sigma(q.sigma)}` : ''}`;
  }
}
