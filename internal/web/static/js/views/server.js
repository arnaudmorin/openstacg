import { run } from '../api.js';
import { h, clear, btn, iconBtn, dialog, field, pickList, snack, errSnack, status, kv, copyable, bytes, tone } from '../dom.js';
import { R, nameOf, options, me } from '../resources.js';
import { peek, load, refresh, watch } from '../store.js';

async function act(argv, msg) {
  try {
    await run(argv);
    snack(msg);
  } catch (e) {
    errSnack(e);
  } finally {
    refresh('servers', 'fips', 'volumes', 'ports');
  }
}

function power(o) {
  const id = o.id, st = o.status, a = [];
  const b = (label, ico, argv, msg) => btn(label, () => act(argv, msg), { ico });
  if (st === 'SHUTOFF') a.push(b('Start', 'play', ['server', 'start', id], `Starting ${o.name}`));
  if (st === 'ACTIVE') {
    a.push(b('Stop', 'stop', ['server', 'stop', id], `Stopping ${o.name}`));
    a.push(b('Reboot', 'reboot', ['server', 'reboot', id], `Rebooting ${o.name}`));
  }
  if (st === 'ERROR') a.push(b('Hard reboot', 'reboot', ['server', 'reboot', '--hard', id], `Rebooting ${o.name}`));
  if (st === 'PAUSED') a.push(b('Unpause', 'play', ['server', 'unpause', id], `Unpausing ${o.name}`));
  if (st === 'SUSPENDED') a.push(b('Resume', 'play', ['server', 'resume', id], `Resuming ${o.name}`));
  if (/^SHELVED/.test(st)) a.push(b('Unshelve', 'play', ['server', 'unshelve', id], `Unshelving ${o.name}`));
  if (st === 'VERIFY_RESIZE') {
    a.push(b('Confirm resize', 'check', ['server', 'resize', 'confirm', id], 'Resize confirmed'));
    a.push(b('Revert resize', 'back', ['server', 'resize', 'revert', id], 'Reverting the resize'));
  }
  if (st === 'ACTIVE' || st === 'SHUTOFF') a.push(btn('Console', () => openConsole(o), { ico: 'console' }));
  return a;
}

async function openConsole(o) {
  const w = window.open('about:blank', '_blank');
  try {
    const res = await run(['console', 'url', 'show', o.id]);
    const url = res.data?.url || res.data?.URL;
    if (!url) throw new Error('No console URL returned');
    if (w) { w.opener = null; w.location.href = url; } else window.open(url, '_blank', 'noopener');
  } catch (e) {
    w?.close();
    errSnack(e);
  }
}

function attachFip(o) {
  load('fips').catch(() => {});
  const free = () => (peek('fips') || []).filter(f => !f.port_id && (!f.project_id || f.project_id === me.projectId));
  const ext = (peek('networks') || []).filter(n => n['router:external']);
  let pick = '', net = ext[0]?.id || '';
  const body = h('div', { class: 'form' },
    field('Floating IP', pickList({
      what: 'floating IPs', none: 'Allocate a new one', loading: () => !peek('fips'), onchange: v => { pick = v; },
      options: () => free().map(f => ({ value: f.floating_ip_address, label: f.floating_ip_address, sub: nameOf('networks', f.floating_network_id) })),
    })),
    ext.length > 0 && field('Allocate from', pickList({
      what: 'networks', value: net, onchange: v => { net = v; },
      options: () => ext.map(n => ({ value: n.id, label: n.name || n.id, sub: n.id })),
    })));
  dialog({
    title: `Floating IP for ${o.name}`, body,
    actions: close => [btn('Cancel', close, { kind: 'text' }), btn('Attach', async () => {
      close();
      try {
        let ip = pick;
        if (!ip) {
          if (!net) throw new Error('No external network to allocate from');
          const res = await run(['floating', 'ip', 'create', net]);
          ip = res.data?.floating_ip_address || res.data?.['Floating IP Address'];
        }
        await run(['server', 'add', 'floating', 'ip', o.id, ip]);
        snack(`${ip} attached to ${o.name}`);
      } catch (e) { errSnack(e); }
      refresh('fips', 'servers');
    }, { kind: 'filled' })],
  });
}

function attachVolume(o) {
  load('volumes').catch(() => {});
  let pick = '';
  dialog({
    title: `Attach a volume to ${o.name}`,
    body: h('div', { class: 'form' }, field('Volume', pickList({
      what: 'available volumes', loading: () => !peek('volumes'), onchange: v => { pick = v; },
      options: () => options('volumes').filter(x => (peek('volumes') || []).find(v => (v.name || v.id) === x.value || v.id === x.value)?.status === 'available'),
    }))),
    actions: close => [btn('Cancel', close, { kind: 'text' }), btn('Attach', () => { close(); if (pick) act(['server', 'add', 'volume', o.id, pick], `Attaching ${pick}`); }, { kind: 'filled' })],
  });
}

