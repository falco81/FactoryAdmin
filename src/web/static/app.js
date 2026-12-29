'use strict';
/* FactoryAdmin web interface. Plain JavaScript without external dependencies. */

const S = {
  me: null, view: 'overview', game: {connected: false}, clients: [], online: true,
  chat: [], chatEnd: false, unread: 0, console: [], consoleHistory: [], drafts: {},
  service: null, sorts: {}, shown: {}, factory: null, factoryTab: 'power', factoryLive: {}, metric: 'points', hours: 24, history: null,
  world: null, worldKind: 'production', worldFind: '',
  settings: null, meta: null, cat: 'server', find: '',
  saves: null, blueprints: null, admins: null, audit: null, log: null, recordTab: 'actions', busy: false,
  update: null
};
const ICONS = {
  rules: 'M6 3h12v18H6zM9 8h6M9 12h6M9 16h3', messages: 'M3 5h15v14H5a2 2 0 0 1-2-2zM18 9h3v8a2 2 0 0 1-2 2M6 8h9v4H6zM6 15h9', status: 'M3 12h4l3-7 4 14 3-7h4', backups: 'M3 4h18v5H3zM5 9v11h14V9M10 13h4', trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5', close: 'M6 6l12 12M18 6L6 18', folder: 'M3 6h6l2 2h10v11H3z', network: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18',
  lock: 'M5 11h14v9H5zM8 11V8a4 4 0 0 1 8 0v3', terminal: 'M3 5h18v14H3zM7 9.500l3 2.5-3 2.500M12.5 15H17', share: 'M4 5h16v10H4zM9 19h6M12 15v4',
  copy: 'M9 9h11v11H9zM5 15H4V4h11v1', check: 'M5 12.500l4.500 4.500L19 7.500',
  overview: 'M4 13h6V4H4zM14 20h6v-9h-6zM4 20h6v-3H4zM14 7h6V4h-6z', live: 'M4 5h16v11H4zM9 20h6M10.5 8.5v4l3.5-2z', map: 'M9 4 3 6.5v13L9 17l6 3 6-2.5v-13L15 7zM9 4v13M15 7v13',
  players: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20c0-4 3-6 6.5-6s6.5 2 6.5 6M16 4.500a3.5 3.5 0 0 1 0 6.500M18.5 14.500c2 .8 3 2.7 3 5.5', factory: 'M3 20V10l5 3.500V10l5 3.500V4h4l1 16zM3 20h18M7 17h.01M11 17h.01M15 17h.01', blueprints: 'M4 4h16v16H4zM4 9h16M9 9v11M13 13h4M13 16.500h4', target: 'M12 5a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM12 2v4M12 18v4M2 12h4M18 12h4', layers: 'M12 4l9 5-9 5-9-5zM3 14l9 5 9-5',
  world: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18', eye: 'M2 12s3.500-6 10-6 10 6 10 6-3.500 6-10 6S2 12 2 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z', eyeoff: 'M3 3l18 18M10 6.200A9.500 9.500 0 0 1 12 6c6.500 0 10 6 10 6a17 17 0 0 1-3 3.600M6.500 7.500C3.500 9.300 2 12 2 12s3.500 6 10 6c1.700 0 3.200-.4 4.500-1', more: 'M5 12h.01M12 12h.01M19 12h.01', pause: 'M8 5v14M16 5v14', play: 'M7 5l12 7-12 7z',
  chat: 'M4 5h16v11H10l-5 4v-4H4z', settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.500v5M9 14.500v5', saves: 'M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6', console: 'M3 5h18v14H3zM7 9.500l3 2.5-3 2.500M12.5 15H17',
  quick: 'M13 3 5 14h6l-1 7 8-11h-6z', lock: 'M6 11h12v9H6zM8.500 11V8a3.500 3.500 0 0 1 7 0v3', unlock: 'M6 11h12v9H6zM8.500 11V7.500a3.500 3.500 0 0 1 6.800-1.200', restart: 'M19 12a7 7 0 1 1-2.200-5.100M19 4v4.500h-4.500', close: 'M6 6l12 12M18 6 6 18', swap: 'M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4', widen: 'M9 6l-6 6 6 6M15 6l6 6-6 6', narrow: 'M4 6l6 6-6 6M20 6l-6 6 6 6', full: 'M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5', unfull: 'M9 4v5H4M20 9h-5V4M15 20v-5h5M4 15h5v5',
  editor: 'M4 20l1-4.500L16 4.500a2 2 0 0 1 3 0l.5.500a2 2 0 0 1 0 3L8.500 19zM14 6.500l3.500 3.500',
  mods: 'M12 3l8 4.500v9L12 21l-8-4.500v-9zM4 7.500l8 4.500 8-4.500M12 12v9', up: 'M12 19V6M6.500 11.500 12 6l5.500 5.500', down: 'M12 5v13M6.500 12.500 12 18l5.500-5.500',
  records: 'M6 3h9l4 4v14H6zM9 11h7M9 14.500h7M9 18h4', admins: 'M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6zM9 12l2 2 4-4', updates: 'M12 4v11M7.500 10.500 12 15l4.500-4.500M4 19h16', menu: 'M4 7h16M4 12h16M4 17h16', theme: 'M20 14.500A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.500z', out: 'M14 4h5v16h-5M10 8l-4 4 4 4M6 12h9'
};
const VIEWS = ['overview', 'status', 'live', 'players', 'factory', 'world', 'editor', 'chat', 'messages', 'rules', 'settings', 'mods', 'blueprints', 'saves', 'backups', 'console', 'records', 'admins', 'updates'];

