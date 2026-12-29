'use strict';
/* The landscape from the files of the game: ground with its kinds of soil, rocks, arches, caves, trees and water. It comes with the package
   of the own mod, see mod/pictures/Land.cs. The browser chooses what is worth drawing by how large it looks from the camera. */

const WILD = {on: false, version: '', shapes: [], materials: [], things: null, picture: null, layers: null, means: null, count: 0, loading: false, changed: true, choice: null};

const NATURE_V = `#version 300 es
precision highp float; precision highp int;
layout(location=0) in vec3 p; layout(location=1) in vec3 n; layout(location=2) in vec3 at; layout(location=3) in vec4 q; layout(location=5) in vec2 t; layout(location=6) in vec3 grow;
uniform mat4 view; uniform vec3 eye, low, size; out vec3 vn, vp; out vec2 uv;
vec3 turn(vec4 r, vec3 v) { vec3 t = 2.0 * cross(r.xyz, v); return v + r.w * t + cross(r.xyz, t); }
void main() { vec4 r = normalize(q); vec3 s = mix(grow, vec3(1e-4), lessThan(abs(grow), vec3(1e-4))), w = turn(r, (low + p * size) * s) + (at - eye); vn = turn(r, n / s); vp = w; uv = t; gl_Position = view * vec4(w, 1); }`;
const NATURE_F = `#version 300 es
precision highp float; precision highp int;
in vec3 vn, vp; in vec2 uv; uniform int kind; uniform bool plain, top; uniform vec2 wide; uniform vec3 colour; uniform sampler2D skin, mask;
${LIGHT}
out vec4 frag;
vec3 around(sampler2D s, vec3 g, vec3 k) { return texture(s, g.yz).rgb * k.x + texture(s, g.xz).rgb * k.y + texture(s, g.xy).rgb * k.z; }
void main() {
  vec4 c = vec4(colour, 1); if (kind == 0 || kind == 4) c = texture(skin, uv) * vec4(colour, 1); if (kind == 4 && c.a < 0.35) discard;
  if (plain) { frag = vec4(0); return; }
  vec3 n = normalize(vn + vec3(0, 0, 1e-5)); if (kind == 4) { if (dot(n, vp) > 0.0) n = -n; n = normalize(n + vec3(0, 0, 0.9)); }
  if (kind == 5) { // a rock has its texture from all sides, and what grows around lies on its top
    vec3 g = vp + eye, k = pow(abs(n), vec3(4)); k /= k.x + k.y + k.z; float far = length(vp);
    c.rgb = around(skin, g / wide.x, k) * colour; c.rgb *= mix(vec3(1), around(skin, g / wide.x * 5.3, k) / max(textureLod(skin, vec2(0.5), 12.0).rgb, vec3(0.05)), 0.45 * clamp(1.2 - far / 400.0, 0.0, 1.0));
    if (top) c.rgb = mix(c.rgb, texture(mask, g.xy / wide.y).rgb, smoothstep(0.55, 0.8, n.z + (noise(g.xy * 0.4) - 0.5) * 0.25));
  }
  frag = vec4(haze(shine(c.rgb, n, vp, 0.0), vp), 1);
}`;

const worldUrl = (name) => modelUrl('land/' + name);
const worldFile = async (name) => { const r = await fetch(worldUrl(name), {credentials: 'same-origin'}); if (!r.ok) throw new Error(name + ': ' + r.status); return r; };