export function serverDetail(id, get, extra, actions) {
  const powerBox = h('div', { style: { display: 'contents' } });
  actions.prepend(powerBox);
  const facts = h('div');
  const addrs = h('div');
  const vols = h('div');
  const groups = h('div');
  const logOut = h('pre', { class: 'out', hidden: true });
  let lastStatus = null;

  const section = (title, ...tail) => h('div', { class: 'section' }, h('h3', { class: 'title-m' }, title), ...tail);
  const logBtn = btn('Show', async () => {
    logBtn.disabled = true;
    try {
      const res = await run(['console', 'log', 'show', id, '--lines', '200']);
      logOut.hidden = false;
      logOut.textContent = res.stdout || '(empty)';
      logOut.scrollTop = logOut.scrollHeight;
      logBtn.lastChild.textContent = 'Refresh';
    } catch (e) { errSnack(e); }
    logBtn.disabled = false;
  }, { kind: 'text', ico: 'log' });

  clear(extra, facts,
    section('Addresses', btn('Floating IP', () => attachFip(get()), { kind: 'text', ico: 'plus' })), addrs,
    section('Volumes', btn('Attach', () => attachVolume(get()), { kind: 'text', ico: 'plus' })), vols,
    section('Security groups'), groups,
    section('Console log', logBtn), logOut);

  const update = o => {
    if (!o) return;
    const key = o.status + '|' + o['OS-EXT-STS:task_state'];
    if (key !== lastStatus) { lastStatus = key; clear(powerBox, tone(o.status, o['OS-EXT-STS:task_state']) === 'busy' ? [] : power(o)); }
    const f = o.flavor || {};
    clear(facts, kv({
      Status: status(o.status, o['OS-EXT-STS:task_state']),
      Image: o.image?.id ? nameOf('images', o.image.id) : 'Boot from volume',
      Flavor: h('span', null, [f.original_name && copyable(f.original_name), [f.vcpus && `${f.vcpus} vCPU`, f.ram && bytes(f.ram * 1048576), f.disk && `${f.disk} GiB`].filter(Boolean).join(' · ')].filter(Boolean).flatMap((x, i) => i ? [' · ', x] : [x])),
      Keypair: o.key_name, Zone: o['OS-EXT-AZ:availability_zone'], Created: o.created && new Date(o.created).toLocaleString(),
    }, { order: ['Status', 'Image', 'Flavor', 'Keypair', 'Zone', 'Created'] }));
    const rows = [];
    for (const [net, list] of Object.entries(o.addresses || {})) for (const a of list) rows.push({ net, ...a });
    const fipOf = ip => (peek('fips') || []).find(x => x.floating_ip_address === ip);
    clear(addrs, rows.length ? h('table', { class: 'data' }, h('tbody', null, rows.map(a => h('tr', null,
      h('td', null, copyable(a.addr, a.addr, 'mono')), h('td', { class: 'muted' }, a.net),
      h('td', { class: 'muted' }, a['OS-EXT-IPS:type'] === 'floating' ? 'Floating' : `IPv${a.version}`),
      h('td', { class: 'acts' }, a['OS-EXT-IPS:type'] === 'floating' && iconBtn('close', 'Detach', () =>
        act(['server', 'remove', 'floating', 'ip', id, a.addr], `Detaching ${a.addr}`), true),
      a['OS-EXT-IPS:type'] === 'floating' && fipOf(a.addr) && iconBtn('trash', 'Release', async () => {
        await act(['server', 'remove', 'floating', 'ip', id, a.addr], `Detaching ${a.addr}`);
        act(['floating', 'ip', 'delete', fipOf(a.addr).id], `Released ${a.addr}`);
      }, true)))))) : h('div', { class: 'faint' }, 'No address'));
    const att = o['os-extended-volumes:volumes_attached'] || [];
    clear(vols, att.length ? h('table', { class: 'data' }, h('tbody', null, att.map(v => {
      const vol = (peek('volumes') || []).find(x => x.id === v.id);
      return h('tr', null, h('td', null, copyable(nameOf('volumes', v.id))), h('td', { class: 'muted' }, vol ? `${vol.size} GiB` : ''),
        h('td', { class: 'muted mono' }, vol?.attachments?.find(x => x.server_id === id)?.device || ''),
        h('td', { class: 'acts' }, iconBtn('close', 'Detach', () => act(['server', 'remove', 'volume', id, v.id], `Detaching ${nameOf('volumes', v.id)}`), true)));
    }))) : h('div', { class: 'faint' }, 'No volume attached'));
    const sgs = [...new Set((o.security_groups || []).map(g => g.name))];
    clear(groups, sgs.length ? h('div', { class: 'chips' }, sgs.map(n => copyable(n, n, 'chip'))) : h('div', { class: 'faint' }, 'None'));
  };
  const unsubs = ['volumes', 'fips', 'images'].filter(k => me.services.includes(R[k].svc)).map(k => watch(k, () => update(get())));
  update(get());
  return { update, close: () => unsubs.forEach(u => u()) };
}

