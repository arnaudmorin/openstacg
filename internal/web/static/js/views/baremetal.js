import { listAll, run } from '../api.js';
import { h, clear, btn, iconBtn, errSnack, confirm, status, kv, value } from '../dom.js';
import { nameOf, nodeBusy } from '../resources.js';
import { refresh, watch } from '../store.js';
import { openForm } from './commands.js';
import { act, section, table, del, contents, faint, link, poller } from './parts.js';

// The next steps that make sense from each provision state; the others are under "More".
const STEPS = {
  enroll: ['manage'], manageable: ['provide', 'inspect'], available: ['manage'], active: ['undeploy'],
  'deploy failed': ['undeploy'], error: ['undeploy'], 'clean failed': ['manage'], 'inspect failed': ['manage'], 'adopt failed': ['manage'],
  rescue: ['unrescue'], 'clean wait': ['abort'], 'inspect wait': ['abort'],
};
const LABELS = { manage: 'Manage', provide: 'Make available', inspect: 'Inspect', undeploy: 'Undeploy', unrescue: 'Unrescue', abort: 'Abort' };

export function bmnodes(id, get, el) {
  const facts = h('div');
  const ports = h('div', null, faint('Loading ports…'));
  const checks = h('div', { hidden: true });
  const actions = contents();
  const node = (verb, msg) => act(['baremetal', 'node', ...verb.split(' '), id], msg, ['bmnodes']);
  const sure = (title, text, ok, verb, msg) => async () => { if (await confirm({ title, text, ok })) node(verb, msg); };
  const what = () => get()?.name || 'this node';

  const validate = btn('Validate', async () => {
    validate.disabled = true;
    try {
      const { data } = await run(['baremetal', 'node', 'validate', id]);
      clear(checks, table(data || [], Object.keys(data?.[0] || {}).map(k => ({ t: k, v: r => value(r[k], k) }))) || faint('Nothing to check'));
      checks.hidden = false;
    } catch (e) { errSnack(e); }
    validate.disabled = false;
  }, { kind: 'text', ico: 'check' });

  clear(el, facts,
    section('Ports', btn('Add port', () => openForm('baremetal port create', { '--node': id }, () => list.reload()), { kind: 'text', ico: 'plus' })), ports,
    section('Driver interfaces', validate), checks);

  const list = poller(ports, () => listAll('baremetal', '/ports/detail', 'ports', { node_uuid: id }), ps => {
    clear(ports, table(ps, [
      { t: 'Address', v: p => p.address },
      { t: 'PXE', v: p => p.pxe_enabled ? 'Yes' : 'No' },
      { t: 'Physical network', v: p => p.physical_network },
      { t: '', cls: 'acts', v: p => iconBtn('trash', 'Delete port', () => del(['baremetal', 'port', 'delete', p.uuid], `port ${p.address}`, ['bmports']).then(() => list.reload()), true) },
    ]) || faint('No port'));
  });

  let last;
  const drawActions = o => clear(actions,
    !nodeBusy(o) && [
      o.power_state === 'power off' && btn('Power on', () => node('power on', `Powering on ${what()}`), { ico: 'play' }),
      o.power_state === 'power on' && [
        btn('Power off', sure(`Power off ${what()}?`, 'The node is stopped without asking its operating system.', 'Power off', 'power off', `Powering off ${what()}`), { ico: 'stop' }),
        btn('Reboot', sure(`Reboot ${what()}?`, 'The node is restarted without asking its operating system.', 'Reboot', 'reboot', `Rebooting ${what()}`), { ico: 'reboot' }),
      ],
    ],
    // Ironic locks the node while its power changes.
    !o.target_power_state && (STEPS[o.provision_state] || []).map(v => btn(LABELS[v], v === 'undeploy'
      ? sure(`Undeploy ${what()}?`, 'Its instance is destroyed and its disks may be erased.', 'Undeploy', v, `Undeploying ${what()}`)
      : () => node(v, `${LABELS[v]}: ${what()}`), { ico: v === 'abort' ? 'stop' : 'run' })),
    o.maintenance
      ? btn('End maintenance', () => node('maintenance unset', `${what()} is out of maintenance`), { ico: 'check' })
      : btn('Maintenance', () => openForm('baremetal node maintenance set', { node: id }, () => refresh('bmnodes')), { ico: 'shield' }));

  const update = o => {
    if (!o) return;
    clear(facts, kv({
      Power: status(o.power_state, o.target_power_state), Provisioning: status(o.provision_state), Maintenance: o.maintenance ? o.maintenance_reason || 'Yes' : 'No',
      Driver: o.driver, 'Resource class': o.resource_class, Server: o.instance_uuid && link('servers', o.instance_uuid, nameOf('servers', o.instance_uuid)),
      Conductor: o.conductor, Properties: Object.entries(o.properties || {}).map(([k, v]) => `${k}=${v}`).join(', '), Description: o.description,
    }, { order: ['Power', 'Provisioning', 'Maintenance', 'Driver', 'Resource class', 'Server', 'Conductor', 'Properties', 'Description'] }));
    const now = [o.power_state, o.target_power_state, o.provision_state, o.maintenance].join('|');
    if (now !== last) { last = now; drawActions(o); }
  };
  const unsub = watch('servers', () => update(get()));
  update(get());
  return { actions, update, close: () => { unsub(); list.close(); } };
}