async function loadNature() {
  if (WILD.loading) return; WILD.loading = true;
  try {
    const d = await api('land'); if (d.version === WILD.version) return; if (!d.version) return;
    const old = WILD.version; WILD.version = d.version;
    try {
      const g = d.ground, bitmap = (name) => worldFile(name).then((r) => r.blob()).then((b) => createImageBitmap(b, {premultiplyAlpha: 'none', colorSpaceConversion: 'none'})), data = (name) => worldFile(name).then((r) => r.arrayBuffer());
      const [height, water, picture, layers, things] = await Promise.all([data('height.bin'), data('water.bin'), bitmap('ground.png'), bitmap('layers.png'), data('things.bin')]);
      const l = joinLand(g, summed(height, g.side), summed(water, MEASURED.side)); // LAND is of this landscape from now on
      if (G3.gl) forgetNature(G3.gl);
      Object.assign(WILD, {on: true, sea: l.sea, materials: d.materials, picture, layers, means: g.means, things, count: d.shapes.reduce((n, s) => n + s.n, 0), soilSent: false, changed: true, choice: null});
      l.pieces = landPieces(l); WILD.shapes = d.shapes.map((s) => sortThings(s, things)); G3.land = l; G3.landNew = true; M.relief = null; WILD.built = -1; ask3D(); repaintMap(); showLand();
    } catch (e) { WILD.version = old; throw e; }
  } finally { WILD.loading = false; }
}
/** Files have differences from the left neighbour, first their lower bytes. */
function summed(buffer, side) {
  const b = new Uint8Array(buffer), n = side * side, o = new Uint16Array(n); for (let y = 0, k = 0; y < side; y++) for (let x = 0, sum = 0; x < side; x++, k++) o[k] = sum = sum + (b[k] | b[n + k] << 8) & 65535; return o;
}
/** Puts heights and water into one net. Water reaches one cell under the shore, so that it ends exactly where the land rises over it. */
function joinLand(g, height, water) {
  const n = g.side, top = Math.max(Math.abs(g.low), Math.abs(g.low + 65535 * g.unit)); let high = 0; for (let k = 0; k < n * n; k++) if (height[k] > high) high = height[k];
  const unit = Math.max(0.02, Math.min(top, Math.max(Math.abs(g.low), Math.abs(g.low + high * g.unit)) + 50) / 32000), a = new Int16Array(n * n), w = new Int16Array(n * n), W = MEASURED.side, raw = new Int16Array(water.buffer);
  Object.assign(LAND, {side: n, step: g.step, piece: 64, x: g.x, y: g.y, unit});
  for (let k = 0; k < n * n; k++) a[k] = height[k] ? Math.round((g.low + (height[k] - 1) * g.unit) / unit) : LAND.void;
  const cell = (v, from) => (from + v * g.step), us = Array.from({length: n}, (_, x) => (cell(x, g.x) - MEASURED.x) / MEASURED.step), vs = Array.from({length: n}, (_, y) => (cell(y, g.y) - MEASURED.y) / MEASURED.step);
  for (let y = 0, k = 0; y < n; y++) { const v0 = Math.floor(vs[y]); for (let x = 0; x < n; x++, k++) {
    const u0 = Math.floor(us[x]); let z = LAND.none; for (let j = 0; j < 2; j++) for (let i = 0; i < 2; i++) { const u = u0 + i, v = v0 + j; if (u >= 0 && v >= 0 && u < W && v < W && raw[v * W + u] > z) z = raw[v * W + u]; }
    w[k] = z === LAND.none ? z : Math.max(-32766, Math.min(32767, Math.round(z * 0.1 / unit)));
  } }
  return {height: a, water: w, sea: openSea(raw, (x, y) => { const u = Math.round((x - g.x) / g.step), v = Math.round((y - g.y) / g.step); return u >= 0 && v >= 0 && u < n && v < n && height[v * n + u] > 0; })};
}
/** The open sea goes on behind the border of the world: a small map of where it is, one point for every 16 metres. */
function openSea(raw, known) {
  const W = MEASURED.side, n = W / 4, o = new Uint8Array(n * n), count = new Map(), cell = MEASURED.step * 4;
  for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) { const z = raw[(y * 4 + 2) * W + x * 4 + 2]; if (z > -195 && z < -140) { o[y * n + x] = 255; count.set(z, (count.get(z) || 0) + 1); } }
  const spread = (from, step, most) => { let k = 0; while (k < most && !o[from + k * step]) k++; if (k < most) for (let i = 0; i < k; i++) o[from + i * step] = 255; };
  for (let y = 0; y < n; y++) { spread(y * n, 1, 45); spread(y * n + n - 1, -1, 22); } for (let x = 0; x < n; x++) { spread(x, n, 22); spread((n - 1) * n + x, -n, 22); }
  // a gap in the sea along the border is sea too, only the large one in the south is the end of the world
  const land = new Uint8Array(n * n); for (let y = 0, k = 0; y < n; y++) for (let x = 0; x < n; x++, k++) land[k] = known(MEASURED.x + (x + 0.5) * cell, MEASURED.y + (y + 0.5) * cell) ? 1 : 0;
  const rim = []; for (let i = 0; i < n - 1; i++) rim.push(i); for (let i = 0; i < n - 1; i++) rim.push(i * n + n - 1); for (let i = n - 1; i > 0; i--) rim.push((n - 1) * n + i); for (let i = n - 1; i > 0; i--) rim.push(i * n);
  const empty = (k) => !o[k] && !land[k], outside = new Uint8Array(n * n), first = rim.findIndex((k) => !empty(k));
  const flood = (from, mark) => { const l = from.filter(empty); l.forEach(mark); while (l.length) { const k = l.pop(), x = k % n; for (const [i, ok] of [[k - 1, x > 0], [k + 1, x < n - 1], [k - n, k >= n], [k + n, k < n * n - n]]) if (ok && empty(i) && !outside[i]) { mark(i); l.push(i); } } };
  if (first >= 0) for (let i = 0; i < rim.length; i++) {
    const at = (j) => rim[(first + j) % rim.length]; if (!empty(at(i))) continue; let j = i; while (j < rim.length && empty(at(j))) j++;
    const gap = []; for (let k = i; k < j; k++) gap.push(at(k)); if (o[at(i - 1)] && o[at(j)] && gap.length < rim.length * 0.2) flood(gap, (k) => { o[k] = 255; }); i = j;
  }
  flood(rim, (k) => { outside[k] = 1; });
  const level = [...count].sort((a, b) => b[1] - a[1])[0]; if (!level) return null;
  // how near the sea without a known bottom is, and how far the hole behind the end of the world: there the sea goes over into the fog
  const deep = new Float32Array(n * n).fill(1e6), hole = new Float32Array(n * n).fill(1e6), soft = new Uint8Array(n * n * 2);
  for (let k = 0; k < n * n; k++) if (o[k] && !land[k]) deep[k] = 0; else if (outside[k]) hole[k] = 0;
  const reach = (d) => { const near = (k, i, far) => { if (d[i] + far < d[k]) d[k] = d[i] + far; }, turn = (f) => { for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) f(x, y); }, D = cell * Math.SQRT2;
    turn((x, y) => { const k = y * n + x; if (x) near(k, k - 1, cell); if (y) { near(k, k - n, cell); if (x) near(k, k - n - 1, D); if (x < n - 1) near(k, k - n + 1, D); } });
    turn((a, b) => { const x = n - 1 - a, y = n - 1 - b, k = y * n + x; if (x < n - 1) near(k, k + 1, cell); if (y < n - 1) { near(k, k + n, cell); if (x < n - 1) near(k, k + n + 1, D); if (x) near(k, k + n - 1, D); } }); };
  reach(deep); reach(hole); for (let k = 0; k < n * n; k++) { soft[k * 2] = 255 * Math.max(0, 1 - deep[k] / 420); soft[k * 2 + 1] = 255 * Math.min(1, hole[k] / 700); }
  return {n, map: o, soft, level: level[0] * 0.1};
}
/** The sea for the flat map. */
function seaPicture() {
  const s = WILD.sea; if (!WILD.on || !s) return null; if (s.picture) return s.picture;
  const c = document.createElement('canvas'); c.width = c.height = s.n; const x = c.getContext('2d'), d = x.createImageData(s.n, s.n); s.map.forEach((v, i) => { if (v) d.data.set([26, 62, 88, 255], i * 4); }); x.putImageData(d, 0, 0); return s.picture = c;
}
const SEA_F = `#version 300 es
precision highp float; precision highp int; in vec3 w; in vec2 uv; uniform sampler2D sea; uniform vec4 around; out vec4 frag;
${LIGHT}
${WATER}
void main() {
  vec2 g = w.xy + eye.xy, o = seaAt(sea, g, around); float a = smoothstep(0.84, 0.95, o.r) * smoothstep(0.0, 1.0, o.g) * (1.0 - smoothstep(11000.0, 15500.0, length(w))); if (a < 0.004) discard;
  frag = vec4(water(g, w, 60.0).rgb, a);
}`;
/** Where the sea is, for the program that draws it and for the one of the known water. */
function useSea(u) {
  const gl = G3.gl, s = WILD.sea, W = MEASURED, on = WILD.on && !!s; if (u.open) gl.uniform1i(u.open, on ? 1 : 0); if (!on) return;
  gl.activeTexture(gl.TEXTURE10);
  if (!s.tex || s.gl !== gl) { s.gl = gl; s.tex = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, s.tex); gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RG8, s.n, s.n, 0, gl.RG, gl.UNSIGNED_BYTE, s.soft); gl.pixelStorei(gl.UNPACK_ALIGNMENT, 4); for (const k of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, k, gl.LINEAR); for (const k of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, k, gl.CLAMP_TO_EDGE); }
  gl.bindTexture(gl.TEXTURE_2D, s.tex); gl.activeTexture(gl.TEXTURE0); gl.uniform1i(u.sea, 10); gl.uniform4f(u.around, W.x, W.y, W.side * W.step, W.side * W.step); gl.uniform1f(u.height, s.level);
}
function drawSea() {
  const s = WILD.sea; if (!WILD.on || !s || !landShown() || M.off.has('water')) return;
  const gl = G3.gl, {p, u} = G3.sea; sendLand(); gl.useProgram(p); giveLight(G3.sea); gl.uniform1i(u.shade, 1); useSea(u); gl.uniform4f(u.box, G3.eye[0] - 5000, G3.eye[1] - 5000, G3.eye[0] + 5000, G3.eye[1] + 5000); gl.uniform1f(u.height, s.level - 0.4);
  gl.bindVertexArray(G3.floorVao); gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); gl.disable(gl.BLEND);
}
/** Things of one shape in squares of 128 m. They are already sorted by them. */
function sortThings(s, buffer) {
  const f = new Float32Array(buffer), b = new Uint16Array(buffer), cells = [], half = (x) => { const e = x >> 10 & 31, m = x & 1023; return e ? 2 ** (e - 15) * (1 + m / 1024) : m / 2 ** 24; }; let c = null, key = '';
  for (let i = s.at; i < s.at + s.n; i++) { // huge rocks behind the border are only the horizon of the game, on a map they would float in the air
    const x = f[i * 7], y = f[i * 7 + 1], z = f[i * 7 + 2], to = Math.floor(x / 128) + '|' + Math.floor(y / 128), size = s.r * Math.max(half(b[i * 14 + 10]), half(b[i * 14 + 11]), half(b[i * 14 + 12]));
    if (x < WORLD.x0 - 100 || x > WORLD.x1 + 100 || y < WORLD.y0 - 100 || y > WORLD.y1 + 100 || size > 250) { key = ''; continue; }
    if (to !== key) { key = to; cells.push(c = {from: i, n: 0, size: 0, box: [x, y, z, x, y, z]}); }
    c.n++; c.size = Math.max(c.size, size); [x, y, z].forEach((v, k) => { c.box[k] = Math.min(c.box[k], v); c.box[k + 3] = Math.max(c.box[k + 3], v); });
  }
  for (const o of cells) { o.at = [0, 1, 2].map((k) => (o.box[k] + o.box[k + 3]) / 2); o.reach = Math.hypot(...[0, 1, 2].map((k) => (o.box[k + 3] - o.box[k]) / 2)) + o.size; }
  return {k: s.k, r: s.r, cells, shape: {asked: false, lods: null, file: 'land/' + s.f}};
}

