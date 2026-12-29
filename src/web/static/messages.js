'use strict';
/* Messages: sending, automatic messages, and templates that give them a sender and a colour. */

const MSG_TABS = ['send', 'auto', 'templates', 'history'];
const MSG_COLOURS = ['#ffffff', '#fa9549', '#ffd166', '#5fd0ff', '#7ee081', '#ff5a4a', '#d59bff', '#a9b4bd'];
Object.assign(S, {messages: null, msgTab: 'send', msg: {text: '', template: ''}, tpl: null, sampleText: ''});

const msgDo = (body) => api('messages', body);
async function loadMessages() { S.messages = await api('messages'); if (!templateById(S.msg.template)) S.msg.template = (S.messages.templates[0] || {}).id; }
const templateById = (id) => S.messages && S.messages.templates.find((x) => x.id === id);
const templateName = (x) => (x ? x.name || t('tpl_' + x.builtin) : '–');
const eventOf = (key) => S.messages.events.find((e) => e.key === key);
const fillText = (s, vars) => s.replace(/\{(\w+)\}/g, (p, k) => (k in vars ? vars[k] : p));
const sampleVars = (more) => ({...S.messages.values, player: (S.clients[0] || {name: 'Alice'}).name, value: '5', train: t('sample_train'), contest: '100 000', rules: S.messages.values.rules || t('gr_none'), ...more});
/** A message as players see it in the chat of the game. */
function chatPaper(x, vars, cls = '') {
  const lines = fillText(x.text, {...vars, text: fillText(vars.text || '', vars)}).split('\n').filter((l) => l.trim());
  return h('div', {class: 'chat-paper ' + cls}, (lines.length ? lines : ['…']).map((l) => h('div', {}, h('b', {style: {color: x.colour}}, (x.sender || 'Server') + ': '), h('span', {}, l))));
}
function valueButtons(vars, area) {
  return h('div', {class: 'values'}, h('span', {class: 'soft'}, t('values')), vars.map((v) => h('button', {type: 'button', class: 'chip', title: TEXT['var_' + v] ? t('var_' + v) : v, onclick: () => { const a = area(); if (!a) return; a.focus(); a.setRangeText(`{${v}}`, a.selectionStart, a.selectionEnd, 'end'); a.dispatchEvent(new Event('input', {bubbles: true})); }}, `{${v}}`)));
}
const sendMessage = (m) => msgDo({action: 'send', text: m.text, look: m.template}).then(() => { m.text = ''; toast(t('msg_sent')); });

/* ---- sending ---- */
function templatePicker(value, pick, name) {
  return h('div', {class: 'picker', role: 'radiogroup', 'aria-label': t('template')}, S.messages.templates.map((x) => h('label', {class: 'pick'}, h('input', {type: 'radio', name, checked: x.id === value, onchange: () => pick(x.id)}), chatPaper(x, sampleVars({text: t('msg_sample')}), 'mini'), h('span', {}, templateName(x)))));
}
function composer(m) {
  const show = h('div', {class: 'preview'}), look = () => show.replaceChildren(chatPaper(templateById(m.template) || {text: '{text}', sender: 'Server', colour: '#fff'}, sampleVars({text: m.text || t('msg_sample')})));
  const area = h('textarea', {rows: '4', maxlength: '1500', required: true, id: 'msg-text', placeholder: t('msg_placeholder'), oninput: (e) => { m.text = e.target.value; look(); }}, m.text);
  look();
  return {show, look, text: h('div', {class: 'field'}, h('label', {for: 'msg-text'}, h('b', {}, t('message'))), area, valueButtons(S.messages.vars, () => area))};
}
/** A message from any page, for example from the map. */
async function liveMessage() {
  if (!S.messages) await loadMessages();
  const m = S.msg, c = composer(m); let wrong = '';
  for (;;) {
    const fields = h('div', {class: 'stack', style: {gap: '16px'}}, wrong ? h('div', {class: 'note bad', role: 'alert'}, wrong) : null, c.text, h('label', {class: 'field'}, h('b', {}, t('template')), h('select', {onchange: (e) => { m.template = e.target.value; c.look(); }}, S.messages.templates.map((x) => h('option', {value: x.id, selected: x.id === m.template}, templateName(x))))), h('div', {class: 'field'}, h('b', {}, t('preview')), c.show));
    if (!await ask({title: t('live_message'), ok: t('send'), wide: true, first: 'textarea', fields})) return;
    try { await sendMessage(m); return; } catch (e) { wrong = e.message; } // the dialog opens again with everything in it
  }
}
function sendPage() {
  const m = S.msg, {show, look, text} = composer(m);
  return h('div', {class: 'split'}, h('section', {class: 'sheet'}, h('form', {class: 'pad stack', style: {gap: '16px'}, onsubmit: act(async () => { await sendMessage(m); await loadMessages(); drawView(); })}, text,
    h('div', {class: 'field'}, h('b', {}, t('template')), templatePicker(m.template, (v) => { m.template = v; look(); }, 'msg-template')),
    h('div', {class: 'row'}, h('button', {class: 'btn go', disabled: !S.game.script}, t('send'))))),
  h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('preview'))), h('div', {class: 'pad'}, show)));
}