/* ---- helpers ---- */
function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'class') e.className = v;
    else if (k === 'style') Object.assign(e.style, v);
    else if (k in e && k !== 'list' && typeof v !== 'string') e[k] = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  e.append(...kids.flat(9).filter((x) => x != null && x !== false));
  return e;
}
function svg(tag, attrs, ...kids) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  e.append(...kids);
  return e;
}
const icon = (n) => { const s = svg('svg', {viewBox: '0 0 24 24', 'aria-hidden': 'true'}, svg('path', {d: ICONS[n]})); return s; };
const $ = (id) => document.getElementById(id);
const num = (n) => new Intl.NumberFormat(locale()).format(n);
const bytes = (n) => new Intl.NumberFormat(locale(), {maximumFractionDigits: 1}).format(n / 1048576) + ' MB';
const when = (d) => new Date(d).toLocaleString(locale(), {dateStyle: 'medium', timeStyle: 'short'});
const clock = (d) => new Date(d).toLocaleTimeString(locale(), {hour: '2-digit', minute: '2-digit'});
function duration(sec) {
  const d = Math.floor(sec / 86400), hr = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60);
  return d ? `${d} d ${hr} h` : hr ? `${hr} h ${m} min` : `${m} min`;
}
const total = (a) => a.reduce((x, y) => x + y, 0);
/** How long the running factory has been played. */
const played = (sec) => (sec === undefined || sec === null ? '–' : `${num(Math.floor(sec / 3600))} h ${String(Math.floor(sec % 3600 / 60)).padStart(2, '0')} min`);
const roman = (n) => ['–', '1', '2', '3', '4', '5'][n] || n;
/** Names of classes and unlocks are only in the program of the game; this makes them readable. */
function niceName(s) {
  if (!s) return '–';
  const known = CLASS_NAMES[s.replace(/_C$/, '')];
  if (known) return known[LANG === 'cs' ? 1 : 0];
  return s.replace(/_C$/, '').replace(/^(Build|Desc|BP|Schematic|Recipe|Research|GP|Char|FG)_/, '').replace(/^Project_Assembly_/, '').replace(/_+/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2').replace(/ ?Mk\.?(\d)/i, ' Mk. $1').trim();
}
/* Pictures of the game, which come with the package of FactoryAdmin Live. Without them only the names are shown. */
let ICONS_OF = {};
const loadIcons = () => api('icons').then((d) => { const had = Object.keys(ICONS_OF).length; ICONS_OF = d.icons || {}; if (had !== Object.keys(ICONS_OF).length && !document.querySelector('dialog[open]')) refreshView(); }).catch(() => {});
function iconOf(cls) {
  const n = String(cls || '').replace(/_C$/, ''), bare = n.replace(/^(Build|BP|Recipe|Desc|Char)_/, '');
  return ICONS_OF[n] || ICONS_OF['Desc_' + bare] || ICONS_OF['BP_EquipmentDescriptor' + bare] || ICONS_OF['Desc_' + bare.replace(/_01$/, '')];
}
/** A picture of a class, nothing when it has none. The name next to it says the same. */
const pic = (cls, size) => { const f = iconOf(cls); return f ? h('img', {class: 'pic' + (size ? ' ' + size : ''), src: 'api/icons/file?name=' + encodeURIComponent(f), alt: '', loading: 'lazy', draggable: 'false'}) : null; };
const withPic = (cls, text) => h('span', {class: 'with-pic'}, pic(cls), text || niceName(cls));
const placeText = (o) => `${num(Math.round(o.x / 100))}, ${num(Math.round(o.y / 100))}`;

function toast(text, bad) {
  const e = h('div', {class: 'toast' + (bad ? ' bad' : '')}, text);
  $('toasts').append(e);
  setTimeout(() => e.remove(), bad ? 9000 : 3500);
}
class ApiError extends Error {}
function errorText(d) {
  if (d.error === 'bak_field') return t('e_bak_field', t('bf_' + d.detail));
  if (/^game_/.test(d.error)) return TEXT['e_' + d.error] ? t('e_' + d.error) : t('e_game', d.detail || d.error.slice(5));
  return (TEXT['e_' + d.error] ? t('e_' + d.error) : d.error) + (d.detail ? ' ' + d.detail.replace(/\b(?:bak|gup)_\w+/g, (c) => (TEXT['e_' + c] ? t('e_' + c) : c)) : ''); // a detail may name another reason
}
async function api(path, body, opt) {
  let r, d = null;
  try {
    r = await fetch('api/' + path, body === undefined ? opt : {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
    d = await r.json();
  } catch (e) { if (!r || r.ok) throw new ApiError(t('e_network')); d = {error: 'network'}; }
  if (r.ok) return d;
  if (r.status === 401 && S.me) { S.me = null; closeSocket(); S.live = 'off'; draw(); }
  const err = new ApiError(errorText(d)); err.code = d.error;
  throw err;
}
const report = (e) => { if (!(e instanceof ApiError)) console.error(e); toast(e.message, true); };
/** Runs an action with a button that is disabled meanwhile. */
function act(fn, done) {
  return async (ev) => {
    const b = ev && ev.currentTarget && ev.currentTarget.tagName === 'BUTTON' ? ev.currentTarget : null;
    if (ev) ev.preventDefault();
    if (b) b.disabled = true;
    try { await fn(ev); if (done) toast(typeof done === 'function' ? done() : t(done)); } catch (e) { report(e); } finally { if (b) b.disabled = false; }
  };
}
function ask({title, help, ok, bad, fields, check, wide, first: focus}) {
  return new Promise((resolve) => {
    // A question may be asked over another dialog.
    const own = $('dialog').open, d = own ? h('dialog') : $('dialog'), id = own ? 'dialog-title-2' : 'dialog-title';
    if (own) document.body.append(d);
    let result = null;
    const problem = h('div', {class: 'note bad', role: 'alert', hidden: true});
    const form = h('form', {method: 'dialog', onsubmit: (e) => {
      const data = Object.fromEntries(new FormData(form)), wrong = check && check(data);
      if (wrong) { e.preventDefault(); problem.textContent = wrong; problem.hidden = false; return; }
      result = data;
    }}, h('h2', {id}, title), help && h('p', {class: 'soft'}, help), problem, fields,
      h('div', {class: 'row'}, h('button', {class: 'btn', type: 'button', onclick: () => d.close()}, t('cancel')), h('button', {class: 'btn go' + (bad ? ' bad' : '')}, ok)));
    d.className = wide ? 'wide' : '';
    d.replaceChildren(form);
    d.setAttribute('aria-labelledby', id);
    d.onclose = () => { d.onclose = null; d.replaceChildren(); if (own) d.remove(); resolve(result); };
    d.showModal();
    const first = form.querySelector(focus || 'input:not([type=checkbox]):not([type=radio]),select,textarea'); if (first) first.focus();
  });
}

/* ---- popup menus ---- */
let closePopup = null;
/** Items: a text is a heading, null a line, false nothing, otherwise [label, action, style, disabled]. */
function popup(ev, items) {
  if (closePopup) closePopup();
  const last = document.activeElement, at = ev && ev.clientX !== undefined && (ev.clientX || ev.clientY) ? [ev.clientX, ev.clientY] : (() => { const r = (last || document.body).getBoundingClientRect(); return [r.left, r.bottom]; })();
  const run = (fn) => { close(); act(() => fn({clientX: at[0], clientY: at[1]}))(); };
  const menu = h('div', {class: 'popup', role: 'menu', tabindex: '-1', oncontextmenu: (e) => e.preventDefault()}, items.filter((i) => i !== false).map((i) => (i === null ? h('hr') : typeof i === 'string' ? h('div', {class: 'name'}, i) : h('button', {type: 'button', role: 'menuitem', class: i[2] || null, disabled: !!i[3], onclick: () => run(i[1])}, i[0]))));
  const outside = (e) => { if (!menu.contains(e.target)) close(); };
  const keys = (e) => {
    const all = [...menu.querySelectorAll('button:not(:disabled)')], n = all.indexOf(document.activeElement);
    const to = {ArrowDown: n + 1, ArrowUp: n < 0 ? -1 : n - 1, Home: 0, End: -1}[e.key];
    if (to !== undefined) { e.preventDefault(); e.stopPropagation(); (all.at(to >= all.length ? 0 : to) || menu).focus(); } else if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); e.stopPropagation(); close(); if (last && last.isConnected) last.focus({preventScroll: true}); }
  };
  function close() { menu.remove(); document.removeEventListener('pointerdown', outside, true); document.removeEventListener('keydown', keys, true); window.removeEventListener('blur', close); window.removeEventListener('resize', close); if (closePopup === close) closePopup = null; }
  closePopup = close;
  ([...document.querySelectorAll('dialog[open]')].pop() || document.body).append(menu); // a dialog covers everything outside of it
  menu.style.left = Math.max(4, Math.min(at[0], innerWidth - menu.offsetWidth - 4)) + 'px';
  menu.style.top = Math.max(4, at[1] + menu.offsetHeight > innerHeight - 4 ? Math.max(4, Math.min(at[1], innerHeight - 4) - menu.offsetHeight) : at[1]) + 'px';
  menu.focus({preventScroll: true});
  document.addEventListener('pointerdown', outside, true); document.addEventListener('keydown', keys, true);
  window.addEventListener('blur', close); window.addEventListener('resize', close);
}
const contextMenu = (items) => (e) => { if (e.shiftKey) return; e.preventDefault(); e.stopPropagation(); popup({clientX: e.clientX, clientY: e.clientY}, items()); };
const more = (items, focus) => h('button', {class: 'icon more', type: 'button', title: t('operations'), 'aria-label': t('operations'), 'aria-haspopup': 'menu', 'data-focus': focus, onclick: (e) => { e.stopPropagation(); const r = e.currentTarget.getBoundingClientRect(); popup({clientX: r.left, clientY: r.bottom + 2}, items()); }}, icon('more'));
async function copyText(text) { try { await navigator.clipboard.writeText(text); toast(t('copied')); } catch (e) { await ask({title: t('copy'), ok: t('ok'), fields: h('input', {value: text, readOnly: true})}); } }

/* ---- hidden values ---- */
function passwordField(name, label, props) {
  const i = h('input', {name, type: 'password', autocomplete: 'off', ...props});
  const b = h('button', {class: 'icon', type: 'button', title: t('show_value'), 'aria-label': t('show_value'), 'aria-pressed': 'false', onclick: () => { const on = i.type === 'password'; i.type = on ? 'text' : 'password'; b.replaceChildren(icon(on ? 'eyeoff' : 'eye')); b.setAttribute('aria-pressed', String(on)); i.focus(); }}, icon('eye'));
  return h('label', {class: 'field'}, t(label), h('span', {class: 'secret'}, i, b));
}
const samePasswords = (d) => (d.repeat === (d.new === undefined ? d.password : d.new) ? null : t('e_passwords_differ'));
/** A stored value behind an eye; get() may load it from the server. */
function secretText(key, get) {
  const out = h('code', {class: 'hidden-value'}), b = h('button', {class: 'icon', type: 'button', 'data-focus': 'eye-' + key});
  const show = () => { const v = S.shown[key], on = v !== undefined; out.textContent = on ? v || t('not_set') : '••••••••'; b.replaceChildren(icon(on ? 'eyeoff' : 'eye')); b.title = t(on ? 'hide_value' : 'show_value'); b.setAttribute('aria-label', b.title); b.setAttribute('aria-pressed', String(on)); };
  b.onclick = async () => { try { if (S.shown[key] !== undefined) delete S.shown[key]; else { S.shown[key] = await get(); setTimeout(() => { delete S.shown[key]; if (out.isConnected) show(); }, 60000); } show(); } catch (e) { report(e); } };
  show();
  return h('span', {class: 'secret grow'}, out, b, copyButton(async () => { const v = S.shown[key] !== undefined ? S.shown[key] : await get(); if (!v) throw new ApiError(t('nothing_to_copy')); return v; }, 'copy-' + key));
}
function copyButton(get, focus, label = 'copy') {
  return h('button', {class: 'icon', type: 'button', title: t(label), 'aria-label': t(label), 'data-focus': focus, onclick: (e) => { e.stopPropagation(); act(async () => copyText(await get()))(); }}, icon('copy'));
}
/** A public key: shortened until its eye is clicked, always copied in full. */
const fullKeys = new Set();
function keyText(key, id) {
  if (!key) return h('span', {class: 'soft'}, '–');
  const full = fullKeys.has(id), label = t(full ? 'key_short' : 'key_full');
  return h('span', {class: 'secret key'}, h('code', {class: 'hidden-value'}, full ? key : key.slice(0, 16) + '…'),
    h('button', {class: 'icon', type: 'button', title: label, 'aria-label': label, 'aria-pressed': String(full), 'data-focus': 'kf' + id, onclick: () => { if (!fullKeys.delete(id)) fullKeys.add(id); drawView(); }}, icon(full ? 'eyeoff' : 'eye')),
    copyButton(() => key, 'kc' + id, 'copy_key'));
}
/** The game never tells its passwords. FactoryAdmin knows those that were set or entered here. */
function gameSecret(name, label) {
  const state = S.secrets && S.secrets[name], g = S.game;
  const enter = async () => {
    const r = await ask({title: t(label), help: t('secret_enter_help'), ok: t('save'), fields: passwordField('password', 'password', {required: true, maxlength: '128'})});
    if (r) { await api('secret', {name, value: r.password, known: true}); toast(t('password_saved')); await loadSecrets(); drawView(); }
  };
  const change = button(t('change'), act(async () => { await changeSecret(name, label); await loadSecrets(); drawView(); }), 'small', {disabled: !g.connected, 'data-focus': 'chg-' + label});
  if (state === 'known') return [secretText('game-' + name, async () => { try { return (await api('secret?name=' + name)).value; } catch (e) { if (e.code === 'secret_changed') { await loadSecrets(); drawView(); } throw e; } }), change];
  if (state === 'unknown') return [h('span', {class: 'secret grow'}, h('span', {class: 'soft', title: t('secret_unknown_help')}, t('secret_unknown')), button(t('secret_enter'), act(enter), 'small', {disabled: !g.connected, title: t('secret_unknown_help'), 'data-focus': 'ent-' + name})), change];
  return [h('span', {class: 'soft'}, state === 'none' ? t('not_set') : '–'), change];
}
async function loadSecrets() { try { S.secrets = S.game.connected ? await api('secret') : null; } catch (e) { S.secrets = null; } }
async function changeSecret(name, label) {
  const r = await ask({title: t(label), help: t(name === 'admin' ? 'admin_secret_help' : 'game_password_help'), ok: t('save'), check: samePasswords, fields: [passwordField('password', 'new_password', {maxlength: '128', autocomplete: 'new-password'}), passwordField('repeat', 'repeat_password', {maxlength: '128', autocomplete: 'new-password'})]});
  if (!r) return;
  await api('secret', {name, value: r.password, repeat: r.repeat}); delete S.shown['game-' + name];
  toast(t('password_saved'));
}
async function renameServer() {
  const r = await ask({title: t('server_name'), ok: t('save'), fields: h('label', {class: 'field'}, t('name'), h('input', {name: 'value', required: true, maxlength: '64', value: S.game.server || ''}))});
  if (r) { await api('secret', {name: 'name', value: r.value}); toast(t('saved')); }
}

/** A sortable table. Columns: [key, label, text|num|node, value, show]. */
function dataTable(id, rows, cols, items, none) {
  if (!rows.length) return h('div', {class: 'empty'}, t(none));
  const [key, dir] = S.sorts[id] || [cols[0][0], 1], col = cols.find((c) => c[0] === key) || cols[0], limit = S.shown['rows-' + id] || 150;
  const list = [...rows].sort((a, b) => { const x = col[3](a), y = col[3](b); return (typeof x === 'string' ? x.localeCompare(y, locale(), {numeric: true}) : x - y) * dir; });
  return h('div', {}, h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, cols.map(([k, label, kind]) => h('th', {class: kind === 'num' ? 'num' : null, 'aria-sort': k === key ? (dir > 0 ? 'ascending' : 'descending') : null}, h('button', {type: 'button', 'data-on': k === key ? '1' : null, 'data-focus': id + k, onclick: () => { S.sorts[id] = [k, k === key ? -dir : kind === 'num' ? -1 : 1]; drawView(); }}, t(label)))), h('th', {}, h('span', {class: 'sr'}, t('action'))))),
    h('tbody', {}, list.slice(0, limit).map((o) => h('tr', {'data-pick': '1', oncontextmenu: contextMenu(() => items(o)), onclick: (e) => { if (!e.target.closest('button')) popup(e, items(o)); }}, cols.map(([, , kind, get, show]) => h('td', {class: kind === 'num' ? 'num' : null}, show ? show(kind === 'node' ? o : get(o)) : get(o))), h('td', {class: 'num'}, more(() => items(o), id + 'm' + o.i))))))),
  list.length > limit ? h('div', {class: 'empty'}, button(t('show_all', num(list.length)), () => { S.shown['rows-' + id] = 1e9; drawView(); }, 'small')) : null);
}
const plainText = (s) => s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '');
const button = (label, onclick, cls, more) => h('button', {class: 'btn ' + (cls || ''), type: 'button', onclick, ...more}, label);
const segment = (value, items, pick) => h('div', {class: 'seg plain'}, items.map(([v, label]) => h('button', {type: 'button', 'aria-pressed': String(v === value), onclick: () => pick(v)}, label)));
const header = (title, ...kids) => h('div', {class: 'head'}, h('h1', {class: 'grow'}, title), kids);
const draft = (key, props) => h('input', {type: 'text', value: S.drafts[key] || '', oninput: (e) => { S.drafts[key] = e.target.value; }, ...props});

