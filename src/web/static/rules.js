'use strict';
/* Rules of the server: words for players and rules that the server keeps by itself. */

const RULE_GROUPS = ['care', 'players', 'chat', 'votes', 'events', 'words'];
async function loadRules() {
  const [r, o] = await Promise.all([api('rules'), S.game.connected ? api('settings').catch(() => null) : null]);
  S.rules = r; S.rulesPause = o && {...o.values, ...o.waiting}['FG.DSAutoPause'];
}
/** The game itself stops when nobody plays, unless its own setting says otherwise. */
const alwaysOn = () => String(S.rulesPause).toLowerCase() === 'false';
async function switchAlways(on) {
  if (on && !await ask({title: t('gr_always_ask'), help: t('gr_always_warn'), ok: t('gr_on_ok')})) { drawView(); return; }
  try { await autoPause(!on); } finally { await loadRules(); drawView(); }
}
function alwaysRow() {
  if (!S.rulesPause) return null;
  const on = alwaysOn(), name = t('gr_always');
  return h('div', {class: 'rule flat' + (on ? ' on' : '')}, toggle(on, name, withValue(switchAlways), 'gr-always'),
    h('div', {class: 'grow rule-main'}, h('b', {}, name), h('div', {class: 'rule-text'}, t(on ? 'gr_always_on' : 'gr_always_off'))));
}
async function rulesDo(body) {
  try { await api('rules', body); } finally { await loadRules(); drawView(); }
}
const minutes = (n) => t(n < 60 ? 'gr_forget_min' : n < 1440 ? 'gr_forget_hours' : 'gr_forget_days', n < 60 ? n : n < 1440 ? n / 60 : n / 1440);
const OFFENCES = ['bad_words', 'flood', 'team_names', 'idle'], isOn = (k) => S.rules.rules.find((r) => r.key === k).on;
const leadsToBan = (r) => r.on && isOn('auto_ban') && S.rules.rules.find((x) => x.bans).counts.includes(r.key);
const withValue = (fn) => (v) => act(() => fn(v))();
const ruleLang = () => (S.rules.lang === 'both' ? LANG : S.rules.lang);
const ruleBody = (r, more) => ({action: 'rule', key: r.key, rule: {on: r.on, number: r.number || 0, words: r.words || '', text: r.text || '', options: r.options, counts: r.counts, save: r.save || '', from: r.from || '', game: r.game || null, ...more}});