/* ---- automatic messages ---- */
const weekdayName = (d, form = 'short') => new Date(Date.UTC(2023, 0, 1 + d)).toLocaleDateString(locale(), {weekday: form, timeZone: 'UTC'});
const niceDate = (d) => new Date(`2024-${d}T00:00:00Z`).toLocaleDateString(locale(), {day: 'numeric', month: 'long', timeZone: 'UTC'});
/** What must happen, in one sentence. */
function ruleWhen(r) {
  const days = r.days || [];
  const parts = [t('evw_' + r.event, r.event === 'interval' ? num(r.minutes) : r.event === 'chat_word' ? r.words || '–' : r.event === 'daily' ? `${r.time}${days.length ? ' · ' + [1, 2, 3, 4, 5, 6, 0].filter((d) => days.includes(d)).map((d) => weekdayName(d)).join(', ') : ''}` : r.event === 'calendar' ? `${niceDate(r.date)} ${r.time}` : num(r.number || 0))];
  if (r.minPlayers) parts.push(t('rule_players', num(r.minPlayers)));
  if (r.cooldown) parts.push(t('rule_cooldown', num(r.cooldown)));
  return parts.join(' · ');
}
const ruleText = (r) => (r.texts.length ? r.texts[0] : t('evt_' + r.event));
const saveRule = (r) => msgDo({action: 'rule', rule: r}).then(async () => { await loadMessages(); drawView(); });
function autoPage() {
  const groups = [...new Set(S.messages.events.map((e) => e.group))];
  const row = (r) => h('div', {class: 'rule' + (r.enabled ? ' on' : '')},
    toggle(r.enabled, r.name || t('ev_' + r.event), (v) => act(async () => { try { await saveRule({...r, enabled: v, texts: r.texts.length ? r.texts : [t('evt_' + r.event)]}); } catch (e) { drawView(); throw e; } })(), 'rule-' + r.id),
    h('div', {class: 'grow rule-main'}, h('b', {}, r.name || t('ev_' + r.event)), h('div', {class: 'soft hint'}, ruleWhen(r)), h('div', {class: 'rule-text'}, ruleText(r).split('\n')[0], r.texts.length > 1 ? [' ', h('span', {class: 'tag'}, t('rule_more', r.texts.length - 1))] : null)),
    h('div', {class: 'rule-tags'}, h('span', {class: 'tag'}, templateName(templateById(r.template)))),
    button(t('edit'), act(() => editRule(r)), 'small', {'data-focus': 're-' + r.id}),
    more(() => [r.name || t('ev_' + r.event), [t('rule_try'), () => tryRule(r), '', !S.game.script], [t('duplicate'), () => editRule({...r, id: '', enabled: false})], null, [t('remove'), async () => { if (await ask({title: t('rule_remove'), help: t('rule_remove_help'), ok: t('remove'), bad: true})) { await msgDo({action: 'rule_delete', id: r.id}); await loadMessages(); drawView(); } }, 'bad']], 'rm-' + r.id));
  return [h('div', {class: 'row', style: {margin: '0 0 18px'}}, h('p', {class: 'soft grow', style: {flexBasis: '320px'}}, t('auto_help')), button(t('rule_add'), act(() => editRule(null)), 'go', {'data-focus': 'ruleadd'})),
    h('div', {class: 'stack'}, groups.map((g) => { const list = S.messages.rules.filter((r) => (eventOf(r.event) || {}).group === g); return list.length ? h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('evg_' + g)), h('span', {class: 'soft'}, t('rules_on', list.filter((r) => r.enabled).length, list.length))), list.map(row)) : null; }))];
}
async function tryRule(r) {
  if (!await ask({title: t('rule_try'), help: t('rule_try_help'), ok: t('send')})) return;
  await msgDo({action: 'test', rule: {...r, texts: r.texts.length ? r.texts : [t('evt_' + r.event)]}}); toast(t('msg_sent'));
}
async function editRule(old) {
  const r = old ? structuredClone(old) : {id: '', event: 'interval', name: '', enabled: true};
  const fresh = (key) => { const e = eventOf(key), like = S.messages.rules.find((x) => x.event === key) || {}; Object.assign(r, {event: key, template: like.template || S.messages.templates[0].id, number: e.number ? e.number[0] : 0, delay: e.delay, cooldown: 0, minPlayers: 0, minutes: 60, time: '20:00', days: [], date: '12-24', words: '!info', texts: [t('evt_' + key)]}); };
  if (!old) fresh(r.event);
  if (!r.texts.length) r.texts = [t('evt_' + r.event)];
  r.days = r.days || []; r.date = r.date || '12-24'; r.time = r.time || '20:00'; r.minutes = r.minutes || 60;
  const box = h('div', {class: 'stack', style: {gap: '18px'}});
  let last = null, shown = 0, wrong = '';
  function draw() {
    const e = eventOf(r.event);
    const field = (label, control, help) => h('label', {class: 'field'}, h('b', {}, label), control, help ? h('span', {class: 'soft hint'}, help) : null);
    const number = (key, min, max, label, help) => field(label, h('input', {type: 'number', min: String(min), max: String(max), required: true, value: String(r[key]), oninput: (ev) => { r[key] = +ev.target.value; }}), help);
    const show = h('div', {class: 'preview'}), look = () => show.replaceChildren(chatPaper(templateById(r.template) || S.messages.templates[0], sampleVars({text: r.texts[shown] || '', value: r.number ? num(r.number) : '5'})));
    const areas = r.texts.map((x, i) => h('textarea', {rows: '3', maxlength: '1500', 'aria-label': `${t('message')} ${i + 1}`, onfocus: (ev) => { last = ev.target; shown = i; look(); }, oninput: (ev) => { r.texts[i] = ev.target.value; shown = i; look(); }}, x));
    last = areas[shown] || areas[0]; look();
    box.replaceChildren(...[
      wrong ? h('div', {class: 'note bad', role: 'alert'}, wrong) : null,
      h('div', {class: 'fields3'},
        old && old.id ? null : field(t('rule_event'), h('select', {onchange: (ev) => { shown = 0; const n = r.name; fresh(ev.target.value); r.name = n; draw(); }}, [...new Set(S.messages.events.map((x) => x.group))].map((g) => h('optgroup', {label: t('evg_' + g)}, S.messages.events.filter((x) => x.group === g).map((x) => h('option', {value: x.key, selected: x.key === r.event}, t('ev_' + x.key))))))),
        field(t('rule_name'), h('input', {type: 'text', maxlength: '60', value: r.name || '', placeholder: t('ev_' + r.event), oninput: (ev) => { r.name = ev.target.value; }}))),
      h('p', {class: 'soft'}, t('evh_' + r.event)),
      h('div', {class: 'fields3'},
        e.number ? number('number', e.number[1], e.number[2], t('evn_' + r.event)) : null,
        r.event === 'interval' ? number('minutes', 1, 100000, t('rule_minutes')) : null,
        r.event === 'chat_word' ? field(t('rule_words'), h('input', {type: 'text', maxlength: '300', required: true, value: r.words, oninput: (ev) => { r.words = ev.target.value; }}), t('rule_words_help')) : null,
        r.event === 'calendar' ? field(t('rule_date'), h('input', {type: 'date', required: true, value: '2024-' + r.date, oninput: (ev) => { if (ev.target.value) r.date = ev.target.value.slice(5); }}), t('rule_date_help')) : null,
        ['daily', 'calendar'].includes(r.event) ? field(t('time'), h('input', {type: 'time', required: true, value: r.time, oninput: (ev) => { r.time = ev.target.value.slice(0, 5); }}), t('plan_zone', S.messages.now, S.messages.zone)) : null,
        r.event === 'daily' ? h('div', {class: 'field'}, h('b', {}, t('rule_days')), h('div', {class: 'days'}, [1, 2, 3, 4, 5, 6, 0].map((d) => h('label', {}, h('input', {type: 'checkbox', checked: r.days.includes(d), onchange: (ev) => { r.days = r.days.filter((x) => x !== d); if (ev.target.checked) r.days.push(d); }}), weekdayName(d)))), h('span', {class: 'soft hint'}, t('rule_days_help'))) : null,
        number('minPlayers', 0, 127, t('rule_min'), t('rule_min_help')),
        r.event === 'server_stop' ? number('delay', 0, 60, t('rule_wait'), t('rule_wait_help')) : ['interval', 'daily', 'calendar'].includes(r.event) ? null : number('delay', 0, 600, t('rule_delay')),
        ['interval', 'daily', 'calendar', 'server_stop'].includes(r.event) ? null : number('cooldown', 0, 100000, t('rule_pause'), t('rule_pause_help'))),
      h('div', {class: 'field'}, h('b', {}, t('message')), areas.map((a, i) => h('div', {class: 'text-row'}, a, r.texts.length > 1 ? h('button', {type: 'button', class: 'icon', title: t('remove'), 'aria-label': t('remove'), onclick: () => { r.texts.splice(i, 1); shown = 0; draw(); }}, icon('trash')) : null)),
        valueButtons([...(e.vars || []), ...S.messages.vars], () => last), h('div', {}, button(t('rule_text_add'), () => { r.texts.push(''); shown = r.texts.length - 1; draw(); last.focus(); }, 'small')), r.texts.length > 1 ? h('span', {class: 'soft hint'}, t('rule_text_turns')) : null),
      field(t('template'), h('select', {onchange: (ev) => { r.template = ev.target.value; look(); }}, S.messages.templates.map((x) => h('option', {value: x.id, selected: x.id === r.template}, templateName(x))))),
      h('div', {class: 'field'}, h('b', {}, t('preview')), show),
      h('div', {class: 'row', style: {justifyContent: 'space-between'}}, h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: r.enabled, onchange: (ev) => { r.enabled = ev.target.checked; }}), t('rule_on')), button(t('rule_try'), act(() => tryRule(r)), 'small', {disabled: !S.game.script}))
    ].filter(Boolean));
  }
  for (;;) {
    draw();
    if (!await ask({title: old && old.id ? r.name || t('ev_' + r.event) : t('rule_add'), ok: t('save'), wide: true, fields: box})) return;
    try { await saveRule(r); toast(t('saved')); return; } catch (e) { wrong = e.message; } // the dialog opens again with everything in it
  }
}

