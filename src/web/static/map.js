'use strict';
/* The map of the factory. Buildings come from the newest save, moving things from the running game. */

/** Edges of the world in metres. A picture of the whole map has the same edges. */
const WORLD = {x0: -3246.99, x1: 4253.02, y0: -3750, y1: 3750};
const MAP_KINDS = {floor: '#4c5863', wall: '#6d6a62', part: '#5b6670', belt: '#c9842f', pipe: '#b89a4e', rail: '#a58bd6', grid: '#5c86b8', storage: '#cbb26a', other: '#8b96a0', production: '#f0a04b', extractor: '#b06fd0', power: '#ffd84d', switch: '#ff6f61', hub: '#66d9a3', station: '#6fc3ff', vehicle: '#9be37d', crate: '#d2d9df', sign: '#ffffff', player: '#ffffff'};
const MAP_ORDER = ['floor', 'wall', 'part', 'pipe', 'belt', 'grid', 'rail', 'storage', 'other', 'extractor', 'production', 'power', 'switch', 'hub', 'station', 'crate', 'sign', 'vehicle', 'player'];
const M = {scale: 0, x: 503, y: 0, data: null, sets: {}, live: [], off: new Set(['sign']), names: true, picture: null, box: null, cv: null, pick: null, goal: null, wait: '', liveAt: 0, find: ''};
try { const o = JSON.parse(localStorage.getItem('map-off')); if (Array.isArray(o)) M.off = new Set(o); } catch (e) { /* optional */ }
if (M.off.delete('parts')) ['floor', 'wall', 'part'].forEach((k) => M.off.add(k)); // before 1.5.0
const keepLayers = () => { try { localStorage.setItem('map-off', JSON.stringify([...M.off])); } catch (e) { /* optional */ } };
const mapVisible = () => S.me && (S.view === 'live' || S.over) && !document.hidden;

function mapState() {
  if (M.wait) return M.wait;
  if (!M.data) return '';
  if (M.data.fail) return t(M.data.fail === 'old_save' ? 'world_old' : 'world_fail', M.data.fail);
  return M.data.from ? t('map_time', when(M.data.at)) + ' · ' + t(M.liveAt ? 'map_live' : 'map_not_live') : t('world_none');
}
const showMapState = () => { const e = $('map-state'); if (e) e.textContent = mapState(); };
let paintAsked = 0;
const repaintMap = () => { if (G3.on) ask3D(); else if (M.cv && !paintAsked) paintAsked = requestAnimationFrame(() => { paintAsked = 0; renderMap(); }); };

async function loadMap() {
  try {
    const d = await api('map' + (M.data ? '?stamp=' + M.data.stamp : ''));
    if (d.same) { M.data.from = d.from; M.data.at = d.at; return; }
    if (!M.data && !M.goal && (d.named || []).length) M.scale = 0; // the first view shows the factory
    M.data = d; M.sets = {};
    for (let i = 0; i < (d.points || []).length; i += 3) { const k = d.kinds[d.points[i]]; (M.sets[k] = M.sets[k] || []).push(d.points[i + 1], d.points[i + 2]); }
    Object.assign(M.sets, d.parts || {});
    if (d.picture !== !!M.picture) loadMapPicture(d.picture);
    if (G3.on) loadScene().catch(report);
  } finally { showMapState(); repaintMap(); }
}
function loadMapPicture(there) {
  if (!there) { M.picture = null; repaintMap(); return; }
  const img = new Image(); img.onload = () => { M.picture = img; repaintMap(); }; img.src = 'api/map/picture?' + Date.now();
}
/** Saves the game, so that the map shows what is built right now. */
async function refreshMap() {
  M.wait = t('map_saving'); showMapState();
  try { await api('factory', {action: 'refresh'}); await loadMap(); } finally { M.wait = ''; showMapState(); }
}
function mapChanged() { if (M.cv && mapVisible()) loadMap().catch(() => {}); else M.stale = true; }
function mapClients() { repaintMap(); }

