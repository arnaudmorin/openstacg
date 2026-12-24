import { spec, run } from '../api.js';
import {
  h, clear, btn, icon, sheet, field, input, select, toggle, segmented, combo, pickList, cliLine, kv, empty, snack, errSnack, dialog, pretty, value,
} from '../dom.js';
import { R, me, keysForCommand } from '../resources.js';
import { pickFor } from '../pick.js';
import { load, peek, refresh } from '../store.js';

let specP = null;
export const getSpec = () => (specP ||= spec().catch(e => { specP = null; throw e; }));

const GROUPS = {
  common: 'Common', compute: 'Compute', network: 'Network', image: 'Image', volume: 'Block storage', identity: 'Identity',
  'load-balancer': 'Load balancer', dns: 'DNS', 'key-manager': 'Key manager', placement: 'Placement', baremetal: 'Bare metal',
  share: 'Shared file systems', workflow: 'Workflow', 'object-store': 'Object storage', s3: 'S3',
};
const groupLabel = g => GROUPS[g] || pretty(g);
const groupSvc = { share: 'shared-file-system', common: null, s3: null };

// Flags shown up front; the rest go under "More options".
const COMMON = {
  'server create': ['flavor', 'image', 'volume', 'boot-from-volume', 'network', 'keypair', 'security-group', 'user-data'],
  'server set': ['name', 'description', 'property'],
  'server rebuild': ['image', 'name', 'keypair', 'user-data'],
  'server image create': ['name'],
  'server add volume': ['device'],
  'security group create': ['description'],
  'security group rule create': ['ingress', 'protocol', 'dst-port', 'remote-ip', 'remote-group', 'ethertype', 'icmp-type', 'icmp-code', 'description'],
  'network create': ['description', 'external', 'share', 'mtu'],
  'network set': ['name', 'description', 'external', 'share', 'mtu'],
  'subnet create': ['network', 'subnet-range', 'ip-version', 'gateway', 'dhcp', 'dns-nameserver', 'allocation-pool', 'description'],
  'router create': ['external-gateway', 'description'],
  'port create': ['network', 'fixed-ip', 'security-group', 'description'],
  'port set': ['name', 'description', 'fixed-ip', 'security-group'],
  'floating ip create': ['port', 'description'],
  'keypair create': ['public-key', 'type'],
  'volume create': ['size', 'type', 'image', 'snapshot', 'source', 'description', 'bootable'],
  'volume set': ['name', 'size', 'description', 'type', 'bootable'],
  'volume snapshot create': ['volume', 'description', 'force'],
  'volume backup create': ['name', 'description', 'incremental', 'snapshot'],
  'image create': ['file', 'disk-format', 'container-format', 'public', 'min-disk', 'min-ram'],
  'image set': ['name', 'public', 'min-disk', 'min-ram', 'os-distro', 'os-version', 'property'],
  'flavor create': ['vcpus', 'ram', 'disk', 'public', 'description'],
  'loadbalancer create': ['name', 'vip-subnet-id', 'vip-network-id', 'flavor', 'description'],
  'loadbalancer listener create': ['name', 'protocol', 'protocol-port', 'default-pool', 'description'],
  'loadbalancer pool create': ['name', 'protocol', 'listener', 'loadbalancer', 'lb-algorithm', 'session-persistence', 'description'],
  'loadbalancer member create': ['name', 'address', 'protocol-port', 'subnet-id', 'weight'],
  'secret container create': ['name', 'type', 'secret'],
  'zone create': ['email', 'type', 'ttl', 'description'],
  'recordset create': ['type', 'record', 'ttl', 'description'],
  'baremetal node create': ['driver', 'name', 'resource-class', 'driver-info', 'property'],
  'baremetal node set': ['name', 'resource-class', 'driver-info', 'property'],
  'aggregate create': ['zone', 'property'],
  'compute service set': ['disable', 'disable-reason'],
  'server group create': ['policy'],
  'share create': ['name', 'share-type', 'share-network', 'snapshot-id', 'description', 'public'],
  'share access create': ['access-level'],
  'share snapshot create': ['name', 'description'],
  'share network create': ['name', 'neutron-net-id', 'neutron-subnet-id', 'description'],
  'share network subnet create': ['neutron-net-id', 'neutron-subnet-id', 'availability-zone'],
  'project create': ['description', 'domain', 'parent', 'enable'],
  'user create': ['project', 'password', 'email', 'description', 'domain', 'enable'],
};
const PAIR_LABEL = { ingress: 'Direction' };
const RARE = new Set(['project', 'project-domain', 'user-domain', 'domain', 'tag', 'no-tag', 'wait', 'or-show', 'all-projects', 'sudo-project-id', 'qos-policy']);

