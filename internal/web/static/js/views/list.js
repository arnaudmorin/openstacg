import { run } from '../api.js';
import { h, clear, toggle, btn, iconBtn, icon, empty, sheet, kv, confirm, snack, errSnack, copy, copyable, cell, popup, short } from '../dom.js';
import { R, me, scope, setAll, nameOf, getOne, keysForCommand } from '../resources.js';
import { watch, state, peek, refresh, patch } from '../store.js';
import { getSpec, openForm } from './commands.js';
import { launch } from './launch.js';
import { serverDetail } from './server.js';
import { extras } from './extras.js';
import { workflowForm, runForm } from './workflow.js';
import { secretForm } from './secret.js';
import { removeContainers } from './objects.js';

export function menu(anchor, items) {
  let p;
  const close = () => { p?.close(); removeEventListener('mousedown', outside, true); removeEventListener('keydown', esc, true); };
  const outside = e => { if (!p.el.contains(e.target)) close(); };
  const esc = e => { if (e.key === 'Escape') { e.stopPropagation(); close(); anchor.focus(); } };
  p = popup(anchor, el => clear(el, items.filter(Boolean).map(it => it === '-' ? h('hr') : h('div', {
    class: 'opt', role: 'menuitem', tabindex: 0,
    onclick: () => { close(); it.run(); },
    onkeydown: e => { if (e.key === 'Enter') { close(); it.run(); } },
  }, it.icon && icon(it.icon), h('span', null, it.label)))));
  p.el.style.width = '240px';
  const r = anchor.getBoundingClientRect();
  p.el.style.left = Math.max(8, r.right - 240) + 'px';
  setTimeout(() => { addEventListener('mousedown', outside, true); addEventListener('keydown', esc, true); p.el.querySelector('.opt')?.focus(); });
  return close;
}

export const argvOf = noun => noun.split(' ');

export function create(key) {
  const r = R[key];
  if (key === 'servers') return launch();
  if (key === 'workflows') return workflowForm();
  if (key === 'executions') return runForm();
  if (key === 'secrets') return secretForm();
  openForm(`${r.noun} create`, r.preset);
}

export async function remove(key, items) {
  const r = R[key];
  if (r.store) { removeContainers(key, items.map(r.id)); return false; }
  const label = items.length === 1 ? `${r.one} ${r.name(items[0]) || short(r.id(items[0]))}` : `${items.length} ${r.title.toLowerCase()}`;
  if (!await confirm({ title: `Delete ${label}?`, text: r.del?.text || 'This cannot be undone.' })) return false;
  const ids = items.map(r.id);
  try {
    await run([...argvOf(r.noun), 'delete', ...(r.del?.flags || []), ...ids]);
    snack(`Deleting ${label}`);
    patch(key, list => r.transient ? list.map(o => ids.includes(r.id(o)) ? { ...o, [o.provisioning_status ? 'provisioning_status' : 'status']: 'deleting' } : o) : list.filter(o => !ids.includes(r.id(o))));
    return true;
  } catch (e) {
    errSnack(e);
    return false;
  } finally {
    refresh(...keysForCommand(r.noun + ' delete'));
  }
}

