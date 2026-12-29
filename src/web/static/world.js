'use strict';
/* Lists of what is in the world: buildings, stations, vehicles, markers and lost crates. */
const WORLD_KINDS = ['production', 'extractor', 'power', 'switch', 'storage', 'station', 'vehicle', 'hub', 'sign', 'crate', 'player', 'other'];
async function loadWorld() {
  const kind = S.worldKind;
  const d = kind === 'all' ? await allWorld() : await api('world?kind=' + kind);
  if (kind === S.worldKind) S.world = {...d, kind};
}
async function allWorld() {
  const list = await Promise.all(WORLD_KINDS.map((k) => api('world?kind=' + k)));
  return {...list[0], rows: list.flatMap((d) => d.rows)};
}
async function refreshWorld() { toast(t('map_saving')); await api('factory', {action: 'refresh'}); await loadView(); }
PAGES.world = () => {
  const w = S.world, kind = S.worldKind, pick = (k) => { S.worldKind = k; S.worldFind = ''; drawView(); loadView().catch(report); };
  const head = header(t('world'), button(t('map_refresh'), act(refreshWorld), '', {disabled: !S.game.running, 'data-focus': 'world-new'}));
  const count = (w && w.count) || {};
  const kinds = h('div', {class: 'chips', style: {marginBottom: '16px'}}, ['all', ...WORLD_KINDS].map((k) => h('button', {type: 'button', class: 'chip', 'aria-pressed': String(k === kind), 'data-focus': 'wk-' + k, onclick: () => pick(k)}, t(k === 'all' ? 'all_word' : 'kind_' + k), count[k] ? h('span', {class: 'soft'}, num(count[k])) : null)));
  if (!w || w.kind !== kind) return [head, offlineNote(), kinds, h('div', {class: 'empty'}, t('loading'))];
  if (!w.count) return [head, offlineNote(), h('section', {class: 'sheet'}, h('div', {class: 'empty'}, t(w.fail === 'old_save' ? 'world_old' : w.fail ? 'world_fail' : 'world_none', w.fail)))];
  const q = plainText(S.worldFind.trim()), rows = w.rows.map((o, i) => ({...o, i: o.i || i, nr: i})).filter((o) => !q || plainText([niceName(o.c), o.n || '', niceName(o.e || ''), o.c].join(' ')).includes(q));
  const find = h('input', {type: 'search', id: 'world-find', style: {width: '100%'}, placeholder: t('world_find'), 'aria-label': t('world_find'), value: S.worldFind, oninput: (e) => { S.worldFind = e.target.value; const p = e.target.selectionStart; drawView(); $('world-find').focus(); $('world-find').setSelectionRange(p, p); }});
  const cols = [['c', 'kind', 'node', (o) => niceName(o.c), (o) => withPic(o.c)], ['n', 'name', 'text', (o) => o.n || ''], ['e', 'makes', 'node', (o) => (o.e ? niceName(o.e) : ''), (o) => (o.e ? withPic(o.e) : '')], ['x', 'place', 'node', (o) => o.x, (o) => placeText(o)], ['z', 'height', 'num', (o) => o.z, (v) => num(Math.round(v / 100)) + ' m']];
  const used = cols.filter(([k]) => !['n', 'e'].includes(k) || rows.some((o) => o[k]));
  if (rows.some((o) => o.on !== undefined)) used.push(['on', 'state', 'node', (o) => (o.on ? 1 : 0), (o) => (o.on === undefined ? '' : lampOf(o.on, 'on', 'off'))]);
  return [head, offlineNote(), kinds, h('div', {class: 'stack', style: {gap: '12px'}}, find, h('div', {class: 'soft hint'}, t('map_time', when(w.at)), ' · ', t('parts_n', num(w.parts || 0))),
    h('section', {class: 'sheet'}, dataTable('world-' + kind, rows, used, (o) => [o.n || niceName(o.c), [t('show_on_map'), () => showOnMap(o.x, o.y, o.z)], ...mapItems(o).slice(1)], q ? 'none_found_here' : 'nothing_here')))];
};