/* ---- templates ---- */
function openTemplate(x, copy, name) {
  S.tpl = {id: copy ? '' : x.id, builtin: copy ? '' : x.builtin || '', name: name || (copy ? t('copy_of', templateName(x)) : x.name || ''), sender: x.sender, colour: x.colour, text: x.text};
  S.tplFirst = copy ? '' : JSON.stringify(S.tpl); drawView(); scroller().scrollTop = 0;
}
function templatesPage() {
  return [h('div', {class: 'row', style: {margin: '0 0 18px'}}, h('p', {class: 'soft grow', style: {flexBasis: '320px'}}, t('tpl_help')), button(t('tpl_new'), () => openTemplate({sender: 'Server', colour: '#fa9549', text: '{text}'}, true, t('tpl_new_name')), 'go', {'data-focus': 'tplnew'})),
  h('div', {class: 'tpl-grid'}, S.messages.templates.map((x) => h('section', {class: 'sheet tpl'}, h('button', {type: 'button', class: 'plain', 'aria-label': `${t('edit')}: ${templateName(x)}`, onclick: () => openTemplate(x)}, chatPaper(x, sampleVars({text: t('msg_sample')}))), h('div', {class: 'row'}, h('b', {class: 'grow'}, templateName(x)), button(t('edit'), () => openTemplate(x), 'small', {'data-focus': 'te-' + x.id}),
    more(() => [templateName(x), [t('duplicate'), () => openTemplate(x, true)], x.builtin ? [t('tpl_original'), async () => { if (await ask({title: t('tpl_original'), help: t('tpl_original_help'), ok: t('tpl_original')})) { await msgDo({action: 'template_reset', id: x.id}); await loadMessages(); drawView(); } }] : false, x.builtin ? false : null,
      x.builtin ? false : [t('remove'), async () => { if (await ask({title: t('tpl_remove', templateName(x)), ok: t('remove'), bad: true})) { await msgDo({action: 'template_delete', id: x.id}); await loadMessages(); drawView(); } }, 'bad']], 'tm-' + x.id)))))];
}
const tplDirty = () => !!S.tpl && JSON.stringify(S.tpl) !== S.tplFirst;
function templateEditor() {
  const e = S.tpl, show = h('div', {class: 'preview'}), problem = h('div', {class: 'note bad', role: 'alert', hidden: true});
  const look = () => { show.replaceChildren(chatPaper(e, sampleVars({text: S.sampleText || t('msg_sample')}))); const none = !e.text.includes('{text}'); problem.hidden = !none; problem.textContent = none ? t('e_msg_no_text') : ''; save.disabled = none; };
  const save = button(t('save'), act(async () => { await msgDo({action: 'template', template: e}); S.tpl = null; toast(t('saved')); await loadMessages(); drawView(); }), 'go', {'data-focus': 'tplsave'});
  const back = act(async () => { if (tplDirty() && !await ask({title: t('tpl_leave'), ok: t('tpl_leave_ok'), bad: true})) return; S.tpl = null; drawView(); });
  const area = h('textarea', {rows: '5', maxlength: '1500', oninput: (ev) => { e.text = ev.target.value; look(); }}, e.text), colour = h('input', {type: 'color', value: e.colour, 'aria-label': t('colour'), oninput: (ev) => { e.colour = ev.target.value; look(); }});
  look();
  return [h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('input', {type: 'text', class: 'grow', maxlength: '60', value: e.name, placeholder: e.builtin ? t('tpl_' + e.builtin) : t('name'), 'aria-label': t('name'), oninput: (ev) => { e.name = ev.target.value; }}), button(t('back'), back), save),
    h('div', {class: 'pad stack', style: {gap: '16px'}}, problem, h('div', {class: 'fields3'}, h('label', {class: 'field'}, h('b', {}, t('tpl_sender')), h('input', {type: 'text', maxlength: '32', value: e.sender, oninput: (ev) => { e.sender = ev.target.value; look(); }}), h('span', {class: 'soft hint'}, t('tpl_sender_help'))),
      h('div', {class: 'field'}, h('b', {}, t('colour')), h('div', {class: 'row'}, h('div', {class: 'swatches'}, MSG_COLOURS.map((c) => h('button', {type: 'button', style: {background: c}, title: c, 'aria-label': c, onclick: () => { e.colour = colour.value = c; look(); }}))), colour))),
      h('div', {class: 'field'}, h('b', {}, t('tpl_text')), area, valueButtons(['text', ...S.messages.vars], () => area), h('span', {class: 'soft hint'}, t('tpl_edit_help'))),
      h('label', {class: 'field'}, t('tpl_sample'), h('input', {type: 'text', maxlength: '600', value: S.sampleText, placeholder: t('msg_sample'), oninput: (ev) => { S.sampleText = ev.target.value; look(); }})), h('div', {class: 'field'}, h('b', {}, t('preview')), show)))];
}
window.addEventListener('beforeunload', (e) => { if (tplDirty()) e.preventDefault(); });