let liveTimer = null;
/** Moving things are asked for only while somebody looks at them. */
async function followLive() {
  clearTimeout(liveTimer);
  if (S.me && M.cv && mapVisible()) { const s = landState.info; if (!s || Date.now() - landState.at > (s.left ? 3000 : 20000)) loadLand(); }
  if (S.me && M.cv && mapVisible() && S.game.editor && S.clients.some((c) => !c.placed)) {
    try { M.people = (await api('live?kinds=people')).people || []; } catch (e) { M.people = []; }
  } else M.people = [];
  if (S.me && M.cv && mapVisible() && S.game.script) {
    try {
      const d = await api('live?kinds=trains,vehicles,drones'), one = (o, kind) => ({k: 'vehicle', live: true, c: o.ClassName, n: o.Name, x: o.location.x, y: o.location.y, z: o.location.z, r: o.location.rotation - 90, tilt: o.location.pitch, // the other mod counts from the north
         speed: o.ForwardSpeed || o.FlyingSpeed || 0, kind, bad: o.Derailed, raw: o});
      M.live = [...d.trains.map((o) => one(o, 'train')), ...d.vehicles.map((o) => one(o, 'vehicle')), ...d.drones.map((o) => one(o, 'drone'))].filter((o) => o.x || o.y);
      M.liveAt = Date.now();
    } catch (e) { M.live = []; M.liveAt = 0; }
  } else if (!S.game.script) { M.live = []; M.liveAt = 0; }
  showMapState(); repaintMap();
  liveTimer = setTimeout(followLive, 4000);
}
function wakeMap() {
  if (!M.cv) return;
  if (!M.data || M.stale) { M.stale = false; loadMap().catch(report); }
  if (!liveTimer) followLive();
  repaintMap();
}

/** Players with places: from the live data, or from the own mod where those are missing. */
const placedPlayers = () => S.clients.map((c) => { if (c.placed) return c; const p = (M.people || []).find((x) => x.name === c.name); return p && p.x !== undefined ? {...c, placed: true, x: p.x, y: p.y, z: p.z, hp: p.health} : null; }).filter(Boolean);
const playerKey = (c) => 'p' + (c.key || c.id || c.name);
/** Shows a player on the map. With follow the view goes with them until somebody moves it. */
function watchPlayer(c, follow) {
  const now = placedPlayers().find((x) => playerKey(x) === playerKey(c)); if (!now) { toast(t('player_no_place'), true); return; }
  if (M.off.delete('player')) keepLayers();
  G3.far = Math.min(G3.far, 45); showOnMap(now.x, now.y, now.z); M.follow = follow ? playerKey(c) : null; if (follow) { G3.follow = M.follow; toast(t('player_followed', c.name)); }
  mapInfo(mapThings().find((o) => o.client && playerKey(o.client) === playerKey(c)) || null); repaintMap();
}
function playersMenu(e) {
  const l = placedPlayers(), r = e.currentTarget.getBoundingClientRect(), at = {clientX: r.left, clientY: r.bottom + 4};
  popup(at, l.length ? [t('kind_player'), ...l.flatMap((c, i) => [i ? null : false, [t('player_show', c.name), () => watchPlayer(c, false)], [t('player_follow', c.name), () => watchPlayer(c, true)]]), M.follow ? null : false, M.follow ? [t('player_unfollow'), () => { M.follow = G3.follow = null; }] : false] : [t(S.clients.length ? 'player_no_place' : 'ed_nobody')]);
}
const mapThings = () => {
  const here = placedPlayers(), named = (M.data && M.data.named || []).filter((o) => !(M.liveAt && o.k === 'vehicle') && !(here.length && o.k === 'player'));
  const people = here.map((c) => ({k: 'player', c: 'Char_Player', n: (c.tag ? c.tag + ' ' : '') + c.name, x: c.x, y: c.y, z: c.z, client: c}));
  return [...named, ...M.live, ...people].filter((o) => !M.off.has(o.k));
};
const thingName = (o) => o.n || niceName(o.c);