/* ---- live connection ---- */
let socket = null, retry = 0;
function closeSocket() { if (socket) { socket.onclose = null; socket.close(); socket = null; } }
function openSocket() {
  closeSocket();
  const ws = socket = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws/events');
  ws.onopen = () => { if (retry) loadChat().then(() => { if (['chat', 'quick'].includes(S.view)) refreshView(); }).catch(() => {}); retry = 0; if (!S.online) { S.online = true; draw(); } };
  ws.onmessage = (m) => { const e = JSON.parse(m.data); (EVENTS[e.type] || (() => {}))(e.data); };
  ws.onclose = async () => {
    if (!S.me) return;
    S.online = false; refreshTop();
    await new Promise((r) => setTimeout(r, Math.min(1000 * 2 ** retry++, 15000)));
    if (!S.me || socket !== ws) return;
    try { if ((await api('me')).version !== S.me.version) { location.reload(); return; } } catch (e) { /* signed out is handled by api() */ }
    if (S.me) openSocket();
  };
}
const EVENTS = {
  rules() { if (S.view === 'rules') loadRules().then(() => { if (S.view === 'rules' && !document.querySelector('dialog[open]')) refreshView(); }).catch(() => {}); },
  messages() { if (S.view === 'messages') loadMessages().then(() => { if (S.view === 'messages' && !S.tpl && !document.querySelector('dialog[open]')) refreshView(); }).catch(() => {}); },
  backups() { loadBackups().then(() => { if (S.view === 'backups') refreshView(); }).catch(() => {}); },
  updates() { loadUpdate().then(() => { if (S.view === 'updates') refreshView(); }).catch(() => {}); },
  state(d) {
    const keys = (l) => l.map((c) => c.id + c.key).join(), other = keys(S.clients) !== keys(d.clients), was = S.game;
    S.game = d.game; S.clients = d.clients;
    if (other) peopleChanged();
    refreshTop(); if (S.view === 'live' || S.over) { drawLiveBar(); mapClients(); }
    if (was.connected !== S.game.connected || was.reachable !== S.game.reachable || was.token !== S.game.token || was.loading !== S.game.loading) { loadView().catch(() => {}); drawView(); return; }
    if (was.loads !== S.game.loads || was.script !== S.game.script || was.liveMod !== S.game.liveMod) loadView().catch(() => {});
    if (['overview', 'quick'].includes(S.view) || S.view === 'players' && other || was.script !== S.game.script || was.liveMod !== S.game.liveMod) refreshView();
  },
  icons() { loadIcons(); },
  models() { if (G3.gl) loadModels().catch(report); },
  land() { if (WILD.version || G3.gl) loadNature().catch(report); },
  world() { mapChanged(); if (['world', 'factory', 'overview'].includes(S.view)) loadView().catch(() => {}); },
  mods() { if (S.view === 'updates') loadUpdate().then(() => { if (S.view === 'updates') refreshView(); }).catch(() => {}); if (S.view === 'mods') loadMods().then(() => { if (S.view === 'mods') refreshView(); }).catch(() => {}); },
  chat(m) {
    peopleChanged();
    S.chat.push(m);
    if (S.view === 'chat' || S.view === 'quick') appendChat(m);
    else if (m.kind === 'chat') { S.unread++; refreshTop(); }
  },
  console(l) {
    pushConsole((l.origin && l.origin !== 'console' ? `[${l.origin}] ` : '') + l.text);
  },
  setting() { if (S.view === 'settings' && !document.activeElement.closest('.opt')) loadSettings().then(drawView).catch(() => {}); }
};
function pushConsole(text, cls) {
  S.console.push([text, cls]);
  if (S.console.length > 1000) S.console.shift();
  const box = $('console-lines');
  if (box) { const end = box.scrollTop + box.clientHeight > box.scrollHeight - 30; box.append(h('div', {class: cls}, text)); if (end) box.scrollTop = box.scrollHeight; }
}

