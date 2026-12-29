'use strict';
/* ---- mods of the server from ficsit.app ---- */
const MOD_TABS = ['files', 'catalogue', 'settings', 'players'], MOD_STEPS = ['resolve', 'download', 'unpack', 'restart'];
Object.assign(S, {mods: null, modTab: 'files', modCat: null, modFilter: {kind: 'known', tag: '', by: '', all: false}, modSettings: null, modInfo: null});
const modsWorking = () => !!(S.mods && S.mods.job && S.mods.job.running);
const modUpdates = () => (S.mods && S.mods.found && S.mods.found.mods) || [];
const wantedMod = (ref) => S.mods.wanted.find((m) => m.reference === ref);
const modDo = (body) => api('mods', body).then(async () => { await loadMods(); drawView(); });
async function loadMods() {
  S.mods = await api('mods');
  if (S.update) { S.update.mods.found = S.mods.found; refreshTop(); }
  if (S.modTab === 'catalogue' && !S.modCat) findMods(0).catch((e) => { S.modCat = {error: e.message}; }).then(() => { if (S.view === 'mods') drawView(); });
}
async function findMods(from) {
  const f = S.modFilter, ask = () => { const q = (S.drafts.modSearch || '').trim(); return `mods/catalogue?q=${encodeURIComponent(q)}&kind=${f.kind}&tag=${encodeURIComponent(f.tag)}&by=${f.by}&all=${f.all ? 1 : 0}&from=${from}`; };
  let key = S.modQuery = ask(), d = await api(key);
  if (key === S.modQuery && !from && !d.total && d.kinds.all && f.kind && !f.tag) { f.kind = ''; key = S.modQuery = ask(); d = await api(key); } // it is in another category
  if (key !== S.modQuery) return;
  if (from && S.modCat) d.items = S.modCat.items.concat(d.items);
  S.modCat = d;
}

