'use strict';
/* ---- mods of the server from ficsit.app ---- */
const MOD_TABS = ['files', 'catalogue', 'settings', 'players'], MOD_STEPS = ['resolve', 'download', 'unpack', 'restart'];
Object.assign(S, {mods: null, modTab: 'files', modCat: null, modOrder: 'popularity', modSettings: null, modOne: null});
const modsWorking = () => !!(S.mods && S.mods.job && S.mods.job.running);
const modUpdates = () => (S.mods && S.mods.found && S.mods.found.mods) || [];
const wantedMod = (ref) => S.mods.wanted.find((m) => m.reference === ref);
const modDo = (body) => api('mods', body).then(async () => { await loadMods(); drawView(); });
const modLogo = (url, big) => h('div', {class: 'mod-pic' + (big ? ' large' : '')}, url ? h('img', {src: 'api/mods/picture?url=' + encodeURIComponent(url), alt: '', loading: 'lazy', onerror: (e) => e.target.replaceWith(icon('mods'))}) : icon('mods'));

async function loadMods() {
  S.mods = await api('mods');
  if (S.update) { S.update.mods.found = S.mods.found; refreshTop(); }
  if (S.modTab === 'catalogue' && !S.modCat) findMods(0).catch((e) => { S.modCat = {error: e.message, items: []}; if (S.view === 'mods') drawView(); });
}
async function findMods(offset) {
  const q = (S.drafts.modSearch || '').trim(), key = q + S.modOrder;
  S.modQuery = key;
  const d = await api(`mods/catalogue?q=${encodeURIComponent(q)}&order=${S.modOrder}&offset=${offset}`);
  if (key !== S.modQuery) return;
  S.modCat = {count: d.count, items: offset ? S.modCat.items.concat(d.mods) : d.mods, key};
  if (S.view === 'mods' && S.modTab === 'catalogue') showCatalogue();
}