export function list(main, key, tabs, openId) {
  const r = R[key];
  const many = r.many || r.title.toLowerCase();
  let filter = '', sort = null, selected = new Set(), detailClose = null;
  const visibleTabs = tabs.filter(t => me.services.includes(R[t].svc));
  const tbody = h('tbody');
  const thead = h('thead');
  const count = h('span', { class: 'count' });
  const body = h('div');
  const allBox = h('input', { type: 'checkbox', class: 'cb', 'aria-label': 'Select all', onchange: () => {
    const rows = rowsNow();
    selected = allBox.checked ? new Set(rows.map(r.id)) : new Set();
    draw();
  } });
  const filterInput = h('input', { type: 'search', placeholder: `Filter ${many}`, 'aria-label': 'Filter', oninput: () => { filter = filterInput.value.toLowerCase(); draw(); } });
  const selbar = h('div', { class: 'selbar', hidden: true });
  const projCol = { t: 'Project', v: o => nameOf('projects', r.proj(o)), s: o => nameOf('projects', r.proj(o)) };
  const colsNow = () => scope.all && r.all ? [...r.cols, projCol] : r.cols;
  let cols = colsNow();
  const unsubs = [];
  let projects = false;
  const needProjects = () => {
    if (projects || !scope.all || !r.all || !me.services.includes('identity')) return;
    projects = true;
    unsubs.push(watch('projects', () => state(key).data && draw()));
  };
  const setScope = async on => {
    const p = setAll(on);
    cols = colsNow();
    sort = null;
    head();
    draw();
    needProjects();
    await p;
    if (on && state(key).error) {
      errSnack(state(key).error);
      allProj.querySelector('input').checked = false;
      setScope(false);
    }
  };
  const allProj = toggle('All projects', scope.all, setScope);

  clear(main,
    visibleTabs.length > 1 && h('nav', { class: 'tabs', 'aria-label': 'Resources' }, visibleTabs.map(t => h('a', { href: '#/' + t, 'aria-current': t === key ? 'page' : null }, R[t].title))),
    h('div', { class: 'toolbar' },
      h('label', { class: 'filter' }, icon('search'), filterInput), count, h('div', { class: 'grow' }),
      r.all && allProj,
      iconBtn('refresh', 'Refresh', () => refresh(key))),
    body,
    !r.fixed && btn(r.create || `Create ${r.one}`, () => create(key), { kind: 'filled fab', ico: 'plus' }),
    selbar);

  const text = o => [...cols.map(c => c.s ? c.s(o) : ''), ...(r.search?.(o) || []), r.proj?.(o), r.id(o)].filter(x => x != null).join(' ').toLowerCase();

  function rowsNow() {
    let rows = state(key).data || [];
    if (filter) rows = rows.filter(o => text(o).includes(filter));
    if (sort) {
      const s = cols[sort.i].s;
      rows = [...rows].sort((a, b) => {
        const x = s(a), y = s(b);
        const c = typeof x === 'number' && typeof y === 'number' ? x - y : String(x ?? '').localeCompare(String(y ?? ''), undefined, { numeric: true });
        return sort.dir * c;
      });
    }
    return rows;
  }

  function head() {
    clear(thead, h('tr', null,
      !r.fixed && h('th', { class: 'check' }, allBox),
      cols.map((c, i) => h('th', {
        class: (c.s ? 'sortable ' : '') + (c.cls || ''), 'aria-sort': sort?.i === i ? (sort.dir > 0 ? 'ascending' : 'descending') : null,
        onclick: c.s && (() => { sort = sort?.i === i ? (sort.dir > 0 ? { i, dir: -1 } : null) : { i, dir: 1 }; head(); draw(); }),
      }, c.t, h('span', { class: 'arrow' }, sort?.i === i ? (sort.dir > 0 ? '↑' : '↓') : ''))),
      h('th', { class: 'acts' })));
  }

  function rowMenu(o, anchor) {
    const items = [
      { label: r.store ? 'Open' : 'Details', icon: 'chevron', run: () => { location.hash = `#/${key}/${encodeURIComponent(r.id(o))}`; } },
      { label: r.store ? 'Copy name' : 'Copy ID', icon: 'copy', run: () => copy(r.id(o)) },
      ...(r.fixed ? [] : ['-', { label: 'Delete', icon: 'trash', run: () => remove(key, [o]) }]),
    ];
    menu(anchor, items);
  }

  function draw() {
    const st = state(key);
    if (st.data === undefined && st.error) {
      const fix = r.fix?.(st.error);
      clear(body, empty(`Cannot list ${many}`, st.error.message,
        fix ? btn(fix.label, () => openForm(fix.command, {}, () => refresh(key)), { kind: 'filled' }) : btn('Retry', () => refresh(key))));
      count.textContent = '';
      return;
    }
    if (st.data === undefined) {
      clear(body, h('table', { class: 'data skeleton' }, thead, h('tbody', null,
        Array.from({ length: 6 }, () => h('tr', null, !r.fixed && h('td', { class: 'check' }), cols.map(() => h('td', null, h('span'))), h('td'))))));
      return;
    }
    const all = st.data;
    const rows = rowsNow();
    selected = new Set([...selected].filter(id => all.some(o => r.id(o) === id)));
    const latest = r.latest && all.length >= r.latest ? 'latest ' : '';
    count.textContent = latest + (filter ? `${rows.length} of ${all.length}` : `${all.length} ${all.length === 1 ? r.one : many}`);
    if (!all.length) {
      if (body.firstChild?.dataset?.none) return;
      const none = empty(`No ${many} yet`, null,
        !r.fixed && btn(r.create || `Create ${r.one}`, () => create(key), { kind: 'filled', ico: 'plus' }));
      none.dataset.none = '1';
      clear(body, none);
    } else {
      clear(tbody, rows.map(o => {
        const id = r.id(o);
        const cb = h('input', { type: 'checkbox', class: 'cb', 'aria-label': 'Select', checked: selected.has(id),
          onclick: e => e.stopPropagation(), onchange: () => { cb.checked ? selected.add(id) : selected.delete(id); draw(); } });
        const open = () => { location.hash = `#/${key}/${encodeURIComponent(id)}`; };
        return h('tr', {
          class: 'row' + (selected.has(id) ? ' selected' : ''), tabindex: 0, onclick: open,
          onkeydown: e => { if (e.key === 'Enter' && e.target === e.currentTarget) open(); },
        },
        !r.fixed && h('td', { class: 'check' }, cb),
        cols.map(c => h('td', { class: c.cls || '' }, cell(c.v(o), c.t))),
        h('td', { class: 'acts' }, iconBtn('more', 'Actions', e => { e.stopPropagation(); rowMenu(o, e.currentTarget); }, true)));
      }));
      if (!body.querySelector('table:not(.skeleton)')) clear(body, h('table', { class: 'data' }, thead, tbody));
      if (!rows.length) clear(tbody, h('tr', null, h('td', { colspan: cols.length + 2, class: 'faint' }, 'Nothing matches the filter')));
    }
    allBox.checked = rows.length > 0 && rows.every(o => selected.has(r.id(o)));
    allBox.indeterminate = !allBox.checked && rows.some(o => selected.has(r.id(o)));
    selbar.hidden = selected.size === 0;
    if (selected.size) {
      const items = all.filter(o => selected.has(r.id(o)));
      clear(selbar, h('span', { class: 'label-l' }, `${selected.size} selected`),
        btn('Delete', async () => { if (await remove(key, items)) { selected.clear(); draw(); } }, { kind: 'text', ico: 'trash' }),
        iconBtn('close', 'Clear selection', () => { selected.clear(); draw(); }));
    }
  }

  head();
  unsubs.push(watch(key, draw));
  needProjects();
  // Name lookups in columns come from other lists.
  for (const k of ['images', 'flavors', 'servers', 'networks', 'subnets', 'routers', 'volumes', ...(r.names || [])]) {
    if (k !== key && R[k] && me.services.includes(R[k].svc)) unsubs.push(watch(k, () => state(key).data && draw()));
  }

  const detail = id => {
    detailClose?.();
    detailClose = id ? openDetail(key, id) : null;
  };
  if (openId) detail(openId);
  const cleanup = () => { unsubs.forEach(u => u()); detailClose?.(); };
  cleanup.detail = detail;
  return cleanup;
}

