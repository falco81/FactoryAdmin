'use strict';
/* The factory in figures: power, production, machines, trains, vehicles, storage and unlocks. */

const FACTORY_TABS = ['power', 'production', 'machines', 'trains', 'vehicles', 'storage', 'milestones'];
const FACTORY_NEEDS = {power: 'power,switches,generators', production: 'production,sink', machines: 'machines', trains: 'trains,stations', vehicles: 'vehicles,drones', storage: 'storage,sink', milestones: 'schematics'};
let factoryTimer = null;
async function loadFactory() {
  clearTimeout(factoryTimer);
  const tab = S.factoryTab;
  S.factory = await api('factory');
  if (S.game.script) S.factoryLive[tab] = await api('live?kinds=' + FACTORY_NEEDS[tab]);
  factoryTimer = setTimeout(function again() {
    if (!S.me || S.view !== 'factory') return;
    if (document.hidden || closePopup) { factoryTimer = setTimeout(again, 5000); return; }
    loadView().catch(() => { factoryTimer = setTimeout(again, 15000); });
  }, tab === 'milestones' || tab === 'machines' ? 20000 : 6000);
}
const box = (title, ...kids) => h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, title)), kids);
const perMinute = (n) => t('per_min', fixed(n, 1));
const share = (v, of) => (of > 0 ? v / of * 100 : 0);
const lampOf = (on, yes, no) => h('span', {class: 'tag ' + (on ? 'good' : 'bad')}, t(on ? yes : no));
const placeItem = (o) => { const p = o.location || {}, x = p.x === undefined ? p.X : p.x, y = p.y === undefined ? p.Y : p.y; return x === undefined ? false : [t('show_on_map'), () => showOnMap(x, y)]; };