const isFile = f => /<file(name)?>/.test(f.metavar || '') || ['user-data', 'file', 'public-key'].includes(f.name);
const isSecret = f => /password|secret$|passphrase|passcode|^payload$/.test(f.name);

function control(c, item, isArg, onchange, preset, get) {
  const pick = pickFor(item, c.group, c.name, get);
  pick?.load();
  const many = isArg ? item.many : item.kind === 'list' || item.kind === 'kv';
  if (!isArg && item.kind === 'bool') return toggle(item.help || item.name, preset === true, onchange);
  if (!isArg && item.choices?.length) {
    if (item.choices.length <= 4) return segmented(item.choices.map(v => ({ value: v, label: v, toggle: true })), preset || '', onchange);
    return select([{ value: '', label: '—' }, ...item.choices], preset || '', onchange);
  }
  if (pick) {
    return pickList({
      multi: many, value: preset, onchange, what: pretty(item.name).toLowerCase(),
      options: pick.options, loading: pick.loading, prepare: pick.load,
    });
  }
  if (many) {
    return combo({
      multi: many, value: many ? [].concat(preset || []) : preset, onchange,
      placeholder: item.kind === 'kv' ? 'key=value, then Enter' : /=/.test(item.metavar || '') ? `${item.metavar.replace(/[<>]/g, '')}, then Enter` : many ? 'Type, then Enter' : '',
    });
  }
  const props = { value: preset ?? '', oninput: e => onchange(e.target.value) };
  if (!isArg && item.kind === 'int') return input({ ...props, type: 'number', inputmode: 'numeric', placeholder: item.default || '' });
  if (!isArg && isSecret(item)) return input({ ...props, type: 'password', autocomplete: 'new-password' });
  if (!isArg && isFile(item)) return input({ ...props, placeholder: 'Path on this machine' });
  return input({ ...props, placeholder: !isArg && item.default ? item.default : '' });
}

export function buildArgv(c, vals) {
  const argv = c.name.split(' ');
  const pos = [];
  for (const a of c.args) {
    const v = vals['a:' + a.name];
    for (const x of [].concat(v ?? [])) if (x !== '') pos.push(x);
  }
  const flags = [];
  for (const f of c.flags) {
    const v = vals['f:' + f.name];
    if (v == null || v === '' || v === false || (Array.isArray(v) && !v.length)) continue;
    if (f.kind === 'bool') flags.push('--' + f.name);
    else for (const x of [].concat(v)) flags.push('--' + f.name, String(x));
  }
  return pos.some(p => p.startsWith('-')) ? [...argv, ...flags, '--', ...pos] : [...argv, ...pos, ...flags];
}

