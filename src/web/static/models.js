'use strict';
/* Real shapes and surfaces of buildings for the 3D map. They come from the game of the administrator with the package of the own mod,
   see mod/pictures/Models.cs. What looks large is drawn whole, smaller things coarse and the smallest ones stay as the simple shapes in the same colour. */

const MODELS = {classes: null, materials: [], version: '', shapes: new Map(), textures: new Map(), busy: 0, wait: [], power: 1, slow: 0, rest: 0, hold: 30000, raised: false, choice: null, changed: true};

const SOLID_V = `#version 300 es
precision highp float; precision highp int;
layout(location=0) in vec4 whole_p; layout(location=1) in vec3 n; layout(location=2) in vec4 at; layout(location=3) in vec4 q; layout(location=4) in uint num; layout(location=5) in vec2 t;
uniform mat4 view; uniform vec3 eye, low, size; uniform int along; uniform float whole, grow; uniform vec3 paints[200];
out vec3 vn, vp; out vec2 uv; flat out int id; flat out vec3 first, second;
vec3 turn(vec4 r, vec3 v) { vec3 t = 2.0 * cross(r.xyz, v); return v + r.w * t + cross(r.xyz, t); }
void main() {
  vec3 p = vec3(whole_p.xy, whole_p.z + whole_p.w / 32767.0); float len = at.w == 0.0 ? whole : at.w; vec3 l = low + p * size;
  if (along == 1) l.x = p.x * len; else if (along == 2) l.z = p.z * len;
  l += n * grow; vec4 r = normalize(q); vec3 w = turn(r, l) + (at.xyz - eye);
  vn = turn(r, n); vp = w; uv = t; id = int(num & 16777215u); int k = int(num >> 24u) * 2; first = paints[k]; second = paints[k + 1]; gl_Position = view * vec4(w, 1);
}`;
const SOLID_F = `#version 300 es
precision highp float; precision highp int; precision highp sampler2DArray;
in vec3 vn, vp; in vec2 uv; flat in int id; flat in vec3 first, second;
uniform int mode, kind; uniform bool masked, worn; uniform vec3 colour; uniform float alpha; uniform sampler2D skin, mask; uniform sampler2DArray layers;
${LIGHT}
out vec4 frag;
void main() {
  if (mode == 1) { frag = vec4(float(id & 255), float((id >> 8) & 255), float((id >> 16) & 255), 255.0) / 255.0; return; }
  if (mode == 2) { frag = vec4(colour, alpha); return; }
  if (mode == 3) { frag = vec4(1); return; }
  vec3 c = colour; float gloss = 0.2, a = 1.0;
  if (kind == 0) {
    c = texture(skin, uv).rgb;
    if (masked) { vec3 m = texture(mask, uv).rgb; c = mix(c, c * first, m.g); c = mix(c, c * second, m.b); if (worn) c *= 0.45 + 0.55 * m.r; }
  } else if (kind == 4) { // nine surfaces in one small picture, the white ones are painted
    ivec2 i = ivec2(floor(fract(uv) * 3.0)); c = texture(skin, uv).rgb; if (i.x == 0 && i.y < 2) c *= i.y == 0 ? first : second;
  } else if (kind == 1) { // nine surfaces, the place in the texture says which one it is
    ivec2 i = ivec2(floor(uv * 3.0)); int k = ((i.x % 3) + 3) % 3 + (((i.y % 3) + 3) % 3) * 3;
    c = texture(layers, vec3(uv * 3.0, float(k))).rgb; c *= k == 0 ? first : k == 3 ? second : k == 1 ? vec3(0.746, 0.768, 0.798) : k == 5 ? vec3(0.249) : vec3(1); if (k == 4 || k == 6) gloss = 0.5;
  } else if (kind == 5) { // a picture of machines in orange, what is orange gets the paint
    c = texture(skin, uv).rgb; float o = clamp((c.r - c.b) * 1.6, 0.0, 1.0); c = mix(vec3(dot(c, vec3(0.3, 0.59, 0.11))), first, o);
  } else if (kind == 3) { c = vec3(0.62, 0.78, 0.82); gloss = 1.0; a = 0.32; }
  frag = vec4(haze(shine(c, normalize(vn + vec3(0, 0, 1e-5)), vp, gloss), vp), a);
}`;