async function switchRule(r, on) {
  if (on && r.key === 'new_map' && !(r.options.days + r.options.hours + r.options.tier)) { await changeRule({...r, on: true}); drawView(); return; }
  if (on && r.danger && !await ask({title: t('gr_on_title', t('grn_' + r.key)), help: t('gr_on_map'), ok: t('gr_on_ok'), bad: true})) { drawView(); return; }
  await rulesDo(ruleBody(r, {on}));
}
/** The other numbers of a rule. The definition of an option has its limits, the rule its values. */
function optionFields(r, v, field) {
  const o = v.options, rest = h('div', {class: 'stack', style: {gap: '18px'}});
  const pick = (d, items, more) => h('select', {onchange: (e) => { o[d.key] = +e.target.value; if (more) draw(); }}, items.map(([n, l]) => h('option', {value: n, selected: n === o[d.key]}, l)));
  const picked = (d) => pick(d, [...new Set([...d.picks, o[d.key]])].map((n) => [n, d.key === 'forget' ? (n < 0 ? t('gr_forget_never') : minutes(n)) : n ? t('gr_forget_days', n) : t('gr_forever')]));
  const weekly = r.key === 'contest' ? 0 : 1;
  const draw = () => rest.replaceChildren(...r.optionDefs.filter((d) => d.kind !== 'weekday' || o.every === weekly).map((d) => field(t(d.kind === 'pick' ? 'gr_' + d.key : `gro_${r.key}_${d.key}`),
    d.kind === 'pick' ? picked(d) : d.kind === 'choice' ? pick(d, d.choices.map((c, i) => [i, t('grc_' + c)]), true)
      : d.kind === 'weekday' ? pick(d, [1, 2, 3, 4, 5, 6, 0].map((n) => [n, weekdayName(n, 'long')]))
        : d.kind === 'clock' ? h('input', {type: 'time', required: true, value: `${String(Math.floor(o[d.key] / 60)).padStart(2, '0')}:${String(o[d.key] % 60).padStart(2, '0')}`, oninput: (e) => { const [a, b] = e.target.value.split(':'); if (b) o[d.key] = +a * 60 + +b; }})
          : h('input', {type: 'number', required: true, min: String(d.limits[1]), max: String(d.limits[2]), value: String(o[d.key]), oninput: (e) => { o[d.key] = +e.target.value; }}),
    d.kind === 'pick' ? t(`gr_${d.key}_help`) : TEXT[`grh_${r.key}_${d.key}`] ? t(`grh_${r.key}_${d.key}`) : null)));
  draw();
  return [rest];
}
function contestSheet() {
  const c = S.rules.contest, on = c.end && !c.end.startsWith('0001') && S.rules.rules.find((r) => r.key === 'contest').on, name = (w) => t('grc_' + S.rules.contestKinds[w]), past = c.past || [];
  if (!on && !past.length) return null;
  const made = c.now - c.from;
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('gr_contest')), on ? h('span', {class: 'soft'}, t('gr_contest_end', when(c.end))) : null),
    on ? h('div', {class: 'pad stack', style: {gap: '8px'}}, h('div', {class: 'row'}, h('span', {class: 'grow'}, name(c.what)), h('b', {}, `${num(Math.max(0, Math.round(made)))} / ${num(c.goal)}`)), h('div', {class: 'busy-bar'}, h('i', {style: {width: Math.max(0, Math.min(100, made / c.goal * 100)) + '%'}})), made >= c.goal ? h('div', {class: 'good-text'}, t('gr_contest_done')) : null) : null,
    past.length ? [h('p', {class: 'pad soft hint'}, t('gr_contest_past')), h('div', {class: 'table'}, h('table', {}, h('tbody', {}, past.map((p) => h('tr', {}, h('td', {class: 'nowrap'}, when(p.end)), h('td', {}, name(p.what)), h('td', {class: 'num'}, `${num(Math.round(p.made))} / ${num(p.goal)}`), h('td', {}, h('span', {class: 'tag ' + (p.made >= p.goal ? 'good' : 'bad')}, t(p.made >= p.goal ? 'gr_reached' : 'gr_missed'))))))))] : null);
}
function nextGameSheet() {
  const r = S.rules.rules.find((x) => x.key === 'new_map'), life = S.rules.life, up = S.rules.restart;
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('nm_title')), button(t('edit'), act(() => changeRule(r)), 'small', {'data-focus': 'nm-edit'})),
    h('div', {class: 'pad stack', style: {gap: '8px'}}, S.rules.change ? h('div', {class: 'note bad'}, t('gr_map_at', when(S.rules.change))) : null, up ? h('div', {class: 'soft'}, t('gr_restart_at', when(up))) : null,
      life.session ? h('div', {class: 'soft hint'}, t('nm_life', life.session, when(life.since))) : null, h('div', {}, r.from ? t('nm_starts_save', r.from) : t('nm_starts_new', r.game.session, t((START_PLACES.find((p) => p[0] === r.game.start) || START_PLACES[0])[1])))));
}
/** Which rules lead to a ban. */
function offencesField(v) {
  return h('fieldset', {class: 'field offences'}, h('legend', {}, h('b', {}, t('gr_counts'))), h('div', {class: 'offence-list'}, OFFENCES.map((k) => h('label', {}, h('span', {class: 'grow'}, t('grn_' + k)), isOn(k) ? null : h('span', {class: 'tag'}, t('gr_rule_off')),
    h('span', {class: 'switch'}, h('input', {type: 'checkbox', checked: v.counts.includes(k), 'data-offence': k, onchange: (e) => { v.counts = OFFENCES.filter((x) => (x === k ? e.target.checked : v.counts.includes(x))); }}), h('span'))))), h('span', {class: 'soft hint'}, t('gr_counts_help')));
}
async function changeRule(r) {
  const map = r.key === 'new_map';
  if (map && !S.meta) S.meta = await (await fetch('settings.json')).json();
  const v = {on: r.on, number: r.number || 0, words: r.words || '', text: r.text || '', options: {...r.options}, counts: r.counts || [], save: r.save || '', from: r.from || '', game: r.game ? structuredClone(r.game) : null}, box = h('div', {class: 'stack', style: {gap: '18px'}});
  if (v.game) v.game.settings = v.game.settings || {};
  const saves = map ? (await api('saves')).saves.filter((s) => !s.auto && !s.broken).map((s) => s.name) : [];
  let wrong = '';
  const field = (label, control, help) => h('label', {class: 'field'}, h('b', {}, label), control, help ? h('span', {class: 'soft hint'}, help) : null);
  const draw = () => box.replaceChildren(...[wrong ? h('div', {class: 'note bad', role: 'alert'}, wrong) : null,
    TEXT['grx_' + r.key] ? h('p', {class: 'soft'}, t('grx_' + r.key)) : null,
    r.limits ? field(t(TEXT['grl_' + r.key] ? 'grl_' + r.key : 'gr_unit_' + r.unit), h('input', {type: 'number', required: true, min: String(r.limits[1]), max: String(r.limits[2]), value: String(v.number), oninput: (e) => { v.number = +e.target.value; }})) : null,
    r.bans ? offencesField(v) : null,
    ...(r.optionDefs ? optionFields(r, v, field) : []),
    map ? field(t('nm_from'), h('select', {onchange: (e) => { v.from = e.target.value; draw(); }}, h('option', {value: ''}, t('nm_new')), [...new Set([...(v.from ? [v.from] : []), ...saves])].map((n) => h('option', {value: n, selected: n === v.from}, t('nm_save', n)))), t('nm_from_help')) : null,
    map && !v.from ? newGameFields(v.game) : null,
    map && !v.from ? h('p', {class: 'soft hint'}, t('nm_number')) : null,
    map ? field(t('nm_backup'), h('input', {type: 'text', maxlength: '60', placeholder: 'before-new-game-…', value: v.save, oninput: (e) => { v.save = e.target.value.trim(); }}), t('nm_backup_help')) : null,
    r.takes_words ? field(t('gr_words'), h('textarea', {rows: '7', maxlength: '3000', oninput: (e) => { v.words = e.target.value; }}, v.words), t('gr_words_help')) : null,
    r.quiet ? null : field(t('gr_text'), h('textarea', {rows: '3', maxlength: '300', placeholder: r.standard[ruleLang()], oninput: (e) => { v.text = e.target.value; }}, v.text), t('gr_text_help'))].flat().filter(Boolean));
  for (;;) {
    draw();
    if (!await ask({title: t('grn_' + r.key), ok: t('save'), wide: true, fields: box})) return;
    try { await rulesDo(ruleBody(r, v)); toast(t('saved')); return; } catch (e) { wrong = e.message; } // the dialog opens again with everything in it
  }
}
const saveOwn = (own) => rulesDo({action: 'own', own});
async function changeOwn(i) {
  const own = S.rules.own, old = own[i];
  let text = old ? old.text : '', wrong = '';
  for (;;) {
    const d = await ask({title: t(old ? 'gr_own_title' : 'gr_own_add'), ok: t('save'), wide: true, first: 'textarea', fields: h('div', {class: 'stack'}, wrong ? h('div', {class: 'note bad', role: 'alert'}, wrong) : null, h('textarea', {rows: '3', maxlength: '300', required: true, 'aria-label': t('gr_own_title'), oninput: (e) => { text = e.target.value; }}, text))});
    if (!d) return;
    try { await saveOwn(old ? own.map((x, n) => (n === i ? {...x, text} : x)) : [...own, {on: true, text}]); return; } catch (e) { wrong = e.message; }
  }
}
function moveOwn(i, by) { const own = [...S.rules.own], [x] = own.splice(i, 1); own.splice(i + by, 0, x); return saveOwn(own); }

