import { run, os, listAll } from '../api.js';
import { h, clear, btn, iconBtn, sheet, snack, errSnack, confirm, copy, status, short, cell, kv } from '../dom.js';
import { nameOf, isLive, wfState, utc } from '../resources.js';
import { peek, refresh, watch } from '../store.js';
import { openForm } from './commands.js';
import { workflowForm, runForm, prettyJSON } from './workflow.js';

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

const contents = () => h('div', { style: { display: 'contents' } });
const when = s => s ? new Date(utc(s)).toLocaleString() : '';
const faint = text => h('div', { class: 'faint' }, text);
const link = (key, id, label) => h('a', { href: `#/${key}/${encodeURIComponent(id)}` }, label);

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

  workflows(id, get, el, reload) {
    const def = h('pre', { class: 'out' }, 'Loading…');
    const execs = h('div', null, faint('Loading executions…'));
    const edit = btn('Edit', () => workflowForm(get(), reload), { ico: 'edit', disabled: true });
    const actions = contents();
    clear(actions, btn('Run', () => runForm(get() || { id }), { kind: 'filled', ico: 'play' }), edit);
    clear(el, section('Definition', btn('Copy', () => copy(get()?.definition || ''), { kind: 'text', ico: 'copy' })), def, section('Latest executions'), execs);
    let closed = false;
    listAll('workflow', '/executions', 'executions', {
      workflow_id: id, limit: 10, sort_keys: 'created_at', sort_dirs: 'desc', fields: 'id,state,description,created_at',
    }, 1).then(list => !closed && clear(execs, table(list, [
      { t: 'Execution', v: x => link('executions', x.id, h('span', { class: 'mono' }, x.id)) },
      { t: 'State', v: x => wfState(x.state) },
      { t: 'Description', v: x => x.description },
      { t: 'Created', v: x => when(x.created_at) },
    ]) || faint('Never executed')), e => clear(execs, faint(e.message)));
    const update = o => {
      if (o?.definition == null) return;
      edit.disabled = false;
      if (def.textContent !== o.definition) def.textContent = o.definition;
    };
    update(get());
    return { actions, update, close: () => { closed = true; } };
  },

  executions(id, get, el, reload) {
    const actions = contents();
    const facts = h('div');
    const output = h('pre', { class: 'out' });
    const input = h('pre', { class: 'out' });
    const tasks = h('div', null, faint('Loading tasks…'));
    clear(el, facts, section('Output', btn('Copy', () => copy(output.textContent), { kind: 'text', ico: 'copy' })), output,
      section('Tasks'), tasks, section('Input'), input);
    let last, timer = 0, closed = false, loading = false;

    const setState = async (state, msg) => {
      try { await run(['workflow', 'execution', 'update', id, '--state', state]); snack(msg); } catch (e) { errSnack(e); }
      refresh('executions');
      load();
    };
    const drawActions = o => {
      const live = isLive(o.state), paused = o.state === 'PAUSED';
      clear(actions,
        live && btn('Pause', () => setState('PAUSED', 'Pausing the execution'), { ico: 'pause' }),
        paused && btn('Resume', () => setState('RUNNING', 'Resuming the execution'), { ico: 'play' }),
        (live || paused) && btn('Cancel execution', () => setState('CANCELLED', 'Cancelling the execution'), { ico: 'stop' }),
        !live && !paused && btn('Run again', () => runForm({ id: o.workflow_id, name: o.workflow_name }, get().input), { ico: 'play' }));
    };
    const showResult = async t => {
      try {
        const full = await os.get('workflow', `/tasks/${t.id}`);
        const s = sheet({ title: t.name, sub: `task · ${t.id}`, wide: true });
        clear(s.body, section('Result'), h('pre', { class: 'out' }, prettyJSON(full.result) || '—'),
          section('Published'), h('pre', { class: 'out' }, prettyJSON(full.published) || '—'),
          full.state_info && [section('State info'), h('pre', { class: 'out' }, full.state_info)]);
      } catch (e) { errSnack(e); }
    };
    // The list only has the state: reload the execution to get its output.
    async function load() {
      if (loading || closed) return;
      loading = true;
      clearTimeout(timer);
      try {
        await reload();
        const list = await listAll('workflow', '/tasks', 'tasks', {
          workflow_execution_id: id, sort_keys: 'created_at', sort_dirs: 'asc', fields: 'id,name,state,started_at,finished_at',
        });
        if (closed) return;
        clear(tasks, table(list, [
          { t: 'Task', v: t => t.name },
          { t: 'State', v: t => wfState(t.state) },
          { t: 'Started', v: t => when(t.started_at) },
          { t: 'Finished', v: t => when(t.finished_at) },
          { t: '', cls: 'acts', v: t => iconBtn('log', 'Show result', () => showResult(t), true) },
        ]) || faint('No task'));
      } catch (e) {
        if (!closed) clear(tasks, faint(e.message));
      } finally {
        loading = false;
        if (!closed && isLive(get()?.state)) timer = setTimeout(load, 3000);
      }
    }
    const update = o => {
      if (!o) return;
      clear(facts, kv({
        State: wfState(o.state), 'State info': o.state_info, Workflow: link('workflows', o.workflow_id, o.workflow_name),
        Description: o.description, Created: when(o.created_at), Updated: when(o.updated_at),
      }, { order: ['State', 'State info', 'Workflow', 'Description', 'Created', 'Updated'] }));
      output.textContent = prettyJSON(o.output) || (isLive(o.state) ? 'Not finished yet' : '—');
      input.textContent = prettyJSON(o.input) || '—';
      if (o.state !== last) { last = o.state; drawActions(o); load(); }
    };
    update(get());
    return { actions, update, close: () => { closed = true; clearTimeout(timer); } };
  },
};
