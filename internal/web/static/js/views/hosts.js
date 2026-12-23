import { listAll, os } from '../api.js';
import { h, clear, btn, iconBtn, confirm, status, kv, bytes, pretty } from '../dom.js';
import { me, nameOf, upDown, migrating, gib } from '../resources.js';
import { watch } from '../store.js';
import { openForm } from './commands.js';
import { act, section, table, contents, when, faint, link, poller } from './parts.js';

const LABEL = { VCPU: 'vCPUs', MEMORY_MB: 'RAM', DISK_GB: 'Disk' };
const UNIT = { MEMORY_MB: n => bytes(n * 1048576), DISK_GB: gib };

export function hypervisors(id, get, el) {
  const facts = h('div');
  const usage = h('div', null, faint('Loading usage…'));
  const servers = h('div', null, faint('Loading servers…'));
  const placed = me.services.includes('placement');
  clear(el, facts, placed && [section('Usage'), usage], section('Servers'), servers);
  const pollers = [];
  // Nova no longer reports the capacity: it comes from the resource provider, which has the same UUID.
  if (placed) {
    pollers.push(poller(usage, () => Promise.all([
      os.get('placement', `/resource_providers/${id}/inventories`), os.get('placement', `/resource_providers/${id}/usages`),
    ]), ([inv, use]) => {
      clear(usage, table(Object.entries(inv.inventories || {}), [
        { t: 'Resource', v: ([k]) => LABEL[k] || k },
        { t: 'Used', v: ([k]) => (UNIT[k] || String)(use.usages?.[k] ?? 0), cls: 'num' },
        { t: 'Capacity', v: ([k, i]) => (UNIT[k] || String)(Math.floor((i.total - i.reserved) * i.allocation_ratio)), cls: 'num' },
        { t: 'Physical', v: ([k, i]) => (UNIT[k] || String)(i.total), cls: 'num' },
        { t: 'Ratio', v: ([, i]) => i.allocation_ratio, cls: 'num' },
      ]) || faint('No inventory'));
    }));
  }
  let started = false;
  const update = o => {
    if (!o) return;
    clear(facts, kv({
      State: upDown(o.state), Status: status(o.status), 'Disabled reason': o.service?.disabled_reason, Host: o.service?.host,
      Type: [o.hypervisor_type, o.hypervisor_version].filter(Boolean).join(' '), Address: o.host_ip, Uptime: o.uptime,
    }, { order: ['State', 'Status', 'Disabled reason', 'Host', 'Type', 'Address', 'Uptime'] }));
    if (started || !o.service?.host) return;
    started = true;
    pollers.push(poller(servers, () => listAll('compute', '/servers/detail', 'servers', { all_tenants: 'true', host: o.service.host, node: o.hypervisor_hostname }), list => {
      clear(servers, table(list, [
        { t: 'Name', v: s => link('servers', s.id, s.name || s.id) },
        { t: 'Status', v: s => status(s.status, s['OS-EXT-STS:task_state']) },
        { t: 'Project', v: s => nameOf('projects', s.tenant_id) },
        { t: 'Flavor', v: s => s.flavor?.original_name },
      ]) || faint('No server'));
    }));
  };
  update(get());
  return { update, close: () => pollers.forEach(p => p.close()) };
}

export function computesvcs(id, get, el) {
  const facts = h('div');
  const actions = contents();
  clear(el, facts);
  const set = (...flags) => ['compute', 'service', 'set', get().host, get().binary, ...flags];
  const keys = ['computesvcs', 'hypervisors'];
  const update = o => {
    if (!o) return;
    clear(actions,
      o.status === 'enabled'
        ? btn('Disable', () => openForm('compute service set', { host: o.host, service: o.binary, '--disable': true, '--disable-reason': '' }), { ico: 'pause' })
        : btn('Enable', () => act(set('--enable'), `Enabled ${o.binary} on ${o.host}`, keys), { ico: 'play' }),
      o.forced_down
        ? btn('Unset forced down', () => act(set('--up'), `${o.host} is no longer forced down`, keys), { ico: 'check' })
        : btn('Force down', async () => {
          if (await confirm({ title: `Force down ${o.binary} on ${o.host}?`, text: 'Nova then considers this host dead and lets its servers be evacuated. Only do it once the host is really off.', ok: 'Force down' })) act(set('--down'), `${o.host} is forced down`, keys);
        }, { ico: 'stop' }));
    clear(facts, kv({
      State: upDown(o.state, o.forced_down), Status: status(o.status), 'Disabled reason': o.disabled_reason, Host: o.host, Zone: o.zone, 'Last seen': when(o.updated_at),
    }, { order: ['State', 'Status', 'Disabled reason', 'Host', 'Zone', 'Last seen'] }));
  };
  update(get());
  return { actions, update };
}

export function aggregates(id, get, el) {
  const hosts = h('div');
  clear(el, section('Hosts', btn('Add host', () => openForm('aggregate add host', { aggregate: id }), { kind: 'text', ico: 'plus' })), hosts);
  const update = o => o && clear(hosts, table(o.hosts || [], [
    { t: 'Host', v: x => x },
    { t: '', cls: 'acts', v: x => iconBtn('close', 'Remove host', async () => {
      if (await confirm({ title: `Remove ${x} from ${o.name}?`, text: 'Its servers keep running.', ok: 'Remove' })) act(['aggregate', 'remove', 'host', id, x], `Removed ${x}`, ['aggregates']);
    }, true) },
  ]) || faint('No host'));
  update(get());
  return { update };
}

export function computemigs(id, get, el) {
  const facts = h('div');
  const actions = contents();
  clear(el, facts);
  const update = o => {
    if (!o) return;
    clear(actions, o.migration_type === 'live-migration' && migrating(o) && btn('Abort', async () => {
      if (await confirm({ title: 'Abort this live migration?', text: `The server stays on ${o.source_compute}.`, ok: 'Abort' })) act(['server', 'migration', 'abort', o.instance_uuid, o.uuid], 'Aborting the migration', ['computemigs']);
    }, { ico: 'stop' }));
    clear(facts, kv({
      Status: status(o.status), Type: pretty(o.migration_type || ''), Server: link('servers', o.instance_uuid, nameOf('servers', o.instance_uuid)),
      From: o.source_compute, To: o.dest_compute, Created: when(o.created_at), Updated: when(o.updated_at),
    }, { order: ['Status', 'Type', 'Server', 'From', 'To', 'Created', 'Updated'] }));
  };
  const unsub = watch('servers', () => update(get()));
  return { actions, update, close: unsub };
}