function renderMap() {
  const cv = M.cv; if (!cv || !cv.width) return;
  const ctx = cv.getContext('2d', {alpha: false}), k = devicePixelRatio || 1, W = cv.width, H = cv.height, w = WORLD.x1 - WORLD.x0, hh = WORLD.y1 - WORLD.y0;
  const fit = Math.min(W / w, H / hh);
  if (!M.scale) { M.scale = fit; M.x = (WORLD.x0 + WORLD.x1) / 2; M.y = 0; if (M.data && M.data.named) centreOnFactory(W, H); }
  if (M.follow) { const c = placedPlayers().find((x) => playerKey(x) === M.follow); if (c) { M.x = c.x / 100; M.y = c.y / 100; } }
  M.scale = Math.max(fit * 0.8, Math.min(40 * k, M.scale));
  M.x = Math.max(WORLD.x0, Math.min(WORLD.x1, M.x)); M.y = Math.max(WORLD.y0, Math.min(WORLD.y1, M.y));
  const sx = (x) => W / 2 + (x - M.x) * M.scale, sy = (y) => H / 2 + (y - M.y) * M.scale;
  ctx.fillStyle = '#11161b'; ctx.fillRect(0, 0, W, H);
  ctx.fillStyle = '#1b232a'; ctx.fillRect(sx(WORLD.x0), sy(WORLD.y0), w * M.scale, hh * M.scale);
  const land = landShown() && relief(); if (land) { ctx.imageSmoothingEnabled = true; const sea = seaPicture(); if (sea) ctx.drawImage(sea, sx(MEASURED.x), sy(MEASURED.y), MEASURED.side * MEASURED.step * M.scale, MEASURED.side * MEASURED.step * M.scale); ctx.drawImage(land, sx(LAND.x), sy(LAND.y), LAND.side * LAND.step * M.scale, LAND.side * LAND.step * M.scale); }
  if (M.picture && !M.off.has('picture')) { ctx.imageSmoothingEnabled = M.scale < 2; ctx.globalAlpha = 0.8; ctx.drawImage(M.picture, sx(WORLD.x0), sy(WORLD.y0), w * M.scale, hh * M.scale); ctx.globalAlpha = 1; }
  // a grid that fits the zoom, with numbers in metres at the edges
  const step = [8, 40, 100, 200, 500, 1000].find((s) => s * M.scale > 70 * k) || 1000;
  ctx.strokeStyle = 'rgba(255,255,255,.07)'; ctx.lineWidth = 1; ctx.beginPath(); ctx.font = `${11 * k}px sans-serif`; ctx.textBaseline = 'top';
  const x0 = M.x - W / 2 / M.scale, x1 = M.x + W / 2 / M.scale, y0 = M.y - H / 2 / M.scale, y1 = M.y + H / 2 / M.scale;
  for (let x = Math.ceil(x0 / step) * step; x < x1; x += step) { ctx.moveTo(sx(x), 0); ctx.lineTo(sx(x), H); }
  for (let y = Math.ceil(y0 / step) * step; y < y1; y += step) { ctx.moveTo(0, sy(y)); ctx.lineTo(W, sy(y)); }
  ctx.stroke();
  for (const kind of MAP_ORDER) {
    const list = M.sets[kind]; if (!list || M.off.has(kind)) continue;
    const flat = ['floor', 'wall', 'part'].includes(kind), real = {floor: 8, wall: 4, storage: 6, other: 4}[kind] || 2.5, side = Math.max(real * M.scale, (flat ? 1 : 1.5) * k), half = side / 2;
    ctx.fillStyle = MAP_KINDS[kind]; ctx.globalAlpha = flat ? 0.75 : 1;
    for (let i = 0; i < list.length; i += 2) { const x = list[i], y = list[i + 1]; if (x > x0 - 9 && x < x1 + 9 && y > y0 - 9 && y < y1 + 9) ctx.fillRect(sx(x) - half, sy(y) - half, side, side); }
    ctx.globalAlpha = 1;
  }
  const things = mapThings(), taken = [], q = M.find ? plainText(M.find) : '';
  things.sort((a, b) => MAP_ORDER.indexOf(a.k) - MAP_ORDER.indexOf(b.k));
  const seen = [];
  for (const o of things) {
    const x = o.x / 100, y = o.y / 100; if (x < x0 - 20 || x > x1 + 20 || y < y0 - 20 || y > y1 + 20) continue;
    const px = sx(x), py = sy(y), hit = q && plainText(thingName(o)).includes(q), small = ['production', 'extractor', 'power'].includes(o.k), r = small ? Math.max(4.5 * M.scale, 2 * k) : Math.max(o.k === 'player' ? 6 * k : 4.5 * k, Math.min(3 * M.scale, 14 * k));
    if (q && !hit) ctx.globalAlpha = 0.25;
    ctx.fillStyle = o.bad || o.on === false ? '#ff5a4a' : MAP_KINDS[o.k] || '#fff';
    if (o.k === 'player') { ctx.beginPath(); ctx.arc(px, py, r, 0, 7); ctx.fillStyle = '#e8863a'; ctx.fill(); ctx.lineWidth = 2 * k; ctx.strokeStyle = '#fff'; ctx.stroke(); }
    else if (o.k === 'vehicle') { ctx.save(); ctx.translate(px, py); ctx.rotate((o.r || 0) * Math.PI / 180); ctx.beginPath(); ctx.moveTo(r * 1.3, 0); ctx.lineTo(-r, r * 0.85); ctx.lineTo(-r * 0.5, 0); ctx.lineTo(-r, -r * 0.85); ctx.closePath(); ctx.fill(); ctx.restore(); }
    else if (['station', 'hub', 'switch'].includes(o.k)) { ctx.beginPath(); ctx.moveTo(px, py - r); ctx.lineTo(px + r, py); ctx.lineTo(px, py + r); ctx.lineTo(px - r, py); ctx.closePath(); ctx.fill(); ctx.lineWidth = k; ctx.strokeStyle = '#11161b'; ctx.stroke(); }
    else if (o.k === 'crate') ctx.fillRect(px - r / 2.4, py - r / 2.4, r / 1.2, r / 1.2);
    else ctx.fillRect(px - r / 1.4, py - r / 1.4, r * 1.4, r * 1.4);
    if (hit || o === M.pick) { ctx.beginPath(); ctx.arc(px, py, r + 6 * k, 0, 7); ctx.lineWidth = 2.5 * k; ctx.strokeStyle = '#fff'; ctx.stroke(); }
    ctx.globalAlpha = 1;
    seen.push([o, px, py, r]);
  }
  M.seen = seen;
  if (M.names) {
    ctx.textBaseline = 'middle';
    for (const [o, px, py, r] of [...seen].reverse()) {
      const close = o.k === 'player' || o.k === 'station' || o.k === 'hub' && M.scale > 0.6 || o.n && M.scale > 0.35 || M.scale > 7;
      if (!close && !(q && plainText(thingName(o)).includes(q))) continue;
      const text = thingName(o); ctx.font = `${o.k === 'player' ? 'bold ' : ''}${12 * k}px "Segoe UI",system-ui,sans-serif`;
      const b = [px + r + 5 * k, py - 9 * k, ctx.measureText(text).width + 8 * k, 18 * k];
      if (taken.some((c) => b[0] < c[0] + c[2] && c[0] < b[0] + b[2] && b[1] < c[1] + c[3] && c[1] < b[1] + b[3])) continue;
      taken.push(b); ctx.fillStyle = 'rgba(17,22,27,.8)'; ctx.fillRect(...b); ctx.fillStyle = o.k === 'player' ? '#ffb27a' : '#e9eef2'; ctx.fillText(text, b[0] + 4 * k, py);
    }
  }
  const mark = $('map-scale'); if (mark) { mark.firstChild.style.width = step * M.scale / k + 'px'; mark.lastChild.textContent = step + ' m'; }
}
/** The first view shows the place where most of the factory is. */
function centreOnFactory(W, H) {
  const l = [...(M.data.named || []).filter((o) => o.k !== 'crate').map((o) => [o.x / 100, o.y / 100])]; const parts = (M.data.parts || {}).floor || []; for (let i = 0; i < parts.length; i += 14) l.push([parts[i], parts[i + 1]]);
  if (!l.length) return;
  const at = (n, f) => l.map((p) => p[n]).sort((a, b) => a - b)[Math.floor((l.length - 1) * f)], ax = at(0, 0.05), bx = at(0, 0.95), ay = at(1, 0.05), by = at(1, 0.95);
  M.x = (ax + bx) / 2; M.y = (ay + by) / 2; M.scale = Math.min(W / (bx - ax + 300), H / (by - ay + 300));
}

