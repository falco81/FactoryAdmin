'use strict';
/* The land under the factory, as the own mod has measured it in the running game. One height is known for every four metres. */
const LAND = {side: 1920, step: 4, piece: 32, x: -3328, y: -3840, none: -32768, void: -32767};
const landState = {stamp: 0, info: null, loading: false, at: 0};
const landShown = () => !!G3.land && !M.off.has('land');

/** Height in metres, or null where nothing is known. */
function landHeight(x, y) {
  const l = G3.land; if (!l) return null;
  const u = (x - LAND.x) / LAND.step, v = (y - LAND.y) / LAND.step, i = Math.floor(u), j = Math.floor(v); if (i < 0 || j < 0 || i >= LAND.side - 1 || j >= LAND.side - 1) return null;
  const k = j * LAND.side + i, a = l.height[k], b = l.height[k + 1], c = l.height[k + LAND.side], d = l.height[k + LAND.side + 1]; if (Math.min(a, b, c, d) <= LAND.void) return null;
  const f = u - i, g = v - j; return ((a * (1 - f) + b * f) * (1 - g) + (c * (1 - f) + d * f) * g) / 10;
}
async function loadLand() {
  if (landState.loading) return; landState.loading = true;
  try {
    const s = landState.info = await api('terrain/state'); landState.at = Date.now(); showLand();
    // while it is being measured, the whole block is fetched only now and then
    if (!s.known || s.stamp === landState.stamp || s.left && landState.got && Date.now() - landState.got < 15000) return;
    const r = await fetch('api/terrain?stamp=' + landState.stamp, {credentials: 'same-origin'}); if (!r.ok || r.status === 204) return;
    const b = await r.arrayBuffer(), n = LAND.side * LAND.side; if (b.byteLength <= n * 4) return;
    const l = {height: new Int16Array(b, 0, n), water: new Int16Array(b, n * 2, n), pieces: []}, m = LAND.side / LAND.piece, done = new Uint8Array(b, n * 4);
    // where a finished piece has neither land nor water, the world has a hole
    for (let k = 0; k < n; k++) if (l.height[k] === LAND.none && done[Math.floor(Math.floor(k / LAND.side) / LAND.piece) * m + Math.floor(k % LAND.side / LAND.piece)] === 2) l.height[k] = LAND.void;
    for (let y = 0; y < m; y++) for (let x = 0; x < m; x++) {
      let low = 1e9, high = -1e9; for (let j = 0; j <= LAND.piece; j += 2) for (let i = 0; i <= LAND.piece; i += 2) { const k = Math.min(LAND.side - 1, y * LAND.piece + j) * LAND.side + Math.min(LAND.side - 1, x * LAND.piece + i); for (const z of [l.height[k], l.water[k]]) if (z > LAND.void) { low = Math.min(low, z); high = Math.max(high, z); } }
      if (high > -1e9) l.pieces.push([x * LAND.piece, y * LAND.piece, low / 10, high / 10]);
    }
    landState.stamp = Number(r.headers.get('X-Stamp')); landState.got = Date.now(); G3.land = l; G3.landNew = true; M.relief = null; repaintMap();
  } catch (e) { landState.info = null; } finally { landState.loading = false; }
}

/* ---- 3D ---- */

function startLand(gl) {
  G3.nets = [32, 16, 8, 4].map((cells) => {
    const v = [], idx = [], w = cells + 3, vao = gl.createVertexArray(); for (let y = -1; y <= cells + 1; y++) for (let x = -1; x <= cells + 1; x++) v.push(x, y);
    for (let y = 0; y < w - 1; y++) for (let x = 0; x < w - 1; x++) { const a = y * w + x; idx.push(a, a + 1, a + w, a + 1, a + w + 1, a + w); }
    gl.bindVertexArray(vao); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(v), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, new Uint16Array(idx), gl.STATIC_DRAW);
    const at = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, at); gl.enableVertexAttribArray(1); gl.vertexAttribPointer(1, 3, gl.FLOAT, false, 0, 0); gl.vertexAttribDivisor(1, 1); gl.bindVertexArray(null);
    return {cells, vao, at, count: idx.length};
  });
}
function sendLand() {
  const gl = G3.gl; if (!G3.land || G3.heights && !G3.landNew) return; G3.landNew = false;
  if (!G3.heights) G3.heights = [gl.createTexture(), gl.createTexture()];
  [G3.land.height, G3.land.water].forEach((d, i) => { gl.activeTexture(gl.TEXTURE2 + i); gl.bindTexture(gl.TEXTURE_2D, G3.heights[i]); gl.pixelStorei(gl.UNPACK_ALIGNMENT, 2); gl.texImage2D(gl.TEXTURE_2D, 0, gl.R16I, LAND.side, LAND.side, 0, gl.RED_INTEGER, gl.SHORT, d); for (const k of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, k, gl.NEAREST); });
  gl.pixelStorei(gl.UNPACK_ALIGNMENT, 4); gl.activeTexture(gl.TEXTURE0);
}
/** Draws the land or the water. plain is for depths only. */
function drawLand(wet, plain) {
  if (!landShown() || wet && M.off.has('water')) return;
  const gl = G3.gl, {p, u} = G3.field, size = LAND.piece * LAND.step, lists = G3.nets.map(() => []), half = size * 0.8; sendLand();
  for (const [x, y, low, high] of G3.land.pieces) {
    const mx = LAND.x + x * LAND.step + size / 2 - G3.eye[0], my = LAND.y + y * LAND.step + size / 2 - G3.eye[1], mz = (low + high) / 2 - G3.eye[2], d = Math.hypot(mx, my, mz), r = Math.hypot(half, (high - low) / 2) + 20;
    if (d > 9000 || !(plain && G3.view === G3.sunView) && mx * G3.front[0] + my * G3.front[1] + mz * G3.front[2] < -r) continue;
    const l = d < 700 ? 0 : d < 1500 ? 1 : d < 3200 ? 2 : 3; lists[l].push(x, y, LAND.piece / G3.nets[l].cells);
  }
  gl.useProgram(p); giveLight(G3.field); gl.uniform4f(u.field, LAND.x, LAND.y, LAND.step, LAND.side); gl.uniform1i(u.wet, wet ? 1 : 0); gl.uniform1i(u.plain, plain ? 1 : 0);
  gl.uniform1i(u.there, M.picture && !M.off.has('picture') ? 1 : 0); gl.uniform4f(u.box, WORLD.x0, WORLD.y0, WORLD.x1, WORLD.y1); if (M.picture && G3.texture) gl.bindTexture(gl.TEXTURE_2D, G3.texture);
  if (wet) { gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false); }
  G3.nets.forEach((n, i) => { const l = lists[i]; if (!l.length) return; gl.bindVertexArray(n.vao); gl.bindBuffer(gl.ARRAY_BUFFER, n.at); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(l), gl.DYNAMIC_DRAW); gl.uniform1i(u.cells, n.cells); gl.drawElementsInstanced(gl.TRIANGLES, n.count, gl.UNSIGNED_SHORT, 0, l.length / 3); });
  if (wet) { gl.depthMask(true); gl.disable(gl.BLEND); }
}