const modelsOn = () => !!MODELS.classes && !M.off.has('models');
/** What belongs to the landscape has land/ before its name. */
const modelSource = (name) => name.startsWith('land/') ? WILD : MODELS;
const modelUrl = (name) => name.startsWith('land/') ? `api/land/file?name=${encodeURIComponent(name.slice(5))}&v=${WILD.version}` : `api/models/file?name=${encodeURIComponent(name)}&v=${MODELS.version}`;

async function loadModels() {
  const d = await api('models'), any = Object.keys(d.classes || {}).length > 0; if (d.version === MODELS.version && any === !!MODELS.classes) return;
  const gl = G3.gl; if (gl) { for (const s of MODELS.shapes.values()) dropShape(gl, s); for (const x of MODELS.textures.values()) if (x.tex) gl.deleteTexture(x.tex); }
  Object.assign(MODELS, {classes: any ? d.classes : null, materials: (d.materials || []).map((m) => m.k === 0 && /_TX_FactoryLod_BC/.test(m.t) ? {...m, k: 4, m: ''} : m.k === 0 && /_TX_Imposter/.test(m.t) ? {...m, k: 5, m: ''} : {...m, worn: !/_TX_Railing_01_MaskAO/.test(m.m) || /Railing|Pillar|Pipe_?Junction/.test(m.t)}), version: d.version, shapes: new Map(), textures: new Map(), wait: [], choice: null, changed: true}); ask3D(); if (G3.cv) drawLiveBar();
}
function dropShape(gl, s) { for (const l of s.lods || []) { gl.deleteVertexArray(l.vao); gl.deleteBuffer(l.corners); gl.deleteBuffer(l.numbers); } }

/** After the graphics card was started or lost everything has to be sent again. */
function startModels(gl, program) {
  MODELS.shapes = new Map(); MODELS.textures = new Map(); MODELS.wait = []; MODELS.choice = null; MODELS.changed = true;
  G3.solid = program(SOLID_V, SOLID_F); MODELS.buffer = gl.createBuffer(); MODELS.single = gl.createBuffer(); MODELS.smooth = gl.getExtension('EXT_texture_filter_anisotropic');
  const {p, u} = G3.solid; gl.useProgram(p); [['shade', 1], ['skin', 4], ['mask', 5], ['layers', 6]].forEach(([n, i]) => u[n] && gl.uniform1i(u[n], i));
}

/** At most a few files at once, the rest waits for its turn. */
function fetchModel(name, done) {
  const from = modelSource(name), version = from.version, gl = G3.gl, next = () => { while (MODELS.busy < 8 && MODELS.wait.length) MODELS.wait.shift()(); };
  // surfaces go first, they belong to shapes that are already seen
  MODELS.wait[done.blob ? 'unshift' : 'push'](() => {
    MODELS.busy++; fetch(modelUrl(name), {credentials: 'same-origin'}).then((r) => { if (!r.ok) throw new Error(name + ': ' + r.status); return done.blob ? r.blob().then((b) => createImageBitmap(b, {premultiplyAlpha: 'none', colorSpaceConversion: 'none'})) : r.arrayBuffer(); })
      .then((b) => { if (version === from.version && gl === G3.gl && !gl.isContextLost()) { done.then(b); if (!from.soon) from.soon = setTimeout(() => { from.soon = 0; from.changed = true; ask3D(); }, 250); } }).catch((e) => console.warn(e)).finally(() => { MODELS.busy--; next(); });
  });
  next();
}