const FAULT = /(^|[_:])(fault|error|last_error|status_reason|fail_reason)$/;

function faults(obj) {
  return Object.keys(obj).filter(k => FAULT.test(k) && obj[k] != null && obj[k] !== '').sort().map(k => {
    const v = obj[k];
    const flat = typeof v === 'object' && !Array.isArray(v);
    const rows = flat ? Object.fromEntries(Object.entries(v).map(([f, x]) => [f, typeof x === 'string' && x.includes('\n') ? h('pre', null, x) : x])) : { [k]: v };
    return h('div', { class: 'fault' }, flat && h('div', { class: 'label-m' }, k),
      kv(rows, flat ? { order: ['message', ...Object.keys(rows).filter(f => f !== 'message').sort()] } : undefined));
  });
}

export function openDetail(key, id) {
  const r = R[key];
  const fromList = () => (peek(key) || []).find(o => r.id(o) === id);
  let obj = fromList();
  let closed = false, timer = 0;
  const s = sheet({
    title: obj ? (r.name(obj) || short(id)) : short(id), sub: `${r.one} · ${id}`, full: true,
    onclose: () => { closed = true; clearTimeout(timer); unsub(); ext?.close?.(); if (location.hash === `#/${key}/${encodeURIComponent(id)}`) history.replaceState(null, '', `#/${key}`); },
  });
  const titleOf = o => o && r.name(o) ? copyable(r.name(o)) : short(id);
  s.title(titleOf(obj));
  s.sub([`${r.one} · `, copyable(id, id, 'mono')]);
  const actions = h('div', { class: 'actions' });
  const fault = h('div');
  const extra = h('div');
  const fields = h('div');
  const rich = key === 'servers' || !!extras[key];
  clear(s.body, actions, fault, extra, h('details', { class: 'more', open: !rich }, h('summary', null, icon('chevron'), 'All fields'), fields));
  let ext = null;

  const draw = () => {
    if (closed || !obj) return;
    s.title(titleOf(obj));
    clear(fault, faults(obj));
    clear(fields, kv(obj, { order: Object.keys(obj).filter(k => !r.hide?.includes(k)).sort() }));
    ext?.update?.(obj);
  };
  const reload = async () => {
    const full = await getOne(r, id);
    if (!full || closed) return;
    obj = { ...obj, ...full };
    draw();
    // This answer may be older than the list, which stops polling once settled.
    const listed = fromList();
    clearTimeout(timer);
    if (r.transient?.(obj) && !(listed && r.transient(listed))) timer = setTimeout(() => reload().catch(() => {}), 3000);
  };
  const genericActions = async () => {
    if (r.fixed) return [];
    const spec = await getSpec().catch(() => []);
    const set = spec.find(c => c.name === `${r.noun} set`);
    const idArg = spec.find(c => c.name === `${r.noun} delete`)?.args[0].name;
    const verbs = spec.filter(c => c.name.startsWith(r.noun + ' ') && [idArg, 'id'].includes(c.args[0]?.name) && !/ (list|create|delete|set|show)$/.test(c.name) &&
      c.name.split(' ').length === r.noun.split(' ').length + 1);
    return [
      set && { label: 'Edit', ico: 'edit', run: () => openForm(set.name, { [set.args[0].name]: id }) },
      verbs.length > 0 && { label: 'More', ico: 'more', run: e => menu(e.currentTarget, verbs.map(c => ({ label: c.help, run: () => openForm(c.name, { [c.args[0].name]: id }) }))) },
      { label: 'Delete', ico: 'trash', run: async () => { if (await remove(key, [obj || { id, name: '' }])) s.close(); } },
    ].filter(Boolean);
  };

  (async () => {
    if (key === 'servers') ext = serverDetail(id, () => obj, extra, actions);
    else if (extras[key]) ext = extras[key](id, () => obj, extra, reload);
    const generic = await genericActions();
    if (key !== 'servers') clear(actions, ext?.actions, generic.map(a => btn(a.label, a.run, { ico: a.ico })));
    else actions.append(h('div', { class: 'grow' }), ...generic.map(a => iconBtn(a.ico, a.label, a.run)));
    draw();
    try {
      await reload();
    } catch (e) {
      if (!obj) clear(fields, empty(`Cannot show this ${r.one}`, e.message));
    }
  })();
  if (!obj) clear(fields, h('div', { class: 'faint' }, 'Loading…'));
  const unsub = watch(key, () => {
    const o = fromList();
    if (o && obj) { obj = { ...obj, ...o }; draw(); }
  });
  if (obj) draw();
  return s.close;
}