/* ---- categories and pictures ---- */
const MOD_KINDS = ['production', 'logistics', 'power', 'building', 'decoration', 'trains', 'vehicles', 'equipment', 'world', 'content', 'comfort', 'interface', 'server', 'cheats', 'library', 'other'];
const KIND_ICONS = {
  all: 'M4 4h6.500v6.500H4zM13.500 4H20v6.500h-6.500zM4 13.500h6.500V20H4zM13.500 13.500H20V20h-6.500z', known: 'M12 3.500l2.600 5.400 5.900.8-4.300 4.100 1 5.900L12 16.900l-5.200 2.800 1-5.900L3.500 9.700l5.900-.8z',
  production: 'M3 20V10l5 3.500V10l5 3.500V4h4l1 16zM3 20h18M7 17h.01M11 17h.01M15 17h.01', logistics: 'M6 14h12a3 3 0 0 1 0 6H6a3 3 0 0 1 0-6zM6 17h.01M12 17h.01M18 17h.01M8 4h8v7H8zM12 4v2.500',
  power: 'M13 2.500 5 14h6l-1 7.500L18 10h-6z', building: 'M4 20V9l5-4 5 4v11M14 20v-9h6v9M3 20h18M7.500 11h3M7.500 15h3M17 14v.01M17 17v.01', decoration: 'M9 18h6M10 21h4M12 3a6 6 0 0 0-3.500 10.900V15h7v-1.100A6 6 0 0 0 12 3z',
  trains: 'M7 4h10a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM5 11h14M12 4v7M8.500 14h.01M15.500 14h.01M8 17l-2 3M16 17l2 3', vehicles: 'M3 6h11v10H3zM14 9h4l3 3.500V16h-7zM5 17.500a2 2 0 1 0 4 0 2 2 0 0 0-4 0M15 17.500a2 2 0 1 0 4 0 2 2 0 0 0-4 0',
  equipment: 'M20.500 7.500a5 5 0 0 1-6.700 5.700L7.500 19.500a2.100 2.100 0 0 1-3-3l6.300-6.300a5 5 0 0 1 5.700-6.700L13.500 6.500l.5 3.500 3.500.5z', world: 'M3 19l6-11 4 7 2.500-4L21 19zM17 7a2 2 0 1 0 0-4 2 2 0 0 0 0 4z',
  content: 'M12 3l9 5-9 5-9-5zM3 12l9 5 9-5M3 16l9 5 9-5', comfort: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 9a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM9 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4z', interface: 'M3 5h18v14H3zM3 9h18M6 7h.01M9 7h.01M7 13h5M7 16h8',
  server: 'M4 4h16v6H4zM4 14h16v6H4zM8 7h.01M8 17h.01M12 7h5M12 17h5', cheats: 'M4 20 15 9M17 7l1-1M13 4v2M20 11h-2M19 3l-1.500 1.500M20 16v3M18.500 17.500h3M7 4v3M5.500 5.500h3', library: 'M5 4h4v16H5zM9 4h4v16H9zM14.500 5.200l3.800-1 3.200 15-3.800 1z', other: 'M12 3l8 4.500v9L12 21l-8-4.500v-9zM4 7.500l8 4.500 8-4.500M12 12v9'
};
function modKindIcon(kind) {
  const NS = 'http://www.w3.org/2000/svg', s = document.createElementNS(NS, 'svg'), p = document.createElementNS(NS, 'path');
  s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', KIND_ICONS[kind] || KIND_ICONS.other); s.append(p); return s;
}
/** The picture of a mod, or the icon of its category. */
function modPicture(x, large) {
  const box = h('div', {class: `mod-pic k-${x.kind || 'other'}${large ? ' large' : ''}`});
  if (x.id === OWN_MOD) { box.append(h('img', {src: 'live-mod.svg', alt: ''})); return box; }
  box.append(x.logo ? h('img', {src: 'api/mods/picture?url=' + encodeURIComponent(x.logo), alt: '', loading: 'lazy', onerror: (e) => e.target.replaceWith(modKindIcon(x.kind))}) : modKindIcon(x.kind));
  return box;
}
const OWN_MOD = 'FactoryAdminLive';
const compact = (n) => new Intl.NumberFormat(locale(), {notation: 'compact', maximumFractionDigits: 1}).format(n);
const modNews = (ref) => modUpdates().find((u) => u.id === ref);
const modState = (ref) => (!wantedMod(ref) ? null : modNews(ref) ? h('span', {class: 'tag warn'}, t('mod_newer')) : h('span', {class: 'tag good'}, t('mod_have')));
const modFault = (x) => (!x.server ? 'mod_no_server' : x.works && x.works !== 'Works' ? x.works === 'Damaged' ? 'mod_damaged' : 'mod_broken' : null);

