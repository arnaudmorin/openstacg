import { listAll, os } from '../api.js';
import { h, clear, btn, iconBtn, status, kv, pretty, copy } from '../dom.js';
import { nameOf, gib } from '../resources.js';
import { peek, watch } from '../store.js';
import { openForm } from './commands.js';
import { section, table, del, contents, when, faint, link, poller } from './parts.js';

const SVC = 'shared-file-system';

export function shares(id, get, el) {
  const facts = h('div');
  const exports = h('div', null, faint('Loading export locations…'));
  const access = h('div', null, faint('Loading access rules…'));
  const snaps = h('div', null, faint('Loading snapshots…'));
  const actions = contents();
  let last;
  clear(actions, btn('Resize', () => openForm('share resize', { share: id, new_size: String(get()?.size ?? '') }), { ico: 'edit' }));
  clear(el, facts, section('Export locations'), exports,
    section('Access rules', btn('Add access', () => openForm('share access create', { share: id, access_type: 'ip', '--access-level': 'rw' }, () => rules.reload()), { kind: 'text', ico: 'plus' })), access,
    section('Snapshots', btn('Create snapshot', () => openForm('share snapshot create', { share: id }), { kind: 'text', ico: 'plus' })), snaps);

  const paths = poller(exports, () => os.get(SVC, `/shares/${id}/export_locations`), d => {
    clear(exports, table(d.export_locations || [], [
      { t: 'Path', v: x => h('span', { class: 'mono' }, x.path) },
      { t: 'Preferred', v: x => x.preferred ? 'Yes' : 'No' },
      { t: '', cls: 'acts', v: x => iconBtn('copy', 'Copy path', () => copy(x.path), true) },
    ]) || faint('No export location yet'));
  });
  const rules = poller(access, () => listAll(SVC, '/share-access-rules', 'access_list', { share_id: id }), list => {
    clear(access, table(list, [
      { t: 'Type', v: r => r.access_type },
      { t: 'Address', v: r => r.access_to },
      { t: 'Level', v: r => ({ rw: 'Read and write', ro: 'Read only' })[r.access_level] || r.access_level },
      { t: 'State', v: r => status(r.state) },
      { t: '', cls: 'acts', v: r => iconBtn('trash', 'Revoke access', () =>
        del(['share', 'access', 'delete', id, r.id], `access for ${r.access_to}`, ['shares']).then(() => rules.reload()), true) },
    ]) || faint('No access rule: nobody can mount this share'));
    return list.some(r => /^(queued_to|applying|denying)/.test(r.state)) && 3000;
  });
  const drawSnaps = () => {
    if (!peek('ssnaps')) return;
    clear(snaps, table(peek('ssnaps').filter(s => s.share_id === id), [
      { t: 'Name', v: s => link('ssnaps', s.id, s.name || s.id) },
      { t: 'Status', v: s => status(s.status) },
      { t: 'Created', v: s => when(s.created_at) },
    ]) || faint('No snapshot'));
  };
  const unsubs = [watch('ssnaps', drawSnaps), watch('sharenets', () => update(get()))];
  function update(o) {
    if (!o) return;
    clear(facts, kv({
      Status: status(o.status), Size: gib(o.size), Protocol: o.share_proto, Type: o.share_type_name, Network: o.share_network_id && link('sharenets', o.share_network_id, nameOf('sharenets', o.share_network_id)),
      Description: o.description, Created: when(o.created_at),
    }, { order: ['Status', 'Size', 'Protocol', 'Type', 'Network', 'Description', 'Created'] }));
    if (last && last !== o.status) paths.reload();
    last = o.status;
  }
  update(get());
  return { actions, update, close: () => { unsubs.forEach(u => u()); paths.close(); rules.close(); } };
}

export function ssnaps(id, get, el) {
  const facts = h('div');
  const actions = contents();
  clear(actions,
    btn('Create share', () => { const o = get() || {}; openForm('share create', { share_proto: o.share_proto || 'NFS', size: String(o.share_size ?? ''), '--snapshot-id': id }); }, { ico: 'plus' }),
    btn('Revert share', () => openForm('share revert', { snapshot: id }), { ico: 'back' }));
  clear(el, facts);
  const update = o => o && clear(facts, kv({
    Status: status(o.status), Share: link('shares', o.share_id, nameOf('shares', o.share_id)), Size: gib(o.share_size), Protocol: o.share_proto, Description: o.description, Created: when(o.created_at),
  }, { order: ['Status', 'Share', 'Size', 'Protocol', 'Description', 'Created'] }));
  const unsub = watch('shares', () => update(get()));
  return { actions, update, close: unsub };
}

export function sharenets(id, get, el, reload) {
  const subs = h('div');
  const again = () => reload().catch(() => {});
  clear(el, section('Subnets', btn('Add subnet', () => openForm('share network subnet create', { share_network: id }, again), { kind: 'text', ico: 'plus' })), subs);
  const update = o => clear(subs, table(o?.share_network_subnets || [], [
    { t: 'Network', v: s => nameOf('networks', s.neutron_net_id) || 'None' },
    { t: 'Subnet', v: s => nameOf('subnets', s.neutron_subnet_id) },
    { t: 'CIDR', v: s => s.cidr },
    { t: 'Type', v: s => s.network_type && pretty(s.network_type) },
    { t: 'Zone', v: s => s.availability_zone },
    { t: '', cls: 'acts', v: s => iconBtn('trash', 'Delete subnet', () => del(['share', 'network', 'subnet', 'delete', id, s.id], 'this subnet', ['sharenets']).then(again), true) },
  ]) || faint('No subnet'));
  const unsubs = [watch('networks', () => update(get())), watch('subnets', () => update(get()))];
  return { update, close: () => unsubs.forEach(u => u()) };
}
