'use strict';
/* Powers of players and roles, and everything that the game lets change while it runs. */
Object.assign(S, {cheat: null, editTab: 'players'});
const POWERS = ['god', 'free', 'fly', 'calm'];
const RULES = ['nopower', 'nofuel', 'nocost', 'nounlock', 'fastcraft', 'fastbuild', 'fight', 'nospiders'];
const ONCE = ['map', 'blueprints', 'customizer', 'efficiency', 'overclock', 'boost', 'daisy'], EVERYTHING = ['milestones', 'research', 'shop'];
const cheatDo = (body) => api('cheats', body);
const lastPart = (path) => path.slice(path.lastIndexOf('.') + 1);
async function loadCheats() { S.cheat = await api('cheats'); }

/* ---- powers ---- */
const powerChecks = (on) => h('div', {class: 'choices'}, POWERS.map((k) => h('label', {class: 'choice'}, h('input', {type: 'checkbox', name: 'pw_' + k, checked: on.includes(k)}), h('span', {}, h('b', {}, t('pw_' + k)), h('span', {class: 'soft hint block'}, t('pw_' + k + '_help'))))));
const powerChips = (list) => list.map((k) => h('span', {class: 'tag power'}, t('pw_' + k)));
/** What a player has: what is set for them, otherwise what the role gives. */
function powersOf(p, d = S.people) {
  const role = p.role && d.kinds.find((k) => k.id === p.role), own = d.powers[p.key] || {};
  return POWERS.filter((k) => (k in own ? own[k] : role && role.powers.includes(k)));
}
async function editPowers(p, done, d = S.people) {
  const role = p.role && d.kinds.find((k) => k.id === p.role), own = d.powers[p.key] || {}, name = personName(p);
  const r = await ask({title: t('pw_title', name), help: t('pw_help'), ok: t('save'), fields: h('div', {class: 'stack', style: {gap: '10px'}}, POWERS.map((k) => {
    const given = !!role && role.powers.includes(k), pick = h('select', {name: k, id: 'pw-' + k}, h('option', {value: ''}, t('pw_role', t(given ? 'on' : 'off'))), h('option', {value: '1'}, t('pw_on')), h('option', {value: '0'}, t('pw_off')));
    pick.value = k in own ? (own[k] ? '1' : '0') : '';
    return h('div', {class: 'power-row'}, h('label', {class: 'grow', for: 'pw-' + k}, h('b', {}, t('pw_' + k)), h('span', {class: 'soft hint block'}, t('pw_' + k + '_help'))), pick);
  }))});
  if (!r) return;
  await api('players/powers', {key: p.key, powers: Object.fromEntries(POWERS.filter((k) => r[k]).map((k) => [k, r[k] === '1']))});
  toast(t('pw_saved')); await done();
}
/** The same from the editor, where only the player in the game is known. */
async function editPowersOf(p) {
  const same = S.clients.filter((c, i) => c.name === p.name && c.key && S.clients.findIndex((x) => x.key === c.key) === i);
  if (same.length !== 1) throw new ApiError(t('e_edit_player'));
  const d = await api('players'), one = d.players.find((x) => x.key === same[0].key);
  if (!one) throw new ApiError(t('e_edit_player'));
  await editPowers(one, async () => { setTimeout(() => { if (S.view === 'editor') loadEditor().then(refreshView).catch(() => {}); }, 1500); }, d);
}