export async function openForm(name, preset = {}, ondone) {
  let c;
  try {
    c = (await getSpec()).find(x => x.name === name);
  } catch (e) { errSnack(e); return; }
  if (!c) { errSnack(new Error(`Unknown command ${name}`)); return; }
  const s = sheet({ title: c.help, sub: 'openstacg ' + c.name, full: true });
  const vals = {};
  const fields = {};
  const line = cliLine();
  const pickers = {};
  const update = from => { line.set(buildArgv(c, vals)); exclusive(); for (const [k, p] of Object.entries(pickers)) if (k !== from) p.refresh(); };
  const flags = c.flags.filter(f => !f.alias);
  const excl = [...(c.excl || []), ...(c.oneOf || [])];

  function exclusive() {
    for (const group of excl) {
      const set = group.filter(n => { const v = vals['f:' + n]; return v != null && v !== '' && v !== false && !(Array.isArray(v) && !v.length); });
      for (const n of group) {
        const f = fields['f:' + n];
        if (!f) continue;
        const off = set.length > 0 && !set.includes(n);
        f.querySelectorAll('input,select,textarea,button').forEach(el => { el.disabled = off; });
        f.style.opacity = off ? .5 : '';
      }
    }
  }

  const mk = (item, isArg) => {
    const k = (isArg ? 'a:' : 'f:') + item.name;
    const pre = isArg ? preset[item.name] : preset['--' + item.name];
    if (pre !== undefined) vals[k] = pre;
    const ctl = control(c, item, isArg, v => { vals[k] = v; fields[k].hint(); update(k); }, pre, n => vals['a:' + n] ?? vals['f:' + n]);
    if (ctl.refresh) pickers[k] = ctl;
    const flag = h('span', { class: 'flag' }, '--' + item.name);
    const label = isArg ? pretty(item.name) : [pretty(item.name), flag];
    const required = isArg ? !item.optional : item.required;
    const hint = item.kind === 'bool' ? null : [item.help, isArg && item.many ? 'one or more' : '', !isArg && item.default ? `default ${item.default}` : ''].filter(Boolean).join(' · ');
    const f = item.kind === 'bool' && !isArg ? h('div', { class: 'boolf' }, ctl, flag) : field(label, ctl, { hint, required });
    f.hint ||= () => {};
    fields[k] = f;
    return f;
  };

  // Opposite switches (--enable/--disable...) read better as one choice.
  const pairs = (c.excl || []).filter(g => g.every(n => flags.find(f => f.name === n)?.kind === 'bool'));
  const paired = new Set(pairs.flat());
  const mkPair = g => {
    const items = g.map(n => flags.find(f => f.name === n));
    const pre = g.find(n => preset['--' + n]);
    if (pre) vals['f:' + pre] = true;
    return field([PAIR_LABEL[g[0]] || items[0].help, h('span', { class: 'flag' }, g.map(n => '--' + n).join(' | '))],
      segmented(items.map(f => ({ value: f.name, label: pretty(f.name), toggle: true })), pre || '', v => { for (const n of g) vals['f:' + n] = n === v; update(); }));
  };

  const inOneOf = new Set((c.oneOf || []).flat());
  const common = COMMON[c.name];
  const usual = n => common ? common.includes(n) : !RARE.has(n) && (['name', 'description'].includes(n) || pickFor(flags.find(f => f.name === n) || { name: n }, c.group, c.name));
  const primary = f => f.required || inOneOf.has(f.name) || preset['--' + f.name] !== undefined || usual(f.name);
  const mainPair = g => common?.some(n => g.includes(n)) || g.some(n => preset['--' + n]);
  const single = flags.filter(f => !paired.has(f.name));
  const rank = g => {
    const at = g.map(n => common?.indexOf(n) ?? -1).filter(i => i >= 0);
    return at.length ? Math.min(...at) : -1;
  };
  const main = [...c.args.map(a => mk(a, true)), ...[
    ...single.filter(primary).map(f => [rank([f.name]), () => mk(f, false)]),
    ...pairs.filter(mainPair).map(g => [rank(g), () => mkPair(g)]),
  ].sort((a, b) => a[0] - b[0]).map(([, el]) => el())];
  const rest = [...single.filter(f => !primary(f)).map(f => mk(f, false)), ...pairs.filter(g => !mainPair(g)).map(mkPair)];
  const form = h('form', { class: 'form', onsubmit: e => { e.preventDefault(); submit(); } },
    main, rest.length > 0 && h('details', { class: 'more', open: main.length === 0 },
      h('summary', null, icon('chevron'), `More options (${rest.length})`), h('div', { class: 'form' }, rest)),
    h('button', { type: 'submit', hidden: true }));
  const output = h('div', { class: 'output' });
  clear(s.body, form, output);
  const runBtn = btn(c.out === 'none' ? 'Run' : c.out === 'list' ? 'List' : 'Run', () => submit(), { kind: 'filled', ico: 'run' });
  s.foot(line, h('div', { class: 'acts' }, h('div', { class: 'grow' }), btn('Cancel', () => s.close(), { kind: 'text' }), runBtn));
  update();

  async function submit() {
    let ok = true;
    for (const a of c.args) if (!a.optional && [].concat(vals['a:' + a.name] ?? []).filter(Boolean).length === 0) { fields['a:' + a.name].hint('Required', true); ok = false; }
    for (const f of flags) if (f.required && !vals['f:' + f.name]) { fields['f:' + f.name].hint('Required', true); ok = false; }
    if (!ok) { s.el.querySelector('.hint.err')?.scrollIntoView({ block: 'center', behavior: 'smooth' }); return; }
    runBtn.disabled = true;
    try {
      const res = await run(buildArgv(c, vals));
      refresh(...keysForCommand(c.name));
      ondone?.();
      if (c.out === 'none') {
        s.close();
        snack(res.stdout?.trim() || 'Done: ' + c.help.toLowerCase());
        return;
      }
      const key = Object.keys(R).find(k => c.name === `${R[k].noun} create`);
      const id = res.data?.id || res.data?.ID;
      if (key && id) snack(`Created ${R[key].one}`, { action: { label: 'Open', run: () => { location.hash = `#/${key}/${encodeURIComponent(id)}`; } } });
      clear(output, h('div', { class: 'section' }, h('h3', { class: 'title-m' }, 'Result'),
        Array.isArray(res.data) && h('span', { class: 'body-s muted' }, `${res.data.length} rows`)), result(res));
      output.scrollIntoView({ behavior: 'smooth', block: 'start' });
    } catch (e) {
      clear(output, h('div', { class: 'section' }, h('h3', { class: 'title-m' }, 'Error')), h('pre', { class: 'out err' }, e.result?.stderr || e.message));
      output.scrollIntoView({ behavior: 'smooth', block: 'start' });
      errSnack(e);
    } finally {
      runBtn.disabled = false;
    }
  }
}

