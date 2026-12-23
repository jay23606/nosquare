import type { P3, Solid } from '../contract.ts';
import { add, cross, dot, ringNormal, scale, sub, unit } from './mesh.ts';

const SAMPLES = 16;
const RADIUS = 2; // mm around an edge

export interface EdgeInput {
  owner: number;
  /** Storey: edges that only exist because another storey is missing are reported apart. */
  group?: number;
  solid: Solid;
}
export interface OwnedEdges {
  /** Always visible. */
  plain: [P3, P3][];
  /** Joints between groups, visible when a group is shown alone. */
  joint: [P3, P3][];
}

interface Body {
  group: number;
  solid: Solid;
  box: [number, number, number, number, number, number];
  /** Height planes z = a·x + b·y + c of underside and top. */
  low: [number, number, number];
  high: [number, number, number];
}

function heightPlane(ring: P3[]): [number, number, number] {
  const n = ringNormal(ring);
  const mid = scale(ring.reduce((s, p) => add(s, p), [0, 0, 0] as P3), 1 / ring.length);
  if (Math.abs(n[2]) < 1e-9) return [0, 0, mid[2]];
  return [-n[0] / n[2], -n[1] / n[2], dot(n, mid) / n[2]];
}

function inside(body: Body, p: P3): boolean {
  const { bottom, top } = body.solid;
  const zLow = body.low[0] * p[0] + body.low[1] * p[1] + body.low[2];
  const zHigh = body.high[0] * p[0] + body.high[1] * p[1] + body.high[2];
  if (p[2] <= zLow || p[2] >= zHigh) return false;
  const t = (p[2] - zLow) / (zHigh - zLow);
  let hit = false;
  for (let i = 0, j = bottom.length - 1; i < bottom.length; j = i++) {
    const xi = bottom[i][0] + (top[i][0] - bottom[i][0]) * t;
    const yi = bottom[i][1] + (top[i][1] - bottom[i][1]) * t;
    const xj = bottom[j][0] + (top[j][0] - bottom[j][0]) * t;
    const yj = bottom[j][1] + (top[j][1] - bottom[j][1]) * t;
    if (yi > p[1] !== yj > p[1] && p[0] < ((xj - xi) * (p[1] - yi)) / (yj - yi) + xi) hit = !hit;
  }
  return hit;
}

/**
 * Visible edges of a union of prisms. Pieces of one wall, and walls that meet, touch along faces; a plain edge
 * extraction would draw every seam. Here each edge is cut where others end on it, and a piece is kept only when the
 * material around it is neither flat nor full: samples on a small circle around the edge tell.
 */