/* ---- the flat map ---- */

/** The land from above, lit from the north-west. */
function relief() {
  if (M.relief || !G3.land) return M.relief;
  const n = LAND.side, {height, water} = G3.land, c = document.createElement('canvas'); c.width = c.height = n; const ctx = c.getContext('2d'), img = ctx.createImageData(n, n), o = img.data;
  for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
    const k = y * n + x, z = height[k], w = water[k]; if (z === LAND.none && w === LAND.none) continue;
    if (z === LAND.void && w === LAND.none) { o[k * 4] = 24; o[k * 4 + 1] = 31; o[k * 4 + 2] = 39; o[k * 4 + 3] = 255; continue; }
    const l = x && height[k - 1] > LAND.void ? height[k - 1] : z, u = y && height[k - n] > LAND.void ? height[k - n] : z, s = Math.max(0.45, Math.min(1.4, 0.95 + ((z - l) + (z - u)) * 0.006)), high = Math.max(0, Math.min(1, (z + 200) / 3500)), wet = w !== LAND.none && w > z;
    const deep = Math.min(1, (w - z) / 300), rgb = wet ? [52 - 26 * deep, 104 - 42 * deep, 122 - 34 * deep] : [66 + 62 * high, 76 + 42 * high, 54 + 48 * high].map((v) => v * s); o[k * 4] = rgb[0]; o[k * 4 + 1] = rgb[1]; o[k * 4 + 2] = rgb[2]; o[k * 4 + 3] = 255;
  }
  ctx.putImageData(img, 0, 0); return M.relief = c;
}

/* ---- in the panel with layers ---- */

function landBox() {
  const s = landState.info; if (!s) return null;
  const ask1 = (what) => act(async () => {
    if (what === 'all' && !await ask({title: t('land_all'), help: t('land_all_ask'), ok: t('land_all')})) return;
    await api('terrain', {action: 'scan', what}); await loadLand();
  });
  const busy = s.left > 0, may = S.game.editor && !s.old;
  return h('div', {id: 'land-box', class: 'pad stack', style: {gap: '8px', borderTop: '1px solid var(--line)'}}, h('b', {}, t('kind_land')),
    h('p', {class: 'soft hint'}, s.old ? t('land_old') : !S.game.editor ? t('land_no_mod') : busy ? t('land_busy', num(s.total - s.left), num(s.total)) : t('land_known', percent(s.known / s.of * 100)) + (s.part ? ' ' + t('land_part', num(s.part)) : '') + ' ' + t('land_help')),
    busy && s.slow ? h('p', {class: 'soft hint'}, t('land_slow')) : null,
    busy ? h('div', {class: 'bar-track', role: 'progressbar', 'aria-valuenow': Math.round((1 - s.left / s.total) * 100), 'aria-valuemin': 0, 'aria-valuemax': 100, 'aria-label': t('kind_land')}, h('i', {style: {width: (1 - s.left / s.total) * 100 + '%'}})) : null,
    may ? h('div', {class: 'row'}, busy ? button(t('land_stop'), act(async () => { await api('terrain', {action: 'stop'}); await loadLand(); }), 'small bad') : [button(t('land_near'), ask1('factory'), 'small'), button(t('land_all'), ask1('all'), 'small')]) : null);
}
function showLand() { const o = $('land-box'), n = o && landBox(); if (n) o.replaceWith(n); }