/** The shape of a class: null when there is none, without lods until it is here. */
function modelOf(cls) {
  const key = cls.replace(/_C$/, ''), known = MODELS.classes && MODELS.classes[key]; if (!known) return null;
  let s = MODELS.shapes.get(key); if (!s) MODELS.shapes.set(key, s = {asked: false, lods: null, file: known.f}); return s;
}
const ENOUGH = 2000; // triangles of a shape in the distance
/** A coarse shape for the distance out of a finer one: corners in one small cube move to one place, so that no holes appear. */
function coarser(b, from, l, size) {
  const raw = b.slice(from + l.v[0], from + l.v[0] + l.v[1] * 16), place = new Int16Array(raw), up = new Int8Array(raw), data = b.slice(from + l.i[0], from + l.i[0] + l.i[1] * l.i[2]), numbers = l.i[2] === 4 ? new Uint32Array(data) : new Uint16Array(data), most = Math.max(...size);
  const half = (x) => { const e = x >> 10 & 31, f = x & 1023, v = e ? 2 ** (e - 15) * (1 + f / 1024) : f * 2 ** -24; return x & 32768 ? -v : v; };
  const skin = new Int32Array(l.v[1]); for (let i = 0; i < l.v[1]; i++) skin[i] = (Math.floor(half(place[i * 8 + 6] & 65535) * 3) & 15) * 128 + (Math.floor(half(place[i * 8 + 7] & 65535) * 3) & 15) * 8 + (up[i * 16 + 8] > 0 ? 4 : 0) + (up[i * 16 + 9] > 0 ? 2 : 0) + (up[i * 16 + 10] > 0 ? 1 : 0); // corners far apart on the picture or turned elsewhere stay apart
  for (let cubes = 120; ; cubes *= 0.8) {
    const cell = new Int32Array(l.v[1]), side = size.map((x) => x / most * cubes / 65536); for (let i = 0; i < cell.length; i++) cell[i] = Math.floor((place[i * 8] + 32768) * side[0]) << 14 | Math.floor((place[i * 8 + 1] + 32768) * side[1]) << 7 | Math.floor((place[i * 8 + 2] + 32768) * side[2]);
    const spots = new Map(); for (let i = 0; i < cell.length; i++) { let m = spots.get(cell[i]); if (!m) spots.set(cell[i], m = [0, 0, 0, 0]); for (let k = 0; k < 3; k++) m[k] += place[i * 8 + k]; m[3]++; }
    const out = [], parts = [], corners = [];
    for (const [m, first, count] of l.parts) {
      const one = new Map(), seen = new Set(), start = out.length, pick = (i) => { const k = cell[i] * 2048 + skin[i], n = one.get(k); if (n !== undefined) return n; one.set(k, corners.length); return corners.push(i) - 1; };
      for (let i = first; i < first + count; i += 3) {
        const [p, q, r] = [numbers[i], numbers[i + 1], numbers[i + 2]]; if (cell[p] === cell[q] || cell[q] === cell[r] || cell[p] === cell[r]) continue;
        const t = [pick(p), pick(q), pick(r)], least = t.indexOf(Math.min(...t)), k = t[least] + ',' + t[(least + 1) % 3] + ',' + t[(least + 2) % 3]; if (seen.has(k)) continue; seen.add(k); out.push(...t);
      }
      if (out.length > start) parts.push([m, start, out.length - start]);
    }
    if (out.length > ENOUGH * 3 && cubes >= 8) continue;
    const own = new Int16Array(corners.length * 8); corners.forEach((i, n) => { own.set(place.subarray(i * 8, i * 8 + 8), n * 8); const m = spots.get(cell[i]); for (let k = 0; k < 3; k++) own[n * 8 + k] = Math.round(m[k] / m[3]); });
    return {corners: own, numbers: l.i[2] === 4 ? new Uint32Array(out) : new Uint16Array(out), parts};
  }
}
function askShape(s) {
  if (s.asked) return; s.asked = true;
  fetchModel(s.file, {then(b) {
    const gl = G3.gl, size = new DataView(b).getUint32(0, true), head = JSON.parse(new TextDecoder().decode(new Uint8Array(b, 4, size))), from = 4 + size; s.low = head.low; s.size = head.size;
    const last = head.lods[head.lods.length - 1], rough = last && last.i[1] > ENOUGH * 4.5 && !/^land|ProjectAssembly/.test(s.file) ? coarser(b, from, last, s.size) : null, all = rough && rough.parts.length ? [head.lods[0], {...last, parts: rough.parts, own: rough.numbers, corners: rough.corners}] : head.lods;
    s.lods = all.map((l) => {
      const vao = gl.createVertexArray(), corners = gl.createBuffer(), numbers = gl.createBuffer(); gl.bindVertexArray(vao);
      gl.bindBuffer(gl.ARRAY_BUFFER, corners); gl.bufferData(gl.ARRAY_BUFFER, l.corners || new Uint8Array(b, from + l.v[0], l.v[1] * 16), gl.STATIC_DRAW);
      gl.vertexAttribPointer(0, 4, gl.SHORT, true, 16, 0); gl.vertexAttribPointer(1, 3, gl.BYTE, true, 16, 8); gl.vertexAttribPointer(5, 2, gl.HALF_FLOAT, false, 16, 12);
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, numbers); gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, l.own || new Uint8Array(b, from + l.i[0], l.i[1] * l.i[2]), gl.STATIC_DRAW);
      for (const i of [0, 1, 2, 3, 4, 5]) gl.enableVertexAttribArray(i); for (const i of [2, 3, 4]) gl.vertexAttribDivisor(i, 1); gl.bindVertexArray(null);
      return {vao, corners, numbers, parts: l.parts, each: l.i[2], kind: l.i[2] === 4 ? gl.UNSIGNED_INT : gl.UNSIGNED_SHORT, cost: (l.own ? l.own.length : l.i[1]) / 3};
    });
  }});
}

