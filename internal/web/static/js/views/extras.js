import { run, listAll } from '../api.js';
import { h, clear, btn, iconBtn, snack, errSnack, confirm, status, short, cell } from '../dom.js';
import { nameOf } from '../resources.js';
import { peek, refresh, watch } from '../store.js';
import { openForm } from './commands.js';

const section = (title, ...tail) => h('div', { class: 'section' }, h('h3', { class: 'title-m' }, title), ...tail);
const table = (rows, cols) => rows.length
  ? h('table', { class: 'data' }, h('thead', null, h('tr', null, cols.map(c => h('th', { class: c.cls || '' }, c.t)))),
    h('tbody', null, rows.map(r => h('tr', null, cols.map(c => h('td', { class: c.cls || '' }, cell(c.v(r), c.t)))))))
  : null;

async function del(argv, what, keys) {
  if (!await confirm({ title: `Delete ${what}?`, text: 'This cannot be undone.' })) return;
  try { await run(argv); snack(`Deleted ${what}`); } catch (e) { errSnack(e); }
  refresh(...keys);
}

const ports = r => {
  if (r.protocol == null) return 'Any';
  if (r.port_range_min == null) return '';
  return r.port_range_min === r.port_range_max ? String(r.port_range_min) : `${r.port_range_min}–${r.port_range_max}`;
};

export const extras = {
  secgroups(id, get, el) {
    const rules = h('div');
    clear(el, section('Rules', btn('Add rule', () => openForm('security group rule create', { group: id }), { kind: 'text', ico: 'plus' })), rules);
    const update = o => {
      const rs = [...(o?.security_group_rules || [])].sort((a, b) => a.direction.localeCompare(b.direction) || (a.port_range_min ?? 0) - (b.port_range_min ?? 0));
      clear(rules, table(rs, [
        { t: 'Direction', v: r => r.direction === 'ingress' ? 'In' : 'Out' },
        { t: 'Type', v: r => r.ethertype },
        { t: 'Protocol', v: r => r.protocol || 'Any' },
        { t: 'Ports', v: ports },
        { t: 'Remote', v: r => r.remote_ip_prefix || (r.remote_group_id ? nameOf('secgroups', r.remote_group_id) : 'Any') },
        { t: '', cls: 'acts', v: r => iconBtn('trash', 'Delete rule', () => del(['security', 'group', 'rule', 'delete', r.id], 'this rule', ['secgroups']), true) },
      ]) || h('div', { class: 'faint' }, 'No rule: nothing is allowed'));
    };
    update(get());
    return { update };
  },

  networks(id, get, el) {
    const subs = h('div');
    clear(el, section('Subnets', btn('Add subnet', () => openForm('subnet create', { '--network': get()?.name || id }), { kind: 'text', ico: 'plus' })), subs);
    const draw = () => {
      const list = (peek('subnets') || []).filter(s => s.network_id === id);
      clear(subs, table(list, [
        { t: 'Name', v: s => s.name || short(s.id) },
        { t: 'CIDR', v: s => h('span', { class: 'mono' }, s.cidr) },
        { t: 'Gateway', v: s => s.gateway_ip || '' },
        { t: 'DHCP', v: s => s.enable_dhcp ? 'Yes' : 'No' },
      ]) || h('div', { class: 'faint' }, 'No subnet'));
    };
    const unsub = watch('subnets', draw);
    return { update: draw, close: unsub };
  },

  routers(id, get, el) {
    const ifs = h('div');
    clear(el, section('Interfaces', btn('Add subnet', () => openForm('router add subnet', { router: id }), { kind: 'text', ico: 'plus' })), ifs);
    const draw = () => {
      const list = (peek('ports') || []).filter(p => p.device_id === id && p.device_owner !== 'network:router_gateway');
      const sub = sid => (peek('subnets') || []).find(s => s.id === sid);
      clear(ifs, table(list, [
        { t: 'Subnet', v: p => p.fixed_ips?.map(i => sub(i.subnet_id)?.name || short(i.subnet_id)).join(', ') },
        { t: 'Address', v: p => h('span', { class: 'mono' }, p.fixed_ips?.map(i => i.ip_address).join(', ')) },
        { t: 'Status', v: p => status(p.status) },
        { t: '', cls: 'acts', v: p => iconBtn('close', 'Remove interface', () =>
          del(['router', 'remove', 'subnet', id, p.fixed_ips[0].subnet_id], 'this interface', ['ports', 'routers']), true) },
      ]) || h('div', { class: 'faint' }, 'No interface'));
    };
    const unsubs = [watch('ports', draw), watch('subnets', draw)];
    return { update: draw, close: () => unsubs.forEach(u => u()) };
  },

  zones(id, get, el) {
    const recs = h('div', { class: 'faint' }, 'Loading records…');
    let timer = 0, closed = false;
    clear(el, section('Records', btn('Add record', () => openForm('recordset create', { zone: id }), { kind: 'text', ico: 'plus' })), recs);
    const load = async () => {
      clearTimeout(timer);
      try {
        const list = await listAll('dns', `/zones/${id}/recordsets`, 'recordsets');
        if (closed) return;
        clear(recs, table(list, [
          { t: 'Name', v: r => r.name },
          { t: 'Type', v: r => r.type },
          { t: 'Records', v: r => h('span', { class: 'mono' }, (r.records || []).join(', ')) },
          { t: 'Status', v: r => status(r.status) },
          { t: '', cls: 'acts', v: r => !['SOA', 'NS'].includes(r.type) && iconBtn('trash', 'Delete record', () =>
            del(['recordset', 'delete', id, r.id], `${r.type} ${r.name}`, []).then(load), true) },
        ]) || h('div', { class: 'faint' }, 'No record'));
        if (list.some(r => r.status === 'PENDING')) timer = setTimeout(load, 3000);
      } catch (e) { clear(recs, h('div', { class: 'faint' }, e.message)); }
    };
    load();
    return { update: () => {}, close: () => { closed = true; clearTimeout(timer); } };
  },

  keypairs(id, get, el) {
    const box = h('div');
    clear(el, box);
    const update = o => { if (o?.public_key) clear(box, section('Public key', btn('Copy', () => navigator.clipboard?.writeText(o.public_key).then(() => snack('Copied')), { kind: 'text', ico: 'copy' })), h('pre', { class: 'out' }, o.public_key)); };
    update(get());
    return { update };
  },
};