/* ---- roles ---- */
async function editRole(k) {
  const own = !k || k.id.startsWith('own-'), who = (v) => h('option', {value: v, selected: (k ? k.staff : '') === v}, t('role_staff_' + (v || 'none')));
  const r = await ask({title: k ? t('role_edit', roleName(k.id)) : t('role_new'), help: own ? t('role_new_help') : t('role_' + k.id + '_help'), ok: t('save'), wide: true, fields: h('div', {class: 'stack', style: {gap: '14px'}},
    own ? [h('label', {class: 'field'}, t('role_name'), h('input', {name: 'name', maxlength: '40', required: true, autocomplete: 'off', value: k ? k.name : ''})),
      h('label', {class: 'field'}, t('pl_tag'), h('input', {name: 'tag', maxlength: '12', autocomplete: 'off', placeholder: '[VIP+]', value: k ? S.people.tags[k.id] || '' : ''})),
      h('label', {class: 'field'}, t('role_staff'), h('select', {name: 'staff'}, ['', 'moderator', 'admin'].map(who))),
      h('label', {class: 'choice'}, h('input', {type: 'checkbox', name: 'exempt', checked: k ? k.exempt : true}), h('span', {}, h('b', {}, t('role_exempt')), h('span', {class: 'soft hint block'}, t('role_exempt_help'))))] : null,
    h('div', {}, h('h3', {}, t('pw_powers')), h('p', {class: 'soft hint'}, t('pw_powers_help')), powerChecks(k ? k.powers : [])))});
  if (!r) return;
  await api('players/kind', {action: 'save', tag: r.tag || '', role: {id: k ? k.id : '', name: r.name || '', staff: r.staff || '', exempt: !!r.exempt, powers: POWERS.filter((x) => r['pw_' + x])}});
  toast(t('saved')); await loadPlayers(); drawView();
}
async function deleteRole(k) {
  const n = S.people.players.filter((p) => p.role === k.id).length;
  if (!await ask({title: t('role_delete', k.name), help: t('role_delete_help', num(n)), ok: t('delete'), bad: true})) return;
  await api('players/kind', {action: 'delete', role: {id: k.id}}); toast(t('deleted')); await loadPlayers(); drawView();
}