/** A texture, or null until it is here. Nine layers are one below another in the file. */
function textureOf(name, place, mirrored) {
  if (!name) return null; let x = MODELS.textures.get(name); if (x) return x.tex; MODELS.textures.set(name, x = {tex: null});
  fetchModel(name, {blob: true, then(b) {
    const gl = G3.gl, many = place === 6, target = many ? gl.TEXTURE_2D_ARRAY : gl.TEXTURE_2D, tex = gl.createTexture(), count = many ? Math.max(1, Math.round(b.height / b.width)) : 1; gl.activeTexture(gl.TEXTURE0 + place); gl.bindTexture(target, tex);
    if (many) {
      const w = b.width, high = Math.floor(b.height / count), c = new OffscreenCanvas(w, high), ctx = c.getContext('2d'); gl.texStorage3D(target, Math.floor(Math.log2(Math.max(w, high))) + 1, gl.RGBA8, w, high, 9);
      for (let i = 0; i < 9; i++) { ctx.drawImage(b, 0, -(i % count) * high); gl.texSubImage3D(target, 0, 0, 0, i, w, high, 1, gl.RGBA, gl.UNSIGNED_BYTE, c); }
    } else {
      gl.texImage2D(target, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, b); const c = new OffscreenCanvas(8, 8), ctx = c.getContext('2d', {willReadFrequently: true}); ctx.imageSmoothingQuality = 'high'; ctx.drawImage(b, 0, 0, 8, 8);
      const d = ctx.getImageData(0, 0, 8, 8).data; x.mean = [0, 1, 2].map((k) => { let sum = 0; for (let i = k; i < 256; i += 4) sum += d[i]; return sum / 64 / 255; });
    }
    b.close(); gl.generateMipmap(target); gl.texParameteri(target, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR); for (const k of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(target, k, mirrored ? gl.MIRRORED_REPEAT : gl.REPEAT);
    if (MODELS.smooth) gl.texParameterf(target, MODELS.smooth.TEXTURE_MAX_ANISOTROPY_EXT, 4); gl.activeTexture(gl.TEXTURE0); x.tex = tex;
  }});
  return null;
}

/** Parts that lie along a way are repeated, so that long ones are not stretched. */
const copiesOf = (s, along, len) => along ? Math.max(1, Math.min(40, Math.round(Math.abs(len) / Math.max(0.2, s.size[along === 1 ? 0 : 2])))) : 1;

/** The mean colour of a shape for its simple form in the distance, so that the change is hardly seen: what has always the same colour and how much of both paints. */
function toneOf(s) {
  if (s.tone !== undefined) return s.tone; const sum = new Array(9).fill(0); let all = 0; const add = (k, c, much) => c.forEach((v, i) => { sum[k * 3 + i] += v * much; });
  for (const [n, , numbers] of s.lods[s.lods.length - 1].parts) {
    const m = MODELS.materials[n]; if (m.k === 3) continue; all += numbers;
    if (m.k === 1 || m.k > 3) { add(0, [0.27, 0.27, 0.28], numbers * 0.6); add(1, [0.9, 0.9, 0.9], numbers * 0.4); continue; }
    if (m.k !== 0) { add(0, m.c, numbers); continue; }
    const x = MODELS.textures.get(m.t), y = MODELS.textures.get(m.m); if (!x || !x.mean || m.m && (!y || !y.mean)) { textureOf(m.t, 4, m.r); textureOf(m.m, 5, m.r); return null; } const [, p, q] = m.m ? y.mean : [0, 0, 0];
    add(0, x.mean, numbers * Math.max(0, 1 - p - q)); add(1, x.mean, numbers * p); add(2, x.mean, numbers * q);
  }
  return s.tone = all ? sum.map((v) => v / all) : null;
}

/** On a slow graphics card there is less detail. It comes back only after a while, or it would go up and down for ever. */
function minePower(dt) {
  if (!dt || MODELS.busy) return; const now = performance.now(); MODELS.slow = MODELS.slow * 0.9 + Math.min(dt, 0.3) * 0.1;
  if (MODELS.slow > 0.05 && MODELS.power > 0.12) { MODELS.power *= 0.75; if (MODELS.raised) MODELS.hold *= 3; MODELS.raised = false; }
  else if (MODELS.slow < 0.02 && MODELS.power < 1 && now - MODELS.rest > MODELS.hold) { MODELS.power = Math.min(1, MODELS.power * 1.3); MODELS.raised = true; } else return;
  MODELS.slow = 0.03; MODELS.rest = now; MODELS.changed = true;
}
/** A new limit is taken only when it differs a lot from the last one. */
const calm = (was, now) => was && Math.abs(Math.log2(now / was)) < 0.4 ? was : now;

/** Decides again how much is drawn of each part whenever the camera has moved a bit. It depends on how large the part looks:
    [whole, coarse, simple] of each group, one after another in one buffer. A part changes back later than it has changed. */
function chooseParts(dt) {
  if (!modelsOn() || !G3.count) { MODELS.choice = null; return; }
  minePower(dt);
  const e = G3.eye, was = MODELS.eye, off = [...M.off].join(); if (!MODELS.changed && was && MODELS.stamp === G3.stamp && MODELS.off === off && Math.hypot(e[0] - was[0], e[1] - was[1], e[2] - was[2]) < Math.max(1.5, G3.far * 0.05)) return;
  if (MODELS.stamp !== G3.stamp || !MODELS.level || MODELS.level.length !== G3.count) MODELS.level = new Uint8Array(G3.count).fill(2);
  Object.assign(MODELS, {eye: [...e], stamp: G3.stamp, off, changed: false});
  const v = G3.values, words = MODELS.words && MODELS.words.buffer === v.buffer ? MODELS.words : MODELS.words = new Uint32Array(v.buffer, v.byteOffset, G3.count * 6), {level} = MODELS, STEP = 8, bins = [new Float64Array(160), new Float64Array(160)], list = [], WHOLE = 0.05, COARSE = 0.006;
  const looks = (i, r, long) => r / Math.max(1, Math.hypot(v[i * 6] - e[0], v[i * 6 + 1] - e[1], v[i * 6 + 2] - e[2]) - long);
  for (const g of G3.groups) {
    g.model = null; if (M.off.has(g.kind) || M.off.has(g.cls)) continue; const s = modelOf(g.look); if (!s) continue; const along = g.shape.along;
    if (!s.lods) { for (let i = g.from; i < g.from + g.count; i++) if (looks(i, 4, along ? Math.abs(v[i * 6 + 3]) : 0) > COARSE) { askShape(s); break; } continue; }
    const near = s.lods[0].cost, coarse = s.lods[s.lods.length - 1].cost, [x, y, z] = s.size, r = Math.min(60, Math.max(1, Math.hypot(along === 1 ? 0 : x, y, along === 2 ? 0 : z) / 2)); list.push([g, s, r]);
    for (let i = g.from; i < g.from + g.count; i++) {
      const len = Math.abs(v[i * 6 + 3] || g.shape.whole || 1), a = looks(i, r, along ? len : r); if (a < COARSE * 0.8) continue; const b = Math.max(0, Math.min(159, Math.floor(Math.log2(a * 1024) * STEP))), n = copiesOf(s, along, len);
      bins[0][b] += near * n; bins[1][b] += coarse * n;
    }
  }
  const limit = (cost, most, least) => { let sum = 0, b = 159; for (; b >= 0; b--) { sum += cost[b]; if (sum > most) break; } return Math.max(least, b < 0 ? 0 : 2 ** ((b + 1) / STEP) / 1024); };
  const l0 = MODELS.l0 = calm(MODELS.l0, limit(bins[0], 5e6 * MODELS.power, WHOLE)), l1 = MODELS.l1 = Math.min(l0, calm(MODELS.l1, limit(bins[1], 9e6 * MODELS.power, COARSE)));
  let total = 0;
  for (const [g, s, r] of list) { // count first, then write
    const n = [0, 0, 0], along = g.shape.along;
    for (let i = g.from; i < g.from + g.count; i++) {
      const len = Math.abs(v[i * 6 + 3] || g.shape.whole || 1), a = looks(i, r, along ? len : r), old = level[i], k = level[i] = a > l0 * (old === 0 ? 0.8 : 1) ? 0 : a > l1 * (old < 2 ? 0.8 : 1) ? 1 : 2; n[k] += k === 2 ? 1 : copiesOf(s, along, len);
    }
    g.model = {s, from: [total, total + n[0], total + n[0] + n[1]], n}; total += n[0] + n[1] + n[2];
  }
  if (!MODELS.out || MODELS.out.length < total * 7) MODELS.out = new Uint32Array(Math.ceil(total * 1.3) * 7); const out = MODELS.out, real = new Float32Array(out.buffer);
  for (const [g, s] of list) {
    const at = [...g.model.from], along = g.shape.along;
    for (let i = g.from; i < g.from + g.count; i++) {
      const k = level[i], len = v[i * 6 + 3] || g.shape.whole || 1, n = k === 2 ? 1 : copiesOf(s, along, len); let way = null;
      if (n > 1) { const q = [words[i * 6 + 4], words[i * 6 + 5]], half = (x) => (x << 16 >> 16) / 32767, x = half(q[0]), y = half(q[0] >>> 16), z = half(q[1]), w = half(q[1] >>> 16); way = along === 1 ? [1 - 2 * (y * y + z * z), 2 * (x * y + w * z), 2 * (x * z - w * y)] : [2 * (x * z + w * y), 2 * (y * z - w * x), 1 - 2 * (x * x + y * y)]; }
      for (let c = 0; c < n; c++) {
        const o = at[k]++ * 7; for (let j = 0; j < 6; j++) out[o + j] = words[i * 6 + j]; out[o + 6] = i + 1 | G3.paint[i] << 24;
        if (way) { for (let j = 0; j < 3; j++) real[o + j] += way[j] * len * c / n; real[o + 3] = len / n; }
      }
    }
  }
  const gl = G3.gl; gl.bindBuffer(gl.ARRAY_BUFFER, MODELS.buffer); gl.bufferData(gl.ARRAY_BUFFER, out.subarray(0, total * 7), gl.DYNAMIC_DRAW); MODELS.choice = {total, whole: l0, coarse: l1};
}

const STATION = 23500; // metres, there the rope ends
/** The station that the rope of the Space Elevator ends at. It grows with the phases of the game. */
function stationOver(hidden) {
  const g = G3.groups.find((x) => x.cls === 'Build_SpaceElevator_C'); if (!g || !g.count || hidden(g) || !modelsOn()) return null;
  const s = modelOf('BP_ProjectAssembly_' + Math.min(5, Number(/\d+$/.exec(G3.phase || '0') || 0))); if (!s) return null; if (!s.lods) { askShape(s); return null; } if (!s.lods.length) return null;
  const b = new ArrayBuffer(24), v = new DataView(b); [G3.values[g.from * 6], G3.values[g.from * 6 + 1], STATION - s.low[2], 0].forEach((n, i) => v.setFloat32(i * 4, n, true)); v.setInt16(20, 32767, true); // always turned the same way
  const gl = G3.gl; gl.bindBuffer(gl.ARRAY_BUFFER, MODELS.single); gl.bufferData(gl.ARRAY_BUFFER, b, gl.DYNAMIC_DRAW); return s;
}

/** Surfaces one after another; the glass is drawn last, because what is behind it is seen. */
function drawShape(s, lod, along, whole, buffer, stride, from, count, mode, glass, id = 0) {
  const gl = G3.gl, {u} = G3.solid, l = s.lods[Math.min(lod, s.lods.length - 1)], parts = mode ? l.parts : l.parts.filter((x) => (MODELS.materials[x[0]].k === 3) === glass); if (!count || !parts.length) return;
  gl.bindVertexArray(l.vao); gl.bindBuffer(gl.ARRAY_BUFFER, buffer); gl.vertexAttribPointer(2, 4, gl.FLOAT, false, stride, from * stride); gl.vertexAttribPointer(3, 4, gl.SHORT, true, stride, from * stride + 16);
  if (stride === 28) { gl.enableVertexAttribArray(4); gl.vertexAttribIPointer(4, 1, gl.UNSIGNED_INT, stride, from * stride + 24); } else { gl.disableVertexAttribArray(4); gl.vertexAttribI4ui(4, id, 0, 0, 0); }
  gl.uniform3fv(u.low, s.low); gl.uniform3fv(u.size, s.size); gl.uniform1i(u.along, along); gl.uniform1f(u.whole, whole || 1);
  for (const [n, first, numbers] of parts) {
    if (!mode) {
      const m = MODELS.materials[n]; let kind = m.k; const place = kind === 1 ? 6 : 4, own = kind < 2 || kind > 3, tex = own ? textureOf(m.t, place, m.r) : null, mask = kind === 0 ? textureOf(m.m, 5, m.r) : null; if (own && !tex) kind = 2;
      if (tex) { gl.activeTexture(gl.TEXTURE0 + place); gl.bindTexture(place === 6 ? gl.TEXTURE_2D_ARRAY : gl.TEXTURE_2D, tex); } if (mask) { gl.activeTexture(gl.TEXTURE5); gl.bindTexture(gl.TEXTURE_2D, mask); }
      gl.uniform1i(u.kind, kind); gl.uniform1i(u.masked, mask ? 1 : 0); gl.uniform1i(u.worn, m.worn ? 1 : 0); gl.uniform3fv(u.colour, m.c);
    } else if (mode === 3 && MODELS.materials[n].k === 3) continue;
    gl.drawElementsInstanced(gl.TRIANGLES, numbers, l.kind, first * l.each, count);
  }
  gl.activeTexture(gl.TEXTURE0);
}
function drawModels(mode, hidden) {
  const gl = G3.gl, {p, u} = G3.solid, list = MODELS.choice ? G3.groups.filter((g) => g.model && !hidden(g)) : [], station = mode ? null : stationOver(hidden), alive = G3.alive || []; if (!list.length && !alive.length && !station) return;
  gl.useProgram(p); giveLight(G3.solid); gl.uniform1i(u.mode, mode); gl.uniform1f(u.grow, 0); gl.uniform1f(u.alpha, 1);
  for (const glass of mode ? [false] : [false, true]) {
    if (glass) { gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false); }
    for (const g of list) for (const lod of [0, 1]) drawShape(g.model.s, mode === 3 ? 1 : lod, g.shape.along, g.shape.whole, MODELS.buffer, 28, g.model.from[lod], g.model.n[lod], mode, glass);
    for (const [s, i, id] of alive) drawShape(s, mode === 3 ? 1 : 0, 0, 1, G3.lively, 24, i, 1, mode, glass, id);
    if (station) { gl.uniform1f(u.fog, fogNow() * 0.1); drawShape(station, 0, 0, 1, MODELS.single, 24, 0, 1, 0, glass); gl.uniform1f(u.fog, fogNow()); } // so large and high that it is seen through the haze
    if (glass) { gl.depthMask(true); gl.disable(gl.BLEND); }
  }
  gl.bindVertexArray(null);
}