export function result(res) {
  const d = res.data;
  if (Array.isArray(d)) {
    if (!d.length) return h('div', { class: 'faint' }, 'Empty list');
    const cols = Object.keys(d[0]);
    return h('div', { class: 'result' }, h('table', { class: 'data' },
      h('thead', null, h('tr', null, cols.map(k => h('th', null, k)))),
      h('tbody', null, d.map(o => h('tr', null, cols.map(k => h('td', null, value(o[k], k))))))));
  }
  if (d && typeof d === 'object') return kv(d, { order: Object.keys(d) });
  return h('pre', { class: 'out' }, res.stdout || res.stderr || 'Done');
}

export function commands(main, group) {
  let filter = '';
  const nav = h('nav', { 'aria-label': 'Groups' });
  const listEl = h('div', { class: 'cmds' });
  const q = h('input', { type: 'search', placeholder: 'Filter commands', 'aria-label': 'Filter commands', oninput: () => { filter = q.value.toLowerCase(); draw(); } });
  clear(main, h('div', { class: 'groups' }, nav, h('div', null,
    h('div', { class: 'toolbar' }, h('label', { class: 'filter' }, icon('search'), q), h('span', { class: 'count' })), listEl)));
  let all = [];
  const draw = () => {
    const groups = [...new Set(all.map(c => c.group))].filter(g => groupSvc[g] === null || me.services.includes(groupSvc[g] || g))
      .sort((a, b) => groupLabel(a).localeCompare(groupLabel(b)));
    const g = groups.includes(group) ? group : groups[0];
    clear(nav, groups.map(x => h('a', { href: '#/commands/' + x, 'aria-current': x === g ? 'page' : null },
      groupLabel(x), h('small', null, all.filter(c => c.group === x).length))));
    const cmds = all.filter(c => (filter ? groups.includes(c.group) : c.group === g) && (!filter || (c.name + ' ' + c.help).toLowerCase().includes(filter)));
    main.querySelector('.count').textContent = `${cmds.length} commands`;
    clear(listEl, cmds.slice(0, 400).map(c => h('button', { type: 'button', onclick: () => openForm(c.name) },
      h('div', { class: 'c' }, h('div', { class: 'verb' }, c.name), h('div', { class: 'body-s muted' }, c.help)), icon('chevron'))));
  };
  getSpec().then(s => { all = s; draw(); }, e => clear(listEl, empty('Cannot load the commands', e.message)));
  return () => {};
}