/** What can be done with a thing or a place on the map. */
function mapItems(o, x, y) {
  const g = S.game, name = o ? thingName(o) : placeText({x: x * 100, y: y * 100}), at = o ? [o.x, o.y, o.z || 0] : [x * 100, y * 100, 10000];
  if (o && o.client) return playerItems(o.client);
  return [name, [t('copy_place'), () => copyText(`${Math.round(at[0] / 100)} ${Math.round(at[1] / 100)}` + (o ? ` ${Math.round(at[2] / 100)}` : ''))], o && o.n ? [t('copy_name'), () => copyText(o.n)] : false,
    [t('map_ping'), async () => { await api('factory', {action: 'ping', x: at[0], y: at[1], z: at[2]}); toast(t('map_pinged')); }, '', !g.script],
    o && o.k === 'switch' ? [t('sw_on'), () => setSwitch(o.i, true), '', !g.script] : false, o && o.k === 'switch' ? [t('sw_off'), () => setSwitch(o.i, false), 'bad', !g.script] : false,
    o && ['production', 'extractor'].includes(o.k) ? [t('machine_on'), () => setMachine(o.i, true), '', !g.script] : false, o && ['production', 'extractor'].includes(o.k) ? [t('machine_off'), () => setMachine(o.i, false), 'bad', !g.script] : false,
    ...(o ? editThing(o) : []), g.editor ? [t('here'), () => whatIsHere(at[0] / 100, at[1] / 100)] : false];
}
async function setSwitch(id, on) { await api('factory', {action: 'switch', id, on}); toast(t(on ? 'sw_is_on' : 'sw_is_off')); if (S.view === 'factory') await loadView(); }
async function setMachine(id, on) { await api('factory', {action: 'machine', id, on}); toast(t(on ? 'machine_is_on' : 'machine_is_off')); if (S.view === 'factory') await loadView(); }

