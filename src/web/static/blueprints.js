'use strict';
/* Blueprints of all sessions: copy them between games, download and upload them. */
async function loadBlueprints() { S.blueprints = await api('blueprints'); }
PAGES.blueprints = () => {
  const d = S.blueprints; if (!d) return [header(t('blueprints')), h('div', {class: 'empty'}, t('working'))];
  const now = S.game.running ? S.game.session : '', session = S.bpSession !== undefined && d.sessions.includes(S.bpSession) ? S.bpSession : d.sessions.includes(now) ? now : d.sessions[0] || '';
  const post = (b, x, more, done) => api('blueprints', {action: b, session: x.session, name: x.name, ...more}).then(async () => { toast(t(done)); await loadView(); });
  const file = h('input', {type: 'file', accept: '.sbp,.sbpcfg,.zip', multiple: true, class: 'sr', tabindex: '-1', onchange: act(async () => {
    for (const f of [...file.files].sort((a, b) => (a.name.endsWith('.sbpcfg') ? 0 : 1) - (b.name.endsWith('.sbpcfg') ? 0 : 1))) await api(`blueprints/file?session=${encodeURIComponent(session)}&name=${encodeURIComponent(f.name)}`, undefined, {method: 'PUT', body: f});
    file.value = ''; toast(t('uploaded')); await loadView();
  })});
  const url = (x) => `api/blueprints/file?session=${encodeURIComponent(x.session)}&name=${encodeURIComponent(x.name)}`;
  const copy = async (x) => { const r = await ask({title: t('bp_copy', x.name), ok: t('copy'), fields: [h('label', {class: 'field'}, t('session'), h('select', {name: 'to'}, d.sessions.map((s) => h('option', {value: s, selected: s !== x.session}, s)))), h('label', {class: 'field'}, t('name'), h('input', {name: 'newName', required: true, maxlength: '80', value: x.name}))]}); if (r) await post('copy', x, r, 'copied'); };
  const rename = async (x) => { const r = await ask({title: t('rename_title', x.name), ok: t('save'), fields: h('label', {class: 'field'}, t('name'), h('input', {name: 'newName', required: true, maxlength: '80', value: x.name}))}); if (r) await post('rename', x, r, 'saved'); };
  const drop = async (x) => { if (await ask({title: t('delete_ask', x.name), help: t('delete_help'), ok: t('delete'), bad: true})) await post('delete', x, {}, 'deleted'); };
  const items = (x) => [x.name, [t('download'), () => h('a', {href: url(x), download: ''}).click()], [t('bp_copy_to'), () => copy(x)], [t('rename'), () => rename(x)], null, [t('delete'), () => drop(x), 'bad']];
  const list = d.blueprints.filter((x) => x.session === session), cost = (x) => Object.entries(x.items || {}).sort((a, b) => b[1] - a[1]);
  return [header(t('blueprints'), d.sessions.length ? h('select', {'aria-label': t('session'), 'data-focus': 'bp-s', onchange: (e) => { S.bpSession = e.target.value; drawView(); }}, d.sessions.map((s) => h('option', {value: s, selected: s === session}, s))) : null, session ? button(t('upload_word'), () => file.click(), 'go') : null, file),
    h('p', {class: 'soft', style: {margin: '0 0 18px', maxWidth: '80ch'}}, t('bp_about')),
    h('section', {class: 'sheet'}, dataTable('blueprints', list.map((x, i) => ({...x, i})), [['name', 'name', 'node', (x) => x.name, (x) => h('span', {}, h('b', {}, x.name), x.broken ? h('span', {class: 'tag bad'}, t('save_broken')) : null, x.text ? h('div', {class: 'soft hint'}, x.text) : null)], ['dims', 'dims', 'node', (x) => x.dims[0] * x.dims[1] * x.dims[2], (x) => (x.dims[0] ? x.dims.join(' × ') : '–')], ['cost', 'cost', 'node', (x) => cost(x).length, (x) => h('span', {class: 'soft hint', title: cost(x).map(([k, n]) => `${niceName(k)} ${n}`).join('\n')}, cost(x).slice(0, 4).map(([k, n]) => `${niceName(k)} ${num(n)}`).join(', ') + (cost(x).length > 4 ? '…' : ''))], ['time', 'time', 'node', (x) => new Date(x.time), (x) => when(x.time)], ['size', 'size', 'num', (x) => x.size, size]], items, 'bp_none'))];
};
