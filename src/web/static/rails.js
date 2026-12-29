'use strict';
/* Trains on the 3D map. The game says where the locomotive is and what is coupled to it, every few seconds.
   The way between two answers and the places of the cars are found on the tracks of the saved game. */

const RAILS = {stamp: null, parts: [], ends: [], cells: new Map()};
const CAR = 16.6, BOGIE = 5.5; // metres between two cars, and from the middle of a car to its wheels
const mix3 = (a, b, k) => [a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k, a[2] + (b[2] - a[2]) * k], gap3 = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]);

function layRails() {
  if (RAILS.stamp === G3.stamp) return;
  const corners = new Map(), name = (x, y) => x * 100003 + y; Object.assign(RAILS, {stamp: G3.stamp, parts: [], ends: [], cells: new Map()});
  const corner = (p) => {
    const x = Math.floor(p[0]), y = Math.floor(p[1]);
    for (let i = -1; i < 2; i++) for (let j = -1; j < 2; j++) for (const n of corners.get(name(x + i, y + j)) || []) if (gap3(RAILS.ends[n].at, p) < 0.4) return n;
    const n = RAILS.ends.length, k = name(x, y); RAILS.ends.push({at: p, parts: []}); if (!corners.has(k)) corners.set(k, []); corners.get(k).push(n); return n;
  };
  const turns = G3.groups.length && G3.block ? new Int16Array(G3.block.buffer.slice(G3.block.byteOffset, G3.block.byteOffset + G3.block.byteLength)) : null;
  for (const g of G3.groups) {
    if (!g.way || !/^Build_RailroadTrack/.test(g.cls)) continue;
    for (let i = g.from; i < g.from + g.count; i++) {
      const v = G3.values, a = [v[i * 6], v[i * 6 + 1], v[i * 6 + 2]], long = v[i * 6 + 3], [x, y, z, w] = [8, 9, 10, 11].map((k) => turns[i * 12 + k] / 32767);
      const dir = [1 - 2 * (y * y + z * z), 2 * (x * y + w * z), 2 * (x * z - w * y)], b = a.map((c, k) => c + dir[k] * long), n = RAILS.parts.length, part = {a, b, dir, long, ends: [corner(a), corner(b)]};
      if (part.ends[0] === part.ends[1]) continue;
      RAILS.parts.push(part); for (const e of part.ends) RAILS.ends[e].parts.push(n);
      const seen = new Set(); for (let m = 0; m <= long + 8; m += 8) { const p = mix3(a, b, Math.min(1, m / long)), k = name(Math.floor(p[0] / 16), Math.floor(p[1] / 16)); if (!seen.has(k)) { seen.add(k); if (!RAILS.cells.has(k)) RAILS.cells.set(k, []); RAILS.cells.get(k).push(n); } }
    }
  }
}
/** The place on a track next to a point: {n: part, k: metres from its beginning}. */
function onRail(p, most = 3) {
  let best = null; const x = Math.floor(p[0] / 16), y = Math.floor(p[1] / 16);
  for (let i = -1; i < 2; i++) for (let j = -1; j < 2; j++) for (const n of RAILS.cells.get((x + i) * 100003 + y + j) || []) {
    const {a, dir, long} = RAILS.parts[n], k = Math.max(0, Math.min(long, (p[0] - a[0]) * dir[0] + (p[1] - a[1]) * dir[1] + (p[2] - a[2]) * dir[2])), d = gap3(p, a.map((c, m) => c + dir[m] * k));
    if (d < most) { most = d; best = {n, k}; }
  }
  return best;
}
const railPoint = ({n, k}) => { const {a, dir} = RAILS.parts[n]; return a.map((c, i) => c + dir[i] * k); };
/** Parts that a train can go on to, the straightest first. way is 1 from the beginning to the end of a part, -1 back. */
function railNext(n, way) {
  const {ends, dir} = RAILS.parts[n], e = ends[way > 0 ? 1 : 0];
  return RAILS.ends[e].parts.filter((x) => x !== n).map((x) => { const p = RAILS.parts[x], w = p.ends[0] === e ? 1 : -1; return {n: x, way: w, turn: dot3(dir, p.dir) * way * w}; }).filter((x) => x.turn > 0.7).sort((a, b) => b.turn - a.turn);
}
/** Points along the track from a place, without the place itself. */
function railAhead(from, way, long) {
  const out = []; let {n, k} = from; const seen = new Set();
  while (long > 0) {
    const p = RAILS.parts[n], left = way > 0 ? p.long - k : k; if (left >= long) { out.push(railPoint({n, k: k + way * long})); break; }
    out.push(way > 0 ? p.b : p.a); long -= left; const on = railNext(n, way)[0]; if (!on || seen.has(on.n)) break;
    n = on.n; seen.add(n); way = on.way; k = way > 0 ? 0 : RAILS.parts[n].long;
  }
  return out;
}
/** The shortest way that a train can go from one place to another, or null. */
function railRoute(from, to, most) {
  if (from.n === to.n) { const way = to.k >= from.k ? 1 : -1; return {first: way, last: way, points: [railPoint(to)], long: Math.abs(to.k - from.k)}; }
  const open = [1, -1].map((way) => ({n: from.n, way, long: way > 0 ? RAILS.parts[from.n].long - from.k : from.k, back: null})), done = new Set(); let best = null;
  while (open.length) {
    let m = 0; for (let i = 1; i < open.length; i++) if (open[i].long < open[m].long) m = i;
    const x = open.splice(m, 1)[0], key = x.n * 2 + (x.way > 0 ? 1 : 0); if (x.long > most || best && x.long >= best.long) break; if (done.has(key)) continue; done.add(key);
    for (const on of railNext(x.n, x.way)) {
      const {long} = RAILS.parts[on.n];
      if (on.n === to.n) { const all = x.long + (on.way > 0 ? to.k : long - to.k); if (all <= most && (!best || all < best.long)) best = {long: all, last: on.way, back: x}; } else open.push({n: on.n, way: on.way, long: x.long + long, back: x});
    }
  }
  if (!best) return null;
  const points = [railPoint(to)]; let first = 1; for (let x = best.back; x; x = x.back) { const p = RAILS.parts[x.n]; points.unshift(x.way > 0 ? p.b : p.a); first = x.way; }
  return {first, last: best.last, points, long: best.long};
}