function mapInfo(o) {
  const box = $('map-info'); if (!box) return;
  M.pick = o; box.hidden = !o;
  if (o) {
    const rows = [[t('kind'), niceName(o.c)], [t('place'), `${placeText(o)} · ${t('height')} ${num(Math.round((o.z || 0) / 100))} m`], o.e ? [t('makes'), niceName(o.e)] : null, o.on === undefined ? null : [t('state'), t(o.on ? 'on' : 'off')],
      o.live ? [t('speed'), `${fixed(Math.abs(o.speed), 0)} km/h`] : null, o.raw && o.raw.TrainStation ? [t('next_stop'), o.raw.TrainStation] : null, o.raw && o.raw.Status ? [t('state'), o.raw.Status] : null, o.client ? [t('health'), `${fixed(o.client.hp, 0)} %`] : null];
    box.replaceChildren(h('b', {class: 'with-pic'}, pic(o.c, 'large'), thingName(o)), ...rows.filter(Boolean).map(([k, v]) => h('div', {}, k + ': ' + v)));
  }
  repaintMap();
}
/** Shows a place given in centimetres, as the game counts. */
function showOnMap(x, y, z) {
  M.follow = null; M.x = x / 100; M.y = y / 100; M.scale = 3 * (devicePixelRatio || 1); M.goal = true;
  if (G3.on) look3D(x / 100, y / 100, z === undefined ? undefined : z / 100);
  if (S.over && $('panel').offsetWidth > $('main').clientWidth - 200) closePanel(); // nothing of the map would be seen
  if (S.view !== 'live' && !S.over) go('live');
  repaintMap();
}
function mapFindBox() {
  const list = h('datalist', {id: 'map-names'}, [...new Set(mapThings().filter((o) => o.n).map((o) => o.n))].slice(0, 400).map((n) => h('option', {value: n})));
  const i = h('input', {type: 'search', class: 'map-find', placeholder: t('map_find'), 'aria-label': t('map_find'), value: M.find, oninput: () => { M.find = i.value.trim(); repaintMap(); }, onkeydown: (e) => {
    if (e.key !== 'Enter' || !M.find) return;
    const all = mapThings().filter((o) => plainText(thingName(o)).includes(plainText(M.find))); if (!all.length) { toast(t('map_not_found'), true); return; }
    M.at = ((M.at || 0) + 1) % all.length; const o = all[M.at]; showOnMap(o.x, o.y, o.z); mapInfo(o);
  }});
  i.setAttribute('list', 'map-names');
  return h('span', {}, i, list);
}
function mapLayers(ev) {
  const old = $('map-layers'); if (old) { old.remove(); return; }
  const count = (k) => ((M.data && M.data.partCount || {})[k] || (M.sets[k] ? M.sets[k].length / 2 : 0)) + mapNamed(k), flip = (k) => (e) => { if (e.target.checked) M.off.delete(k); else M.off.add(k); keepLayers(); repaintMap(); };
  const line = (k, colour, n) => h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: !M.off.has(k), 'data-layer': k, onchange: flip(k)}), h('i', {class: 'swatch', style: {background: colour}}), h('span', {class: 'grow'}, t('kind_' + k)), n === undefined ? null : h('span', {class: 'soft num'}, num(n)));
  const all = (on) => { for (const k of MAP_ORDER) if (on) M.off.delete(k); else M.off.add(k); keepLayers(); repaintMap(); box.querySelectorAll('[data-layer]').forEach((i) => { i.checked = !M.off.has(i.dataset.layer); }); };
  // single buildings can be hidden too, they are known only in 3D
  const single = (k) => { const l = G3.on ? [...new Map(G3.groups.filter((g) => g.kind === k).map((g) => [g.cls, 0])).keys()].map((c) => [c, G3.groups.filter((g) => g.cls === c && !g.way && !g.head).reduce((n, g) => n + g.count, 0)]).sort((a, b) => b[1] - a[1]) : []; return l.length < 2 ? line(k, k === 'player' ? '#e8863a' : MAP_KINDS[k], k === 'player' ? S.clients.length : count(k)) : h('details', {class: 'layer'}, h('summary', {}, line(k, MAP_KINDS[k], count(k))), l.map(([c, n]) => h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: !M.off.has(c), onchange: flip(c)}), h('span', {class: 'grow'}, niceName(c)), n ? h('span', {class: 'soft num'}, num(n)) : null))); };
  const file = h('input', {type: 'file', accept: 'image/png,image/jpeg,image/webp', class: 'sr', onchange: act(async () => { const f = file.files[0]; if (!f) return; toast(t('working')); await api('map/picture', undefined, {method: 'PUT', body: f}); loadMapPicture(true); box.remove(); toast(t('saved')); })});
  const box = h('div', {id: 'map-layers', class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('map_layers')), h('button', {class: 'icon', type: 'button', 'aria-label': t('close'), title: t('close'), onclick: () => box.remove()}, icon('close'))),
    h('div', {class: 'pad'}, h('div', {class: 'row', style: {marginBottom: '6px'}}, button(t('layers_all'), () => all(true), 'small'), button(t('layers_none'), () => all(false), 'small')), [...MAP_ORDER].reverse().map(single),
      line('land', '#6f7a4a'), G3.on ? [line('water', '#3f8f9c'), line('shadows', '#20262b'), MODELS.classes ? line('models', '#c98a3b') : null, WILD.on ? [line('rocks', '#8a7a66'), line('trees', '#4f7a3f')] : null, line('grid3', '#c9d0c4')] : null, M.picture ? line('picture', '#7a8a99') : null,
      h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: M.names, onchange: (e) => { M.names = e.target.checked; repaintMap(); }}), h('i', {class: 'swatch'}), t('map_names'))),
    landBox(), h('div', {class: 'pad stack', style: {gap: '8px', borderTop: '1px solid var(--line)'}}, h('b', {}, t('map_picture')), h('p', {class: 'soft hint'}, t('map_picture_help')), h('div', {class: 'row'}, button(t('map_picture_pick'), () => file.click(), 'small'), file, M.picture ? button(t('remove'), act(async () => { await api('map/picture', {}); loadMapPicture(false); box.remove(); }), 'small bad') : null)));
  $('stage').append(box);
}
const mapNamed = (k) => (M.data && M.data.named || []).filter((o) => o.k === k).length;