// fuzzy scores q as a subsequence of s (0: no match); runs and word starts count more.
function fuzzy(q, s) {
  let best = 0;
  for (let from = s.indexOf(q[0]); from >= 0; from = s.indexOf(q[0], from + 1)) {
    let score = 0, run = 0, j = 0;
    for (let i = from; i < s.length && j < q.length; i++) {
      if (s[i] !== q[j]) { run = 0; continue; }
      score += ++run + (i === 0 || /[ ._-]/.test(s[i - 1]) ? 3 : 0);
      j++;
    }
    if (j === q.length && score > best) best = score;
  }
  return best;
}

function fuzzyAll(words, s) {
  let total = 0;
  for (const w of words) {
    const sc = fuzzy(w, s);
    if (!sc) return 0;
    total += sc;
  }
  return total;
}

export async function palette() {
  if (document.querySelector('.palette')) return;
  const q = h('input', { type: 'text', placeholder: 'Search resources or commands', 'aria-label': 'Search', autocomplete: 'off', spellcheck: 'false' });
  const listEl = h('div', { class: 'list', role: 'listbox' });
  const body = h('div', null, h('div', { class: 'q' }, icon('search'), q), listEl,
    h('div', { class: 'foot' }, h('span', null, h('kbd', null, '↑↓'), ' move'), h('span', null, h('kbd', null, 'Enter'), ' open'), h('span', null, h('kbd', null, 'Esc'), ' close')));
  const d = dialog({ body, cls: 'palette' });
  let all = [];
  let items = [], active = 0;
  getSpec().then(s => { all = s; draw(); }).catch(errSnack);

  const score = (c, words) => {
    const parts = c.name.split(' ');
    const abbrev = words.length <= parts.length && words.every((w, i) => parts[i].startsWith(w)) ? 1000 : 0;
    return abbrev + fuzzyAll(words, c.name) || (words.every(w => c.help.toLowerCase().includes(w)) ? 1 : 0);
  };
  const draw = () => {
    const text = q.value.trim().toLowerCase();
    const words = text.split(/\s+/).filter(Boolean);
    const found = [];
    if (text) {
      for (const [k, r] of Object.entries(R)) {
        for (const o of peek(k) || []) {
          const n = String(r.name(o) || '');
          const sc = r.id(o) === text ? 2000 : fuzzyAll(words, n.toLowerCase());
          if (sc) found.push([sc, { kind: r.one, label: n || r.id(o), sub: r.id(o), run: () => { location.hash = `#/${k}/${encodeURIComponent(r.id(o))}`; } }]);
        }
      }
    }
    for (const c of all) {
      const sc = words.length ? score(c, words) : 1;
      if (sc) found.push([sc, { kind: groupLabel(c.group), label: c.name, sub: c.help, cmd: true, run: () => openForm(c.name) }]);
    }
    items = found.sort((a, b) => b[0] - a[0] || a[1].label.length - b[1].label.length).slice(0, 60).map(([, it]) => it);
    active = Math.min(active, Math.max(0, items.length - 1));
    clear(listEl, items.length ? items.map((it, i) => h('div', {
      class: 'opt' + (i === active ? ' active' : ''), role: 'option', 'aria-selected': String(i === active),
      onmousemove: () => { if (active !== i) { active = i; mark(); } }, onclick: () => go(it),
    }, icon(it.cmd ? 'terminal' : 'chevron'), h('div', { class: 'c' }, h('div', { class: it.cmd ? 'mono' : 'title-s' }, it.label), h('div', { class: 'body-s muted' }, it.sub)),
    h('span', { class: 'g' }, it.kind))) : h('div', { class: 'opt faint' }, 'No match'));
  };
  const mark = () => [...listEl.children].forEach((el, i) => el.classList.toggle('active', i === active));
  const go = it => { d.close(); it.run(); };
  q.addEventListener('input', () => { active = 0; draw(); });
  q.addEventListener('keydown', e => {
    if (e.key === 'ArrowDown') { e.preventDefault(); active = Math.min(active + 1, items.length - 1); mark(); listEl.children[active]?.scrollIntoView({ block: 'nearest' }); }
    if (e.key === 'ArrowUp') { e.preventDefault(); active = Math.max(active - 1, 0); mark(); listEl.children[active]?.scrollIntoView({ block: 'nearest' }); }
    if (e.key === 'Enter' && items[active]) { e.preventDefault(); go(items[active]); }
  });
  draw();
}
