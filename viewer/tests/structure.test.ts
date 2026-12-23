import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { parseGeometry } from '../src/contract.ts';
import { Model } from '../src/model.ts';
import type { Part } from '../src/scene/batch.ts';
import { buildParts } from '../src/scene/parts.ts';
import { makeStyler } from '../src/scene/styles.ts';
import { decodeState, encodeState, initialState, type ViewState } from '../src/state.ts';

const load = (id: string) => new Model(parseGeometry(JSON.parse(readFileSync(new URL(`../../examples/${id}/derived/geometry.json`, import.meta.url), 'utf8'))));
const house = load('detached-house');
const old = load('terraced-house');

/** Ids of the objects of which at least one piece is drawn. */
function shown(model: Model, patch: Partial<ViewState>, level: number | null = null): Set<string> {
  const style = makeStyler({ state: { ...initialState(), ...patch }, model, theme: 'light', level, traced: new Set(), hover: null, cutaway: new Set(), hidden: new Set(), lit: new Set(), overrides: new Map() });
  const parts = buildParts(model).map((p) => ({ state: p.entity.status.state, solids: [], ...p }) as unknown as Part);
  return new Set(parts.filter((p) => style(p).visible).map((p) => p.entity.id));
}

describe('load-bearing structure', () => {
  it('alone shows members, load-bearing walls and slabs, and nothing else', () => {
    const ids = shown(house, { structure: 'only' });
    for (const id of ['e-rafters-south', 'e-ring-beam', 'e-lintel-front-door', 'w-living-hall', 'w-living-out-1', 'slab-living']) expect(ids).toContain(id);
    for (const id of ['w-study-hall', 'e-roof', 'e-stair', 'op-terrace', 'r-living', 'n-light-kitchen']) expect(house.entities.has(id) && ids.has(id)).toBe(false);
  });
  it('can be left out, which keeps the walls', () => {
    const ids = shown(house, { structure: 'none' });
    expect(ids).toContain('w-living-hall');
    expect(ids).not.toContain('e-rafters-south');
  });
  it('does not include chimneys', () => {
    const chimneys = old.geo.elements.filter((e) => e.type === 'core:chimney').map((e) => e.id);
    expect(chimneys.length).toBeGreaterThan(0);
    const only = shown(old, { structure: 'only' });
    const without = shown(old, { structure: 'none' });
    for (const id of chimneys) {
      expect(only).not.toContain(id);
      expect(without).toContain(id);
    }
    expect(shown(old, { off: ['chimney'] })).not.toContain(chimneys[0]);
  });
  it('does not cover the rooms of a storey shown alone', () => {
    const attic = shown(house, {}, 1);
    expect(attic).not.toContain('e-rafters-south');
    expect(attic).toContain('r-bedroom');
    expect(shown(house, { structure: 'only' }, 1)).toContain('e-rafters-south');
  });
  it('is part of the link', () => {
    const state = { ...initialState(), structure: 'only' as const, off: ['structure'], raw: true };
    expect(encodeState(state, house)).toBe('off=structure&structure=only&sizes=raw');
    expect(decodeState('off=structure,nonsense&structure=only&sizes=raw', house)).toEqual(state);
  });
});

describe('window over two storeys', () => {
  it('is cut at the floor between them and belongs to the rooms of both', () => {
    const frames = buildParts(house).filter((p) => p.entity.id === 'op-stair-window' && p.role === 'frame');
    expect(frames.map((p) => p.levels)).toEqual([[0], [1]]);
    const z = (k: number) => frames[k].solids!.flatMap((s) => [...s.bottom, ...s.top].map((p) => p[2]));
    expect([Math.min(...z(0)), Math.max(...z(0)), Math.min(...z(1)), Math.max(...z(1))]).toEqual([1100, 2800, 2800, 3550]);
    expect(house.entities.get('op-stair-window')!.rooms).toEqual(['r-hall', 'r-landing']);
  });
});