/* ---- one player ---- */
async function playerDeed(p, what, value) {
  await cheatDo({action: 'life', player: p.id, name: p.name, what, value}); toast(t('done_word')); if (S.view === 'editor') { await loadEditor(); drawView(); }
}
const sure = (title, help) => ask({title, help, ok: t('do_it'), bad: true});
function deedItems(p) {
  const foot = !!p.most;
  return [p.name, [t('pw_powers'), () => editPowersOf(p)], [t('lf_revive'), () => playerDeed(p, 'revive'), '', !foot],
    [t('lf_most'), async () => { const r = await ask({title: t('lf_most'), help: t('lf_most_help'), ok: t('save'), fields: h('label', {class: 'field'}, t('health'), h('input', {type: 'number', name: 'n', min: '1', max: '100000', value: String(Math.round(p.most)), required: true}))}); if (r) await playerDeed(p, 'most', +r.n); }, '', !foot],
    [t('lf_trip'), () => playerDeed(p, 'trip'), '', !foot], null, [t('sp_title'), () => spawnNear(p), '', !foot], [t('hunt_near'), () => hunt(p), '', !foot], null,
    [t('lf_empty'), async () => { if (await sure(t('lf_empty_ask', p.name), t('lf_empty_help'))) await playerDeed(p, 'empty'); }, 'bad', !foot],
    [t('lf_kill'), async () => { if (await sure(t('lf_kill_ask', p.name), t('lf_kill_help'))) await playerDeed(p, 'kill'); }, 'bad', !foot]];
}
async function spawnNear(p) {
  if (!S.cheat) await loadCheats();
  if (S.cheat.old) throw new ApiError(t('ed_newer'));
  const all = S.cheat.spawn, group = (name, pat) => h('optgroup', {label: t(name)}, all.filter((x) => pat.test(x)).map((x) => h('option', {value: x}, niceName(lastPart(x)))));
  const r = await ask({title: t('sp_title_of', p.name), help: t('sp_help'), ok: t('sp_go'), fields: [h('label', {class: 'field'}, t('kind'), h('select', {name: 'cls'}, group('sp_tame', /\/Wildlife\//), group('sp_wild', /\/Enemy\//), group('sp_vehicle', /\/Vehicle\//))), h('label', {class: 'field'}, t('count'), h('input', {type: 'number', name: 'n', min: '1', max: '50', value: '1', required: true}))]});
  if (!r) return;
  toast(t('working')); const out = await cheatDo({action: 'spawn', player: p.id, name: p.name, class: r.cls, count: +r.n}); toast(t('sp_done', num(out.added)));
}
async function hunt(p) {
  const r = await ask({title: t(p ? 'hunt_near' : 'hunt_all'), help: t(p ? 'hunt_near_help' : 'hunt_all_help'), ok: t('hunt_go'), bad: true, fields: p ? h('label', {class: 'field'}, t('hunt_radius'), h('input', {type: 'number', name: 'n', min: '1', max: '10000', value: '100', required: true})) : null});
  if (!r) return;
  const out = await cheatDo({action: 'hunt', player: p ? p.id : '', name: p ? p.name : '', value: p ? +r.n : 0}); toast(t('hunt_done', num(out.taken)));
}

/* ---- machines and places on the map ---- */
async function openMachine(o) {
  const name = thingName(o), building = String(o.i), m = await cheatDo({action: 'machine', building});
  const label = (x) => (LANG === 'cs' && CLASS_NAMES[x.recipe.replace(/^Recipe_/, 'Desc_').replace(/_C$/, '')] ? niceName(x.recipe.replace(/^Recipe_/, 'Desc_')) : x.name || niceName(x.recipe));
  const r = await ask({title: name, help: t('mc_help'), ok: t('save'), fields: h('div', {class: 'stack', style: {gap: '12px'}},
    m.recipes.length ? h('label', {class: 'field'}, t('mc_recipe'), h('select', {name: 'recipe'}, m.recipe ? null : h('option', {value: ''}, t('mc_none')), m.recipes.map((x) => ({...x, label: label(x)})).sort((a, b) => a.label.localeCompare(b.label, locale())).map((x) => h('option', {value: x.recipe, selected: x.recipe === m.recipe}, x.label)))) : null,
    h('label', {class: 'field'}, t('mc_speed', num(Math.round(m.most * 100))), h('input', {type: 'number', name: 'speed', min: '1', max: String(Math.max(100, Math.round(m.most * 100))), step: 'any', value: String(Math.round(m.speed * 1e4) / 100), required: true})),
    h('label', {class: 'row'}, h('input', {type: 'checkbox', name: 'paused', checked: m.paused}), t('mc_paused')))});
  if (!r) return;
  const speed = +r.speed / 100;
  await cheatDo({action: 'machine', building, set: true, recipe: r.recipe && r.recipe !== m.recipe ? r.recipe : '', speed: Math.abs(speed - m.speed) > 1e-4 ? speed : 0, paused: !!r.paused === m.paused ? null : !!r.paused});
  toast(t('saved'));
}
async function whatIsHere(x, y) {
  const r = await cheatDo({action: 'place', x: Math.round(x * 100), y: Math.round(y * 100)}), text = [`${Math.round(x)} ${Math.round(y)} m`, ...r.lines].join('\n');
  sheet((close) => [t('here_title'), h('div', {class: 'stack', style: {gap: '12px'}}, h('p', {class: 'soft'}, t('here_help')), h('pre', {class: 'here'}, text)), [button(t('close'), close), button(t('copy'), () => copyText(text), 'go')]]);
}

/* ---- the whole game ---- */
const ruleDo = (what, body, saved) => act(async () => { await cheatDo({action: 'rule', what, ...body}); toast(t(saved || 'saved')); await loadCheats(); drawView(); });
const newerNote = () => h('div', {class: 'note row'}, h('span', {class: 'grow'}, t('ed_newer')), button(t('ed_go'), () => go('updates'), 'go', {'data-focus': 'newer-go'}));
const cheatText = (k) => h('span', {class: 'grow'}, h('b', {}, t('ru_' + k)), h('span', {class: 'soft hint block'}, t('ru_' + k + '_help')));
function numberRule(k, now, least, most, step) {
  const key = 'ru_' + k;
  return h('form', {class: 'cheat-row', onsubmit: (e) => { const v = +S.drafts[key]; S.drafts[key] = ''; ruleDo(k, {value: v})(e); }}, cheatText(k), now === undefined ? null : h('span', {class: 'soft nowrap'}, t('now_is', num(now))),
    draft(key, {type: 'number', min: String(least), max: String(most), step: String(step || 1), required: true, 'aria-label': t('ru_' + k), 'data-focus': key, style: {width: '100px'}}), h('button', {class: 'btn small'}, t(['slots', 'armslots', 'depotlimit', 'depotslots'].includes(k) ? 'ed_add' : 'ed_set')));
}
const box2 = (title, ...kids) => h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t(title))), ...kids);
function gamePanel(coupons, time) {
  const c = S.cheat; if (!c) return h('div', {class: 'empty'}, t('loading'));
  if (c.old) return h('div', {class: 'stack'}, newerNote(), box2('ed_world', h('div', {class: 'pad stack', style: {gap: '12px'}}, coupons, time)));
  return h('div', {class: 'stack'},
    box2('ru_title', RULES.filter((k) => k in c.on).map((k) => h('label', {class: 'cheat-row'}, cheatText(k), h('input', {type: 'checkbox', class: 'switch', role: 'switch', checked: c.on[k], 'data-focus': 'r-' + k, onchange: (e) => ruleDo(k, {on: e.target.checked})()})))),
    box2('ru_numbers', h('div', {class: 'cheat-row plain'}, coupons), h('div', {class: 'cheat-row plain'}, time), numberRule('speed', c.speed, 0.1, 10, 0.1), numberRule('dayspeed', undefined, 0, 1000, 0.1), numberRule('phase', c.phase, 0, 20),
      numberRule('slots', c.slots, 1, 200), numberRule('armslots', c.armslots, 1, 10), numberRule('depotlimit', undefined, 1, 100), numberRule('depotslots', undefined, 1, 100)));
}
function cheatPanel() {
  const c = S.cheat; if (!c) return h('div', {class: 'empty'}, t('loading'));
  if (c.old) return newerNote();
  const run = (x, value) => act(async () => {
    if (x.save && !await ask({title: t('ch_' + x.name) + '?', help: t('ch_save_help'), ok: t('do_it'), bad: true})) return;
    toast(t('working')); await cheatDo({action: 'cheat', what: x.name, value: value ? value() : undefined}); toast(t('ch_sent'));
  });
  const control = (x) => {
    const v = x.value, focus = {'data-focus': 'c-' + x.name};
    if (!v) return button(t('do_it'), run(x), 'small', focus);
    if (v.kind === 'bool') return h('div', {class: 'row nowrap'}, button(t('pw_on'), run(x, () => true), 'small', focus), button(t('pw_off'), run(x, () => false), 'small'));
    const key = 'ch_' + x.name, part = v.name === 'pct', label = {'aria-label': t('ch_' + x.name)};
    if (v.kind === 'class') { const s = h('select', {...label, onchange: () => { S.drafts[key] = s.value; }}, v.choice.map((o) => h('option', {value: o}, niceName(lastPart(o))))); if (S.drafts[key]) s.value = S.drafts[key]; return h('div', {class: 'row nowrap'}, s, button(t('do_it'), run(x, () => s.value), 'small', focus)); }
    const field = draft(key, {type: 'number', min: String(v.least), max: String(part ? 100 : v.most), step: v.most <= 20 && !part || x.name.endsWith('Death') || x.name.endsWith('Deg') ? '1' : 'any', required: true, placeholder: part ? '%' : '', style: {width: '100px'}, ...label});
    return h('form', {class: 'row nowrap', onsubmit: run(x, () => +field.value / (part ? 100 : 1))}, field, h('button', {class: 'btn small', ...focus}, t('do_it')));
  };
  const group = (g) => { const l = c.cheats.filter((x) => x.group === g); return l.length ? box2('ch_group_' + g, l.map((x) => h('div', {class: 'cheat-row'}, h('b', {class: 'grow'}, t('ch_' + x.name)), control(x)))) : null; };
  return h('div', {class: 'stack'}, h('div', {class: 'note'}, t('ch_about')), !c.cheats.length ? h('div', {class: 'note'}, t('ch_missing')) : !S.edit.players.length ? h('div', {class: 'note'}, t('ch_nobody')) : null, box2('hunt_all', h('div', {class: 'cheat-row'}, h('span', {class: 'grow soft'}, t('hunt_all_help')), button(t('hunt_go'), act(() => hunt()), 'small bad', {'data-focus': 'hunt'}))), ['world', 'traffic', 'progress'].map(group));
}
const onceRow = (k) => h('div', {class: 'cheat-row'}, cheatText(k), S.cheat.on && S.cheat.on[k] ? h('span', {class: 'tag good'}, t('ed_unlocked')) : button(t('ed_unlock'), act(async () => { if (await ask({title: t('ed_unlock_ask', t('ru_' + k)), help: t('ed_unlock_help'), ok: t('ed_unlock')})) { toast(t('working')); S.edit = null; await ruleDo(k, {on: true}, 'done_word')(); await loadEditor(); drawView(); } }), 'small', {'data-focus': 'o-' + k}));
const oncePanel = () => (!S.cheat || S.cheat.old ? null : [box2('ru_features', ONCE.map(onceRow)), box2('ru_all', EVERYTHING.map(onceRow))]);