export function featureEdges(input: EdgeInput[]): Map<number, OwnedEdges> {
  const bodies: Body[] = input.map(({ group = 0, solid }) => {
    const box: Body['box'] = [Infinity, Infinity, Infinity, -Infinity, -Infinity, -Infinity];
    for (const p of [...solid.bottom, ...solid.top]) {
      for (let k = 0; k < 3; k++) {
        box[k] = Math.min(box[k], p[k] - RADIUS);
        box[k + 3] = Math.max(box[k + 3], p[k] + RADIUS);
      }
    }
    return { group, solid, box, low: heightPlane(solid.bottom), high: heightPlane(solid.top) };
  });

  interface Line {
    dir: P3;
    base: P3;
    spans: { from: number; to: number; owner: number; group: number }[];
  }
  const lines = new Map<string, Line>();
  const addEdge = (a: P3, b: P3, owner: number, group: number) => {
    let dir = sub(b, a);
    if (Math.hypot(...dir) < 1) return;
    dir = unit(dir);
    const lead = dir.find((v) => Math.abs(v) > 1e-4) ?? 1;
    if (lead < 0) dir = scale(dir, -1);
    const base = sub(a, scale(dir, dot(a, dir)));
    const key = [...dir.map((v) => Math.round(v * 500) || 0), ...base.map((v) => Math.round(v) || 0)].join(',');
    const s = [dot(a, dir), dot(b, dir)].sort((x, y) => x - y);
    const line = lines.get(key) ?? { dir, base, spans: [] };
    line.spans.push({ from: s[0], to: s[1], owner, group });
    lines.set(key, line);
  };
  for (const { owner, group = 0, solid } of input) {
    const { bottom, top } = solid;
    bottom.forEach((a, i) => {
      const j = (i + 1) % bottom.length;
      addEdge(a, bottom[j], owner, group);
      addEdge(top[i], top[j], owner, group);
      addEdge(a, top[i], owner, group);
    });
  }

  // Bodies by plan cell, so that a large storey does not compare everything with everything.
  const CELL = 4000;
  const cells = new Map<string, Body[]>();
  for (const b of bodies) {
    for (let x = Math.floor(b.box[0] / CELL); x <= Math.floor(b.box[3] / CELL); x++) {
      for (let y = Math.floor(b.box[1] / CELL); y <= Math.floor(b.box[4] / CELL); y++) {
        const list = cells.get(`${x},${y}`);
        if (list) list.push(b);
        else cells.set(`${x},${y}`, [b]);
      }
    }
  }
  const touching = (p: P3) =>
    (cells.get(`${Math.floor(p[0] / CELL)},${Math.floor(p[1] / CELL)}`) ?? []).filter(
      ({ box }) => p[0] >= box[0] && p[1] >= box[1] && p[2] >= box[2] && p[0] <= box[3] && p[1] <= box[4] && p[2] <= box[5],
    );

  const result = new Map<number, OwnedEdges>();
  for (const { dir, base, spans } of lines.values()) {
    const stops = [...new Set(spans.flatMap((s) => [s.from, s.to]))].sort((a, b) => a - b);
    const u = unit(Math.abs(dir[2]) > 0.9 ? cross(dir, [1, 0, 0]) : cross(dir, [0, 0, 1]));
    const v = cross(dir, u);
    /** Is there a corner in the material of these bodies around a point of the line? */
    const corner = (mid: P3, near: Body[]) => {
      const ring: boolean[] = [];
      for (let k = 0; k < SAMPLES; k++) {
        const angle = ((k + 0.5) / SAMPLES) * 2 * Math.PI;
        const p = add(mid, add(scale(u, RADIUS * Math.cos(angle)), scale(v, RADIUS * Math.sin(angle))));
        ring.push(near.some((b) => inside(b, p)));
      }
      const filled = ring.filter(Boolean).length;
      const changes = ring.filter((x, k) => x !== ring[(k + 1) % SAMPLES]).length;
      return changes > 0 && !(changes === 2 && Math.abs(filled - SAMPLES / 2) <= 1);
    };
    let open: { owner: number; kind: keyof OwnedEdges; from: number; to: number } | null = null;
    const flush = () => {
      if (!open) return;
      const own = result.get(open.owner) ?? { plain: [], joint: [] };
      own[open.kind].push([add(base, scale(dir, open.from)), add(base, scale(dir, open.to))]);
      result.set(open.owner, own);
      open = null;
    };
    for (let i = 0; i + 1 < stops.length; i++) {
      const [from, to] = [stops[i], stops[i + 1]];
      if (to - from < 0.5) continue;
      const covers = spans.filter((s) => s.from <= from + 0.01 && s.to >= to - 0.01);
      const mid = add(base, scale(dir, (from + to) / 2));
      const near = covers.length ? touching(mid) : [];
      const cover = covers.find((c) => corner(mid, near.filter((b) => b.group === c.group)));
      if (!cover) {
        flush();
        continue;
      }
      const mixed = near.some((b) => b.group !== cover.group);
      const kind = mixed && !corner(mid, near) ? 'joint' : 'plain';
      const last = open as { owner: number; kind: string; to: number } | null;
      if (last && last.owner === cover.owner && last.kind === kind) last.to = to;
      else {
        flush();
        open = { owner: cover.owner, kind, from, to };
      }
    }
    flush();
  }
  return result;
}

/** Edges of a single object made of several solids. */
export function objectEdges(solids: Solid[]): [P3, P3][] {
  return featureEdges(solids.map((solid) => ({ owner: 0, solid }))).get(0)?.plain ?? [];
}
