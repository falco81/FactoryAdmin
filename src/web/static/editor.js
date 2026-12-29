'use strict';
/* Changes in the running game through the mod FactoryAdmin Live. */
Object.assign(S, {edit: null, editFind: '', editType: '3', editAll: false});
const GAME_TYPES = ['3', '4', '6', '7', '10', 'x'];
let editTimer = null, editKnown = null;
const itemLabel = (x) => (CLASS_NAMES[x.item.replace(/_C$/, '')] ? niceName(x.item) : x.name || niceName(x.item));
const editDo = (body) => api('editor', body);
const editPlayers = async () => (await api('editor?what=players')).players || [];
/** Items of the running game, asked for once for each loaded game. */
async function editItemsList() {
  if (!editKnown || editKnown.loads !== S.game.loads) editKnown = {loads: S.game.loads, list: ((await api('editor?what=items')).items || []).map((x) => ({...x, label: itemLabel(x)})).sort((a, b) => a.label.localeCompare(b.label, locale()))};
  return editKnown.list;
}
const labelOf = (list, cls) => { const x = list.find((i) => i.item === cls); return x ? x.label : niceName(cls); };
/** The same player as the mod knows them. Names may repeat, then the nearest one is meant. */
async function editFor(c) {
  const far = (p) => Math.hypot(p.x - c.x, p.y - c.y), all = (await editPlayers()).filter((p) => p.name === c.name);
  if (!all.length || all.length > 1 && !c.placed) throw new ApiError(t('e_edit_player'));
  return all.sort((a, b) => far(a) - far(b))[0];
}

/* ---- where items can be ---- */
const ofPlayer = (p) => ({player: p.id, name: p.name});
const ofThing = (o) => (o.i ? {building: String(o.i)} : {class: o.c, x: o.x, y: o.y, z: o.z});
async function giveItems(where, name) {
  const list = await editItemsList(); let chosen = '';
  const count = h('input', {type: 'number', name: 'count', min: '1', max: '100000', value: '1', required: true, 'aria-label': t('count')}), hint = h('span', {class: 'soft hint'});
  const box = h('select', {name: 'item', size: '8', 'aria-label': t('ed_item'), onchange: () => { chosen = box.value; const x = list.find((i) => i.item === chosen); if (x) { count.value = x.stack; hint.textContent = t('ed_stack', num(x.stack)); } }});
  const fill = (q) => { box.replaceChildren(...list.filter((x) => !q || plainText(x.label + ' ' + x.name + ' ' + x.item).includes(q)).map((x) => h('option', {value: x.item, selected: x.item === chosen}, x.label))); if (box.options.length === 1) { box.selectedIndex = 0; box.dispatchEvent(new Event('change')); } };
  const find = h('input', {type: 'search', placeholder: t('ed_find_item'), 'aria-label': t('ed_find_item'), autocomplete: 'off', oninput: () => fill(plainText(find.value.trim())), onkeydown: (e) => { if (e.key === 'Enter' && !box.value) e.preventDefault(); if (e.key === 'ArrowDown') { e.preventDefault(); box.focus(); if (box.selectedIndex < 0 && box.options.length) { box.selectedIndex = 0; box.dispatchEvent(new Event('change')); } } }});
  fill('');
  const r = await ask({title: t('ed_give_to', name), ok: t('ed_give'), first: 'input[type=search]', check: (d) => (!d.item ? t('ed_pick_item') : +d.count >= 1 && +d.count <= 100000 && Number.isInteger(+d.count) ? '' : t('ed_bad_count')),
    fields: h('div', {class: 'stack', style: {gap: '10px'}}, find, box, h('label', {class: 'field'}, t('count'), h('div', {class: 'row nowrap'}, count, hint)))});
  if (!r) return false;
  const out = await editDo({action: 'give', ...where, item: r.item, count: +r.count}), label = labelOf(list, r.item);
  if (out.added < +r.count) toast(t('ed_added_part', num(out.added), num(+r.count)), true); else toast(t('ed_added', num(out.added), label));
  return true;
}
async function openInventory(where, name) {
  const list = await editItemsList(), load = () => editDo({action: 'inventory', ...where}); let inv = await load();
  sheet((close, draw) => {
    const again = act(async () => { inv = await load(); draw(); });
    const take = (s) => act(async () => {
      const label = labelOf(list, s.item), r = await ask({title: t('ed_take_ask', label), help: t('ed_take_help'), ok: t('ed_take'), bad: true, fields: h('label', {class: 'field'}, t('count'), h('input', {type: 'number', name: 'count', min: '1', max: String(s.count), value: String(s.count), required: true}))});
      if (!r) return;
      try { const out = await editDo({action: 'take', ...where, item: s.item, slot: s.slot, count: +r.count}); toast(t('ed_taken', num(out.taken), label)); } finally { inv = await load(); draw(); }
    });
    return [`${name} – ${t(where.player ? 'ed_inventory' : 'ed_contents')}`, h('div', {class: 'stack', style: {gap: '12px'}}, h('div', {class: 'soft'}, t('ed_slots', num(inv.slots.length), num(inv.size))),
      inv.slots.length ? h('div', {class: 'table'}, h('table', {}, h('tbody', {}, inv.slots.map((s) => h('tr', {}, h('td', {}, labelOf(list, s.item)), h('td', {class: 'num'}, num(s.count)), h('td', {style: {textAlign: 'right'}}, button(t('ed_take'), take(s), 'small bad', {'data-focus': 'take' + s.slot}))))))) : h('div', {class: 'empty'}, t('ed_empty'))),
      [button(t('close'), close), button(t('refresh'), again, '', {'data-focus': 'inv-again'}), button(t('ed_give'), act(async () => { if (await giveItems(where, name)) { inv = await load(); draw(); } }), 'go', {'data-focus': 'inv-give'})]];
  });
}