/** A line of points with the distance of each from the first. */
function railLine(points) {
  const l = points.filter((p, i) => !i || gap3(p, points[i - 1]) > 1e-4), far = [0]; for (let i = 1; i < l.length; i++) far.push(far[i - 1] + gap3(l[i], l[i - 1])); return {points: l, far};
}
/** A point of the line; beyond its ends it goes on straight. */
function lineAt({points, far}, s) {
  if (points.length < 2) return points[0]; let a = 0, b = points.length - 1; while (b - a > 1) { const m = (a + b) >> 1; if (far[m] <= s) a = m; else b = m; }
  return mix3(points[a], points[b], (s - far[a]) / (far[b] - far[a]));
}
const lineHeading = (l, s) => sub3(lineAt(l, s + 0.5), lineAt(l, s - 0.5));

/** The cars of a train as [class, place behind the leading locomotive, turned round]. */
function trainCars(o) {
  const l = (o.raw.Vehicles || []).map((v) => v.ClassName || ''), engine = (c) => /Locomotive/.test(c); if (!l.length) return [['BP_Locomotive_C', 0, false]];
  const last = l.length - 1, lead = engine(l[0]) ? 0 : engine(l[last]) ? last : Math.max(0, l.findIndex(engine)), side = lead === last && lead ? -1 : 1;
  return l.map((c, i) => [c || 'BP_FreightWagon_C', (i - lead) * side, i !== lead && engine(c) && (i === 0 || i === last)]);
}
const trainSpot = (m, now) => m.rail.from + (m.rail.to - m.rail.from) * Math.min(1, (now - m.at) / 4200);

/** Finds the way of a train to the place that the game has just told. */
function railTrain(m, to, before, now) {
  layRails(); m.railed = RAILS.stamp; const was = before === null ? null : m.rail; m.rail = null; if (m.thing.bad) return;
  const place = onRail(to); if (!place) return;
  const room = trainCars(m.thing).length * CAR + 60, look = [Math.cos(to[3]), Math.sin(to[3]), 0], along = (way) => dot3(RAILS.parts[place.n].dir, look) * way >= 0 ? 1 : -1;
  if (was) {
    const here = lineAt(was, before), start = onRail(here, 1), road = start && railRoute(start, place, gap3(here, to) * 2 + 30);
    if (road && road.long < 0.02) { m.rail = {...was, from: before, to: before}; return; }
    if (road) {
      const same = dot3(RAILS.parts[start.n].dir, lineHeading(was, before)) * road.first >= 0;
      let past = was.points.filter((p, i) => same ? was.far[i] < before && was.far[i] > before - room : was.far[i] > before && was.far[i] < before + room); if (!same) past = past.reverse();
      const l = railLine([...past, here, ...road.points, ...railAhead(place, road.last, room)]), n = railLine([...past, here]).far; m.rail = {...l, from: n[n.length - 1], to: n[n.length - 1] + road.long, face: along(road.last)}; return;
    }
  }
  const way = along(1), back = railAhead(place, -way, room).reverse(), l = railLine([...back, railPoint(place), ...railAhead(place, way, room)]), n = railLine([...back, railPoint(place)]).far;
  m.rail = {...l, from: n[n.length - 1], to: n[n.length - 1], face: 1};
}
/** Where the locomotive and all cars are at this moment: [x, y, z, yaw, pitch]. */
function trainNow(m, now) {
  const s = m.rail ? trainSpot(m, now) : 0;
  m.cars = trainCars(m.thing).map(([cls, n, round]) => {
    if (!m.rail) { const [x, y, z, r] = m.now; return {cls, now: [x - Math.cos(r) * n * CAR, y - Math.sin(r) * n * CAR, z, r + (round ? Math.PI : 0), 0]}; }
    const mid = s - n * CAR * m.rail.face, a = lineAt(m.rail, mid + BOGIE), b = lineAt(m.rail, mid - BOGIE), d = sub3(a, b).map((x) => x * m.rail.face * (round ? -1 : 1));
    return {cls, now: [...mix3(a, b, 0.5), Math.atan2(d[1], d[0]), Math.atan2(d[2], Math.hypot(d[0], d[1]))]};
  });
  const lead = trainCars(m.thing).findIndex(([, n]) => n === 0); m.now = m.cars[lead].now;
}
