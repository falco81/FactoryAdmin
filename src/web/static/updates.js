'use strict';
/* ---- updates of FactoryAdmin and of the game server ---- */
const UPDATE_STEPS = {
  app: [['start', 'upd_start'], ['download', 'upd_download'], ['verify', 'upd_verify'], ['install', 'upd_install_step'], ['restart', 'upd_restart']],
  game: [['start', 'upd_start'], ['backup', 'gup_backup'], ['stop', 'gup_stop'], ['keep', 'gup_keep'], ['install', 'gup_install'], ['start_game', 'gup_restart']]
};
const INSTALL_STEPS = [['start', 'upd_start'], ['install', 'gin_files'], ['start_game', 'gin_start']];
const firstTime = (kind, j) => kind === 'game' && (!j.from || j.from === '0'); // the first installation has no version before it
const PRODUCT = {app: 'FactoryAdmin', game: 'gup_server'};
const productOf = (kind) => (kind === 'game' ? S.update.game : kind === 'mods' || kind === 'catalogue' ? S.update[kind] : S.update);
const modUpdatesFound = () => { const f = S.update && S.update.mods.found; return (f && f.mods) || []; };
const updateRunning = (kind) => !!(S.update && productOf(kind).job && !['done', 'failed'].includes(productOf(kind).job.state));
const foundIn = (p) => (p.found && (p.found.releases || p.found.games)) || [];
/** Another branch of the game is an offer, not an update. */
const updatesFound = () => (S.update ? foundIn(S.update).length + foundIn(S.update.game).filter((r) => r.version === S.update.game.branch).length : 0);
let updateTimer = null;
async function loadUpdate() {
  [S.update] = await Promise.all([api('update'), S.view === 'updates' ? loadModInfo() : null]);
  if (S.drafts.updateUrl === undefined) S.drafts.updateUrl = S.update.url;
  refreshTop(); watchUpdate();
}
/** Follows a running update. The web service restarts during its own one, so missing answers are expected. */
function watchUpdate() {
  clearTimeout(updateTimer);
  if (!updateRunning('app') && !updateRunning('game')) return;
  updateTimer = setTimeout(async () => {
    const state = () => ['app', 'game'].map((k) => { const j = productOf(k).job || {}; return j.state + (j.state === 'install' ? j.detail : ''); }).join(), before = state();
    try { S.update = await api('update'); } catch (e) { if (S.update.job && S.update.job.state === 'install') S.update.job.state = 'restart'; }
    if (!S.me) return;
    if (S.update.version !== S.me.version) { location.reload(); return; }
    if (state() !== before) {
      if (!updateRunning('game')) loadBackups().catch(() => {}); // an update makes a backup too
      refreshTop(); if (S.view === 'updates') drawView();
    }
    watchUpdate();
  }, 1500);
}
async function saveUpdateUrl(url) {
  await api('update', {action: 'url', url});
  delete S.drafts.updateUrl;
  toast(t('upd_url_saved')); await loadView();
}
const buildName = (b, n) => `${t('branch_' + b)} · build ${n || '–'}`;
async function installUpdate(kind, version, to) {
  const game = kind === 'game', mods = game && S.mods && S.mods.installed.length;
  const help = game ? h('div', {class: 'stack', style: {gap: '10px'}}, h('span', {}, t('gup_ask_help')), mods ? h('div', {class: 'note'}, t('gup_mods_help')) : null, h('b', {}, t('gup_players'))) : t('upd_ask_help');
  if (!await ask({title: t(game ? 'gup_ask' : 'upd_ask', to || version), help, ok: t(game ? 'gup_go' : 'upd_install', version)})) return;
  await api('update', {action: 'install', kind, version});
  await loadView();
}
/** The stages of a running update: finished ones are ticked, the current one turns. */
function updateSteps(kind, j) {
  const first = firstTime(kind, j), steps = first ? INSTALL_STEPS : UPDATE_STEPS[kind], at = Math.max(0, steps.findIndex(([s]) => s === j.state));
  return h('div', {class: 'pad progress'},
    h('div', {class: 'row', role: 'status'}, h('b', {class: 'grow'}, t(first ? 'gin_running' : kind === 'game' ? 'gup_running' : 'upd_running', j.version)), h('span', {class: 'soft'}, t('upd_step', at + 1, steps.length, t(steps[at][1])) + (kind === 'game' && j.state === 'install' && j.detail ? ` · ${j.detail} %` : ''))),
    h('ol', {class: 'steps'}, steps.map(([, label], i) => h('li', {class: i < at ? 'done' : i === at ? 'now' : null, 'aria-current': i === at ? 'step' : null}, h('span', {class: 'dot', 'aria-hidden': 'true'}, i < at ? icon('check') : String(i + 1)), h('span', {}, t(label))))),
    h('div', {class: 'soft hint'}, t(first ? 'gin_wait' : kind === 'game' ? 'gup_wait' : 'upd_wait')));
}
function updateJob(kind, j) {
  if (!j) return null;
  if (j.state === 'back') return h('div', {class: 'pad'}, h('div', {class: 'note'}, t('gup_going_back')));
  if (updateRunning(kind)) return updateSteps(kind, j);
  if (j.state === 'done') return h('div', {class: 'pad soft'}, `${kind === 'game' ? t('gup_done') : t('upd_done', j.version)} · ${when(j.time)}`);
  const log = ['update_install', 'gup_steam', 'gup_back'].includes(j.error), tail = h('pre', {class: 'log-tail', tabindex: '0'}, j.detail);
  setTimeout(() => { tail.scrollTop = tail.scrollHeight; });
  return h('div', {class: 'pad'}, h('div', {class: 'note bad'}, h('b', {}, `${t(firstTime(kind, j) ? 'gin_failed' : kind === 'game' ? 'gup_failed' : 'upd_failed', j.version)} · ${when(j.time)}`), h('div', {}, errorText({error: j.error, detail: log ? '' : j.detail})), log && j.detail ? tail : null));
}
async function installGame() {
  if (!await ask({title: t('gin_ask'), help: t('gin_help'), ok: t('gin_install')})) return;
  await api('update', {action: 'install', kind: 'game', version: 'public'});
  await loadView();
}
function missingGame() {
  const g = S.update.game, running = updateRunning('game'), busy = running || updateRunning('app');
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t(PRODUCT.game)), running ? null : button(t('gin_install'), act(installGame), 'go', {disabled: busy, 'data-focus': 'install-new'})),
    updateJob('game', g.job), running ? null : h('div', {class: 'pad stack', style: {gap: '6px'}}, h('b', {}, t('gin_none')), h('div', {class: 'soft'}, t('gin_about'))));
}
/** One product: its installed version, the last check, a running update and the versions on offer. */
function product(kind) {
  const p = productOf(kind), game = kind === 'game', busy = updateRunning('app') || updateRunning('game'), f = p.found, list = foundIn(p), same = list.filter((r) => !game || r.version === p.branch);
  const check = act(async () => { try { await api('update', {action: 'check', kind}); } finally { await loadUpdate(); drawView(); } });
  const state = f && f.error ? h('div', {class: 'note bad'}, errorText(f)) : same.length ? null : h('div', {}, t(f ? 'upd_none' : 'upd_unknown'));
  return h('section', {class: 'sheet'},
    h('div', {class: 'title'}, h('h2', {class: 'grow'}, game ? t(PRODUCT.game) : PRODUCT.app), h('span', {class: 'soft'}, t('upd_installed')), h('b', {}, (game ? [p.version, buildName(p.branch, p.build)].filter(Boolean).join(' · ') : p.version) || '–'), button(t('upd_check'), check, list.length ? '' : 'go', {disabled: busy, 'data-focus': 'check-' + kind})),
    updateJob(kind, p.job),
    updateRunning(kind) ? null : h('div', {class: 'pad stack', style: {gap: '6px'}}, state, game && p.itself ? h('div', {class: 'soft'}, t('gup_itself')) : null, f ? h('div', {class: 'soft hint'}, t(f.auto ? 'upd_checked_auto' : 'upd_checked', when(f.time))) : null),
    updateRunning(kind) ? null : list.map((r, i) => h('div', {class: 'pad stack', style: {gap: '10px', borderTop: '1px solid var(--line)'}},
      h('div', {class: 'row'}, h('b', {}, game ? buildName(r.version, r.build) : r.version), h('span', {class: 'soft grow'}, new Date(r.date).toLocaleDateString(locale(), {dateStyle: 'medium'}) + (r.size ? ' · ' + bytes(r.size) : '')), button(game ? t(r.version === p.branch ? 'gup_go' : 'gup_switch') : t('upd_install', r.version), act(() => installUpdate(kind, r.version, game ? buildName(r.version, r.build) : '')), !i && (!game || r.version === p.branch) ? 'go' : '', {disabled: busy || game && p.itself && r.version !== 'public', 'data-focus': `install-${kind}-${i}`})),
      game && r.version === 'experimental' && p.branch !== 'experimental' ? h('div', {class: 'soft hint'}, t('gup_experimental')) : null,
      r.notes ? h('div', {class: 'notes', lang: 'en', tabindex: '0'}, r.notes) : null)),
    game ? h('div', {class: 'pad soft hint', style: {borderTop: '1px solid var(--line)'}}, t('gup_about')) : null);
}
/** The own mod of FactoryAdmin. Its package is built by the administrator and only uploaded here. */
let ownTimer = null;
function ownPanel() {
  const o = S.update.live, at = o.installed, busy = o.job.running || updateRunning('app') || updateRunning('game');
  clearTimeout(ownTimer);
  if (o.state === 'starting' && !o.job.running) ownTimer = setTimeout(() => { if (S.view === 'updates') loadUpdate().then(() => { if (S.view === 'updates') refreshView(); }).catch(() => {}); }, 5000);
  const upload = () => pick('.zip', async (f) => {
    const r = await ask({title: t('own_ask'), help: h('div', {class: 'stack', style: {gap: '10px'}}, h('span', {}, t('own_ask_help')), h('b', {}, f.name)), ok: t('own_go'), fields: h('label', {class: 'mod-pick'}, h('input', {type: 'checkbox', name: 'now', checked: true}), h('span', {}, h('b', {}, t('mod_now')), h('span', {class: 'soft hint block'}, t('mod_now_help'))))});
    if (!r) return;
    toast(t('working'));
    await api('mods/file?only=FactoryAdminLive' + (r.now ? '&restart=1' : ''), undefined, {method: 'PUT', body: f});
    await loadUpdate(); drawView();
  });
  const again = button(t('restart'), act(async () => { await service('restart'); await loadUpdate(); drawView(); }), 'go', {disabled: S.busy || busy, 'data-focus': 'own-restart'});
  const build = (b) => [b.version, b.built ? t('own_built', when(b.built)) : '', b.sml ? 'SML ' + b.sml : ''].filter(Boolean).join(' · ');
  const wait = o.next && at ? h('div', {class: 'note row'}, h('span', {class: 'grow'}, t('own_waits', build(o.next))), again) : null;
  const now = o.state === 'ready' ? h('div', {class: 'row'}, h('span', {class: 'tag good'}, t('own_ready')), h('span', {class: 'soft'}, t('own_ready_help')))
    : o.state === 'silent' ? h('div', {class: 'note bad row'}, h('span', {class: 'grow'}, t('own_silent')), button(t('live_why'), act(() => liveReason(o)), '', {'data-focus': 'own-why'}), again)
    : o.state === 'old' ? h('div', {class: 'note bad'}, t('own_old'))
    : o.state === 'restart' ? h('div', {class: 'note row'}, h('span', {class: 'grow'}, t('own_restart')), again) : h('div', {}, t('own_' + o.state));
  return h('section', {class: 'sheet', id: 'own-mod'},
    h('div', {class: 'title'}, h('h2', {class: 'grow'}, 'FactoryAdmin Live'), at ? [h('span', {class: 'soft'}, t('upd_installed')), h('b', {}, build(at))] : null, button(t('own_upload'), upload, at ? '' : 'go', {disabled: busy, 'data-focus': 'own-upload'})),
    o.job.running || o.job.error ? modJob(o.job, true) : null,
    o.job.running ? null : h('div', {class: 'pad stack', style: {gap: '10px'}}, wait || now, h('div', {class: 'soft hint'}, t('own_help'), ' ', h('a', {href: 'https://github.com/falco81/FactoryAdmin/blob/main/mod/README.md', target: '_blank', rel: 'noopener noreferrer'}, t('own_guide')))));
}
/** When to look for new versions. Every change is saved at once. */
function planRow(kind) {
  const plan = {...productOf(kind).plan}, label = kind === 'game' ? t(PRODUCT.game) : kind === 'mods' ? t('mods') : kind === 'catalogue' ? t('inf_plan') : PRODUCT.app;
  const save = (change) => act(async () => { Object.assign(plan, change); await api('update', {action: 'plan', kind, plan: {every: plan.every, day: plan.day, time: plan.time}}); await loadUpdate(); drawView(); }, 'saved')();
  const pick = (name, value, options, set) => h('select', {'aria-label': `${label}: ${name}`, 'data-focus': `plan-${kind}-${name}`, onchange: (e) => save(set(e.target.value))}, options.map(([v, text]) => h('option', {value: v, selected: String(v) === String(value)}, text)));
  const weekday = (d) => new Date(Date.UTC(2023, 0, 1 + d)).toLocaleDateString(locale(), {weekday: 'long', timeZone: 'UTC'});
  return h('div', {class: 'row plan'}, h('b', {}, label),
    pick(t('plan_every'), plan.every, [['off', t('plan_off')], ['day', t('plan_day')], ['week', t('plan_week')]], (v) => ({every: v})),
    plan.every === 'week' ? pick(t('plan_weekday'), plan.day, [1, 2, 3, 4, 5, 6, 0].map((d) => [d, weekday(d)]), (v) => ({day: +v})) : null,
    plan.every === 'off' ? null : h('input', {type: 'time', required: true, value: plan.time, 'aria-label': `${label}: ${t('time')}`, 'data-focus': `plan-${kind}-time`, onchange: (e) => { if (e.target.value) save({time: e.target.value.slice(0, 5)}); }}));
}
PAGES.updates = () => {
  const u = S.update;
  if (!u) return [header(t('updates')), h('div', {class: 'empty'}, t('working'))];
  const busy = updateRunning('app') || updateRunning('game');
  const form = h('form', {class: 'pad stack', style: {gap: '12px'}, onsubmit: act(() => saveUpdateUrl(S.drafts.updateUrl))},
    h('label', {class: 'field'}, t('upd_url'), draft('updateUrl', {type: 'url', required: true, pattern: 'https://.+', maxlength: '500', spellcheck: 'false', autocomplete: 'off', 'data-focus': 'updateUrl'})),
    h('div', {class: 'soft'}, t('upd_url_help')),
    h('div', {class: 'row'}, h('button', {class: 'btn go', disabled: busy}, t('save')), u.url === u.default ? null : button(t('upd_default'), act(() => saveUpdateUrl(u.default)), '', {disabled: busy})));
  return [header(t('updates')),
    h('div', {class: 'stack'}, product('app'), S.update.game.missing || updateRunning('game') && firstTime('game', S.update.game.job) ? missingGame() : product('game'), S.update.game.missing ? null : ownPanel(), infoPanel(),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('plan_title'))), h('div', {class: 'pad stack', style: {gap: '12px'}}, h('div', {class: 'soft'}, t('plan_help')), planRow('app'), planRow('game'), planRow('mods'), h('div', {class: 'soft hint'}, t('plan_zone', u.now, u.zone)))),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {}, t('upd_source'))), form))];
};