/* ---- players ---- */
async function healPlayer(p) { await editDo({action: 'heal', ...ofPlayer(p)}); toast(t('ed_healed', p.name)); }
/** To another player or, from the map, to a building. */
async function teleport(who, to) {
  const all = await editPlayers(), others = all.filter((p) => !who || p.id !== who.id), pickOne = (name, list) => h('select', {name}, list.map((p) => h('option', {value: p.id}, p.name)));
  if (!all.length) { toast(t('ed_nobody'), true); return; }
  if (!to && !others.length) { toast(t('ed_no_target'), true); return; }
  const r = await ask({title: who ? t('ed_teleport_to', who.name) : t('ed_teleport_here'), ok: t('ed_teleport'), help: to ? to.name : t('ed_teleport_help'), fields: to ? h('label', {class: 'field'}, t('ed_who'), pickOne('who', all)) : h('label', {class: 'field'}, t('ed_where'), pickOne('to', others))});
  if (!r) return;
  const p = who || all.find((x) => x.id === r.who), at = to || (await editPlayers()).find((x) => x.id === r.to);
  if (!at) throw new ApiError(t('e_edit_player'));
  await editDo({action: 'teleport', ...ofPlayer(p), x: at.x, y: at.y, z: at.z}); toast(t('ed_teleported', p.name));
}
/** Lines for the menu of a connected player. */
function editItems(c) {
  if (!S.game.editor) return [];
  const on = (fn) => async () => fn(await editFor(c));
  return [null, [t('ed_give'), on((p) => giveItems(ofPlayer(p), p.name))], [t('ed_inventory'), on((p) => openInventory(ofPlayer(p), p.name))], [t('ed_teleport'), on((p) => teleport(p))], [t('ed_heal'), on(healPlayer)], null];
}
/** Lines for the menu of a thing on the map. */
function editThing(o) {
  if (!S.game.editor || o.x === undefined) return [];
  const building = /^Build_/.test(o.c || ''), store = /^Build_(Storage(Container|Integrated|Player|Blueprint)|CentralStorage)/.test(o.c || ''), name = thingName(o);
  return [null, store ? [t('ed_contents'), () => openInventory(ofThing(o), name)] : false, store ? [t('ed_give'), () => giveItems(ofThing(o), name)] : false,
    [t('ed_teleport_here'), () => teleport(null, {x: o.x, y: o.y, z: o.z || 0, name})], building ? [t('ed_dismantle'), () => dismantle(o, name), 'bad'] : false];
}
async function dismantle(o, name) {
  const all = await editPlayers();
  const r = await ask({title: t('ed_dismantle_ask', name), ok: t('ed_dismantle'), bad: true, help: placeText(o), fields: h('label', {class: 'field'}, t('ed_dismantle_help'), h('select', {name: 'to'}, h('option', {value: ''}, t('ed_nobody_gets')), all.map((p) => h('option', {value: p.id}, p.name))))});
  if (!r) return;
  toast(t('working'));
  await editDo({action: 'dismantle', ...ofThing(o), player: r.to}); mapInfo(null); toast(t('ed_dismantled'));
}