/* ---- the graphics card ---- */

function startNature(gl, program) {
  G3.sea = program(GROUND_V, SEA_F); G3.nature = program(NATURE_V, NATURE_F); const {p, u} = G3.nature; gl.useProgram(p); gl.uniform1i(u.shade, 1); gl.uniform1i(u.skin, 4); gl.uniform1i(u.mask, 5);
  Object.assign(WILD, {buffer: gl.createBuffer(), soilSent: false, soil: null, changed: true, choice: null}); for (const s of WILD.shapes) s.shape = {asked: false, lods: null, file: s.shape.file};
}
function forgetNature(gl) {
  for (const s of WILD.shapes) dropShape(gl, s.shape); for (const [name, x] of MODELS.textures) if (name.startsWith('land/')) { if (x.tex) gl.deleteTexture(x.tex); MODELS.textures.delete(name); }
}
/** Slopes and kinds of soil for the ground. */
function sendSoil() {
  if (!WILD.on || WILD.soilSent) return; WILD.soilSent = true;
  const gl = G3.gl, n = LAND.side, {height} = G3.land, slopes = new Int8Array(n * n * 2), old = WILD.soil; if (old) old.forEach((x) => gl.deleteTexture(x));
  for (let y = 0, k = 0; y < n; y++) for (let x = 0; x < n; x++, k++) {
    const z = height[k]; if (z <= LAND.void) continue; const at = (i, ok) => ok && height[i] > LAND.void ? height[i] : z;
    const a = (at(k - 1, x > 0) - at(k + 1, x < n - 1)) * LAND.unit, b = (at(k - n, y > 0) - at(k + n, y < n - 1)) * LAND.unit, l = 127 / Math.sqrt(a * a + b * b + 4 * LAND.step * LAND.step); slopes[k * 2] = a * l; slopes[k * 2 + 1] = b * l;
  }
  const [s, g, k] = WILD.soil = [gl.createTexture(), gl.createTexture(), gl.createTexture()], smooth = (target, wrap) => { gl.generateMipmap(target); gl.texParameteri(target, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR); for (const w of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(target, w, wrap); if (MODELS.smooth) gl.texParameterf(target, MODELS.smooth.TEXTURE_MAX_ANISOTROPY_EXT, 4); };
  gl.activeTexture(gl.TEXTURE7); gl.bindTexture(gl.TEXTURE_2D, s); gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RG8_SNORM, n, n, 0, gl.RG, gl.BYTE, slopes); gl.pixelStorei(gl.UNPACK_ALIGNMENT, 4);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR); for (const w of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, w, gl.CLAMP_TO_EDGE);
  gl.activeTexture(gl.TEXTURE8); gl.bindTexture(gl.TEXTURE_2D, g); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, WILD.picture); smooth(gl.TEXTURE_2D, gl.CLAMP_TO_EDGE);
  const l = WILD.layers, w = l.width, count = Math.max(1, Math.min(24, Math.round(l.height / w))), c = new OffscreenCanvas(w, w), ctx = c.getContext('2d'); gl.activeTexture(gl.TEXTURE9); gl.bindTexture(gl.TEXTURE_2D_ARRAY, k); gl.texStorage3D(gl.TEXTURE_2D_ARRAY, Math.floor(Math.log2(w)) + 1, gl.RGBA8, w, w, count);
  for (let i = 0; i < count; i++) { ctx.drawImage(l, 0, -i * w); gl.texSubImage3D(gl.TEXTURE_2D_ARRAY, 0, 0, 0, i, w, w, 1, gl.RGBA, gl.UNSIGNED_BYTE, c); } smooth(gl.TEXTURE_2D_ARRAY, gl.REPEAT); gl.activeTexture(gl.TEXTURE0);
}
function useSoil(u) {
  const gl = G3.gl, on = WILD.on && !!WILD.soil; gl.uniform1i(u.soil, on ? 1 : 0); if (on && u['means[0]']) gl.uniform3fv(u['means[0]'], WILD.means.slice(0, 24).flat());
}