/* ---- frame ---- */
async function setLang(l) {
  LANG = l;
  document.documentElement.lang = l;
  try { localStorage.setItem('lang', l); } catch (e) { /* optional */ }
  draw();
  if (S.me) { S.me.lang = l; api('profile', {lang: l}).catch(() => {}); }
}
const langSwitch = () => h('div', {class: 'seg', role: 'group', 'aria-label': t('language')}, [['en', 'EN', 'English'], ['cs', 'CZ', 'Čeština']].map(([v, l, full]) => h('button', {type: 'button', title: full, 'aria-label': full, 'aria-pressed': String(LANG === v), onclick: () => setLang(v)}, l)));
function toggleTheme() {
  const r = document.documentElement;
  r.dataset.theme = r.dataset.theme === 'dark' ? 'light' : 'dark';
  try { localStorage.setItem('theme', r.dataset.theme); } catch (e) { /* optional */ }
  repaintMap();
}
const saveButton = (cls) => button([icon('saves'), h('span', {}, t('save_now'))], act(saveNow), 'with-icon ' + (cls || ''), {'data-focus': 'savenow' + (cls || ''), 'aria-label': t('save_now')});
function go(view) {
  if (S.over && view === 'live') { closePanel(); return; }
  S.view = view;
  if (view === 'chat' || view === 'quick') S.unread = 0;
  if (S.over) { S.panelView = view; refreshTop(); drawView(); loadView().catch(report); return; }
  if (location.hash !== '#' + view) history.pushState(null, '', '#' + view);
  const f = document.querySelector('.frame'); if (f) f.classList.remove('open');
  refreshTop(); drawView();
  loadView().catch(report);
}
function draw() {
  const live = $('live');
  if (!S.me) { $('app').replaceChildren(loginPage()); return; }
  if ($('main')) {
    // Only texts change here; the running live game must survive a language switch.
    refreshTop(); drawView(); if (live) drawLiveBar();
    return;
  }
  $('app').replaceChildren(h('div', {class: 'frame'}, h('header', {class: 'top', id: 'top'}), h('nav', {id: 'nav'}), h('main', {id: 'main'}, h('div', {id: 'live', hidden: true}), panelParts())));
  refreshTop(); drawView();
}
const navBadges = () => ({chat: S.unread, players: S.clients.length, updates: updatesFound(), mods: modUpdatesFound().length, backups: S.backups && S.backups.problem ? '!' : 0});
let topKey = '';
function refreshTop() {
  const top = $('top');
  if (!top) return;
  const g = S.game, state = S.online && g.loading ? ['paused', 'loading_short'] : !S.online || !g.connected ? ['off', g.reachable ? 'not_signed' : 'offline'] : !g.running ? ['paused', 'no_session'] : g.paused ? ['paused', g.players ? 'paused' : 'paused_empty'] : ['', 'running'];
  const key = JSON.stringify([LANG, state, g.server, S.view, S.unread, S.clients.length, updatesFound(), !!(S.backups && S.backups.problem), !!S.over]);
  if (key === topKey && top.firstChild) { for (const id of ['clock', 'panel-clock']) if ($(id)) $(id).textContent = played(g.running ? g.duration : null); return; }
  topKey = key;
  top.replaceChildren(...[
    h('button', {class: 'icon menu', type: 'button', 'aria-label': t('menu'), onclick: () => document.querySelector('.frame').classList.toggle('open')}, icon('menu')),
    h('div', {class: 'brand'}, h('img', {src: 'favicon.svg', alt: ''}), h('span', {}, 'FactoryAdmin')),
    h('div', {class: 'server grow'}, [g.server, g.running ? g.session : ''].filter(Boolean).join(' · ')),
    g.connected && g.running && S.online && !g.loading ? saveButton('top-pause') : null,
    h('div', {class: 'lamp ' + state[0], title: t(state[1])}, h('i'), h('span', {}, t(state[1]))),
    h('div', {class: 'clock', id: 'clock', title: t('played')}, played(g.running ? g.duration : null)),
    langSwitch(),
    h('button', {class: 'icon', type: 'button', title: t('theme'), 'aria-label': t('theme'), onclick: toggleTheme}, icon('theme')),
    h('button', {class: 'icon', type: 'button', title: `${t('logout')} (${S.me.name})`, 'aria-label': t('logout'), onclick: async () => { try { await api('logout', {}); } catch (e) { /* the session is dropped anyway */ } closeSocket(); location.reload(); }}, icon('out'))].filter(Boolean));
  const badge = navBadges(), here = S.over ? 'live' : S.view;
  $('nav').replaceChildren(...VIEWS.map((v) => h('button', {type: 'button', 'aria-current': here === v ? 'page' : null, onclick: () => { if (v !== 'live') S.over = false; go(v); }}, icon(v), t(v), badge[v] ? h('span', {class: 'badge'}, badge[v]) : null)));
  drawPanel();
}
const PAGES = {};
let pageCleanup = null;
function drawView() {
  const v = $('view');
  if (!v) return;
  drawPanel();
  const main = $('main'), at = scroller(), full = S.view === 'live', scroll = main.dataset.view === S.view ? at.scrollTop : 0;
  if (pageCleanup) { pageCleanup(); pageCleanup = null; }
  main.className = S.over || full ? 'full' : '';
  $('panel-body').className = S.over && full ? 'full' : '';
  main.dataset.view = S.view;
  $('live').hidden = S.view !== 'live' && !S.over;
  if (S.over) drawLive();
  if (S.view === 'live') { v.replaceChildren(); drawLive(); } else {
    let page;
    try { page = [PAGES[S.view]()].flat(9).filter(Boolean); } catch (e) { console.error(e); page = [header(t(S.view)), h('div', {class: 'note bad'}, t('page_failed') + ' ' + e.message)]; }
    v.replaceChildren(...page);
  }
  at.scrollTop = scroll;
}
/** Redraws live data unless the user is just typing or choosing something. */
function refreshView() {
  const a = document.activeElement;
  if (a && $('view') && $('view').contains(a) && ['INPUT', 'SELECT', 'TEXTAREA'].includes(a.tagName)) return;
  if (document.querySelector('.chart:hover')) return; // keep the tooltip readable
  const mark = a && a.dataset ? a.dataset.focus : null;
  drawView();
  if (mark) { const n = document.querySelector(`[data-focus="${CSS.escape(mark)}"]`); if (n) n.focus({preventScroll: true}); }
}
async function loadView() {
  const v = S.view, need = {
    overview: async () => { const [s, f, hs] = await Promise.all([api('service'), api('factory'), api('history?hours=' + S.hours), loadSecrets()]); S.service = s; S.factory = f; S.history = hs; },
    players: loadPlayers, settings: loadSettings, chat: loadChat, quick: loadChat, factory: loadFactory, world: loadWorld, live: async () => { drawLive(); },
    saves: async () => { S.saves = await api('saves'); }, blueprints: loadBlueprints, admins: async () => { S.admins = await api('admins'); }, records: loadRecords, updates: loadUpdate, backups: loadBackups, status: loadStatus, messages: loadMessages, rules: loadRules, mods: loadMods, editor: loadEditor
  }[v];
  if (!need) return;
  await need();
  if (S.view === v) refreshView();
}
/** Why the pages are empty, with the way out: install, connect or start. */
function offlineNote() {
  const g = S.game, row = (text, ...more) => h('div', {class: 'note row', style: {marginBottom: '18px'}}, h('span', {class: 'grow'}, text), more);
  if (!S.online) return row(t('reconnecting'));
  if (g.loading) return row(t('loading_help', g.loading));
  if (g.connected) return g.running ? null : row(t('no_session_help'), S.view === 'saves' ? null : button(t('saves'), () => go('saves'), 'go', {'data-focus': 'go-saves'}));
  if (g.missing) return row(t('gin_missing'), S.view === 'updates' ? null : button(t('gin_go'), () => go('updates'), 'go', {'data-focus': 'gin-go'}));
  if (g.reachable) return row(t(g.claimed ? 'connect_help' : 'claim_help'), button(t(g.claimed ? 'connect' : 'claim'), act(connectGame), 'go', {'data-focus': 'connect'}));
  return row(t('offline_help') + (g.error ? ` (${g.error})` : ''));
}
/** What needs the mod with live data says so in its place. */
/** Everything that helps to find out why the mod does not answer. */
async function liveReason(own) {
  const r = await api('mods/live'), about = own ? [`FactoryAdmin Live: ${own.installed.version}, SML ${own.installed.sml}`, `${t('live_answer')}: ${own.detail || '–'}`] : [`Ficsit Remote Monitoring: ${r.place || '?'}`, `${t('live_answer')}: ${r.answer || '–'}`];
  const text = [`FactoryAdmin ${S.me.version}, Satisfactory ${S.game.version || '?'}`, ...about, '', ...(r.lines.length ? r.lines : [t('live_no_lines')])].join('\n');
  sheet((close) => [t(own ? 'own_why' : 'live_why_title'), h('div', {class: 'stack', style: {gap: '12px'}}, h('p', {class: 'soft'}, t('live_why_help')), h('pre', {class: 'log-tail', tabindex: '0'}, text)), [button(t('close'), close), button(t('copy'), act(() => copyText(text)), 'go')]]);
}
function scriptNote(text) {
  const g = S.game;
  if (!g.connected || !g.running || g.script) return null;
  if (g.liveMod) return h('div', {class: 'note row', style: {marginBottom: '18px'}}, h('span', {class: 'grow'}, t('live_mod_' + g.liveMod)), g.liveMod === 'silent' ? button(t('live_why'), act(() => liveReason()), '', {'data-focus': 'mod-why'}) : null, button(t('restart'), act(() => service('restart')), 'go', {disabled: S.busy, 'data-focus': 'mod-again'}));
  return h('div', {class: 'note row', style: {marginBottom: '18px'}}, h('span', {class: 'grow'}, t(text || 'live_mod_help')), button(t('live_mod_on'), act(liveModOn), 'go', {'data-focus': 'mod-on'}));
}
async function liveModOn() {
  if (!await ask({title: t('live_mod_ask'), help: h('div', {class: 'stack', style: {gap: '10px'}}, h('span', {}, t('live_mod_ask_help')), h('b', {}, t('live_mod_players'))), ok: t('live_mod_on')})) return;
  await api('mods', {action: 'live'}); go('mods');
}
/** Gets the rights of an administrator of the game: a new server is claimed, others need their password. */
async function connectGame() {
  const g = S.game;
  if (!g.claimed) {
    const r = await ask({title: t('claim'), help: t('claim_ask'), ok: t('claim'), check: samePasswords, fields: [h('label', {class: 'field'}, t('server_name'), h('input', {name: 'name', required: true, maxlength: '64', value: 'Satisfactory'})), passwordField('password', 'admin_secret', {required: true, minlength: '4', autocomplete: 'new-password'}), passwordField('repeat', 'repeat_password', {required: true, autocomplete: 'new-password'})]});
    if (r) { await api('connect', {action: 'claim', ...r}); toast(t('connected')); }
    return;
  }
  const token = h('input', {name: 'token', type: 'password', autocomplete: 'off', spellcheck: 'false'});
  const r = await ask({title: t('connect'), help: t('connect_ask'), ok: t('connect'), check: (d) => (d.password || d.token ? null : t('connect_empty')), fields: [passwordField('password', 'admin_secret', {}), h('details', {}, h('summary', {class: 'soft'}, t('connect_token')), h('p', {class: 'soft hint', style: {margin: '8px 0'}}, t('connect_token_help')), h('label', {class: 'field'}, 'Token', token))]});
  if (r) { await api('connect', r.token ? {action: 'token', token: r.token} : {action: 'password', password: r.password}); toast(t('connected')); }
}