function mountMap(stage) {
  const cv = M.cv = h('canvas', {tabindex: '0', 'aria-label': t('live')});
  const box = M.box = h('div', {class: 'map'}, cv, h('div', {class: 'coords', id: 'map-info', hidden: true}), h('div', {id: 'map-place'}), h('div', {id: 'map-scale'}, h('i'), h('span')), h('div', {class: 'zoom'}, h('button', {type: 'button', 'aria-label': t('zoom_in'), title: t('zoom_in'), onclick: () => G3.on ? zoom3D(1.6) : zoomTo(1.6)}, '+'), h('button', {type: 'button', 'aria-label': t('zoom_out'), title: t('zoom_out'), onclick: () => G3.on ? zoom3D(1 / 1.6) : zoomTo(1 / 1.6)}, '−'), h('button', {type: 'button', 'aria-label': t('zoom_all'), title: t('zoom_all'), onclick: () => { if (G3.on) placeCamera(); M.scale = 0; repaintMap(); }}, '⤢')));
  stage.replaceChildren(box);
  const world = ([px, py]) => [M.x + (px - cv.width / 2) / M.scale, M.y + (py - cv.height / 2) / M.scale];
  const point = (e) => { const r = cv.getBoundingClientRect(), k = cv.width / r.width; return [(e.clientX - r.left) * k, (e.clientY - r.top) * k]; };
  function zoomTo(f, at) { at = at || [cv.width / 2, cv.height / 2]; const [wx, wy] = world(at); M.scale = Math.max(Math.min(cv.width / 7500, cv.height / 7500) * 0.8, Math.min(40 * (devicePixelRatio || 1), M.scale * f)); M.x = wx - (at[0] - cv.width / 2) / M.scale; M.y = wy - (at[1] - cv.height / 2) / M.scale; repaintMap(); }
  const nearest = (p) => { const k = devicePixelRatio || 1; let best = null, d = 16 * k; for (const [o, x, y, r] of M.seen || []) { const n = Math.hypot(x - p[0], y - p[1]) - r; if (n < d) { d = n; best = o; } } return best; };
  const ptr = new Map(); let gap = 0, moved = 0;
  cv.addEventListener('pointerdown', (e) => { if (e.button === 2) return; cv.setPointerCapture(e.pointerId); if (!ptr.size) moved = 0; ptr.set(e.pointerId, point(e)); box.classList.add('drag'); });
  cv.addEventListener('pointermove', (e) => {
    const p = point(e), old = ptr.get(e.pointerId), at = world(p); $('map-place').textContent = `${num(Math.round(at[0]))}, ${num(Math.round(at[1]))}`;
    if (old && ptr.size === 1) { moved += Math.abs(p[0] - old[0]) + Math.abs(p[1] - old[1]); M.follow = null; M.x -= (p[0] - old[0]) / M.scale; M.y -= (p[1] - old[1]) / M.scale; repaintMap(); }
    if (old) ptr.set(e.pointerId, p); else cv.style.cursor = nearest(p) ? 'pointer' : '';
    if (ptr.size === 2) { moved = 99; const [a, b] = [...ptr.values()], d = Math.hypot(a[0] - b[0], a[1] - b[1]); if (gap) zoomTo(d / gap, [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2]); gap = d; }
  });
  const up = (e) => { const had = ptr.delete(e.pointerId); gap = 0; if (ptr.size) return; box.classList.remove('drag'); if (had && e.type === 'pointerup' && moved < 6) mapInfo(nearest(point(e))); };
  cv.addEventListener('pointerup', up); cv.addEventListener('pointercancel', up);
  cv.addEventListener('wheel', (e) => { e.preventDefault(); zoomTo(Math.exp(-Math.max(-200, Math.min(200, e.deltaY * (e.deltaMode ? 40 : 1))) / 350), point(e)); }, {passive: false});
  cv.addEventListener('contextmenu', (e) => { if (e.shiftKey) return; e.preventDefault(); ptr.clear(); box.classList.remove('drag'); const p = point(e), o = nearest(p); mapInfo(o); popup({clientX: e.clientX, clientY: e.clientY}, mapItems(o, ...world(p))); });
  cv.addEventListener('keydown', (e) => { const s = 120 / M.scale, k = {ArrowLeft: [-s, 0], ArrowRight: [s, 0], ArrowUp: [0, -s], ArrowDown: [0, s]}[e.key]; if (k) { e.preventDefault(); M.follow = null; M.x += k[0]; M.y += k[1]; repaintMap(); } else if (e.key === '+' || e.key === '=') zoomTo(1.6); else if (e.key === '-') zoomTo(1 / 1.6); else if (e.key === 'Escape') mapInfo(null); });
  mount3D(box);
  new ResizeObserver(() => { const k = devicePixelRatio || 1; cv.width = Math.round(box.clientWidth * k); cv.height = Math.round(box.clientHeight * k); G3.cv.width = cv.width; G3.cv.height = cv.height; if (G3.on) ask3D(); else renderMap(); }).observe(box);
  document.addEventListener('visibilitychange', () => { if (mapVisible()) { wakeMap(); followLive(); } });
}
