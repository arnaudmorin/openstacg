import { listAll } from '../api.js';
import { h, clear, btn, iconBtn, status, kv, tone, pretty, short } from '../dom.js';
import { nameOf } from '../resources.js';
import { peek, refresh, watch } from '../store.js';
import { openForm } from './commands.js';
import { section, table, del, contents, when, faint, poller } from './parts.js';

const SVC = 'load-balancer';
const LB = ['loadbalancer'];
const label = o => o.name || short(o.id);
const states = [
  { t: 'Operating', v: o => status(o.operating_status) },
  { t: 'Provisioning', v: o => status(o.provisioning_status) },
];

export function lbs(id, get, el) {
  const facts = h('div');
  const listeners = h('div', null, faint('Loading listeners…'));
  const pools = contents();
  const actions = contents();
  // The pickers of the forms cache these lists.
  const again = () => { refresh('listeners', 'pools', 'healthmons', 'lbs'); tree.reload(); };
  const add = (text, name, preset) => btn(text, () => openForm(name, preset, again), { kind: 'text', ico: 'plus' });
  const drop = (argv, what) => iconBtn('trash', `Delete ${what}`, () => del([...LB, ...argv], what, []).then(again), true);
  const edit = (name, preset) => iconBtn('edit', 'Edit', () => openForm(name, preset, again), true);

  clear(el, facts, section('Listeners', add('Add listener', 'loadbalancer listener create', { loadbalancer: id })), listeners, pools);

  const tree = poller(listeners, async () => {
    const [ls, ps, hms] = await Promise.all([
      listAll(SVC, '/lbaas/listeners', 'listeners', { loadbalancer_id: id }),
      listAll(SVC, '/lbaas/pools', 'pools', { loadbalancer_id: id }),
      listAll(SVC, '/lbaas/healthmonitors', 'healthmonitors'),
    ]);
    const members = await Promise.all(ps.map(p => listAll(SVC, `/lbaas/pools/${p.id}/members`, 'members')));
    return { ls, ps: ps.map((p, i) => ({ ...p, members: members[i], hm: hms.find(m => m.id === p.healthmonitor_id) })) };
  }, ({ ls, ps }) => {
    clear(listeners, table(ls, [
      { t: 'Name', v: label },
      { t: 'Protocol', v: l => `${l.protocol} ${l.protocol_port}` },
      { t: 'Default pool', v: l => l.default_pool_id && label(ps.find(p => p.id === l.default_pool_id) || { id: l.default_pool_id }) },
      ...states,
      { t: '', cls: 'acts', v: l => [edit('loadbalancer listener set', { listener: l.id }), drop(['listener', 'delete', l.id], `listener ${label(l)}`)] },
    ]) || faint('No listener: nothing is served yet'));
    clear(pools, section('Pools', add('Add pool', 'loadbalancer pool create', ls.length === 1 && !ls[0].default_pool_id
      ? { '--listener': ls[0].id, '--protocol': ls[0].protocol, '--lb-algorithm': 'ROUND_ROBIN' }
      : { '--loadbalancer': id, '--lb-algorithm': 'ROUND_ROBIN' })), !ps.length && faint('No pool'), ps.map(pool));
    const all = [...ls, ...ps, ...ps.flatMap(p => [...p.members, p.hm].filter(Boolean))];
    // Slower once settled: the health of the members keeps changing.
    return all.some(o => tone(o.provisioning_status) === 'busy') ? 3000 : 15000;
  });

  const pool = p => h('div', { class: 'group' },
    h('div', { class: 'group-head' }, h('span', { class: 'title-s' }, label(p)),
      h('span', { class: 'muted' }, `${p.protocol} · ${pretty(p.lb_algorithm)}`), status(p.operating_status),
      tone(p.provisioning_status) !== 'ok' && status(p.provisioning_status), h('div', { class: 'grow' }),
      add('Add member', 'loadbalancer member create', { pool: p.id }),
      edit('loadbalancer pool set', { pool: p.id }), drop(['pool', 'delete', p.id], `pool ${label(p)}`)),
    table(p.members, [
      { t: 'Member', v: label },
      { t: 'Address', v: m => `${m.address}:${m.protocol_port}` },
      { t: 'Weight', v: m => m.weight, cls: 'num' },
      ...states,
      { t: '', cls: 'acts', v: m => [edit('loadbalancer member set', { pool: p.id, member: m.id }), drop(['member', 'delete', p.id, m.id], `member ${label(m)}`)] },
    ]) || faint('No member'),
    h('div', { class: 'group-head' }, p.hm
      ? [h('span', { class: 'muted' }, 'Health monitor'), h('span', null, `${p.hm.type}${p.hm.url_path ? ' ' + p.hm.url_path : ''} every ${p.hm.delay} s`),
        tone(p.hm.provisioning_status) !== 'ok' && status(p.hm.provisioning_status), h('div', { class: 'grow' }),
        edit('loadbalancer healthmonitor set', { health_monitor: p.hm.id }), drop(['healthmonitor', 'delete', p.hm.id], 'this health monitor')]
      : [h('span', { class: 'muted' }, 'No health monitor: members are never checked'), h('div', { class: 'grow' }),
        add('Add health monitor', 'loadbalancer healthmonitor create', {
          pool: p.id, '--type': ['HTTP', 'HTTPS', 'TCP'].includes(p.protocol) ? p.protocol : 'TCP', '--delay': '5', '--timeout': '3', '--max-retries': '3',
        })]));

  const fip = o => (peek('fips') || []).find(f => f.port_id && f.port_id === o.vip_port_id)?.floating_ip_address;
  let last;
  const update = o => {
    if (!o) return;
    const ip = fip(o);
    clear(facts, kv({
      Operating: status(o.operating_status), Provisioning: status(o.provisioning_status), VIP: o.vip_address, 'Floating IP': ip,
      Subnet: nameOf('subnets', o.vip_subnet_id), Provider: o.provider, Description: o.description, Created: when(o.created_at),
    }, { order: ['Operating', 'Provisioning', 'VIP', 'Floating IP', 'Subnet', 'Provider', 'Description', 'Created'] }));
    clear(actions, peek('fips') && !ip && o.vip_port_id && btn('Floating IP', () => openForm('floating ip create', { '--port': o.vip_port_id }), { ico: 'plus' }));
    if (last && last !== o.provisioning_status) tree.reload();
    last = o.provisioning_status;
  };
  const unsubs = [watch('fips', () => update(get())), watch('subnets', () => update(get()))];
  update(get());
  return { actions, update, close: () => { unsubs.forEach(u => u()); tree.close(); } };
}