/* ---- sign in ---- */
function loginPage() {
  const err = h('div', {class: 'note bad', role: 'alert', hidden: true});
  const form = h('form', {onsubmit: async (e) => {
    e.preventDefault();
    const b = form.querySelector('.go'); b.disabled = true; err.hidden = true;
    try { const lang = LANG; await api('login', Object.fromEntries(new FormData(form))); await start(); if (LANG !== lang) setLang(lang); } catch (x) { err.textContent = x.message; err.hidden = false; form.password.value = ''; form.password.focus(); } finally { b.disabled = false; }
  }}, h('h1', {}, 'FactoryAdmin'), err,
    h('label', {class: 'field'}, t('user_name'), h('input', {name: 'name', autocomplete: 'username', autocapitalize: 'none', required: true, autofocus: true, value: S.drafts.user || '', oninput: (e) => { S.drafts.user = e.target.value; }})),
    passwordField('password', 'password', {autocomplete: 'current-password', required: true}),
    h('button', {class: 'btn go'}, t('sign_in')));
  return h('div', {class: 'login'}, h('div', {class: 'art', 'aria-hidden': 'true'}, beltArt()), h('div', {class: 'side'}, langSwitch(), form));
}
/** Belts, splitters and machines seen from above. */
function beltArt() {
  const s = svg('svg', {viewBox: '0 0 900 900', preserveAspectRatio: 'xMidYMid slice'}), add = (tag, a) => s.append(svg(tag, a));
  for (let i = 0; i < 900; i += 60) { add('path', {d: `M${i} 0V900M0 ${i}H900`, stroke: '#3a444d', 'stroke-width': 1, fill: 'none', opacity: .55}); }
  const belts = ['M-20 210H270V450H510V690H920', 'M-20 570H150V750H390V920', 'M630-20V210H510V450', 'M920 330H750V510H630V690', 'M270 450V630H150'];
  for (const d of belts) { add('path', {d, fill: 'none', stroke: '#151a1f', 'stroke-width': 30, 'stroke-linejoin': 'round'}); add('path', {d, fill: 'none', stroke: '#59646e', 'stroke-width': 24, 'stroke-linejoin': 'round'}); add('path', {d, fill: 'none', stroke: '#e8863a', 'stroke-width': 4, 'stroke-dasharray': '10 26', class: 'moving'}); }
  for (const [x, y, w, hh, c] of [[90, 60, 120, 90, 0], [330, 300, 120, 90, 1], [570, 510, 120, 90, 0], [690, 120, 150, 150, 1], [210, 690, 120, 120, 0], [450, 780, 150, 90, 1], [30, 390, 90, 120, 1]]) { add('rect', {x, y, width: w, height: hh, rx: 8, fill: c ? '#2d3740' : '#38434d', stroke: '#e8863a', 'stroke-width': 3}); add('circle', {cx: x + w / 2, cy: y + hh / 2, r: 20, fill: 'none', stroke: '#8d99a4', 'stroke-width': 6, 'stroke-dasharray': '10 6'}); add('circle', {cx: x + w - 16, cy: y + 16, r: 5, fill: '#6fd08c'}); }
  for (const [x, y] of [[270, 210], [270, 450], [510, 450], [510, 690], [150, 750], [630, 690]]) add('rect', {x: x - 20, y: y - 20, width: 40, height: 40, rx: 5, fill: '#e8863a', stroke: '#151a1f', 'stroke-width': 4});
  return s;
}

/* ---- overview ---- */
async function service(action) {
  if (action !== 'start' && !await ask({title: t(action + '_ask'), help: t(action + '_help'), ok: t(action), bad: action === 'stop'})) return;
  S.busy = true; drawView();
  try {
    try { await api('service', {action}); } catch (e) {
      if (e.code !== 'stop_unsaved' || !await ask({title: t('stop_unsaved_ask'), help: t('e_stop_unsaved'), ok: t(action), bad: true})) throw e;
      await api('service', {action, force: true});
    }
    toast(t('done_' + action));
  } finally { S.busy = false; S.service = await api('service').catch(() => S.service); drawView(); }
}
/** The game cannot be paused by hand, it stands still by itself when nobody plays. */
async function autoPause(on) { await api('settings', {name: 'FG.DSAutoPause', value: on ? 'True' : 'False'}); toast(t('saved_setting')); }
const METRICS = [['points', 'm_points'], ['coupons', 'm_coupons'], ['buildings', 'm_buildings'], ['produced', 'm_produced'], ['consumed', 'm_consumed'], ['capacity', 'm_capacity'], ['tier', 'm_tier'], ['players', 'players_online']];
const watts = (n) => (Math.abs(n) >= 1000 ? fixed(n / 1000, 2) + ' GW' : fixed(n, n < 10 ? 1 : 0) + ' MW');
function development() {
  const m = S.metric, pts = (S.history || []).filter((p) => p[m] !== null).map((p) => [p.t * 1000, p[m]]), power = ['produced', 'consumed', 'capacity'].includes(m);
  const load = (hours) => act(async () => { S.hours = hours; S.history = await api('history?hours=' + hours); drawView(); })();
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('development')), h('select', {'aria-label': t('metric'), 'data-focus': 'metric', onchange: (e) => { S.metric = e.target.value; drawView(); }}, METRICS.map(([k, l]) => h('option', {value: k, selected: k === m}, t(l)))), segment(S.hours, [[24, t('hours_24')], [168, t('days_7')], [2160, t('days_90')]], load)),
    pts.length > 1 ? lineChart(pts, power ? watts : (n) => new Intl.NumberFormat(locale(), {notation: Math.abs(n) >= 1e6 ? 'compact' : 'standard', maximumFractionDigits: 1}).format(n)) : h('div', {class: 'empty'}, t(power && !S.game.script ? 'live_mod_short' : 'no_history')));
}
PAGES.overview = () => {
  const g = S.game, s = S.service || {}, up = s.ActiveState === 'active', f = S.factory || {}, last = (S.history || []).at(-1) || {};
  const fact = (k, v) => [h('dt', {}, t(k)), h('dd', {}, v)], big = (label, value, detail) => tile(t(label), value, detail);
  return [header(t('overview')), offlineNote(), h('div', {class: 'split'},
    h('div', {class: 'stack'},
      g.connected && g.running ? h('div', {class: 'tiles'}, big('m_tier', String(g.tier), g.phase ? t('phase', niceName(g.phase)) : ''), big('played', played(g.duration), g.session), big('m_coupons', f.coupons === undefined ? '–' : num(f.coupons), f.points === undefined ? '' : t('points_n', num(f.points))), big('m_buildings', f.parts === undefined ? '–' : num(total(Object.entries(f.classes || {}).filter(([k]) => k.startsWith('Build_')).map(([, n]) => n)) + f.parts), f.at && f.parts !== undefined ? t('map_time', when(f.at)) : ''),
        last.produced !== undefined && last.produced !== null ? tile(t('power'), watts(last.consumed), t('power_of', watts(last.capacity)), level(last.capacity ? last.consumed / last.capacity * 100 : 0, 80, 95), last.capacity ? last.consumed / last.capacity * 100 : 0) : null) : null,
      development(),
      f.fail ? h('div', {class: 'note'}, t(f.fail === 'old_save' ? 'world_old' : 'world_fail', f.fail)) : null),
    h('div', {class: 'stack'},
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('server'))), h('div', {class: 'pad stack', style: {gap: '14px'}},
        h('dl', {class: 'facts'}, fact('service_state', S.busy ? t('working') : TEXT[s.ActiveState] ? t(s.ActiveState) : '–'),
          up && +s.ActiveEnterTimestamp ? fact('uptime', duration(Date.now() / 1000 - s.ActiveEnterTimestamp)) : null, up && +s.MemoryCurrent ? fact('memory', bytes(+s.MemoryCurrent)) : null,
          g.version ? fact('version', g.version) : null, g.connected ? [fact('players_online', `${Math.max(S.clients.length, g.players)} / ${g.limit || '–'}`), g.running && g.tick ? fact('st_speed', t('st_speed_of', fixed(g.tick, 1), fixed((S.status || {}).expected || 30, 0))) : null] : null),
        g.missing ? null : h('div', {class: 'row'}, up ? [button(t('restart'), act(() => service('restart')), '', {disabled: S.busy, 'data-focus': 'restart'}), button(t('stop'), act(() => service('stop')), 'bad', {disabled: S.busy, 'data-focus': 'stop'})] : button(t('start'), act(() => service('start')), 'go', {disabled: S.busy || !S.service})),
        g.connected && g.running ? h('div', {class: 'row'}, saveButton()) : null)),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('connection'))), h('dl', {class: 'pad secrets'}, h('dt', {}, t('server_name')), h('dd', {}, h('span', {class: 'hidden-value'}, g.server || '–'), button(t('change'), act(renameServer), 'small', {disabled: !g.connected, 'data-focus': 'chg-server_name'})), ['client', 'admin'].map((n) => [h('dt', {}, t(n + '_secret')), h('dd', {}, gameSecret(n, n + '_secret'))]))),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('players'))), S.clients.length ? h('div', {class: 'pad stack', style: {gap: '8px'}}, S.clients.map((c) => h('div', {class: 'row', oncontextmenu: contextMenu(() => playerItems(c))}, h('b', {class: 'grow'}, nameTag(c.tag), c.name), h('span', {class: 'soft'}, c.since ? ago(c.since) : ''), more(() => playerItems(c), 'pm' + c.id)))) : h('div', {class: 'empty'}, t('no_players')))))];
};