/** Where the lowest part of the factory over each square of four metres is: no trees grow through it. */
function builtOver() {
  if (WILD.built === G3.stamp) return; WILD.built = G3.stamp; const n = 2048, o = WILD.roof = new Float32Array(n * n).fill(1e9), v = G3.values;
  for (const g of G3.groups || []) { if (g.way || /^(BP_|Char_)/.test(g.cls)) continue; const wide = g.kind === 'floor' || g.kind === 'wall' ? 1 : 2; for (let i = g.from; i < g.from + g.count; i++) {
    const x = Math.floor(v[i * 6] / 4) + n / 2, y = Math.floor(v[i * 6 + 1] / 4) + n / 2, z = v[i * 6 + 2]; for (let b = -wide; b <= wide; b++) for (let a = -wide; a <= wide; a++) { const k = (y + b) * n + x + a; if (x + a >= 0 && x + a < n && k >= 0 && k < n * n && z < o[k]) o[k] = z; }
  } }
}
const underFactory = (x, y, z) => { const n = 2048, u = Math.floor(x / 4) + n / 2, v = Math.floor(y / 4) + n / 2; if (u < 0 || v < 0 || u >= n || v >= n) return false; const d = WILD.roof[v * n + u] - z; return d < 25 && d > -40; };

/** Decides again what is worth drawing whenever the camera has moved or turned: things that look large enough, as many as the computer can take. */
function chooseThings() {
  if (!WILD.on || !landShown()) { WILD.choice = null; return; }
  const e = G3.eye, f = G3.front, was = WILD.eye, off = [M.off.has('rocks'), M.off.has('trees')].join(), up = G3.eye[2] - G3.at[2];
  if (!WILD.changed && was && WILD.offs === off && WILD.built === G3.stamp && WILD.power === MODELS.power && dot3(f, WILD.front) > 0.985 && Math.hypot(e[0] - was[0], e[1] - was[1], e[2] - was[2]) < Math.max(4, Math.min(60, Math.abs(up) * 0.06))) return;
  builtOver(); Object.assign(WILD, {eye: [...e], front: [...f], offs: off, changed: false, power: MODELS.power});
  const wide = Math.atan(0.45 * Math.hypot(1, G3.cv.width / G3.cv.height)) + 0.2, seen = [], bins = new Float64Array(200), STEP = 12, bin = (x) => Math.max(0, Math.min(199, Math.floor(Math.log2(x * 4096) * STEP)));
  for (const s of WILD.shapes) {
    const tree = s.k === 'tree'; if (M.off.has(tree ? 'trees' : 'rocks')) continue; const o = s.shape;
    for (const c of s.cells) {
      const d = [c.at[0] - e[0], c.at[1] - e[1], c.at[2] - e[2]], far = Math.hypot(...d), gap = Math.max(1, far - c.reach); if (gap > 9000) continue;
      if (far > c.reach + 250 && Math.acos(Math.max(-1, Math.min(1, dot3(d, f) / far))) > wide + Math.asin(Math.min(1, c.reach / far))) continue;
      const look = c.size / gap * (tree ? 0.45 : 1); if (look < 0.0035) { c.seen = false; continue; } const near = c.near = c.size / gap > (c.near ? 0.12 : 0.16), l = o.lods && o.lods[near ? 0 : o.lods.length - 1];
      seen.push([s, c, look, near]); bins[bin(look)] += (l ? l.cost : tree ? 300 : 500) * c.n;
    }
  }
  let sum = 0, b = 199; for (; b > 0 && sum + bins[b] < 5e6 * MODELS.power; b--) sum += bins[b];
  const least = WILD.least = calm(WILD.least, Math.max(0.0035, b ? 2 ** ((b + 1) / STEP) / 4096 : 0)), groups = new Map(); let total = 0;
  for (const [s, c, look, near] of seen) { if (!(c.seen = look >= least * (c.seen ? 0.8 : 1))) continue; if (!s.shape.lods) { askShape(s.shape); continue; } if (!s.shape.lods.length) continue; const k = groups.get(s) || groups.set(s, [[], []]).get(s); k[near ? 0 : 1].push(c); total += c.n; }
  if (!WILD.out || WILD.out.length < total * 7) WILD.out = new Uint32Array(Math.ceil(total * 1.3 + 16) * 7);
  const out = WILD.out, all = new Uint32Array(WILD.things), real = new Float32Array(WILD.things), list = []; let to = 0;
  for (const [s, k] of groups) k.forEach((cells, lod) => {
    const from = to; for (const c of cells) {
      if (s.k !== 'tree') { out.set(all.subarray(c.from * 7, (c.from + c.n) * 7), to * 7); to += c.n; continue; }
      for (let i = c.from; i < c.from + c.n; i++) if (!underFactory(real[i * 7], real[i * 7 + 1], real[i * 7 + 2])) { const o = to++ * 7; for (let j = 0; j < 7; j++) out[o + j] = all[i * 7 + j]; }
    }
    if (to > from) list.push({s: s.shape, lod, from, n: to - from, r: s.r});
  });
  const gl = G3.gl; gl.bindBuffer(gl.ARRAY_BUFFER, WILD.buffer); gl.bufferData(gl.ARRAY_BUFFER, out.subarray(0, to * 7), gl.DYNAMIC_DRAW); WILD.choice = {list, total: to};
}
/** mode 0 is the picture, 3 only depths. */
function drawThings(mode) {
  const c = WILD.choice; if (!c || !c.list.length || !landShown()) return;
  const gl = G3.gl, {p, u} = G3.nature; gl.useProgram(p); giveLight(G3.nature); gl.uniform1i(u.plain, mode ? 1 : 0); gl.bindBuffer(gl.ARRAY_BUFFER, WILD.buffer);
  for (const o of c.list) {
    const s = o.s, l = s.lods && s.lods[Math.min(o.lod, s.lods.length - 1)]; if (!l) continue; gl.bindVertexArray(l.vao);
    if (!l.nature) { l.nature = true; gl.disableVertexAttribArray(4); gl.enableVertexAttribArray(6); gl.vertexAttribDivisor(6, 1); }
    gl.vertexAttribPointer(2, 3, gl.FLOAT, false, 28, o.from * 28); gl.vertexAttribPointer(3, 4, gl.SHORT, true, 28, o.from * 28 + 12); gl.vertexAttribPointer(6, 3, gl.HALF_FLOAT, false, 28, o.from * 28 + 20); gl.uniform3fv(u.low, s.low); gl.uniform3fv(u.size, s.size);
    for (const [n, first, numbers] of l.parts) {
      const m = WILD.materials[n]; if (m.k === 3) continue; let kind = m.k; const tex = kind === 2 || mode && kind !== 4 ? null : textureOf(m.t && 'land/' + m.t, 4, false), top = kind === 5 && !mode ? textureOf(m.m && 'land/' + m.m, 5, false) : null; if (!tex) { if (kind === 4) continue; kind = 2; }
      if (tex) { gl.activeTexture(gl.TEXTURE4); gl.bindTexture(gl.TEXTURE_2D, tex); } if (top) { gl.activeTexture(gl.TEXTURE5); gl.bindTexture(gl.TEXTURE_2D, top); }
      gl.uniform1i(u.kind, kind); gl.uniform1i(u.top, top ? 1 : 0); gl.uniform3fv(u.colour, tex ? m.c : m.c.map((x) => x * (m.k === 2 ? 1 : 0.5))); gl.uniform2fv(u.wide, m.w && m.w.length === 2 ? m.w : [10, 5]);
      gl.drawElementsInstanced(gl.TRIANGLES, numbers, l.kind, first * l.each, o.n);
    }
  }
  gl.activeTexture(gl.TEXTURE0); gl.bindVertexArray(null);
}