/** Players need most mods too, so everybody should know before the server changes. */
async function installMod(ref, name, version, both) {
  const up = S.game.connected, r = await ask({title: t(wantedMod(ref) ? 'mod_change_ask' : 'mod_install_ask', name), ok: t('mod_install'), help: h('div', {class: 'stack', style: {gap: '10px'}}, h('span', {}, t('mod_install_help')), both === false ? null : h('b', {}, t('mod_both_warn'))),
    fields: h('label', {class: 'mod-pick'}, h('input', {type: 'checkbox', name: 'now', checked: !S.clients.length}), h('span', {}, h('b', {}, t('mod_now')), h('span', {class: 'soft hint block'}, t(up ? 'mod_now_help' : 'mod_now_off'))))});
  if (!r) return;
  await api('mods', {action: 'install', reference: ref, name, version: version || '', restart: !!r.now});
  S.modTab = 'files'; await loadMods(); drawView();
}
/** What to do with a mod: install it, or go to those that are here. */
const modAction = (x, cls = 'small') => (wantedMod(x.id) ? button(t('mod_manage'), () => openModTab('files'), cls) : button(t('mod_install'), act(() => installMod(x.id, x.name, '', x.both)), cls + ' go', {disabled: modsWorking() || !x.server}));
/** Everything about one mod: its picture, facts, description and versions. */
function modDetail(x) {
  const d = h('dialog', {class: 'wide mod-detail', 'aria-label': x.name}), close = () => d.close();
  let one = null, wrong = '', tab = 'about', all = false;
  const text = h('div', {class: 'detail-text'}), facts = h('dl', {class: 'add-facts'}), foot = h('div', {class: 'row detail-foot'}), tags = h('div', {class: 'detail-tags'});
  const versions = () => [h('div', {class: 'table'}, h('table', {}, h('thead', {}, h('tr', {}, ['mod_version_word', 'size', 'mod_needs', 'action'].map((k) => h('th', {}, t(k))))), h('tbody', {}, one.versions.slice(0, all ? 40 : 8).map((v) => h('tr', {}, h('td', {class: 'nowrap'}, h('b', {}, v.version), ' ', !v.server ? h('span', {class: 'tag bad'}, t('mod_no_server')) : v.fits ? null : h('span', {class: 'tag bad'}, t('mod_unfit'))), h('td', {class: 'nowrap'}, v.size ? size(v.size) : '–'), h('td', {class: 'soft hint'}, v.needs.map((n) => `${n.mod} ${n.condition}`).join(', ') || '–'),
    h('td', {}, v.server && v.fits ? button(t('mod_this_version'), () => { close(); act(() => installMod(x.id, x.name, v.version, v.both))(); }, 'small', {disabled: modsWorking()}) : null)))))), one.versions.length > 8 && !all ? h('div', {class: 'row', style: {marginTop: '12px'}}, button(t('mod_all_versions'), () => { all = true; draw(); }, 'small')) : null];
  if (x.mine) one = {mod: null, versions: []};
  const draw = () => {
    const m = one && one.mod, ea = m && (m.compatibility || {}).EA, first = one && one.versions.find((v) => v.fits && v.server), link = x.mine ? 'https://github.com/falco81/FactoryAdmin/blob/main/mod/README.md' : 'https://ficsit.app/mod/' + x.id;
    const both = first ? first.both : x.both, labels = [...new Set([...(x.tags || []), ...((m && m.tags) || []).map((g) => g.name.trim())])];
    tags.replaceChildren(...[h('span', {class: 'tag'}, t('mk_' + (x.kind || 'other'))), modState(x.id), one && !first && !x.mine ? h('span', {class: 'tag bad'}, t('mod_no_fit')) : null, ea ? h('span', {class: 'tag ' + (ea.state === 'Works' ? 'good' : 'bad')}, t(ea.state === 'Works' ? 'mod_works' : ea.state === 'Damaged' ? 'mod_damaged' : 'mod_broken')) : null, first || x.server ? h('span', {class: 'tag' + (both ? ' warn' : '')}, t(both ? 'mod_both' : 'mod_server_only')) : null, ...labels.map((g) => h('span', {class: 'tag'}, g))].filter(Boolean));
    facts.replaceChildren(...[[t('mod_author'), (m ? (m.authors || []).map((a) => a.user && a.user.username).filter(Boolean) : x.authors || []).join(', ') || '–'], x.mine ? null : [t('mod_downloads'), num(m ? m.downloads : x.downloads || 0)], x.mine ? null : [t('mod_updated'), (m ? m.last_version_date : x.updated) ? when(m ? m.last_version_date : x.updated) : '–'], ea && ea.note ? [t('mod_note'), ea.note] : null, [t('mod_page'), h('a', {href: link, target: '_blank', rel: 'noopener noreferrer'}, link)]].filter(Boolean).flatMap(([k, v]) => [h('dt', {}, k), h('dd', {}, v)]));
    text.replaceChildren(h('div', {class: 'seg plain'}, [['about', t('mod_description')], x.mine ? null : ['versions', t('mod_versions')]].filter(Boolean).map(([k, l]) => h('button', {type: 'button', class: k === tab ? 'on' : null, 'aria-pressed': String(k === tab), onclick: () => { tab = k; draw(); }}, l))),
      h('div', {class: 'detail-body', tabindex: '0', lang: tab === 'about' ? 'en' : null}, wrong ? h('div', {class: 'stack', style: {gap: '10px'}}, h('div', {class: 'note bad'}, wrong), x.text ? h('p', {}, x.text) : null) : !one ? h('div', {class: 'detail-wait soft', role: 'status'}, h('span', {class: 'spin'}), t('loading')) : tab === 'about' ? readable(x.full || (m && (m.full_description || m.short_description)) || x.text || '') : versions()));
    const install = first && (!wantedMod(x.id) || modNews(x.id)) ? button(t(wantedMod(x.id) ? 'mod_newest' : 'mod_install'), () => { close(); act(() => installMod(x.id, x.name, '', first.both))(); }, 'go', {disabled: modsWorking()}) : null;
    foot.replaceChildren(...[h('button', {class: 'btn', type: 'button', onclick: close}, t('close')), wantedMod(x.id) && S.modTab !== 'files' ? button(t('mod_manage'), () => { close(); openModTab('files'); }) : null, x.mine ? button(t('editor'), () => { close(); go('editor'); }, 'go') : null, first ? install : null].filter(Boolean));
  };
  draw();
  d.append(h('form', {method: 'dialog'}, h('div', {class: 'detail-head'}, modPicture(x, true), h('button', {class: 'icon detail-close', type: 'button', title: t('close'), 'aria-label': t('close'), onclick: close}, icon('close'))),
    h('div', {class: 'detail-title'}, h('h2', {}, x.name), h('div', {class: 'soft'}, [x.version ? t('mod_version_n', x.version) : '', x.id].filter(Boolean).join(' · ')), tags), facts, text, foot));
  document.body.append(d);
  d.onclose = () => d.remove();
  d.showModal();
  if (!x.mine) api('mods/one?id=' + encodeURIComponent(x.id)).then((r) => { one = r; }, (e) => { wrong = e.message; }).then(draw);
}
function modCard(x) {
  const fault = modFault(x);
  return h('li', {class: 'mod-card'}, h('button', {type: 'button', class: 'mod-open', 'data-focus': 'mod' + x.id, onclick: () => modDetail(x), 'aria-label': `${x.name} – ${t('mod_about')}`}, modPicture(x), h('b', {}, x.name), h('span', {class: 'soft hint'}, [t('mk_' + x.kind), x.authors[0]].filter(Boolean).join(' · ')), h('span', {class: 'mod-brief'}, x.text)),
    h('div', {class: 'row nowrap mod-foot'}, h('span', {class: 'soft hint grow'}, t('mod_downloads_n', compact(x.downloads))), fault ? h('span', {class: 'tag bad'}, t(fault)) : null, modState(x.id), modAction(x)));
}
let searchTimer = null;
function cataloguePage() {
  const c = S.modCat, f = S.modFilter;
  const again = act(async () => { await findMods(0); drawView(); });
  const set = (change) => act(async () => { Object.assign(f, change); await findMods(0); drawView(); })();
  const later = (e) => { S.drafts.modSearch = e.target.value; if (e.target.value.trim() && f.kind === 'known') f.kind = ''; clearTimeout(searchTimer); searchTimer = setTimeout(async () => {
    try { await findMods(0); } catch (err) { report(err); return; }
    if (S.view !== 'mods' || S.modTab !== 'catalogue') return;
    const at = document.activeElement && document.activeElement.id === 'mod-search' ? document.activeElement.selectionStart : null;
    drawView();
    if (at !== null) { const i = $('mod-search'); i.focus(); i.setSelectionRange(at, at); }
  }, 300); };
  const input = draft('modSearch', {type: 'search', id: 'mod-search', placeholder: t('mod_find'), 'aria-label': t('mod_find'), autocomplete: 'off', oninput: later});
  if (!c) return h('section', {class: 'sheet'}, h('div', {class: 'empty'}, t('mod_loading')));
  if (c.error) return h('section', {class: 'sheet'}, h('div', {class: 'pad stack', style: {gap: '12px'}}, h('div', {class: 'note bad'}, c.error), h('div', {}, button(t('mod_again'), () => { S.modCat = null; openModTab('catalogue'); }))));
  const kinds = ['known', '', ...MOD_KINDS].filter((k) => k === f.kind || !k || c.kinds[k]);
  const tags = Object.entries(c.tags).filter(([g, n]) => n > 1 || g === f.tag).sort((a, b) => a[0].localeCompare(b[0], locale()));
  if (f.tag && !c.tags[f.tag]) tags.unshift([f.tag, 0]);
  return h('div', {class: 'set mod-cat'},
    h('div', {class: 'stack side', style: {gap: '12px'}}, h('form', {onsubmit: again}, input),
      h('div', {class: 'cats mod-kinds'}, kinds.map((k) => h('button', {type: 'button', 'aria-pressed': String(k === f.kind), 'data-focus': 'kind-' + k, onclick: () => { $('main').scrollTop = 0; set({kind: k}); }}, modKindIcon(k || 'all'), h('span', {class: 'grow'}, t('mk_' + (k || 'all'))), h('span', {class: 'soft hint'}, num(c.kinds[k || 'all'] || 0)))))),
    h('div', {class: 'stack', style: {gap: '14px'}},
      h('div', {class: 'row mod-bar'}, h('div', {class: 'grow'}, h('b', {}, t('mod_found_n', num(c.total))), h('div', {class: 'soft hint'}, t('mod_catalogue_help'))),
        h('select', {'aria-label': t('mod_tag'), 'data-focus': 'mod-tag', onchange: (e) => set({tag: e.target.value})}, h('option', {value: ''}, t('mod_tag_all')), tags.map(([g, n]) => h('option', {value: g, selected: g === f.tag}, `${g} (${n})`))),
        h('select', {'aria-label': t('mod_order'), 'data-focus': 'mod-sort', onchange: (e) => set({by: e.target.value})}, ['', 'downloads', 'hot', 'new', 'updated', 'name'].map((k) => h('option', {value: k, selected: k === f.by}, t('mod_o_' + (k || 'popularity'))))),
        h('label', {class: 'row nowrap'}, h('input', {type: 'checkbox', checked: f.all, 'data-focus': 'mod-all', onchange: (e) => set({all: e.target.checked})}), t('mod_show_all'))),
      c.items.length ? h('ul', {class: 'mod-cards'}, c.items.map(modCard)) : h('div', {class: 'sheet empty'}, t('mod_none_found')),
      c.items.length < c.total ? h('div', {class: 'row', style: {justifyContent: 'center'}}, button(t('older_more'), act(async () => { await findMods(c.items.length); drawView(); }), '', {'data-focus': 'mod-more'})) : null,
      h('div', {class: 'soft hint'}, t('mod_copy_from', when(c.time)), ' ', h('a', {href: '#updates'}, t('updates')))));
}
/** Shows a description written in Markdown as plain text with headings, lists and links. */
function readable(text) {
  const out = [], inline = (s) => { const parts = []; let at = 0; for (const m of s.matchAll(/!\[[^\]]*\]\([^)]*\)|\[([^\]]+)\]\((https?:\/\/[^)\s]+)[^)]*\)|\*\*([^*]+)\*\*|`([^`]+)`|<[^>]+>/g)) { parts.push(s.slice(at, m.index)); at = m.index + m[0].length; if (m[1]) parts.push(h('a', {href: m[2], target: '_blank', rel: 'noopener noreferrer'}, m[1])); else if (m[3]) parts.push(h('b', {}, m[3])); else if (m[4]) parts.push(h('code', {}, m[4])); } parts.push(s.slice(at)); return parts; };
  let list = null;
  for (const l of text.replace(/\r/g, '').replace(/^\s*>\s?/gm, '').split('\n')) {
    const li = /^\s*[-*+]\s+(.*)/.exec(l), hd = /^\s*#{1,6}\s+(.*)/.exec(l);
    if (li) { if (!list) out.push(list = h('ul', {class: 'plain-list'})); list.append(h('li', {}, inline(li[1]))); continue; }
    list = null; if (hd) out.push(h('h3', {}, inline(hd[1]))); else if (l.trim() && !/^[-=*_\s]+$/.test(l)) out.push(h('p', {}, inline(l)));
  }
  return h('div', {class: 'readme'}, out);
}

/* ---- pages ---- */
function modJob(j = S.mods.job, plain = false) {
  if (!j) return null;
  if (j.running) {
    const at = Math.max(0, MOD_STEPS.indexOf(j.step));
    return h(plain ? 'div' : 'section', {class: plain ? '' : 'sheet'}, h('div', {class: 'pad progress'}, h('div', {class: 'row', role: 'status'}, h('b', {class: 'grow'}, t('mod_changing')), h('span', {class: 'soft'}, [t('mod_step_' + MOD_STEPS[at]), j.what, j.whole ? `${size(j.done)} / ${size(j.whole)}` : ''].filter(Boolean).join(' · '))),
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
      const ref = (w || m).reference, name = m ? m.name : w.name, u = modNews(ref), needed = have.filter((x) => x.needs.some((n) => n.mod === ref && !n.optional)).map((x) => x.name), live = ref === S.mods.live;
      const x = ref === OWN_MOD ? {id: ref, name, text: t('own_text'), full: t('own_about'), kind: 'server', authors: ['falco81'], tags: [], downloads: 0, server: true, both: false, mine: true} : S.mods.about[ref] || {id: ref, name, text: m ? m.text : '', kind: w ? 'other' : 'library', logo: '', authors: m && m.author ? [m.author] : [], tags: [], downloads: 0, server: true, both: m && m.both}, open = () => modDetail({...x, version: m ? m.version : x.version});
      const mine = w && w.own, closed = mine && ref !== OWN_MOD;
      return h('li', {class: 'mod-row mod-have'}, h('button', {type: 'button', class: 'mod-open', disabled: closed, onclick: open, 'aria-label': `${name} – ${t('mod_about')}`}, modPicture(x)),
        h('div', {class: 'grow'}, h('div', {class: 'row'}, h('b', {}, name), m ? h('span', {class: 'soft'}, t('mod_version_n', m.version)) : null),
          h('div', {class: 'row'}, live ? h('span', {class: 'tag good'}, t('mod_live_tag')) : null, m ? h('span', {class: 'tag' + (m.both ? ' warn' : '')}, t(m.both ? 'mod_both' : 'mod_server_only')) : h('span', {class: 'tag'}, t(w.off ? 'off' : 'mod_not_yet')), mine ? h('span', {class: 'tag'}, t('mod_own')) : null, w && w.version ? h('span', {class: 'tag'}, t('mod_pinned', w.version)) : null, w ? null : h('span', {class: 'tag'}, t('mod_library'))),
          m && m.text ? h('div', {class: 'hint'}, x.mine ? x.text : m.text) : null, h('div', {class: 'soft hint'}, [t('mk_' + x.kind), m && m.author, m && m.size ? size(m.size) : '', needed.length ? t('mod_needed_by', needed.join(', ')) : ''].filter(Boolean).join(' · '))),
        h('div', {class: 'mod-uses'}, w ? h('div', {class: 'mod-use'}, h('span', {class: 'switch'}, h('input', {type: 'checkbox', checked: !w.off, disabled: busy, 'aria-label': name, 'data-focus': 'mod-' + ref, onchange: (e) => act(() => now({action: e.target.checked ? 'on' : 'off', reference: ref}, t(e.target.checked ? 'mod_on_ask' : 'mod_off_ask', name), e.target.checked ? '' : t('mod_off_help')))()}), h('span')), h('span', {class: 'grow'}, t('mod_use_server'))) : null,
          u ? button(t('mod_update_to', u.version), act(() => now({action: 'update'}, t('mod_update_all_ask'), t('mod_update_help'))), 'small go', {disabled: busy}) : null),
        h('div', {class: 'mod-last'}, more(() => [name, closed ? false : [t('mod_about'), open], w && w.version ? [t('mod_unpin'), () => installMod(ref, name, '', m && m.both)] : false, w ? [t('remove'), () => now({action: 'remove', reference: ref}, t('mod_delete_ask', name), t('mod_delete_help')), 'bad', busy] : false], 'mm-' + ref)));
    };
    // After a restore on a server with another version of the game the mods are chosen, but not there.
    const missing = busy || S.mods.waiting ? [] : S.mods.wanted.filter((w) => !w.off && !have.some((m) => m.reference === w.reference));
    return [modJob(), waitingMods(), missing.length ? h('div', {class: 'note bad row'}, h('span', {class: 'grow'}, h('b', {}, t('mod_missing')), h('div', {}, missing.map((w) => w.name).join(', ')), h('div', {}, t('mod_missing_help'))), button(t('mod_missing_go'), act(() => now({action: 'update'}, t('mod_missing_ask'), t('mod_update_help'))), 'go', {'data-focus': 'mods-missing'})) : null, S.game.liveMod && !S.mods.waiting && !busy ? scriptNote() : null, S.mods.script || S.mods.wanted.some((w) => w.reference === S.mods.live && !w.off) ? null : h('div', {class: 'note row'}, h('span', {class: 'grow'}, h('b', {}, t('live_mod_title')), h('div', {}, t('live_mod_help'))), button(t('live_mod_on'), act(liveModOn), 'go', {disabled: busy, 'data-focus': 'mod-live'})),
      h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('mod_tab_files')), news.length ? button(t('mod_update_all'), act(() => now({action: 'update'}, t('mod_update_all_ask'), t('mod_update_help'))), 'go', {disabled: busy}) : null, list.length ? button(t('upd_check'), check, '', {disabled: busy, 'data-focus': 'mods-check'}) : null, button(t('mod_upload'), send, '', {disabled: busy})),
        h('div', {class: 'pad stack', style: {gap: '6px'}}, h('div', {class: 'soft'}, t('mod_files_help')), list.length && found ? h('div', {class: 'soft hint'}, found.error ? h('span', {class: 'bad-text'}, errorText(found)) : news.length ? h('b', {}, t('mod_updates_n', news.length)) : t('mod_updates_none'), ' ', t(found.auto ? 'upd_checked_auto' : 'upd_checked', when(found.time))) : null),
        list.length ? h('ul', {class: 'mod-list'}, list.map(card)) : h('div', {class: 'empty stack', style: {gap: '14px'}}, h('div', {}, t('mod_no_files')), h('div', {}, button(t('mod_open_catalogue'), () => openModTab('catalogue'), 'go'))))];
  },
  catalogue: () => [modJob(), cataloguePage()],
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
/* ---- information and pictures of the whole catalogue, on the page Updates ---- */
const infoRunning = () => !!(S.modInfo && S.modInfo.run && ['list', 'pictures'].includes(S.modInfo.run.state));
async function loadModInfo() { try { S.modInfo = await api('mods/information'); } catch (e) { S.modInfo = {error: e.message}; } }
const infoCounts = (r) => [t('inf_mods', num(r.mods), num(r.new), num(r.changed)), r.made || r.same || r.none || r.failed ? t('inf_pictures', num(r.made), num(r.same), num(r.none), num(r.failed)) : ''].filter(Boolean).join(' ');
function infoProgress(r) {
  const part = r.whole ? r.done / r.whole : 0, left = r.state === 'pictures' && part > 0.02 ? (Date.now() - new Date(r.start)) * (1 / part - 1) / 1000 : 0;
  return h('div', {class: 'stack', id: 'info-progress', style: {gap: '7px'}},
    h('div', {class: 'row nowrap'}, h('b', {class: 'grow pic-now'}, r.state === 'list' ? t('inf_listing') : r.name ? t('inf_picture', r.name) : t('working')), r.whole ? h('span', {class: 'soft num'}, `${num(r.done)} / ${num(r.whole)} · ${Math.floor(part * 100)} %`) : null),
    h('div', {class: 'busy-bar', role: 'progressbar', 'aria-label': t('inf_title'), 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(Math.floor(part * 100))}, h('i', {style: {width: `${Math.max(2, part * 100)}%`}})),
    r.mods ? h('div', {class: 'soft hint'}, infoCounts(r), r.bytes ? ` · ${size(r.bytes)}` : '', left ? ' · ' + t('inf_left', duration(left + 59)) : '') : null);
}
function infoPanel() {
  const p = S.modInfo, run = p && p.run, busy = infoRunning();
  const head = h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('inf_title')), busy ? button(t('inf_stop'), act(async () => { await api('mods/information', {action: 'stop'}); await loadModInfo(); drawView(); }), '', {'data-focus': 'inf-stop'}) : null);
  if (!p) return h('section', {class: 'sheet'}, head, h('div', {class: 'empty'}, t('loading')));
  if (p.error) return h('section', {class: 'sheet'}, head, h('div', {class: 'pad'}, h('div', {class: 'note bad'}, p.error)));
  const o = p.options, tick = (key, label, off) => h('label', {class: 'row nowrap', style: {justifyContent: 'flex-start'}}, h('input', {type: 'checkbox', checked: o[key] && !off, disabled: off, 'data-focus': 'inf-' + key, onchange: (e) => act(async () => { o[key] = e.target.checked; await api('mods/information', {action: 'options', ...o}); drawView(); })()}), label);
  return h('section', {class: 'sheet'}, head, h('div', {class: 'pad stack', style: {gap: '14px'}},
    h('div', {}, busy ? null : h('b', {}, p.mods ? t('inf_have', num(p.mods), num(p.have), num(p.pictures)) : t('inf_nothing')), p.time && !busy ? h('span', {class: 'soft'}, ' · ' + t('inf_from', when(p.time))) : null, h('div', {class: 'soft hint'}, t('inf_help'))),
    busy ? infoProgress(run) : h('div', {class: 'stack', style: {gap: '10px'}}, tick('pictures', t('inf_with_pictures')), tick('again', t('inf_again'), !o.pictures),
      h('div', {}, button(t('inf_start'), act(async () => { await api('mods/information', {action: 'start', ...o}); await loadModInfo(); drawView(); }), 'go', {'data-focus': 'inf-start'}))),
    !run || busy ? null : h('div', {class: run.state === 'failed' ? 'note bad' : 'soft hint'}, `${t('inf_' + run.state)} ${when(run.end)}${run.auto ? ', ' + t('inf_auto') : ''}. ${run.mods ? infoCounts(run) : ''}`, run.error ? h('div', {}, errorText(run)) : null),
    S.update ? h('div', {class: 'stack', style: {gap: '6px'}}, planRow('catalogue'), h('div', {class: 'soft hint'}, t('inf_plan_help'), ' ', t('plan_zone', S.update.now, S.update.zone))) : null));
}
EVENTS.catalogue = (r) => {
  if (!S.modInfo || !S.modInfo.options) return;
  const was = infoRunning(); S.modInfo.run = r;
  if (S.view !== 'updates') return;
  const at = $('info-progress');
  if (infoRunning() && was && at) { at.replaceWith(infoProgress(r)); return; }
  loadModInfo().then(() => { if (S.view === 'updates') refreshView(); });
};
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