function lineChart(pts, fmt) {
  const W = 760, H = 230, L = 74, R = 14, T = 12, B = 26;
  let lo = Math.min(...pts.map((p) => p[1])), hi = Math.max(...pts.map((p) => p[1]));
  const pad = (hi - lo) * 0.12 || Math.max(1, Math.abs(hi) * 0.02); lo -= pad; hi += pad;
  const raw = (hi - lo) / 4, mag = 10 ** Math.floor(Math.log10(raw)), step = [1, 2, 2.5, 5, 10].map((x) => x * mag).find((x) => x >= raw);
  const t0 = pts[0][0], t1 = pts[pts.length - 1][0], x = (v) => L + (W - L - R) * (v - t0) / (t1 - t0 || 1), y = (v) => T + (H - T - B) * (1 - (v - lo) / (hi - lo));
  const s = svg('svg', {viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': `${fmt(pts[0][1])} – ${fmt(pts[pts.length - 1][1])}`});
  const text = (px, py, anchor, v) => { const e = svg('text', {x: px, y: py, 'text-anchor': anchor}); e.textContent = v; s.append(e); };
  // Compact labels can repeat when a value barely changes; such ticks are shown in full.
  const ticks = []; for (let v = Math.ceil(lo / step) * step; v <= hi; v += step) ticks.push(v);
  const same = new Set(ticks.map(fmt)).size < ticks.length;
  for (const v of ticks) { s.append(svg('line', {class: 'grid', x1: L, x2: W - R, y1: y(v), y2: y(v)})); text(L - 8, y(v) + 4, 'end', same ? new Intl.NumberFormat(locale(), {notation: 'compact', maximumSignificantDigits: 6}).format(v) : fmt(v)); }
  const long = t1 - t0 > 36 * 36e5;
  for (let i = 0; i < 4; i++) { const v = t0 + (t1 - t0) * i / 3; text(x(v), H - 6, ['start', 'middle', 'middle', 'end'][i], long ? new Date(v).toLocaleDateString(locale(), {day: 'numeric', month: 'numeric'}) : clock(v)); }
  s.append(svg('path', {d: 'M' + pts.map((p) => `${x(p[0]).toFixed(1)} ${y(p[1]).toFixed(1)}`).join('L'), fill: 'none', stroke: 'var(--chart)', 'stroke-width': 2, 'stroke-linejoin': 'round', 'vector-effect': 'non-scaling-stroke'}));
  const line = svg('line', {y1: T, y2: H - B, stroke: 'var(--soft)', visibility: 'hidden'}), dot = svg('circle', {r: 5, fill: 'var(--chart)', stroke: 'var(--sheet)', 'stroke-width': 2, visibility: 'hidden'});
  s.append(line, dot);
  const tip = h('div', {class: 'tip', hidden: true}), box = h('div', {class: 'chart'}, s, tip);
  const hide = () => { tip.hidden = true; line.setAttribute('visibility', 'hidden'); dot.setAttribute('visibility', 'hidden'); };
  s.addEventListener('pointermove', (e) => {
    const m = s.getScreenCTM().inverse(), px = e.clientX * m.a + e.clientY * m.c + m.e;
    const p = pts.reduce((a, b) => (Math.abs(x(b[0]) - px) < Math.abs(x(a[0]) - px) ? b : a));
    for (const [k, v] of [['x1', x(p[0])], ['x2', x(p[0])], ['visibility', 'visible']]) line.setAttribute(k, v);
    for (const [k, v] of [['cx', x(p[0])], ['cy', y(p[1])], ['visibility', 'visible']]) dot.setAttribute(k, v);
    const c = s.getScreenCTM(), r = box.getBoundingClientRect(), left = x(p[0]) * c.a + c.e - r.left;
    tip.hidden = false; tip.textContent = `${when(p[0])}: ${fmt(p[1])}`;
    tip.style.left = Math.max(tip.offsetWidth / 2, Math.min(r.width - tip.offsetWidth / 2, left)) + 'px'; tip.style.top = y(p[1]) * c.d + c.f - r.top + 'px';
  });
  s.addEventListener('pointerleave', hide);
  return box;
}

/* ---- players ---- */
const reasonField = () => h('label', {class: 'field'}, t('reason'), h('input', {name: 'text', maxlength: '150'}));
/** Rules that somebody can break, for a ban given by hand. */
const BREAKABLE = ['fair', 'no_dismantle', 'no_stealing', 'power_care', 'tidy', 'ask_plans', 'trains', 'nuclear', 'nodes', 'newcomers', 'team_names', 'bad_words', 'flood', 'idle', 'vote_kick'];
const ruleField = (now = '') => h('label', {class: 'field'}, t('ban_rule'), h('select', {name: 'rule'}, h('option', {value: ''}, t('ban_rule_none')), [...new Set([...BREAKABLE, ...(now ? [now] : [])])].map((k) => h('option', {value: k, selected: k === now}, t('grn_' + k)))));
const daysField = () => h('label', {class: 'field'}, t('ban_length'), h('select', {name: 'days'}, [1, 3, 7, 14, 30, 90, 365, 0].map((n) => h('option', {value: String(n), selected: !n}, n ? t('days_n', n) : t('forever')))));
const players = {
  write: (c) => { S.drafts.chat = `@${c.name} `; go('chat'); setTimeout(() => { const i = document.querySelector('.send input'); if (i) i.focus(); }); },
  async kick(c) { const r = await ask({title: t('kick_title', c.name), help: t('kick_help'), ok: t('kick'), bad: true, fields: reasonField()}); if (r) { await api('action', {action: 'kick', client: c.id, text: r.text}); toast(t('kicked')); } },
  async ban(c) { const r = await ask({title: t('ban_title', c.name), help: t('ban_help', c.ip), ok: t('ban'), bad: true, fields: [ruleField(), reasonField(), daysField()]}); if (r) { await api('action', {action: 'ban', client: c.id, text: r.text, rule: r.rule, days: +r.days}); toast(t('banned')); loadView().catch(report); } }
};
/** The tag of a role in front of a name. */
const nameTag = (tag) => (tag ? h('span', {class: 'name-tag'}, tag + ' ') : null);
const playerItems = (c) => [c.name, [t('write'), () => players.write(c), '', !S.game.script], c.placed ? [t('show_on_map'), () => watchPlayer(c)] : false, ...editItems(c),
  c.key ? [t('pl_open'), () => pickPerson(c.key)] : false, c.account ? [t('copy_account'), () => copyText(c.account)] : false, c.ip ? [t('copy_address'), () => copyText(c.ip)] : false, null, [t('kick'), () => players.kick(c), 'bad', !c.ip], [t('ban'), () => players.ban(c), 'bad', !c.ip]];

/* ---- chat ---- */
async function loadChat() { const d = await api('chat'), last = d.length ? d[0].id : 0; S.chat = d.slice().reverse().concat(S.chat.filter((m) => m.id > last)); S.chatEnd = d.length < 100; }
/** What happened to a player, in words. */
const toldTo = () => t('pl_server');
function eventText(m) {
  if (m.kind === 'command') return t('pl_command') + ' ' + m.text;
  if (['milestone', 'phase', 'loaded', 'fuse', 'derailed'].includes(m.kind)) return t('c_' + m.kind, m.text);
  if (m.kind.startsWith('rule_')) { const [rule, count] = m.text.split(' '); return t('c_' + m.kind, TEXT['grn_' + rule] ? t('grn_' + rule) : rule) + (count ? ' (' + count.replace('/', ' / ') + ')' : ''); }
  if (m.kind === 'leave' && m.text) return t('c_leave') + (TEXT['end_' + m.text] ? ': ' + t('end_' + m.text) : '');
  return t('c_' + m.kind) + (['kicked', 'banned'].includes(m.kind) && m.text ? ': ' + m.text : '');
}
const EVENT_LINES = ['join', 'leave', 'kicked', 'banned', 'rule_warned', 'rule_kick', 'rule_ban', 'command', 'paused', 'unpaused', 'milestone', 'phase', 'loaded', 'fuse', 'derailed'];
function chatLine(m) {
  const event = EVENT_LINES.includes(m.kind), told = ['answer', 'notice'].includes(m.kind);
  const today = new Date(m.time).toDateString() === new Date().toDateString();
  const who = S.clients.find((c) => c.name === m.author);
  return h('div', {oncontextmenu: contextMenu(() => (who ? [...playerItems(who), null] : [m.author || t('pl_server')]).concat([[t('copy_message'), () => copyText(m.text)]])), class: 'msg' + (event ? ' event' : told ? ' told' : '') + (m.kind.startsWith('rule_') || ['fuse', 'derailed'].includes(m.kind) ? ' trouble' : '') + (m.kind === 'admin' ? ' mine' : '')}, h('time', {}, today ? clock(m.time) : when(m.time)),
    h('span', {}, h('b', {}, nameTag(m.tag), m.author || t('pl_server')), ' ', event ? eventText(m) : m.text));
}
function appendChat(m) { const b = $('chat-lines'); if (!b) return; const e = b.querySelector('.empty'); if (e) e.remove(); const end = b.scrollTop + b.clientHeight > b.scrollHeight - 40; b.append(chatLine(m)); if (end) b.scrollTop = b.scrollHeight; }
const chatBox = () => {
  const input = draft('chat', {placeholder: t('message'), 'aria-label': t('message'), maxlength: '300', autocomplete: 'off', disabled: !S.game.script});
  const box = h('div', {class: 'lines', id: 'chat-lines', tabindex: '0'}, S.chatEnd || !S.chat.length ? null : h('div', {}, button(t('older'), act(async () => { const old = await api('chat?before=' + S.chat[0].id); S.chatEnd = old.length < 100; S.chat = old.reverse().concat(S.chat); drawView(); $('chat-lines').scrollTop = 0; }), 'small')), S.chat.length ? S.chat.map(chatLine) : h('div', {class: 'empty'}, t('no_chat')));
  setTimeout(() => { box.scrollTop = box.scrollHeight; });
  return h('section', {class: 'sheet chat'}, box, h('form', {class: 'send', onsubmit: async (e) => {
    e.preventDefault(); const text = input.value.trim(); if (!text) return;
    try { await api('chat', {text}); input.value = S.drafts.chat = ''; } catch (x) { report(x); }
    input.focus();
  }}, input, h('button', {class: 'btn go', disabled: !S.game.script}, t('send'))));
};
PAGES.chat = () => [header(t('chat')), offlineNote(), scriptNote('chat_needs_mod'), chatBox()];

/* ---- live factory ---- */
function drawLiveBar() {
  const bar = $('live-bar'); if (!bar || bar.contains(document.activeElement)) return;
  bar.replaceChildren(h('h2', {}, t('live')), h('span', {class: 'soft grow', id: 'map-state'}, mapState()), mapFindBox(),
    button(G3.on ? t('d2') : t('d3'), () => set3D(!G3.on), 'small' + (G3.on ? '' : ' go'), {title: t('d3_help')}),
    button([icon('players'), h('span', {}, t('kind_player') + (placedPlayers().length ? ` (${placedPlayers().length})` : ''))], playersMenu, 'small with-icon', {'aria-haspopup': 'true', 'data-focus': 'map-players'}),
    button([icon('layers'), h('span', {}, t('map_layers'))], (e) => mapLayers(e), 'small with-icon', {'aria-haspopup': 'true'}),
    button([icon('admins'), h('span', {}, t('pn_title'))], togglePanel, 'small with-icon ' + (S.over ? '' : 'go'), {title: 'Alt+Q', 'aria-pressed': String(!!S.over)}), S.game.script ? button(t('live_message'), act(liveMessage), 'small') : '', button(t('map_refresh'), act(refreshMap), 'small', {disabled: !S.game.running}), button(t('fullscreen'), toggleFull, 'small'));
  if (S.over) sizePanel();
}
/** The map stays in its place, so it keeps its position while other pages are open. */
function drawLive() {
  const box = $('live');
  if (!$('stage')) { box.replaceChildren(h('div', {class: 'bar', id: 'live-bar'}), h('div', {class: 'stage', id: 'stage'})); mountMap($('stage')); }
  drawLiveBar(); wakeMap();
}

/* ---- settings ---- */
async function loadSettings() {
  if (!S.meta) S.meta = await (await fetch('settings.json')).json();
  S.settings = await api('settings');
}
const settingTitle = (e) => e[LANG] || e.en || e.name.replace(/^FG\./, '');
const helpOf = (e) => (LANG === 'cs' ? e.helpCs : e.helpEn);
function showValue(e, v) {
  if (v === undefined || v === '') return '–';
  if (e.type === 'bool') return t(/^(true|1)$/i.test(v) ? 'on' : 'off');
  const o = e.options && e.options.find((x) => x[0] === v || +x[0] === +v);
  if (o) return o[LANG === 'cs' ? 2 : 1];
  return ['int', 'float'].includes(e.type) && v.trim() !== '' && !isNaN(v) ? num(+v) : v;
}
function control(e, value) {
  const off = e.kind !== 'ini' && !S.game.connected || e.kind === 'advanced' && !S.game.running, label = settingTitle(e);
  const put = async (v, el) => {
    if (e.kind === 'advanced' && !S.settings.creative && !await ask({title: t('creative_ask'), help: t('creative_help'), ok: t('creative_ok'), bad: true})) { drawView(); return; }
    if (el) el.disabled = true;
    try { await api('settings', {name: e.name, value: String(v)}); toast(t(e.kind === 'ini' ? 'saved_later' : 'saved_setting')); } catch (x) { report(x); }
    await loadSettings().catch(report); drawView();
  };
  if (e.type === 'bool') return h('span', {class: 'switch'}, h('input', {type: 'checkbox', checked: /^(true|1)$/i.test(value || e.def || ''), disabled: off, 'aria-label': label, onchange: (x) => put(x.target.checked ? 'True' : 'False', x.target)}), h('span'));
  if (e.options) {
    const items = e.options.map((o) => [o[0], o[LANG === 'cs' ? 2 : 1]]), now = (items.find((i) => i[0] === value || value !== '' && +i[0] === +value) || [value || ''])[0];
    if (!items.some((i) => i[0] === now)) items.unshift([now, now || '–']);
    const s = h('select', {disabled: off, 'aria-label': label, onchange: (x) => put(x.target.value, x.target)}, items.map(([v, l]) => h('option', {value: v}, l)));
    s.value = now; return s;
  }
  const b = h('button', {class: 'btn go small', hidden: true}, t('save')), number = ['int', 'float'].includes(e.type), shown = number && value && !isNaN(value) ? String(+value) : value || '';
  const i = h('input', {type: number ? 'number' : 'text', value: shown, step: e.type === 'float' ? 'any' : null, min: number ? String(e.min) : null, max: number ? String(e.max) : null, placeholder: e.def || '', disabled: off, 'aria-label': label, maxlength: '200', oninput: () => { b.hidden = i.value === shown; }});
  return h('form', {class: 'row', onsubmit: (x) => { x.preventDefault(); put(i.value, b); }}, b, i);
}
function option(e) {
  const v = S.settings.values[e.name], later = S.settings.waiting[e.name], info = [];
  if (['int', 'float'].includes(e.type) && !e.options) info.push(t('range', num(e.min), num(e.max)));
  if (e.def) info.push(t('default_value', showValue(e, e.def)));
  return h('div', {class: 'opt'}, h('div', {class: 'what'}, h('div', {}, settingTitle(e), ' ', S.settings.managed.includes(e.name) ? h('button', {class: 'tag', type: 'button', title: t('stored_help'), style: {background: 'none', cursor: 'pointer'}, onclick: act(async () => { await api('settings', {name: e.name, action: 'release'}); await loadSettings(); drawView(); }, 'released')}, t('stored')) : null,
    later === undefined ? null : h('span', {class: 'tag warn'}, t('waits_restart', later === '' ? t('default_word') : showValue(e, later)))),
    helpOf(e) ? h('div', {class: 'help'}, helpOf(e)) : null, h('div', {class: 'help'}, h('code', {}, e.name), info.length ? ' ' + info.join('; ') : '')),
  h('div', {class: 'ctl'}, control(e, later === undefined ? v : later)));
}
/** One broken entry must never take the whole page down. */
const safeOption = (e) => { try { return option(e); } catch (x) { console.error(e.name, x); return h('div', {class: 'opt'}, h('div', {class: 'what'}, settingTitle(e), h('div', {class: 'help'}, h('code', {}, e.name)))); } };
PAGES.settings = () => {
  const head = header(t('settings'));
  if (!S.settings || !S.meta) return [head, offlineNote(), h('div', {class: 'empty'}, t('working'))];
  const known = new Set(S.meta.settings.map((e) => e.name));
  // Options that a mod or a newer game has added are shown as they are.
  const extra = Object.entries(S.settings.values).filter(([n]) => !known.has(n)).map(([n, v]) => ({name: n, kind: /^FG\.(GameRules|PlayerRules)\./.test(n) ? 'advanced' : 'server', type: /^(true|false)$/i.test(v) ? 'bool' : 'text', en: n.replace(/^FG\./, ''), group: 'other'}));
  const all = S.meta.settings.concat(extra), q = plainText(S.find.trim()), groups = Object.keys(S.meta.groups).filter((g) => all.some((e) => e.group === g));
  if (!groups.includes(S.cat)) S.cat = groups[0];
  const gname = (g) => S.meta.groups[g][LANG === 'cs' ? 1 : 0], list = all.filter((e) => (q ? plainText([e.name, e.en, e.cs, e.helpEn, e.helpCs].join(' ')).includes(q) : e.group === S.cat));
  const search = h('input', {type: 'search', id: 'find', placeholder: t('search'), 'aria-label': t('search'), value: S.find, oninput: (e) => { S.find = e.target.value; const p = e.target.selectionStart; drawView(); $('find').focus(); $('find').setSelectionRange(p, p); }});
  const waits = Object.keys(S.settings.waiting).length, advanced = list.some((e) => e.kind === 'advanced');
  return [head, offlineNote(), waits ? h('div', {class: 'note row', style: {marginBottom: '18px'}}, h('span', {class: 'grow'}, t('waits_n', waits)), button(t('restart'), act(async () => { await service('restart'); await loadSettings(); drawView(); }), 'go', {disabled: S.busy, 'data-focus': 'set-restart'})) : null, h('div', {class: 'set'},
    h('div', {class: 'stack side', style: {gap: '12px'}}, search, h('div', {class: 'cats'}, groups.map((g) => h('button', {type: 'button', 'aria-pressed': String(!q && g === S.cat), onclick: () => { S.cat = g; S.find = ''; drawView(); scroller().scrollTop = 0; }}, gname(g))))),
    h('div', {class: 'stack'}, advanced ? h('div', {class: 'note'}, t(S.settings.creative ? 'creative_on' : 'creative_note')) : null, list.length ? h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, q ? t('all_found') : gname(S.cat))), list.map((e) => safeOption(e))) : h('div', {class: 'empty'}, t('none_found'))))];
};