/* ---- the page ---- */
async function loadEditor() {
  if (!S.game.editor) { S.edit = null; return; }
  const loads = S.game.loads, [players, d] = await Promise.all([editPlayers(), S.edit && S.edit.loads === loads ? S.edit.schematics : api('editor?what=schematics').then((r) => r.schematics || [])]);
  S.edit = {loads, players, schematics: d};
  clearTimeout(editTimer); editTimer = setTimeout(() => { if (S.view === 'editor' && !document.hidden && !document.querySelector('dialog[open]')) loadView().catch(() => {}); }, 10000);
}
function unlockPanel() {
  const typeOf = (x) => (GAME_TYPES.includes(String(x.type)) ? String(x.type) : 'x'), q = plainText(S.editFind.trim());
  const all = S.edit.schematics.filter((x) => x.type !== 1), rows = all.filter((x) => typeOf(x) === S.editType && (S.editAll || !x.have) && (!q || plainText(x.name + ' ' + x.schematic).includes(q))).sort((a, b) => a.tier - b.tier || a.name.localeCompare(b.name, locale()));
  const unlock = (x) => act(async () => {
    if (!await ask({title: t('ed_unlock_ask', x.name || niceName(x.schematic)), help: t('ed_unlock_help'), ok: t('ed_unlock')})) return;
    toast(t('working')); await editDo({action: 'unlock', schematic: x.schematic}); S.edit = null; await loadEditor(); drawView();
  });
  const find = h('input', {type: 'search', id: 'unlock-find', class: 'grow', placeholder: t('ed_find_unlock'), 'aria-label': t('ed_find_unlock'), value: S.editFind, oninput: () => { S.editFind = find.value; const p = find.selectionStart; drawView(); $('unlock-find').focus(); $('unlock-find').setSelectionRange(p, p); }});
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('ed_unlocks'))),
    h('div', {class: 'pad stack', style: {gap: '12px'}}, h('div', {class: 'chips'}, GAME_TYPES.map((k) => { const l = all.filter((x) => typeOf(x) === k); return l.length ? h('button', {type: 'button', class: 'chip', 'aria-pressed': String(k === S.editType), 'data-focus': 'ut-' + k, onclick: () => { S.editType = k; drawView(); }}, `${t('ed_type_' + k)} ${l.filter((x) => x.have).length}/${l.length}`) : null; })),
      h('div', {class: 'row'}, find, h('label', {class: 'row nowrap'}, h('input', {type: 'checkbox', checked: S.editAll, 'data-focus': 'unlock-all', onchange: (e) => { S.editAll = e.target.checked; drawView(); }}), t('ed_show_have')))),
    rows.length ? h('ul', {class: 'mod-list'}, rows.slice(0, 100).map((x) => h('li', {class: 'mod-row'}, h('div', {class: 'grow'}, h('b', {}, x.name || niceName(x.schematic)), x.tier > 0 && x.type === 3 ? h('span', {class: 'soft hint'}, t('tier_n', x.tier)) : null), x.have ? h('span', {class: 'tag good'}, t('ed_unlocked')) : button(t('ed_unlock'), unlock(x), 'small', {'data-focus': 'u-' + x.schematic})))) : h('div', {class: 'empty'}, t(q ? 'none_found_here' : 'nothing_here')),
    rows.length > 100 ? h('div', {class: 'pad soft'}, t('ed_more', num(rows.length - 100))) : null);
}
PAGES.editor = () => {
  const head = header(t('editor')), off = offlineNote();
  if (off || !S.game.editor) return [head, off || h('div', {class: 'note row'}, h('span', {class: 'grow'}, t('ed_needs')), button(t('ed_go'), () => go('updates'), 'go', {'data-focus': 'ed-go'}))];
  if (!S.edit) return [head, h('div', {class: 'empty'}, t('loading'))];
  const player = (p) => h('li', {class: 'mod-row'}, h('div', {class: 'grow'}, h('b', {}, p.name), h('span', {class: 'soft hint'}, p.most ? `${t('health')} ${num(Math.round(p.health))} / ${num(Math.round(p.most))} · ${placeText(p)}` : t('ed_away'))),
    h('div', {class: 'row'}, button(t('ed_give'), act(() => giveItems(ofPlayer(p), p.name)), 'small go', {disabled: !p.most, 'data-focus': 'eg' + p.id}), button(t('ed_inventory'), act(() => openInventory(ofPlayer(p), p.name)), 'small', {disabled: !p.most, 'data-focus': 'ei' + p.id}), button(t('ed_teleport'), act(() => teleport(p)), 'small', {disabled: !p.most, 'data-focus': 'et' + p.id}), button(t('ed_heal'), act(async () => { await healPlayer(p); await loadEditor(); drawView(); }), 'small', {disabled: !p.most, 'data-focus': 'eh' + p.id}), p.most ? button(t('show_on_map'), () => showOnMap(p.x, p.y, p.z), 'small') : null));
  const coupons = h('form', {class: 'row', onsubmit: act(async () => { const r = await editDo({action: 'coupons', count: +S.drafts.edCoupons}); S.drafts.edCoupons = ''; toast(t('ed_coupons_done', num(r.coupons))); drawView(); })}, h('label', {class: 'grow', for: 'ed-coupons'}, t('ed_coupons')), draft('edCoupons', {type: 'number', id: 'ed-coupons', min: '1', max: '100000', required: true, style: {width: '130px'}}), h('button', {class: 'btn'}, t('ed_add')));
  const time = h('form', {class: 'row', onsubmit: act(async () => { const [a, b] = S.drafts.edTime.split(':'); await editDo({action: 'time', hours: +a + b / 60}); toast(t('saved')); })}, h('label', {class: 'grow', for: 'ed-time'}, t('ed_time')), draft('edTime', {type: 'time', id: 'ed-time', required: true, style: {width: '130px'}}), h('button', {class: 'btn'}, t('ed_set')));
  return [head, h('div', {class: 'stack'}, h('p', {class: 'soft'}, t('ed_help')),
    h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('ed_players'))), S.edit.players.length ? h('ul', {class: 'mod-list'}, S.edit.players.map(player)) : h('div', {class: 'empty'}, t('ed_nobody'))),
    h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('ed_world'))), h('div', {class: 'pad stack', style: {gap: '12px'}}, coupons, time)), unlockPanel())];
};
