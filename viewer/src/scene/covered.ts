import type { Geometry, P3 } from '../contract.ts';
import { inRing } from '../model.ts';

const NEAR = 5; // mm
/** How far (mm) the top of a wall is drawn below a floor in the same plane. */
export const BELOW_FLOOR = 10;
type Edge = [P3, P3];

const between = (a: P3, b: P3, t: number): P3 => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t];

/** Is a point within a few mm of the outline of a ring, seen from above? */
function onOutline(ring: P3[] | [number, number][], x: number, y: number): boolean {
  return ring.some((a, i) => {
    const b = ring[(i + 1) % ring.length];
    const [dx, dy] = [b[0] - a[0], b[1] - a[1]];
    const t = Math.max(0, Math.min(1, ((x - a[0]) * dx + (y - a[1]) * dy) / (dx * dx + dy * dy || 1)));
    return Math.hypot(a[0] + t * dx - x, a[1] + t * dy - y) < NEAR;
  });
}

/**
 * Walls reach up to the floor of the storey above, so their tops and that floor lie in one plane, and the sides of a
 * slab over an outer wall lie in its face. Drawn as they are, both flicker.
 */
export class Covered {
  private readonly faces = new Map<string, { ring: [number, number][]; box: number[] }[]>();
  private readonly floors: { storey: string; z: number; ring: P3[] }[];
  constructor(private readonly geo: Geometry) {
    this.floors = geo.rooms.flatMap((r) => r.floor.facets
      .filter((f) => Math.max(...f.map((p) => p[2])) - Math.min(...f.map((p) => p[2])) < NEAR)
      .map((ring) => ({ storey: r.storey, z: ring[0][2], ring })));
  }

  /** Does a floor of another storey lie in the plane of this level ring? */
  top(storey: string, ring: P3[]): boolean {
    return ring.every((p) => Math.abs(p[2] - ring[0][2]) < NEAR) && this.floors.some((f) => f.storey !== storey && Math.abs(f.z - ring[0][2]) < NEAR);
  }

  /** The point itself, or a little lower when it ends below the middle of a floor of another storey. */
  lowered(storey: string, p: P3): P3 {
    const hit = this.floors.some((f) => f.storey !== storey && Math.abs(f.z - p[2]) < NEAR && inRing(f.ring, p[0], p[1]) && !onOutline(f.ring, p[0], p[1]));
    return hit ? [p[0], p[1], p[2] - BELOW_FLOOR] : p;
  }

  /** Divides the edges of a storey into those in sight and those under a floor of another storey. */
  split(storey: string, edges: Edge[]): { open: Edge[]; under: Edge[] } {
    const open: Edge[] = [];
    const under: Edge[] = [];
    for (const [a, b] of edges) {
      const above = this.floors.filter((f) => f.storey !== storey && Math.abs(f.z - a[2]) < NEAR && Math.abs(f.z - b[2]) < NEAR);
      if (!above.length) {
        open.push([this.lowered(storey, a), this.lowered(storey, b)]);
        continue;
      }
      const [dx, dy] = [b[0] - a[0], b[1] - a[1]];
      const cuts = [0, 1];
      for (const { ring } of above) {
        ring.forEach((p, i) => {
          const q = ring[(i + 1) % ring.length];
          const [ex, ey] = [q[0] - p[0], q[1] - p[1]];
          const den = dx * ey - dy * ex;
          if (Math.abs(den) < 1e-6) return;
          const t = ((p[0] - a[0]) * ey - (p[1] - a[1]) * ex) / den;
          const s = ((p[0] - a[0]) * dy - (p[1] - a[1]) * dx) / den;
          if (t > 0 && t < 1 && s >= 0 && s <= 1) cuts.push(t);
        });
      }
      cuts.sort((x, y) => x - y);
      cuts.slice(1).forEach((t, i) => {
        if (t - cuts[i] < 1e-6) return;
        const m = between(a, b, (cuts[i] + t) / 2);
        const hidden = above.some((f) => inRing(f.ring, m[0], m[1]) || onOutline(f.ring, m[0], m[1]));
        (hidden ? under : open).push([between(a, b, cuts[i]), between(a, b, t)]);
      });
    }
    return { open, under };
  }

  /** Does a line of a slab run along the face of a wall of another storey that reaches up to `z`? */
  onWall(storey: string, a: P3, b: P3, z: number): boolean {
    const key = `${storey} ${z}`;
    let faces = this.faces.get(key);
    if (!faces) {
      faces = this.geo.walls
        .filter((w) => w.storey !== storey && w.solids.some((s) => s.top.some((p) => Math.abs(p[2] - z) < NEAR)))
        .flatMap((w) => w.footprint.map((ring) => {
          const [x, y] = [0, 1].map((k) => ring.map((p) => p[k]));
          return { ring, box: [Math.min(...x) - NEAR, Math.min(...y) - NEAR, Math.max(...x) + NEAR, Math.max(...y) + NEAR] };
        }));
      this.faces.set(key, faces);
    }
    return [0.1, 0.3, 0.5, 0.7, 0.9].every((t) => {
      const p = between(a, b, t);
      return faces.some(({ ring, box }) => p[0] >= box[0] && p[1] >= box[1] && p[0] <= box[2] && p[1] <= box[3] && onOutline(ring, p[0], p[1]));
    });
  }
}