/* ---- saves ---- */
const START_PLACES = [['', 'start_default'], ['Grass Fields', 'start_grass'], ['Rocky Desert', 'start_rocky'], ['Northern Forest', 'start_forest'], ['Dune Desert', 'start_dune']];
/** A new game with everything that can be chosen for it. value is kept by the caller, so that it can be used again. */
function newGameFields(value) {
  const rules = (S.meta ? S.meta.settings : []).filter((e) => e.kind === 'advanced'), box = h('div', {class: 'stack', style: {gap: '10px', marginTop: '10px'}});
  const draw = () => box.replaceChildren(...rules.map((e) => {
    const now = value.settings[e.name] === undefined ? '' : value.settings[e.name], set = (v) => { if (v === '') delete value.settings[e.name]; else value.settings[e.name] = v; };
    const items = e.type === 'bool' ? [['True', t('on')], ['False', t('off')]] : e.options ? e.options.map((o) => [o[0], o[LANG === 'cs' ? 2 : 1]]) : null;
    return h('label', {class: 'field'}, settingTitle(e), items ? h('select', {onchange: (x) => set(x.target.value)}, h('option', {value: ''}, t('rule_normal')), items.map(([v, l]) => h('option', {value: v, selected: v === now}, l))) : h('input', {type: 'number', step: 'any', min: String(e.min), max: String(e.max), value: now, placeholder: e.def || '', oninput: (x) => set(x.target.value)}));
  }));
  draw();
  return [h('label', {class: 'field'}, t('session_name'), h('input', {name: 'session', required: true, maxlength: '60', value: value.session, oninput: (e) => { value.session = e.target.value; }})),
    h('label', {class: 'field'}, t('start_place'), h('select', {onchange: (e) => { value.start = e.target.value; }}, START_PLACES.map(([v, l]) => h('option', {value: v, selected: v === value.start}, t(l))))),
    h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: value.skip, onchange: (e) => { value.skip = e.target.checked; }}), t('skip_intro')),
    h('details', {}, h('summary', {}, t('new_rules')), h('p', {class: 'soft hint', style: {margin: '8px 0'}}, t('new_rules_help')), box)];
}
async function newGame() {
  if (!S.meta) S.meta = await (await fetch('settings.json')).json();
  const g = {session: '', start: '', skip: false, settings: {}};
  if (!await ask({title: t('new_game'), help: t(S.game.running ? 'new_game_help' : 'new_game_first'), ok: t('create'), bad: S.game.running, wide: true, fields: newGameFields(g)})) return;
  toast(t('working')); await api('saves', {action: 'new', game: g}); toast(t('game_created')); await loadView();
}
PAGES.saves = () => {
  const reload = () => loadView(), d = S.saves, up = S.game.connected && !S.game.loading;
  const file = h('input', {type: 'file', accept: '.sav', class: 'sr', tabindex: '-1', onchange: async () => {
    const f = file.files[0]; if (!f) return;
    try { toast(t('working')); await api('saves/file?name=' + encodeURIComponent(f.name), undefined, {method: 'PUT', body: f}); toast(t('uploaded')); await reload(); } catch (e) { report(e); }
    file.value = '';
  }});
  const name = draft('save', {placeholder: t('save_as'), 'aria-label': t('save_as'), maxlength: '90', required: true});
  const load = async (s) => { if (await ask({title: t('load_ask', s.name), help: t('load_help'), ok: t('load')})) { toast(t('working')); await api('saves', {action: 'load', name: s.name}); toast(t('loading_game')); await reload(); } };
  const drop = async (s) => { if (await ask({title: t('delete_ask', s.name), help: t('delete_help'), ok: t('delete'), bad: true})) { await api('saves', {action: 'delete', name: s.name}); toast(t('deleted')); await reload(); } };
  const url = (s) => `api/saves/file?name=${encodeURIComponent(s.name)}`, fetchSave = (s) => h('a', {href: url(s), download: s.name}).click();
  const items = (s) => [s.name, up && !s.broken ? [t('load'), () => load(s)] : false, [t('download'), () => fetchSave(s)], null, [t('delete'), () => drop(s), 'bad']];
  const row = (s) => h('tr', {oncontextmenu: contextMenu(() => items(s))}, h('td', {}, s.name.replace(/\.sav$/i, ''), ' ', s.auto ? h('span', {class: 'tag'}, t('autosave')) : null, s.broken ? h('span', {class: 'tag bad'}, t('save_broken')) : null, s.modded ? h('span', {class: 'tag'}, t('mods')) : null, s.creative ? h('span', {class: 'tag'}, t('creative_tag')) : null), h('td', {class: 'nowrap'}, when(s.time)), h('td', {class: 'num'}, s.seconds === undefined ? '–' : played(s.seconds)), h('td', {class: 'num'}, bytes(s.size)), h('td', {}, h('div', {class: 'row nowrap', style: {justifyContent: 'flex-end'}},
    up && !s.broken ? button(t('load'), act(() => load(s)), 'small') : null, more(() => items(s), 'sv-' + s.name))));
  const sessions = [...new Set((d ? d.saves : []).map((s) => s.session || ''))];
  const part = (n) => {
    const list = d.saves.filter((s) => (s.session || '') === n), all = S.shown['sv-' + n], auto = n && d.autoLoad === n, now = S.game.running && S.game.session === n;
    return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, n || t('session_unknown'), ' ', now ? h('span', {class: 'tag good'}, t('running')) : null, ' ', auto ? h('span', {class: 'tag'}, t('autoload_tag')) : null), h('span', {class: 'soft'}, num(list.length)),
      n && up ? more(() => [n, auto ? false : [t('autoload_set'), async () => { await api('saves', {action: 'autoload', session: n}); toast(t('saved')); await reload(); }], [t('delete_session'), async () => { if (await ask({title: t('delete_session_ask', n), help: t('delete_session_help', num(list.length)), ok: t('delete'), bad: true})) { await api('saves', {action: 'delete_session', session: n}); toast(t('deleted')); await reload(); } }, 'bad', now]], 'se-' + n) : null),
    h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, t('file')), h('th', {}, t('time')), h('th', {class: 'num'}, t('played')), h('th', {class: 'num'}, t('size')), h('th', {}, h('span', {class: 'sr'}, t('action'))))), h('tbody', {}, (all ? list : list.slice(0, 12)).map(row)))),
    list.length > 12 && !all ? h('div', {class: 'empty'}, button(t('show_all', num(list.length)), () => { S.shown['sv-' + n] = 1; drawView(); }, 'small')) : null);
  };
  return [header(t('saves'), button(t('upload'), () => file.click()), file, up ? button(t('new_game'), act(newGame), S.game.running ? 'bad' : 'go', {'data-focus': 'newgame'}) : null), offlineNote(), h('div', {class: 'stack'},
    up && S.game.running ? h('form', {class: 'row', onsubmit: act(async () => { await api('saves', {action: 'save', name: name.value.trim()}); toast(t('game_saved')); S.drafts.save = ''; name.value = ''; await reload(); })}, name, h('button', {class: 'btn go'}, t('save_game'))) : null,
    !d ? h('div', {class: 'empty'}, t('working')) : d.saves.length ? sessions.map(part) : h('section', {class: 'sheet'}, h('div', {class: 'empty'}, t('no_saves'))))];
};