/* ---- history ---- */
function historyPage() {
  const list = S.messages.log;
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('msg_tab_history')), list.length ? button(t('bk_clear'), act(async () => { await msgDo({action: 'clear'}); await loadMessages(); drawView(); }), 'small', {'data-focus': 'msgclear'}) : null),
    list.length ? h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, ['time', 'msg_from', 'message'].map((k) => h('th', {}, t(k))))), h('tbody', {}, list.map((e) => h('tr', {}, h('td', {class: 'nowrap'}, when(e.time)), h('td', {}, e.event ? e.name || t('ev_' + e.event) : e.admin, e.event && e.admin ? h('span', {class: 'soft'}, ` · ${t('rule_trial')} (${e.admin})`) : null), h('td', {class: 'msg-cell'}, e.text, e.error ? h('div', {class: 'bad-text hint'}, TEXT['e_' + e.error] ? t('e_' + e.error) : e.error) : null)))))) : h('div', {class: 'empty'}, t('msg_none')));
}
PAGES.messages = () => {
  const head = [header(t('messages'), S.tpl ? null : segment(S.msgTab, MSG_TABS.map((k) => [k, t('msg_tab_' + k)]), (v) => { S.msgTab = v; drawView(); })), offlineNote(), scriptNote('chat_needs_mod')];
  if (!S.messages) return [...head, h('div', {class: 'empty'}, t('loading'))];
  return [...head, S.tpl ? templateEditor() : {send: sendPage, auto: autoPage, templates: templatesPage, history: historyPage}[S.msgTab]()];
};