function ruleNote(r) {
  if (!r.on) return null;
  if (!r.useful) return t(r.bans ? 'gr_needs_chat' : 'e_rules_goal');
  return r.live && S.game.connected && S.game.running && !S.game.script ? t('gr_needs_mod') : null;
}
function ruleRow(r) {
  const note = ruleNote(r), name = t('grn_' + r.key);
  return h('div', {class: 'rule flat' + (r.on ? ' on' : '')}, toggle(r.on, name, withValue((v) => switchRule(r, v)), 'gr-' + r.key),
    h('div', {class: 'grow rule-main'}, h('div', {class: 'row', style: {gap: '8px'}}, h('b', {}, name), r.danger ? h('span', {class: 'tag temporary'}, t('gr_ends_game')) : null, r.live ? h('span', {class: 'tag'}, t('needs_mod_tag')) : null, leadsToBan(r) ? h('span', {class: 'tag'}, t('gr_leads')) : null), h('div', {class: 'rule-text'}, r.sentence[ruleLang()]), note ? h('div', {class: 'bad-text hint'}, note) : null),
    button(t('edit'), act(() => changeRule(r)), 'small', {'data-focus': 'gre-' + r.key}));
}
function ownRow(o, i, all) {
  return h('div', {class: 'rule flat' + (o.on ? ' on' : '')}, toggle(o.on, o.text, withValue((v) => saveOwn(all.map((x, n) => (n === i ? {...x, on: v} : x)))), 'gro-' + i), h('div', {class: 'grow rule-main'}, h('div', {class: 'rule-text'}, o.text)),
    button(t('edit'), act(() => changeOwn(i)), 'small', {'data-focus': 'groe-' + i}),
    more(() => [o.text.slice(0, 40), i > 0 ? [t('move_up'), () => moveOwn(i, -1)] : false, i < all.length - 1 ? [t('move_down'), () => moveOwn(i, 1)] : false, [t('remove'), () => saveOwn(all.filter((_, n) => n !== i)), 'bad']], 'grom-' + i));
}
PAGES.rules = () => {
  const head = [header(t('rules')), offlineNote(), scriptNote('rules_need_mod')], R = S.rules;
  if (!R) return [...head, h('div', {class: 'empty'}, t('loading'))];
  const group = (g) => h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('grg_' + g)), h('span', {class: 'soft'}, t('rules_on', R.rules.filter((r) => r.group === g && r.on).length + (g === 'care' && S.rulesPause && alwaysOn() ? 1 : 0), R.rules.filter((r) => r.group === g).length + (g === 'care' && S.rulesPause ? 1 : 0)))),
    h('p', {class: 'pad soft hint'}, t('grh_' + g)), g === 'care' ? alwaysRow() : null, R.rules.filter((r) => r.group === g).map(ruleRow));
  return [...head, h('p', {class: 'soft', style: {margin: '0 0 18px', maxWidth: '80ch'}}, t('gr_intro')), h('div', {class: 'split'},
    h('div', {class: 'stack'}, RULE_GROUPS.map((g) => [group(g), g === 'events' ? [contestSheet(), nextGameSheet()] : null]),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('gr_own')), button(t('gr_own_add'), act(() => changeOwn(-1)), 'small go', {'data-focus': 'grown'})), h('p', {class: 'pad soft hint'}, t(R.own.length ? 'gr_own_help' : 'gr_own_none')), R.own.map(ownRow))),
    h('div', {class: 'stack'},
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('gr_preview')), R.text ? button(t('gr_copy'), act(() => copyText(R.text)), 'small', {'data-focus': 'grcopy'}) : null), h('div', {class: 'pad stack', style: {gap: '14px'}},
        h('div', {class: 'field'}, h('b', {}, t('gr_lang')), h('div', {}, segment(R.lang, [['cs', 'Čeština'], ['en', 'English'], ['both', t('gr_lang_both')]], withValue((v) => rulesDo({action: 'lang', lang: v}))))),
        h('div', {class: 'rules-text' + (R.text ? '' : ' soft')}, R.text || t('gr_none')), R.text.length > 900 ? h('p', {class: 'soft hint'}, t('gr_long')) : null)),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('gr_uses'))), h('p', {class: 'pad soft hint'}, t('gr_uses_help')),
        R.uses.map((u) => h('div', {class: 'rule flat' + (u.on ? ' on' : '')}, toggle(u.on, t('ev_' + u.event), withValue((v) => rulesDo({action: 'use', event: u.event, on: v})), 'gru-' + u.event), h('div', {class: 'grow rule-main'}, h('b', {}, t('ev_' + u.event)), h('div', {class: 'rule-text'}, t('gru_' + u.event))),
          button(t('edit'), () => { S.msgTab = 'auto'; go('messages'); }, 'small', {'data-focus': 'grue-' + u.event})))),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('gr_log'))), R.log.length ? h('div', {class: 'table'}, h('table', {}, h('tbody', {}, R.log.map((a) => h('tr', {}, h('td', {class: 'nowrap'}, when(a.time)), h('td', {}, TEXT['a_' + a.action] ? t('a_' + a.action) : a.action), h('td', {class: 'msg-cell'}, a.detail)))))) : h('div', {class: 'empty'}, t('gr_log_none')))))];
};
