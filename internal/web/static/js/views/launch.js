import { run } from '../api.js';
import { h, clear, btn, icon, sheet, field, input, textarea, toggle, combo, pickList, cliLine, snack, errSnack, bytes, short } from '../dom.js';
import { R, me, options } from '../resources.js';
import { watch, peek, refresh } from '../store.js';

const GiB = 1024 ** 3;
const unlimited = n => n == null || n < 0;

export function launch() {
  const v = { name: '', count: 1, image: null, flavor: null, networks: null, keypair: null, groups: null, bfv: false, size: '', dot: false,
    az: '', sgroup: '', userData: '', drive: false, props: [], description: '' };
  let imgFilter = '', flvFilter = '';
  const s = sheet({ title: 'Launch server', sub: 'Everything below is loaded already', full: true, onclose: () => unsubs.forEach(u => u()) });

  const steps = {};
  const step = (n, title) => {
    const num = h('span', { class: 'n' }, n);
    const pick = h('span', { class: 'pick' });
    steps[n] = { num, pick };
    return h('div', { class: 'step' }, num, h('h3', { class: 'title-m' }, title), pick);
  };
  const mark = (n, done, text) => { steps[n].num.classList.toggle('done', !!done); clear(steps[n].pick, text || ''); };

  const nameIn = input({ placeholder: 'web-1', oninput: e => { v.name = e.target.value.trim(); nameF.hint(); update(); } });
  const nameF = field('Name', nameIn, { required: true });
  const countIn = input({ type: 'number', value: '1', min: 1, oninput: e => { v.count = Math.max(1, parseInt(e.target.value) || 1); drawFlavors(); update(); } });

  const search = (what, set) => h('label', { class: 'filter' }, icon('search'),
    h('input', { type: 'search', placeholder: `Filter ${what}`, 'aria-label': `Filter ${what}`, oninput: e => set(e.target.value.trim().toLowerCase()) }));
  const bar = (...kids) => h('div', { class: 'toolbar' }, ...kids);
  const cards = h('div', { class: 'cards', role: 'listbox', 'aria-label': 'Images' });
  const bfvSize = input({ type: 'number', min: 1, placeholder: 'GiB', oninput: e => { v.size = e.target.value; update(); } });
  const bfvBox = h('div', { class: 'row2', hidden: true }, field('Volume size (GiB)', bfvSize),
    h('div', { class: 'field' }, h('div', { class: 'lbl' }, ' '), toggle('Delete the volume with the server', false, x => { v.dot = x; update(); })));

  const flavorBody = h('tbody');
  const flavors = h('div', { class: 'flavors' }, h('table', { class: 'data' },
    h('thead', null, h('tr', null, ['Name', 'vCPUs', 'RAM', 'Disk', ''].map((t, i) => h('th', { class: i && i < 4 ? 'num' : '' }, t)))), flavorBody));

  const mine = o => !o.project_id || o.project_id === me.projectId;
  const netPick = pickList({
    multi: true, what: 'networks', loading: () => !peek('networks'), onchange: x => { v.networks = x; update(); },
    options: () => (peek('networks') || []).filter(n => mine(n) || n.shared || n['router:external'])
      .map(n => ({ value: n.id, label: n.name || short(n.id), sub: n.id, meta: n['router:external'] ? 'External' : n.shared ? 'Shared' : '' })),
  });
  const sgPick = pickList({
    multi: true, what: 'security groups', loading: () => !peek('secgroups'), onchange: x => { v.groups = x; update(); },
    options: () => (peek('secgroups') || []).filter(mine).map(g => ({ value: g.id, label: g.name || short(g.id), sub: g.description || g.id })),
  });
  const keyPick = pickList({
    what: 'keypairs', none: 'None', loading: () => !peek('keypairs'), onchange: x => { v.keypair = x; update(); },
    options: () => (peek('keypairs') || []).map(k => ({ value: k.name, label: k.name, sub: k.fingerprint || '', meta: k.type || 'ssh' })),
  });
  const azPick = pickList({ what: 'zones', none: 'Any', onchange: x => { v.az = x; update(); }, options: () => (peek('azs') || []).map(z => ({ value: z, label: z })) });
  const sgroupPick = pickList({ what: 'server groups', none: 'None', onchange: x => { v.sgroup = x; update(); }, options: () => options('servergroups') });

  const line = cliLine();
  const launchBtn = btn('Launch', () => submit(), { kind: 'filled', ico: 'run' });

  clear(s.body,
    step(1, 'Name'),
    h('div', { class: 'row2' }, nameF, field('Count', countIn)),
    step(2, 'Image'),
    bar(search('images', q => { imgFilter = q; drawImages(); }), h('div', { class: 'grow' }),
      toggle('Boot from a new volume', false, x => { v.bfv = x; bfvBox.hidden = !x; drawFlavors(); update(); })),
    cards, bfvBox,
    step(3, 'Flavor'), bar(search('flavors', q => { flvFilter = q; drawFlavors(); })), flavors,
    step(4, 'Networks'), netPick,
    step(5, 'Access'),
    h('div', { class: 'form' }, field('Keypair', keyPick, { hint: 'Used to log in with SSH; create one in Compute › Keypairs' }), field('Security groups', sgPick)),
    h('details', { class: 'more' }, h('summary', null, icon('chevron'), 'Advanced'),
      h('div', { class: 'form' },
        h('div', { class: 'row2' }, field('Availability zone', azPick), field('Server group', sgroupPick)),
        field('User data', textarea({ placeholder: '#cloud-config', rows: 6, oninput: e => { v.userData = e.target.value; update(); } }), { hint: 'cloud-init script or config, sent as --user-data' }),
        field('Properties', combo({ multi: true, placeholder: 'key=value, then Enter', onchange: x => { v.props = x; update(); } })),
        field('Description', input({ oninput: e => { v.description = e.target.value; update(); } })),
        toggle('Use a config drive', false, x => { v.drive = x; update(); }))));
  s.foot(line, h('div', { class: 'acts' }, h('div', { class: 'grow' }), btn('Cancel', () => s.close(), { kind: 'text' }), launchBtn));

  const image = () => (peek('images') || []).find(i => i.id === v.image);
  const flavor = () => (peek('flavors') || []).find(f => f.id === v.flavor);

  function drawImages() {
    const all = (peek('images') || []).filter(i => i.status === 'active');
    if (!peek('images')) { clear(cards, h('div', { class: 'faint' }, 'Loading images…')); return; }
    const shown = all.filter(i => !imgFilter || `${i.name} ${i.os_distro || ''} ${i.os_version || ''} ${i.id}`.toLowerCase().includes(imgFilter))
      .sort((a, b) => String(a.name).localeCompare(String(b.name), undefined, { numeric: true }));
    if (!all.length) { clear(cards, h('div', { class: 'faint' }, 'No active image')); return; }
    clear(cards, shown.map(i => h('button', {
      type: 'button', class: 'card', 'aria-pressed': String(i.id === v.image), title: i.id,
      onclick: () => { v.image = i.id; if (v.bfv && !v.size) suggestSize(); drawImages(); drawFlavors(); update(); },
    }, h('span', { class: 'title-s' }, i.name || short(i.id)),
    h('span', { class: 'body-s muted' }, [[i.os_distro, i.os_version].filter(Boolean).join(' '), bytes(i.size)].filter(Boolean).join(' · ') || i.disk_format))));
    if (!shown.length) clear(cards, h('div', { class: 'faint' }, 'No image matches'));
  }

  function suggestSize() {
    const i = image(), f = flavor();
    const n = Math.max(i?.min_disk || 0, f?.disk || 0, Math.ceil((i?.virtual_size || i?.size || 0) / GiB), 1);
    bfvSize.value = v.size = String(n);
  }

  function why(f) {
    const i = image();
    const lim = peek('limits.compute') || {};
    const need = [];
    if (i?.min_ram && f.ram < i.min_ram) need.push(`image needs ${bytes(i.min_ram * 1048576)} RAM`);
    if (i?.min_disk && !v.bfv && f.disk && f.disk < i.min_disk) need.push(`image needs ${i.min_disk} GiB disk`);
    const left = (max, used) => unlimited(max) ? Infinity : max - (used || 0);
    if (f.vcpus * v.count > left(lim.maxTotalCores, lim.totalCoresUsed)) need.push('over the vCPU quota');
    else if (f.ram * v.count > left(lim.maxTotalRAMSize, lim.totalRAMUsed)) need.push('over the RAM quota');
    return need.join(', ');
  }

  function drawFlavors() {
    const all = peek('flavors');
    if (!all) { clear(flavorBody, h('tr', null, h('td', { colspan: 5, class: 'faint' }, 'Loading flavors…'))); return; }
    if (v.flavor && why(flavor() || {})) v.flavor = null;
    const match = f => f.id === v.flavor || !flvFilter ||
      `${f.name} ${f.vcpus} vcpu ${bytes(f.ram * 1048576)} ${f.disk} gib ${f.id}`.toLowerCase().includes(flvFilter);
    const shown = all.filter(match);
    if (!shown.length) { clear(flavorBody, h('tr', null, h('td', { colspan: 5, class: 'faint' }, 'No flavor matches'))); return; }
    clear(flavorBody, shown.map(f => {
      const reason = why(f);
      const choose = () => { if (reason) return; v.flavor = f.id; if (v.bfv && !v.size) suggestSize(); drawFlavors(); update(); };
      return h('tr', {
        class: 'row' + (reason ? ' disabled' : ''), tabindex: reason ? -1 : 0, 'aria-pressed': String(f.id === v.flavor), 'aria-disabled': reason ? 'true' : null,
        title: reason || null, onclick: choose, onkeydown: e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); choose(); } },
      }, h('td', null, f.name), h('td', { class: 'num' }, f.vcpus), h('td', { class: 'num' }, bytes(f.ram * 1048576)),
      h('td', { class: 'num' }, f.disk ? `${f.disk} GiB` : '—'), h('td', { class: 'body-s faint' }, reason));
    }));
  }

  function drawNets() {
    if (v.networks == null && peek('networks')) {
      const own = (peek('networks') || []).filter(n => mine(n) && !n['router:external']);
      v.networks = own.length === 1 ? [own[0].id] : [];
    }
    netPick.set(v.networks || []);
  }

  function drawGroups() {
    if (v.groups == null && peek('secgroups')) v.groups = (peek('secgroups') || []).filter(g => mine(g) && g.name === 'default').map(g => g.id);
    sgPick.set(v.groups || []);
  }

  function drawKeys() {
    const keys = peek('keypairs') || [];
    if (v.keypair == null && peek('keypairs')) v.keypair = keys.length === 1 ? keys[0].name : '';
    keyPick.set(v.keypair || '');
  }

  function drawAZ() { azPick.refresh(); }

  const nameOf = (key, id) => { const o = (peek(key) || []).find(x => x.id === id); return o ? R[key].name(o) : id; };
  const uniq = (key, id) => { const n = nameOf(key, id); return (peek(key) || []).filter(x => R[key].name(x) === n).length === 1 ? n : id; };

  function argv(display) {
    const a = ['server', 'create', v.name || '<name>'];
    if (v.flavor) a.push('--flavor', uniq('flavors', v.flavor));
    if (v.image) a.push('--image', uniq('images', v.image));
    if (v.bfv && v.size) a.push('--boot-from-volume', v.size);
    if (v.bfv && v.dot) a.push('--delete-on-termination');
    for (const n of v.networks || []) a.push('--network', uniq('networks', n));
    if (v.networks && !v.networks.length && peek('networks')?.length) a.push('--no-network');
    if (v.keypair) a.push('--keypair', v.keypair);
    for (const g of v.groups || []) a.push('--security-group', uniq('secgroups', g));
    if (v.groups && !v.groups.length) a.push('--no-security-group');
    if (v.az) a.push('--availability-zone', v.az);
    if (v.sgroup) a.push('--server-group', v.sgroup);
    if (v.drive) a.push('--use-config-drive');
    for (const p of v.props) a.push('--property', p);
    if (v.description) a.push('--description', v.description);
    if (v.count > 1) a.push('--min', String(v.count), '--max', String(v.count));
    if (display && v.userData) a.push('--user-data', '<file>');
    return a;
  }

  function update() {
    line.set(argv(true));
    const i = image(), f = flavor();
    mark(1, v.name, v.count > 1 ? `${v.count} servers` : '');
    mark(2, i, i ? i.name + (v.bfv ? ` on a ${v.size || '?'} GiB volume` : '') : '');
    mark(3, f, f ? `${f.name} · ${f.vcpus} vCPU · ${bytes(f.ram * 1048576)}` : '');
    mark(4, v.networks?.length, (v.networks || []).map(n => nameOf('networks', n)).join(', '));
    mark(5, v.keypair || v.groups?.length, [v.keypair, (v.groups || []).map(g => nameOf('secgroups', g)).join(', ')].filter(Boolean).join(' · '));
    launchBtn.disabled = !(v.name && v.image && v.flavor);
  }

  async function submit() {
    if (!v.name) { nameF.hint('Required', true); nameIn.focus(); return; }
    launchBtn.disabled = true;
    try {
      await run(argv(false), v.userData ? { 'user-data': v.userData } : undefined);
      s.close();
      snack(v.count > 1 ? `Launching ${v.count} servers` : `Launching ${v.name}`);
      if (!location.hash.startsWith('#/servers')) location.hash = '#/servers';
      refresh('servers', 'limits.compute', 'ports', 'volumes');
    } catch (e) {
      errSnack(e);
      launchBtn.disabled = false;
    }
  }

  const unsubs = [
    watch('images', drawImages), watch('flavors', drawFlavors), watch('networks', drawNets), watch('secgroups', drawGroups),
    watch('keypairs', drawKeys), watch('azs', drawAZ), watch('limits.compute', drawFlavors), watch('servergroups', () => sgroupPick.refresh()),
  ].concat(['images', 'flavors', 'networks', 'secgroups', 'keypairs'].map(k => watch(k, update)));
  drawImages(); drawFlavors(); drawNets(); drawGroups(); drawKeys(); drawAZ(); update();
  requestAnimationFrame(() => nameIn.focus());
}