const FACTORY_PAGES = {
  power(d) {
    const sum = (k) => total(d.power.map((c) => c[k])), used = sum('PowerConsumed'), room = sum('PowerCapacity'), blown = d.power.filter((c) => c.FuseTriggered);
    const rename = async (o) => { const r = await ask({title: t('rename_title', o.Name), ok: t('save'), fields: h('label', {class: 'field'}, t('name'), h('input', {name: 'name', required: true, maxlength: '60', value: o.Name}))}); if (r) { await api('factory', {action: 'switch', id: o.ID, name: r.name, on: o.IsOn}); toast(t('saved')); await loadView(); } };
    const order = async (o) => { const r = await ask({title: t('sw_priority_title', o.Name), help: t('sw_priority_help'), ok: t('save'), fields: h('label', {class: 'field'}, t('sw_priority'), h('input', {name: 'n', type: 'number', min: '0', max: '8', required: true, value: String(o.Priority || 0)}))}); if (r) { await api('factory', {action: 'switch', id: o.ID, priority: +r.n, on: o.IsOn}); toast(t('saved')); await loadView(); } };
    const kinds = Object.values(d.generators.reduce((m, g) => { const k = g.Name, x = m[k] = m[k] || {n: k, count: 0, now: 0, most: 0}; x.count++; x.now += g.RegulatedDemandProd || g.BaseProd || 0; x.most += g.PowerProductionPotential || g.ProductionCapacity || 0; return m; }, {}));
    return [blown.length ? h('div', {class: 'note bad'}, h('b', {}, t('c_fuse', blown.map((c) => c.CircuitGroupID).join(', '))), h('div', {}, t('fuse_help'))) : null,
      h('div', {class: 'tiles'}, tile(t('m_consumed'), watts(used), t('power_of', watts(room)), level(share(used, room), 80, 95), share(used, room)), tile(t('m_produced'), watts(sum('PowerProduction')), ''), tile(t('power_peak'), watts(sum('PowerMaxConsumed')), t('power_peak_help'), sum('PowerMaxConsumed') > room ? ['warn', 'level_warn'] : ['good', 'level_good']), tile(t('battery'), sum('BatteryCapacity') ? fixed(total(d.power.map((c) => c.BatteryPercent * c.BatteryCapacity)) / sum('BatteryCapacity'), 0) + ' %' : '–', sum('BatteryCapacity') ? fixed(sum('BatteryCapacity'), 0) + ' MWh' : t('battery_none'))),
      box(t('circuits'), dataTable('circuits', d.power.map((c, i) => ({...c, i})), [['id', 'circuit', 'num', (c) => c.CircuitGroupID], ['used', 'm_consumed', 'num', (c) => c.PowerConsumed, watts], ['cap', 'm_capacity', 'num', (c) => c.PowerCapacity, watts], ['peak', 'power_peak', 'num', (c) => c.PowerMaxConsumed, watts], ['load', 'load_word', 'node', (c) => share(c.PowerConsumed, c.PowerCapacity), (c) => meterCell(share(c.PowerConsumed, c.PowerCapacity))], ['bat', 'battery', 'num', (c) => (c.BatteryCapacity ? c.BatteryPercent : -1), (v) => (v < 0 ? '–' : fixed(v, 0) + ' %')], ['fuse', 'fuse', 'node', (c) => (c.FuseTriggered ? 1 : 0), (c) => lampOf(!c.FuseTriggered, 'fuse_ok', 'fuse_blown')]], (c) => [t('circuit') + ' ' + c.CircuitGroupID, [t('copy_name'), () => copyText(String(c.CircuitGroupID))]], 'nothing_here')),
      box(t('switches'), dataTable('switches', d.switches.map((c, i) => ({...c, i})), [['name', 'name', 'text', (o) => o.Name || '–'], ['on', 'state', 'node', (o) => (o.IsOn ? 1 : 0), (o) => h('label', {class: 'switch', onclick: (e) => e.stopPropagation()}, h('input', {type: 'checkbox', checked: o.IsOn, 'aria-label': o.Name, onchange: act(async (e) => { const on = e.target.checked; if (!on && !await ask({title: t('sw_off_ask', o.Name), help: t('sw_off_help'), ok: t('sw_off'), bad: true})) { drawView(); return; } await setSwitch(o.ID, on); })}), h('span'))], ['prio', 'sw_priority', 'num', (o) => (/Priority/.test(o.ClassName) ? o.Priority : -1), (v) => (v < 0 ? '–' : v || t('off'))], ['place', 'place', 'node', (o) => o.location.x, (o) => placeText(o.location)]],
        (o) => [o.Name, [t('sw_on'), () => setSwitch(o.ID, true), '', o.IsOn], [t('sw_off'), () => setSwitch(o.ID, false), 'bad', !o.IsOn], [t('rename'), () => rename(o)], /Priority/.test(o.ClassName) ? [t('sw_priority'), () => order(o)] : false, placeItem(o)], 'switches_none')),
      box(t('generators'), dataTable('generators', kinds.map((g, i) => ({...g, i})), [['n', 'kind', 'text', (g) => g.n], ['c', 'count', 'num', (g) => g.count, num], ['now', 'm_produced', 'num', (g) => g.now, watts], ['most', 'm_capacity', 'num', (g) => g.most, watts]], (g) => [g.n], 'nothing_here'))];
  },
  production(d) {
    const rows = d.production.filter((p) => p.MaxProd || p.MaxConsumed || p.CurrentProd || p.CurrentConsumed).map((p, i) => ({...p, i, left: p.CurrentProd - p.CurrentConsumed}));
    return [sinkTiles(d.sink), box(t('items'), dataTable('items', rows, [['name', 'item', 'text', (p) => p.Name], ['prod', 'made', 'num', (p) => p.CurrentProd, perMinute], ['pmax', 'made_most', 'num', (p) => p.MaxProd, perMinute], ['ppc', 'used_share', 'node', (p) => share(p.CurrentProd, p.MaxProd), (p) => (p.MaxProd ? meterCell(share(p.CurrentProd, p.MaxProd), true) : '–')], ['cons', 'used_up', 'num', (p) => p.CurrentConsumed, perMinute], ['cmax', 'used_most', 'num', (p) => p.MaxConsumed, perMinute], ['left', 'balance', 'node', (p) => p.left, (p) => h('b', {class: p.left < -0.05 ? 'bad-text' : p.left > 0.05 ? 'good-text' : ''}, (p.left > 0 ? '+' : '') + fixed(p.left, 1))]], (p) => [p.Name, [t('copy_name'), () => copyText(p.Name)], [t('find_machines'), () => { S.factoryTab = 'machines'; S.drafts.machines = p.Name; go('factory'); }]], 'nothing_here'))];
  },
  machines(d) {
    const q = plainText(S.drafts.machines || ''), state = (m) => (!m.IsConfigured ? ['warn', 'ms_unset'] : m.IsPaused ? ['', 'ms_paused'] : m.IsProducing ? ['good', 'ms_works'] : ['bad', 'ms_waits']);
    const only = S.machinesOnly || 'all', all = d.machines.map((m, i) => ({...m, i})), found = all.filter((m) => (only === 'all' || state(m)[1] === only) && (!q || plainText([m.Name, m.Recipe, ...(m.production || []).map((x) => x.Name)].join(' ')).includes(q)));
    const count = (k) => all.filter((m) => state(m)[1] === k).length;
    const find = h('input', {type: 'search', id: 'machine-find', placeholder: t('machine_find'), 'aria-label': t('machine_find'), value: S.drafts.machines || '', oninput: (e) => { S.drafts.machines = e.target.value; const p = e.target.selectionStart; drawView(); $('machine-find').focus(); $('machine-find').setSelectionRange(p, p); }});
    const many = (on) => act(async () => { if (!await ask({title: t(on ? 'machines_on_ask' : 'machines_off_ask', num(found.length)), ok: t(on ? 'machine_on' : 'machine_off'), bad: !on})) return; for (const m of found) await api('factory', {action: 'machine', id: m.ID, on}); toast(t('saved')); await loadView(); });
    return [h('div', {class: 'row'}, h('div', {class: 'grow', style: {minWidth: '220px'}}, find), h('div', {class: 'chips'}, ['all', 'ms_works', 'ms_waits', 'ms_paused', 'ms_unset'].map((k) => h('button', {type: 'button', class: 'chip', 'aria-pressed': String(only === k), 'data-focus': 'mo-' + k, onclick: () => { S.machinesOnly = k; drawView(); }}, t(k === 'all' ? 'all_word' : k), h('span', {class: 'soft'}, num(k === 'all' ? all.length : count(k)))))), found.length && (q || only !== 'all') && found.length <= 200 ? [button(t('machine_on'), many(true), 'small'), button(t('machine_off'), many(false), 'small bad')] : null),
      box(t('machines'), dataTable('machines', found, [['name', 'machine', 'text', (m) => m.Name], ['recipe', 'recipe', 'text', (m) => m.Recipe || '–'], ['state', 'state', 'node', (m) => state(m)[1], (m) => h('span', {class: 'tag ' + state(m)[0]}, t(state(m)[1]))], ['prod', 'used_share', 'node', (m) => m.Productivity, (m) => meterCell(m.Productivity, true)], ['speed', 'clock_speed', 'num', (m) => m.ManuSpeed, (v) => fixed(v, 0) + ' %'], ['made', 'made', 'num', (m) => ((m.production || [])[0] || {}).CurrentProd || 0, perMinute], ['power', 'power', 'num', (m) => (m.PowerInfo || {}).PowerConsumed || 0, watts], ['circuit', 'circuit', 'num', (m) => (m.PowerInfo || {}).CircuitGroupID || 0]],
        (m) => [m.Name + (m.Recipe ? ' · ' + m.Recipe : ''), [t('machine_on'), () => setMachine(m.ID, true), '', !m.IsPaused], [t('machine_off'), () => setMachine(m.ID, false), 'bad', m.IsPaused], placeItem(m)], 'nothing_here'))];
  },
  trains(d) {
    const cargo = (x) => (x.Vehicles || []).flatMap((v) => v.Inventory || []).reduce((m, i) => { m[i.Name] = (m[i.Name] || 0) + i.Amount; return m; }, {});
    return [box(t('trains'), dataTable('trains', d.trains.map((x, i) => ({...x, i})), [['name', 'name', 'text', (x) => x.Name], ['state', 'state', 'node', (x) => (x.Derailed ? 0 : 1), (x) => (x.Derailed ? h('span', {class: 'tag bad'}, t('derailed')) : x.Status)], ['next', 'next_stop', 'text', (x) => x.TrainStation || '–'], ['speed', 'speed', 'num', (x) => Math.abs(x.ForwardSpeed), (v) => fixed(v, 0) + ' km/h'], ['len', 'wagons', 'num', (x) => (x.Vehicles || []).length], ['load', 'cargo', 'node', (x) => x.PayloadMass, (x) => h('span', {class: 'soft hint'}, Object.entries(cargo(x)).map(([k, v]) => `${k} ${num(v)}`).join(', ') || t('empty_word'))]], (x) => [x.Name, placeItem(x), [t('copy_name'), () => copyText(x.Name)]], 'trains_none')),
      box(t('train_stations'), dataTable('stations', d.stations.map((x, i) => ({...x, i})), [['name', 'name', 'text', (x) => x.Name], ['in', 'flow_in', 'num', (x) => x.InflowRate, perMinute], ['out', 'flow_out', 'num', (x) => x.OutflowRate, perMinute], ['plat', 'platforms', 'num', (x) => (x.CargoInventory || []).length], ['stock', 'cargo', 'node', (x) => 0, (x) => h('span', {class: 'soft hint'}, (x.CargoInventory || []).flatMap((c) => c.Inventory || []).slice(0, 4).map((c) => `${c.Name} ${num(c.Amount)}`).join(', ') || t('empty_word'))]], (x) => [x.Name, placeItem(x), [t('copy_name'), () => copyText(x.Name)]], 'stations_none'))];
  },
  vehicles(d) {
    const goods = (x) => h('span', {class: 'soft hint'}, (x.Inventory || []).slice(0, 4).map((c) => `${c.Name} ${num(c.Amount)}`).join(', ') || t('empty_word'));
    return [box(t('vehicles'), dataTable('vehicles', d.vehicles.map((x, i) => ({...x, i})), [['name', 'name', 'text', (x) => x.Name], ['route', 'route', 'text', (x) => x.PathName || '–'], ['next', 'next_stop', 'text', (x) => x.NextStop || '–'], ['speed', 'speed', 'num', (x) => Math.abs(x.ForwardSpeed), (v) => fixed(v, 0) + ' km/h'], ['fuel', 'fuel', 'node', (x) => (x.HasFuel ? 1 : 0), (x) => lampOf(x.HasFuel, 'fuel_yes', 'fuel_no')], ['driver', 'driver', 'text', (x) => x.Driver || (x.Autopilot ? t('autopilot') : '–')], ['load', 'cargo', 'node', (x) => (x.Inventory || []).length, goods]], (x) => [x.Name, placeItem(x)], 'vehicles_none')),
      box(t('drones'), dataTable('drones', d.drones.map((x, i) => ({...x, i})), [['home', 'home_port', 'text', (x) => x.HomeStation || '–'], ['pair', 'other_port', 'text', (x) => x.PairedStation || '–'], ['dest', 'next_stop', 'text', (x) => x.CurrentDestination || '–'], ['mode', 'state', 'text', (x) => x.CurrentFlyingMode || '–'], ['speed', 'speed', 'num', (x) => x.FlyingSpeed || 0, (v) => fixed(v, 0) + ' km/h'], ['load', 'cargo', 'node', (x) => (x.Inventory || []).length, goods]], (x) => [x.Name, placeItem(x)], 'drones_none'))];
  },
  storage(d) {
    const rows = Object.values(d.storage.reduce((m, x) => { const o = m[x.Name] = m[x.Name] || {n: x.Name, a: 0}; o.a += x.Amount; return m; }, {})).map((x, i) => ({...x, i}));
    return [sinkTiles(d.sink), box(t('stock'), dataTable('stock', rows, [['a', 'amount', 'num', (x) => x.a, num], ['n', 'item', 'text', (x) => x.n]].reverse(), (x) => [x.n, [t('copy_name'), () => copyText(x.n)]], 'nothing_here'))];
  },
  milestones(d) {
    const all = d.schematics, groups = [...new Set(all.map((x) => x.TechTier))].filter((n) => n > 0).sort((a, b) => a - b), done = (x) => x.Purchased;
    const others = [['Alternate', 'alternates'], ['MAM', 'research'], ['Resource Sink', 'shop']].map(([k, l]) => [l, all.filter((x) => x.Type === k)]).filter(([, l]) => l.length);
    const chip = (x) => h('span', {class: 'chip', title: x.Name, 'aria-pressed': String(!!done(x)), style: {cursor: 'default'}}, done(x) ? icon('check') : null, x.Name);
    return [groups.map((n) => { const l = all.filter((x) => x.TechTier === n && x.Type === 'Milestone'); return l.length ? h('section', {class: 'sheet'}, h('div', {class: 'title'}, h('h2', {class: 'grow'}, t('tier_n', n)), h('span', {class: 'soft'}, t('n_of', l.filter(done).length, l.length))), h('div', {class: 'pad chips done-chips'}, l.map(chip))) : null; }),
      others.map(([label, l]) => h('details', {class: 'sheet'}, h('summary', {class: 'title'}, h('h2', {class: 'grow'}, t(label)), h('span', {class: 'soft'}, t('n_of', l.filter(done).length, l.length))), h('div', {class: 'pad chips done-chips'}, l.map(chip))))];
  }
};
function meterCell(v, good) { return h('span', {class: 'cell-meter'}, h('span', {class: 'bar-track'}, h('i', {style: {width: Math.max(0, Math.min(100, v)) + '%', background: good ? (v < 40 ? 'var(--bad)' : v < 80 ? 'var(--amber)' : 'var(--s1)') : v >= 95 ? 'var(--bad)' : v >= 80 ? 'var(--amber)' : 'var(--s1)'}})), h('span', {class: 'num'}, fixed(v, 0) + ' %')); }
function sinkTiles(list) {
  const s = list && list[0]; if (!s) return null;
  return h('div', {class: 'tiles'}, tile(t('m_coupons'), num(s.NumCoupon), ''), tile(t('m_points'), num(s.TotalPoints), ''), tile(t('next_coupon'), fixed(s.Percent > 1 ? s.Percent : s.Percent * 100, 0) + ' %', t('points_left', num(s.PointsToCoupon)), undefined, s.Percent > 1 ? s.Percent : s.Percent * 100));
}
/** Without the mod the newest save still tells what is built and unlocked. */
function savedFactory() {
  const f = S.factory; if (!f || !f.classes) return h('section', {class: 'sheet'}, h('div', {class: 'empty'}, t(f && f.fail ? (f.fail === 'old_save' ? 'world_old' : 'world_fail') : 'world_none', f && f.fail)));
  const pat = {power: /^Build_(Generator|PowerStorage|AlienPower|PowerSwitch|PriorityPower)/, trains: /^(BP_Locomotive|BP_FreightWagon|Build_Train|Build_Railroad)/, vehicles: /^(BP_(Truck|Tractor|Explorer|Golfcart|Drone)|Build_(TruckStation|DroneStation))/, storage: /^Build_(Storage|IndustrialTank|PipeStorage|CentralStorage)/}[S.factoryTab] || /^Build_(Smelter|Foundry|Constructor|Assembler|Manufacturer|OilRefinery|Packager|Blender|HadronCollider|Converter|QuantumEncoder|Miner|OilPump|WaterPump|Fracking)/;
  if (S.factoryTab === 'milestones') return h('div', {class: 'stack'}, h('div', {class: 'tiles'}, tile(t('m_tier'), String(S.game.tier), S.game.phase ? t('phase', niceName(S.game.phase)) : ''), tile(t('unlocked'), num((f.unlocked || []).length), ''), tile(t('m_coupons'), num(f.coupons || 0), t('points_n', num(f.points || 0)))), box(t('unlocked'), h('div', {class: 'pad chips done-chips'}, (f.unlocked || []).map((x) => h('span', {class: 'chip', 'aria-pressed': 'true', style: {cursor: 'default'}}, niceName(x))))));
  const rows = Object.entries(f.classes).filter(([k]) => pat.test(k)).map(([k, n], i) => ({i, k, n}));
  return box(t('built'), dataTable('built', rows, [['n', 'count', 'num', (x) => x.n, num], ['k', 'kind', 'node', (x) => niceName(x.k), (x) => withPic(x.k)]].reverse(), (x) => [niceName(x.k), [t('show_in_world'), () => { S.worldFind = niceName(x.k); S.worldKind = 'all'; go('world'); }]], 'nothing_here'));
}
PAGES.factory = () => {
  const tab = S.factoryTab, d = S.factoryLive[tab], pick = (v) => { S.factoryTab = v; drawView(); loadView().catch(report); };
  let page;
  if (S.game.script) page = d ? FACTORY_PAGES[tab](d) : h('div', {class: 'empty'}, t('loading')); else page = S.factory ? savedFactory() : h('div', {class: 'empty'}, t('loading'));
  return [header(t('factory')), offlineNote(), scriptNote('factory_needs_mod'), h('div', {class: 'tabs-row'}, segment(tab, FACTORY_TABS.map((k) => [k, t('ft_' + k)]), pick)), h('div', {class: 'stack'}, page)];
};