/** Players need most mods too, so everybody should know before the server changes. */
async function installMod(ref, name, version, both) {
  const up = S.game.connected, r = await ask({title: t(wantedMod(ref) ? 'mod_change_ask' : 'mod_install_ask', name), ok: t('mod_install'), help: h('div', {class: 'stack', style: {gap: '10px'}}, h('span', {}, t('mod_install_help')), both === false ? null : h('b', {}, t('mod_both_warn'))),
    fields: h('label', {class: 'mod-pick'}, h('input', {type: 'checkbox', name: 'now', checked: !S.clients.length}), h('span', {}, h('b', {}, t('mod_now')), h('span', {class: 'soft hint block'}, t(up ? 'mod_now_help' : 'mod_now_off'))))});
  if (!r) return;
  await api('mods', {action: 'install', reference: ref, name, version: version || '', restart: !!r.now});
  S.modTab = 'files'; await loadMods(); drawView();
}
/** Everything about one mod from the catalogue, with its versions. */
async function modDetail(ref, name) {
  let d = null, wrong = '', all = false;
  const paint = () => {
    if (!d) return [name, wrong ? h('div', {class: 'note bad'}, wrong) : h('div', {class: 'detail-wait soft', role: 'status'}, h('span', {class: 'spin'}), t('loading')), []];
    const m = d.mod, ea = (m.compatibility || {}).EA, first = d.versions.find((v) => v.fits && v.server), link = 'https://ficsit.app/mod/' + m.mod_reference;
    return [m.name, h('div', {class: 'stack', style: {gap: '16px'}}, modLogo(m.logo, true), h('div', {class: 'detail-tags'}, ea ? h('span', {class: 'tag ' + (ea.state === 'Works' ? 'good' : 'bad')}, t(ea.state === 'Works' ? 'mod_works' : 'mod_broken')) : null, first ? null : h('span', {class: 'tag bad'}, t('mod_no_server')), first && first.both ? h('span', {class: 'tag warn'}, t('mod_both')) : null, (m.tags || []).map((x) => h('span', {class: 'tag'}, x.name))),
      h('dl', {class: 'add-facts'}, [[t('mod_author'), (m.authors || []).map((a) => a.user.username).join(', ')], [t('mod_downloads'), num(m.downloads)], [t('mod_updated'), m.last_version_date ? when(m.last_version_date) : '–'], ea && ea.note ? [t('mod_note'), ea.note] : null, [t('mod_page'), h('a', {href: link, target: '_blank', rel: 'noopener noreferrer'}, link)]].filter(Boolean).map(([k, v]) => [h('dt', {}, k), h('dd', {}, v)])),
      h('div', {class: 'detail-body', lang: 'en'}, readable(m.full_description || m.short_description || '')),
      h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, ['mod_version_word', 'size', 'mod_needs', 'action'].map((k) => h('th', {}, t(k))))), h('tbody', {}, d.versions.slice(0, all ? 40 : 5).map((v) => h('tr', {}, h('td', {class: 'nowrap'}, h('b', {}, v.version), ' ', v.server ? v.fits ? null : h('span', {class: 'tag bad'}, t('mod_unfit')) : h('span', {class: 'tag bad'}, t('mod_no_server'))), h('td', {class: 'nowrap'}, v.size ? size(v.size) : '–'), h('td', {class: 'soft hint'}, v.needs.map((n) => `${n.mod} ${n.condition}`).join(', ')), h('td', {}, v.server && v.fits ? button(t('mod_this_version'), () => { view.close(); act(() => installMod(ref, m.name, v.version, v.both))(); }, 'small') : null))))))),
      [d.versions.length > 5 && !all ? button(t('mod_all_versions'), () => { all = true; view.draw(); }) : null, button(t('close'), () => view.close()), first ? button(t(wantedMod(ref) ? 'mod_newest' : 'mod_install'), () => { view.close(); act(() => installMod(ref, m.name, '', first.both))(); }, 'go', {disabled: modsWorking()}) : null].filter(Boolean)];
  };
  const view = {close: () => {}, draw: () => {}};
  sheet((close, draw) => { view.close = close; view.draw = draw; return paint(); });
  try { d = await api('mods/one?id=' + encodeURIComponent(ref)); } catch (e) { wrong = e.message; }
  view.draw();
}
/** Shows a description written in Markdown as plain text with headings, lists and links. */
function readable(text) {
  const out = [], inline = (s) => { const parts = []; let at = 0; for (const m of s.matchAll(/!\[[^\]]*\]\([^)]*\)|\[([^\]]+)\]\((https?:\/\/[^)\s]+)[^)]*\)|\*\*([^*]+)\*\*|`([^`]+)`|<[^>]+>/g)) { parts.push(s.slice(at, m.index)); at = m.index + m[0].length; if (m[1]) parts.push(h('a', {href: m[2], target: '_blank', rel: 'noopener noreferrer'}, m[1])); else if (m[3]) parts.push(h('b', {}, m[3])); else if (m[4]) parts.push(h('code', {}, m[4])); } parts.push(s.slice(at)); return parts; };
  let list = null;
  for (const l of text.replace(/\r/g, '').split('\n')) {
    const li = /^\s*[-*+]\s+(.*)/.exec(l), hd = /^\s*#{1,6}\s+(.*)/.exec(l);
    if (li) { if (!list) out.push(list = h('ul', {class: 'plain-list'})); list.append(h('li', {}, inline(li[1]))); continue; }
    list = null; if (hd) out.push(h('h3', {}, inline(hd[1]))); else if (l.trim() && !/^[-=*_\s]+$/.test(l)) out.push(h('p', {}, inline(l)));
  }
  return h('div', {class: 'readme'}, out);
}

/* ---- pages ---- */
function modJob() {
  const j = S.mods.job;
  if (!j) return null;
  if (j.running) {
    const at = Math.max(0, MOD_STEPS.indexOf(j.step));
    return h('section', {class: 'sheet'}, h('div', {class: 'pad progress'}, h('div', {class: 'row', role: 'status'}, h('b', {class: 'grow'}, t('mod_changing')), h('span', {class: 'soft'}, [t('mod_step_' + MOD_STEPS[at]), j.what, j.whole ? `${size(j.done)} / ${size(j.whole)}` : ''].filter(Boolean).join(' · '))),
      h('ol', {class: 'steps'}, MOD_STEPS.map((s, i) => h('li', {class: i < at ? 'done' : i === at ? 'now' : null, 'aria-current': i === at ? 'step' : null}, h('span', {class: 'dot', 'aria-hidden': 'true'}, i < at ? icon('check') : String(i + 1)), h('span', {}, t('mod_step_' + s))))), j.whole ? h('div', {class: 'busy-bar'}, h('i', {style: {width: j.done / j.whole * 100 + '%'}})) : null));
  }
  return j.error ? h('div', {class: 'note bad'}, h('b', {}, t('mod_failed') + ' '), errorText(j)) : null;
}
function waitingMods() {
  if (!S.mods.waiting || modsWorking()) return null;
  return h('div', {class: 'note row'}, h('span', {class: 'grow'}, h('b', {}, t('mod_waits')), h('div', {class: 'soft hint'}, S.mods.next.map((m) => `${m.name} ${m.version}`).join(', ') || t('mod_waits_none'))), button(t('mod_cancel'), act(() => modDo({action: 'cancel'})), '', {'data-focus': 'mod-cancel'}), button(t('restart'), act(async () => { await service('restart'); await loadMods(); drawView(); }), 'go', {disabled: S.busy, 'data-focus': 'mod-restart'}));
}
const MOD_VIEWS = {
  files() {
    const have = S.mods.installed, busy = modsWorking(), news = modUpdates(), found = S.mods.found;
    // Mods that were chosen but are switched off or still wait belong to the list too.
    const list = [...S.mods.wanted.map((w) => ({w, m: have.find((m) => m.reference === w.reference)})), ...have.filter((m) => !wantedMod(m.reference)).map((m) => ({w: null, m}))];
    const send = () => pick('.zip,.smod', async (f) => { toast(t('working')); await api('mods/file?name=' + encodeURIComponent(f.name), undefined, {method: 'PUT', body: f}); await loadMods(); drawView(); });
    const check = act(async () => { try { await api('update', {action: 'check', kind: 'mods'}); } finally { await loadMods(); await loadUpdate(); drawView(); } });
    const now = async (body, title, help) => { const r = await ask({title, help, ok: t('continue'), bad: body.action === 'remove', fields: h('label', {class: 'mod-pick'}, h('input', {type: 'checkbox', name: 'now', checked: !S.clients.length}), h('span', {}, h('b', {}, t('mod_now')), h('span', {class: 'soft hint block'}, t('mod_now_help'))))}); if (r) await modDo({...body, restart: !!r.now}); else drawView(); };
    const card = ({w, m}) => {
      const ref = (w || m).reference, name = m ? m.name : w.name, u = news.find((x) => x.id === ref), needed = have.filter((x) => x.needs.some((n) => n.mod === ref && !n.optional)).map((x) => x.name), live = ref === S.mods.live;
      return h('li', {class: 'mod-row'}, h('div', {class: 'grow'}, h('div', {class: 'row'}, h('b', {}, name), m ? h('span', {class: 'soft'}, m.version) : null, live ? h('span', {class: 'tag good'}, t('mod_live_tag')) : null, m ? h('span', {class: 'tag' + (m.both ? ' warn' : '')}, t(m.both ? 'mod_both' : 'mod_server_only')) : h('span', {class: 'tag'}, t(w.off ? 'off' : 'mod_not_yet')), w && w.own ? h('span', {class: 'tag'}, t('mod_own')) : null, w && w.version ? h('span', {class: 'tag'}, t('mod_pinned', w.version)) : null, w ? null : h('span', {class: 'tag'}, t('mod_library'))),
        m && m.text ? h('div', {class: 'soft hint'}, m.text) : null, h('div', {class: 'soft hint'}, [m && m.author, m && m.size ? size(m.size) : '', needed.length ? t('mod_needed_by', needed.join(', ')) : ''].filter(Boolean).join(' · '))),
      u ? button(t('mod_update_to', u.version), act(() => now({action: 'update'}, t('mod_update_all_ask'), t('mod_update_help'))), 'small go', {disabled: busy}) : null,
      w ? h('span', {class: 'switch'}, h('input', {type: 'checkbox', checked: !w.off, disabled: busy, 'aria-label': name, 'data-focus': 'mod-' + ref, onchange: (e) => act(() => now({action: e.target.checked ? 'on' : 'off', reference: ref}, t(e.target.checked ? 'mod_on_ask' : 'mod_off_ask', name), e.target.checked ? '' : t('mod_off_help')))()}), h('span')) : null,
      more(() => [name, w && w.own ? false : [t('mod_about'), () => modDetail(ref, name)], w && w.version ? [t('mod_unpin'), () => installMod(ref, name, '', m && m.both)] : false, w ? null : false, w ? [t('remove'), () => now({action: 'remove', reference: ref}, t('mod_delete_ask', name), t('mod_delete_help')), 'bad', busy] : false], 'mm-' + ref));
    };
    return [modJob(), waitingMods(), S.game.liveMod && !S.mods.waiting && !busy ? scriptNote() : null, S.mods.script || S.mods.wanted.some((w) => w.reference === S.mods.live && !w.off) ? null : h('div', {class: 'note row'}, h('span', {class: 'grow'}, h('b', {}, t('live_mod_title')), h('div', {}, t('live_mod_help'))), button(t('live_mod_on'), act(liveModOn), 'go', {disabled: busy, 'data-focus': 'mod-live'})),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('mod_tab_files')), news.length ? button(t('mod_update_all'), act(() => now({action: 'update'}, t('mod_update_all_ask'), t('mod_update_help'))), 'go', {disabled: busy}) : null, list.length ? button(t('upd_check'), check, '', {disabled: busy, 'data-focus': 'mods-check'}) : null, button(t('mod_upload'), send, '', {disabled: busy})),
        h('div', {class: 'pad stack', style: {gap: '6px'}}, h('div', {class: 'soft'}, t('mod_files_help')), list.length && found ? h('div', {class: 'soft hint'}, found.error ? h('span', {class: 'bad-text'}, errorText(found)) : news.length ? h('b', {}, t('mod_updates_n', news.length)) : t('mod_updates_none'), ' ', t(found.auto ? 'upd_checked_auto' : 'upd_checked', when(found.time))) : null),
        list.length ? h('ul', {class: 'mod-list'}, list.map(card)) : h('div', {class: 'empty stack', style: {gap: '14px'}}, h('div', {}, t('mod_no_files')), h('div', {}, button(t('mod_open_catalogue'), () => openModTab('catalogue'), 'go'))))];
  },
  catalogue() {
    let wait = 0;
    const again = () => act(async () => { S.modCat = null; showCatalogue(); try { await findMods(0); } catch (e) { S.modCat = {error: e.message, items: []}; showCatalogue(); } })();
    const find = h('input', {type: 'search', class: 'grow', id: 'mod-find', placeholder: t('mod_find'), 'aria-label': t('mod_find'), value: S.drafts.modSearch || '', oninput: (e) => { S.drafts.modSearch = e.target.value; clearTimeout(wait); wait = setTimeout(again, 400); }});
    const order = h('select', {'aria-label': t('mod_order'), onchange: (e) => { S.modOrder = e.target.value; again(); }}, ['popularity', 'downloads', 'hot', 'new', 'updated', 'name'].map((k) => h('option', {value: k, selected: k === S.modOrder}, t('mod_o_' + k))));
    return [modJob(), h('div', {class: 'row mod-bar'}, find, order), h('div', {class: 'soft hint'}, t('mod_catalogue_help')), h('div', {id: 'mod-found'}, catalogueList())];
  },
  settings() {
    const files = S.mods.settings, one = S.modSettings;
    const open = (f) => act(async () => { S.modSettings = {file: f, values: (await api('mods/settings?file=' + encodeURIComponent(f))).values}; drawView(); });
    if (!files.length) return h('section', {class: 'sheet'}, h('div', {class: 'empty'}, t('mod_settings_none')));
    return h('div', {class: 'set'}, h('div', {class: 'cats side'}, files.map((f) => h('button', {type: 'button', 'aria-pressed': String(!!one && one.file === f), 'data-focus': 'ms-' + f, onclick: open(f)}, f.replace(/\.cfg$/, '')))), one && files.includes(one.file) ? modForm(one) : h('div', {class: 'empty'}, t('mod_settings_pick')));
  },
  players() {
    const list = S.mods.installed.filter((m) => m.both), text = () => list.map((m) => `${m.name} ${m.version}`).join('\n');
    return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('mod_tab_players')), list.length ? [button(t('copy'), act(() => copyText(text())), 'small'), h('a', {class: 'btn small', href: 'api/mods/list', download: ''}, t('download'))] : null), h('p', {class: 'pad soft'}, t(list.length ? 'mod_players_help' : 'mod_players_none')),
      list.length ? h('ul', {class: 'mod-list'}, list.map((m) => h('li', {class: 'mod-row'}, h('b', {class: 'grow'}, m.name), h('span', {class: 'soft'}, m.version), h('a', {href: 'https://ficsit.app/mod/' + m.reference, target: '_blank', rel: 'noopener noreferrer'}, 'ficsit.app')))) : null);
  }
};
function catalogueList() {
  const c = S.modCat;
  if (!c) return h('div', {class: 'empty'}, t('loading'));
  if (c.error) return h('div', {class: 'note bad'}, c.error);
  if (!c.items.length) return h('div', {class: 'empty'}, t('mod_none_found'));
  return [h('div', {class: 'soft hint', style: {marginBottom: '10px'}}, t('mod_found_n', num(c.count))), h('ul', {class: 'mod-cards'}, c.items.map((m) => {
    const ea = (m.compatibility || {}).EA, w = wantedMod(m.mod_reference), v = m.latestVersions && m.latestVersions.release && m.latestVersions.release.version;
    return h('li', {class: 'mod-card'}, h('button', {type: 'button', class: 'mod-open', onclick: () => modDetail(m.mod_reference, m.name)}, modLogo(m.logo), h('b', {}, m.name), h('span', {class: 'soft hint'}, `${(m.authors || []).map((a) => a.user.username)[0] || ''} · ${v || ''}`), h('span', {class: 'mod-brief'}, h('span', {style: {display: 'block', padding: '0 13px'}}, m.short_description))),
      h('div', {class: 'row mod-foot'}, ea && ea.state !== 'Works' ? h('span', {class: 'tag bad'}, t('mod_broken')) : h('span', {class: 'soft hint'}, t('mod_downloads_n', new Intl.NumberFormat(locale(), {notation: 'compact'}).format(m.downloads))), h('span', {class: 'grow'}), w ? h('span', {class: 'tag good'}, t('mod_have')) : button(t('mod_install'), act(() => installMod(m.mod_reference, m.name)), 'small go', {disabled: modsWorking()})));
  })), c.items.length < c.count ? h('div', {class: 'empty'}, button(t('older_more'), act(() => findMods(c.items.length)), 'small')) : null];
}
const showCatalogue = () => { const b = $('mod-found'); if (b) b.replaceChildren(...[catalogueList()].flat(3).filter(Boolean)); };
/** A form made from the settings file of a mod. Only values can be changed, never the shape of the file. */
function modForm(one) {
  const field = (o, k) => {
    const v = o[k], label = String(k).replace(/_/g, ' ');
    if (v && typeof v === 'object') return h('fieldset', {class: 'offences'}, h('legend', {}, h('b', {}, label)), h('div', {class: 'stack', style: {gap: '12px', paddingLeft: '14px', borderLeft: '3px solid var(--line)'}}, Object.keys(v).map((x) => field(v, x))));
    if (typeof v === 'boolean') return h('label', {class: 'row'}, h('input', {type: 'checkbox', checked: v, onchange: (e) => { o[k] = e.target.checked; }}), label);
    const secret = /token|password|secret/i.test(k);
    if (secret) return h('div', {class: 'field'}, label, h('span', {class: 'soft hint'}, t('mod_secret')));
    return h('label', {class: 'field'}, label, h('input', {type: typeof v === 'number' ? 'number' : 'text', step: 'any', value: String(v === null ? '' : v), oninput: (e) => { o[k] = typeof v === 'number' ? +e.target.value : e.target.value; }}));
  };
  return h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, one.file.replace(/\.cfg$/, ''))), h('form', {class: 'pad stack', style: {gap: '14px'}, onsubmit: act(async () => { await api('mods', {action: 'settings', file: one.file, values: one.values}); toast(t('mod_settings_saved')); })}, h('div', {class: 'note'}, t('mod_settings_help')), Object.keys(one.values).filter((k) => !/^SML_ModVersion/.test(k)).map((k) => field(one.values, k)), h('div', {class: 'row'}, h('button', {class: 'btn go'}, t('save')))));
}
function openModTab(tab) { S.modTab = tab; drawView(); act(loadView)(); }
PAGES.mods = () => {
  const head = header(t('mods'));
  if (!S.mods) return [head, h('div', {class: 'empty'}, t('loading'))];
  return [head, S.game.missing ? offlineNote() : null, h('div', {class: 'tabs-row'}, segment(S.modTab, MOD_TABS.map((x) => [x, t('mod_tab_' + x)]), openModTab)), h('div', {class: 'stack'}, MOD_VIEWS[S.modTab]())];
};
