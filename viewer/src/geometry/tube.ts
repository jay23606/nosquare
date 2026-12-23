import type { P3 } from '../contract.ts';
import { add, cross, dot, length, type Mesh, scale, sub, unit } from './mesh.ts';

/** Drops repeated points and points on a straight run. */
export function cleanPolyline(line: P3[]): P3[] {
  const out: P3[] = [];
  for (const p of line) {
    if (out.length && length(sub(p, out[out.length - 1])) < 0.5) continue;
    if (out.length > 1) {
      const a = unit(sub(out[out.length - 1], out[out.length - 2]));
      const b = unit(sub(p, out[out.length - 1]));
      if (dot(a, b) > 0.99999) out.pop();
    }
    out.push(p);
  }
  return out;
}

/** Cross-section: a circle for one size, a rectangle for two (duct, cable tray). */
function profile(size: number[], sides: number): [number, number][] {
  if (size.length > 1) {
    const [w, h] = [size[0] / 2, size[1] / 2];
    return [[w, h], [-w, h], [-w, -h], [w, -h]];
  }
  return Array.from({ length: sides }, (_, i) => {
    const a = ((i + 0.5) / sides) * 2 * Math.PI;
    return [(Math.cos(a) * size[0]) / 2, (Math.sin(a) * size[0]) / 2];
  });
}

/**
 * Sweeps a profile along a polyline with mitred bends, so pipes keep their width around every corner.
 * Returns for each new vertex the height of the path point it belongs to.
 */
export function pushTube(mesh: Mesh, line: P3[], size: number[], sides = 8): number[] {
  const heights: number[] = [];
  const path = cleanPolyline(line);
  if (path.length < 2) return heights;
  const flat = size.length > 1;
  const shape = profile(size, sides);
  const dirs = path.slice(1).map((p, i) => unit(sub(p, path[i])));

  // Frame of the first leg; width of a rectangular profile stays horizontal.
  let side: P3 = Math.abs(dirs[0][2]) > 0.9 ? [1, 0, 0] : unit(cross(dirs[0], [0, 0, 1]));
  let up = unit(cross(side, dirs[0]));
  side = unit(cross(dirs[0], up));

  const emit = (from: P3[], to: P3[], normals: P3[], za: number, zb: number) => {
    for (let i = 0; i < shape.length; i++) {
      const j = (i + 1) % shape.length;
      const quad = [from[i], to[j], from[j], from[i], to[i], to[j]];
      const face = unit(add(normals[i], normals[j]));
      const n = flat ? [face, face, face, face, face, face] : [normals[i], normals[j], normals[j], normals[i], normals[i], normals[j]];
      quad.forEach((p, k) => {
        mesh.position.push(...p);
        mesh.normal.push(...n[k]);
        mesh.shade.push(1);
        heights.push(k === 1 || k > 3 ? zb : za);
      });
    }
  };
  const cap = (ring: P3[], normal: P3, reverse: boolean, z: number) => {
    for (let i = 1; i < ring.length - 1; i++) {
      const tri = reverse ? [ring[0], ring[i + 1], ring[i]] : [ring[0], ring[i], ring[i + 1]];
      for (const p of tri) {
        mesh.position.push(...p);
        mesh.normal.push(...normal);
        mesh.shade.push(1);
        heights.push(z);
      }
    }
  };
  // Profile order (side, up) turns counter-clockwise seen from the start of the leg.
  const offsets = () => shape.map(([u, v]) => add(scale(side, u), scale(up, v)));

  let ring = offsets().map((o) => add(path[0], o));
  cap(ring, scale(dirs[0], -1), false, path[0][2]);
  dirs.forEach((dir, k) => {
    const off = offsets();
    const next = dirs[k + 1];
    const end = path[k + 1];
    let target: P3[];
    if (next && dot(dir, next) > -0.9) {
      // Slide the profile along this leg onto the plane that bisects the bend.
      const plane = unit(add(dir, next));
      target = off.map((o) => add(end, add(o, scale(dir, -dot(o, plane) / dot(dir, plane)))));
    } else {
      target = off.map((o) => add(end, o));
    }
    emit(ring, target, off.map(unit), path[k][2], end[2]);
    ring = target;
    if (next) {
      // Turn the frame with the bend (rotation that takes dir to next).
      const axis = cross(dir, next);
      const s = length(axis);
      if (s > 1e-6) {
        const a = scale(axis, 1 / s);
        const c = dot(dir, next);
        const turn = (v: P3): P3 => add(add(scale(v, c), scale(cross(a, v), s)), scale(a, dot(a, v) * (1 - c)));
        side = unit(turn(side));
        up = unit(turn(up));
      }
    }
  });
  cap(ring, dirs[dirs.length - 1], true, path[path.length - 1][2]);
  return heights;
}