/* ---- console ---- */
PAGES.console = () => {
  let pos = S.consoleHistory.length;
  const input = draft('console', {placeholder: t('command'), 'aria-label': t('command'), autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', maxlength: '450', onkeydown: (e) => {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
    e.preventDefault(); pos = Math.max(0, Math.min(S.consoleHistory.length, pos + (e.key === 'ArrowUp' ? -1 : 1))); input.value = S.drafts.console = S.consoleHistory[pos] || '';
  }});
  const box = h('div', {class: 'lines log', id: 'console-lines', tabindex: '0'}, S.console.length ? null : h('div', {class: 'soft'}, t('console_help')), S.console.map(([x, c]) => h('div', {class: c}, x)));
  setTimeout(() => { box.scrollTop = box.scrollHeight; });
  return [header(t('console')), offlineNote(), h('section', {class: 'sheet chat'}, box, h('form', {class: 'send', onsubmit: async (e) => {
    e.preventDefault(); const c = input.value.trim(); if (!c) return;
    S.consoleHistory.push(c); pos = S.consoleHistory.length; input.value = S.drafts.console = ''; pushConsole('> ' + c, 'in');
    try { const r = await api('console', {command: c}); if (!r.lines || !r.lines.length) pushConsole(t('no_output'), 'soft'); else r.lines.forEach((l) => pushConsole(l)); } catch (x) { report(x); }
  }}, input, h('button', {class: 'btn go'}, t('run'))))];
};

/* ---- records ---- */
async function loadRecords() { if (S.recordTab === 'actions') S.audit = await api('audit'); else S.log = (await api('log')).text; }
PAGES.records = () => {
  const tab = (v) => { S.recordTab = v; drawView(); loadView().catch(report); };
  let body;
  if (S.recordTab === 'actions') body = S.audit && S.audit.length ? h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, ['time', 'who', 'action', 'detail'].map((k) => h('th', {}, t(k))))), h('tbody', {}, S.audit.map((a) => h('tr', {}, h('td', {class: 'nowrap'}, when(a.time)), h('td', {}, a.admin), h('td', {class: 'nowrap'}, TEXT['a_' + a.action] ? t('a_' + a.action) : a.action), h('td', {style: {overflowWrap: 'anywhere'}}, a.detail)))))) : h('div', {class: 'empty'}, t(S.audit ? 'nothing_yet' : 'working'));
  else { body = h('div', {class: 'lines log', style: {height: 'calc(100dvh - 170px)'}, tabindex: '0'}, S.log === null ? t('working') : S.log || t('nothing_yet')); setTimeout(() => { body.scrollTop = body.scrollHeight; }); }
  return [header(t('records'), segment(S.recordTab, [['actions', t('actions')], ['log', t('server_log')]], tab), button(t('refresh'), act(loadView))), h('section', {class: 'sheet'}, body)];
};

/* ---- administrators ---- */
PAGES.admins = () => {
  const pw = (name, label, ac) => passwordField(name, label, {autocomplete: ac, required: true, minlength: ac === 'new-password' ? '10' : null, placeholder: ac === 'new-password' ? t('password_rule') : null});
  const mine = h('form', {class: 'pad stack', style: {gap: '14px', padding: '14px 16px'}, onsubmit: async (e) => { e.preventDefault(); try { const d = Object.fromEntries(new FormData(mine)), wrong = samePasswords(d); if (wrong) throw new ApiError(wrong); await api('profile', d); mine.reset(); toast(t('password_changed')); } catch (x) { report(x); } }}, h('input', {type: 'text', class: 'sr', autocomplete: 'username', value: S.me.name, tabindex: '-1', 'aria-hidden': 'true', readOnly: true}), pw('old', 'old_password', 'current-password'), pw('new', 'new_password', 'new-password'), pw('repeat', 'repeat_password', 'new-password'), h('div', {}, h('button', {class: 'btn go'}, t('change_password'))));
  return [header(t('admins'), button(t('add_admin'), act(async () => {
    const r = await ask({title: t('add_admin'), ok: t('add_admin'), check: samePasswords, fields: [h('label', {class: 'field'}, t('user_name'), h('input', {name: 'name', required: true, pattern: '[A-Za-z0-9._\\-]{2,32}', autocomplete: 'off', autocapitalize: 'none'})), pw('password', 'password', 'new-password'), pw('repeat', 'repeat_password', 'new-password')]});
    if (r) { await api('admins', {action: 'create', ...r}); toast(t('admin_created')); await loadView(); }
  }), 'go')), h('div', {class: 'split'}, h('section', {class: 'sheet'}, h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, t('name')), h('th', {}, t('added')), h('th', {}, t('last_login')), h('th', {}, h('span', {class: 'sr'}, t('action'))))), h('tbody', {}, (S.admins || []).map((a) => h('tr', {}, h('td', {}, h('b', {}, a.name)), h('td', {class: 'nowrap'}, when(a.created)), h('td', {class: 'nowrap'}, a.lastLogin ? when(a.lastLogin) : t('never')), h('td', {class: 'num'}, a.name === S.me.name ? null : button(t('remove'), act(async () => { if (await ask({title: t('admin_delete_ask', a.name), help: t('admin_delete_help'), ok: t('remove'), bad: true})) { await api('admins', {action: 'delete', id: a.id}); toast(t('admin_deleted')); await loadView(); } }), 'small bad')))))))),
    h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('my_password'))), mine))];
};
