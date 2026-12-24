import { objects, run, activity } from '../api.js';
import { h, clear, btn, iconBtn, icon, empty, dialog, confirm, input, field, snack, errSnack, bytes, ago } from '../dom.js';
import { R, utc } from '../resources.js';
import { refresh } from '../store.js';
import { task } from './tasks.js';

const MAX = 5 * 2 ** 30; // of a single request, for both APIs
const enc = encodeURIComponent;
const nounOf = key => key === 's3' ? ['s3', 'object'] : ['object'];
const plural = (n, what) => `${n.toLocaleString()} ${what}${n === 1 ? '' : 's'}`;

const views = new Set();
const changed = key => { views.forEach(reload => reload()); refresh(key); };

// Counts the objects of each target, then asks to go on. Unless all are
// empty, type is the word to enter first.
function ask({ key, title, targets, files = 0, type, ok, go }) {
  const okBtn = btn(ok, () => { d.close(); go(); }, { kind: 'danger', disabled: true });
  const word = input({ 'aria-label': 'Confirmation', oninput: () => update(), onkeydown: e => { if (e.key === 'Enter' && !okBtn.disabled) okBtn.click(); } });
  const typed = field(['Type ', h('b', null, type), ' to confirm'], word);
  typed.hidden = true;
  let ready = false;
  const update = () => { okBtn.disabled = !ready || (!typed.hidden && word.value.trim() !== type); };
  const rows = targets.map(t => h('div', { class: 'k' }, t.container + (t.prefix ? '/' + t.prefix : '')));
  const counts = targets.map(() => h('div', null, 'Counting…'));
  const d = dialog({
    title,
    body: h('div', { class: 'body form' }, h('div', { class: 'kv' }, rows.map((r, i) => [r, counts[i]]),
      files > 0 && [h('div', { class: 'k' }, 'Selected objects'), h('div', null, files.toLocaleString())]),
      h('div', null, `All the versions of the objects ${targets.some(t => t.prefix) ? 'of these folders ' : ''}are deleted. This cannot be undone.`), typed),
    actions: close => [btn('Cancel', close, { kind: 'text' }), okBtn],
  });
  Promise.all(targets.map(async (t, i) => {
    try {
      const n = await objects.count(key, t.container, t.prefix);
      clear(counts[i], n);
      return !n.startsWith('0 ');
    } catch (e) { clear(counts[i], e.message); throw e; }
  })).then(full => {
    ready = true;
    typed.hidden = !type || !full.some(Boolean);
    update();
    if (!typed.hidden) word.focus();
  }, () => {});
}

async function runAll(key, label, runs) {
  const t = task(label);
  try {
    for (const argv of runs) {
      const id = crypto.randomUUID();
      const timer = setInterval(() => activity().then(a => t.text(a.runs?.find(r => r.id === id)?.progress || ''), () => {}), 1000);
      try { await run(argv, undefined, id); } finally { clearInterval(timer); }
    }
    snack(`Done: ${label.charAt(0).toLowerCase()}${label.slice(1)}`);
  } catch (e) { errSnack(e); }
  t.end();
  changed(key);
}

export function removeContainers(key, names) {
  const r = R[key];
  const what = names.length === 1 ? `${r.one} ${names[0]}` : plural(names.length, r.one);
  ask({
    key, title: `Delete ${what}?`, targets: names.map(container => ({ container })), type: names.length === 1 ? names[0] : 'delete', ok: 'Delete',
    go: () => {
      if (names.some(n => location.hash.startsWith(`#/${key}/${enc(n)}`))) location.hash = `#/${key}`;
      runAll(key, `Deleting ${what}`, [[...r.noun.split(' '), 'delete', '--recursive', '--yes', '--', ...names]]);
    },
  });
}

function emptyContainer(key, container) {
  ask({
    key, title: `Empty ${R[key].one} ${container}?`, targets: [{ container }], type: container, ok: 'Delete the objects',
    go: () => runAll(key, `Emptying ${container}`, [[...nounOf(key), 'delete', '--recursive', '--yes', '--', container]]),
  });
}

async function removeObjects(key, container, items) {
  const files = items.filter(o => !o.folder).map(o => o.name);
  const folders = items.filter(o => o.folder).map(o => o.name);
  const what = items.length === 1 ? items[0].name : plural(items.length, 'item');
  const runs = [
    files.length && [...nounOf(key), 'delete', '--', container, ...files],
    folders.length && [...nounOf(key), 'delete', '--recursive', '--yes', '--', container, ...folders],
  ].filter(Boolean);
  const go = () => runAll(key, `Deleting ${what}`, runs);
  if (folders.length) ask({ key, title: `Delete ${what}?`, targets: folders.map(prefix => ({ container, prefix })), files: files.length, ok: 'Delete', go });
  else if (await confirm({ title: `Delete ${what}?`, text: 'This cannot be undone, unless the versions are kept.' })) go();
}

let uploading = 0;
addEventListener('beforeunload', e => { if (uploading) e.preventDefault(); });

async function upload(key, container, files) {
  const big = files.find(f => f.file.size > MAX);
  if (big) { errSnack(new Error(`${big.name} is over 5 GiB, which is not supported`)); return; }
  const total = files.reduce((n, f) => n + f.file.size, 0);
  const sent = new Map();
  const stop = new AbortController();
  const t = task(`Uploading ${files.length === 1 ? files[0].name : plural(files.length, 'file')} to ${container}`, () => stop.abort());
  const draw = () => {
    const n = Math.min(total, [...sent.values()].reduce((a, b) => a + b, 0));
    t.progress(total ? n / total : 0);
    t.text(`${bytes(n)} of ${bytes(total)}`);
  };
  const queue = [...files];
  const failed = [];
  uploading++;
  await Promise.all([1, 2, 3].map(async () => {
    for (let f = queue.shift(); f && !stop.signal.aborted; f = queue.shift()) {
      const { name, file } = f;
      try {
        await objects.upload(key, container, name, file, n => { sent.set(name, n); draw(); }, stop.signal);
      } catch (e) { if (!stop.signal.aborted) failed.push(e); }
    }
  }));
  uploading--;
  t.end();
  if (stop.signal.aborted) snack('Upload cancelled');
  else if (failed.length) errSnack(failed.length === 1 ? failed[0] : new Error(`${failed.length} of ${files.length} uploads failed: ${failed[0].message}`));
  else snack(`Uploaded ${files.length === 1 ? files[0].name : plural(files.length, 'file')}`);
  changed(key);
}

// The files of a drop, with those of its folders.
async function dropped(data) {
  const out = [];
  const walk = async (entry, path) => {
    if (entry.isFile) { out.push({ name: path + entry.name, file: await new Promise((ok, ko) => entry.file(ok, ko)) }); return; }
    const reader = entry.createReader();
    for (;;) {
      const batch = await new Promise((ok, ko) => reader.readEntries(ok, ko));
      if (!batch.length) return;
      for (const e of batch) await walk(e, `${path}${entry.name}/`);
    }
  };
  const entries = [...data.items].map(i => i.webkitGetAsEntry()).filter(Boolean);
  for (const e of entries) await walk(e, '');
  return out;
}

export function browse(main, key, container, prefix = '') {
  const r = R[key];
  let items = null, next = '', search = '', selected = new Set(), seq = 0, timer = 0;
  const body = h('div');
  const count = h('span', { class: 'count' });
  const selbar = h('div', { class: 'selbar', hidden: true });
  const filter = h('input', { type: 'search', placeholder: 'Name starts with', 'aria-label': 'Name starts with', oninput: () => {
    clearTimeout(timer);
    timer = setTimeout(() => { search = filter.value; load(); }, 300);
  } });
  const picker = h('input', { type: 'file', multiple: true, hidden: true, onchange: () => {
    send([...picker.files].map(file => ({ name: file.name, file })));
    picker.value = '';
  } });
  const add = kind => btn('Upload files', () => picker.click(), { kind, ico: 'upload' });
  const href = p => `#/${key}/${enc(container)}${p ? '/' + enc(p) : ''}`;
  const folders = prefix.split('/').slice(0, -1);
  const crumbs = [[`#/${key}`, r.title], [href(''), container], ...folders.map((f, i) => [href(folders.slice(0, i + 1).join('/') + '/'), f || '/'])];

  async function send(files) {
    files = files.map(f => ({ ...f, name: prefix + f.name }));
    if (!files.length) return;
    const there = files.filter(f => items?.some(o => o.name === f.name));
    if (there.length && !await confirm({
      title: `Replace ${there.length === 1 ? there[0].name : plural(there.length, 'object')}?`, text: 'Objects with the same name are already there.', ok: 'Replace', danger: false,
    })) return;
    upload(key, container, files);
  }

  let depth = 0;
  const drag = (e, d) => { if (e.dataTransfer?.types.includes('Files')) { e.preventDefault(); depth += d; box.classList.toggle('over', depth > 0); } };
  const box = h('div', {
    class: 'drop', ondragenter: e => drag(e, 1), ondragleave: e => drag(e, -1), ondragover: e => drag(e, 0),
    ondrop: e => { drag(e, -depth); if (e.dataTransfer?.types.includes('Files')) dropped(e.dataTransfer).then(send, errSnack); },
  },
  h('nav', { class: 'crumbs', 'aria-label': 'Folders' }, crumbs.map(([to, label], i) => [i > 0 && icon('chevron'),
    i === crumbs.length - 1 ? h('b', null, label) : h('a', { href: to }, label)])),
  h('div', { class: 'toolbar' }, h('label', { class: 'filter' }, icon('search'), filter), count, h('div', { class: 'grow' }),
    btn('Empty', () => emptyContainer(key, container), { kind: 'text' }),
    btn(`Delete ${r.one}`, () => removeContainers(key, [container]), { kind: 'text', ico: 'trash' }),
    iconBtn('refresh', 'Refresh', () => load())),
  body, picker);
  const fab = add('filled');
  fab.classList.add('fab');
  clear(main, box, fab, selbar);

  async function load(more) {
    const n = ++seq;
    try {
      const page = await objects.list(key, container, prefix + search, more ? next : '');
      if (n !== seq) return;
      // The folder itself, as some clients store it.
      items = [...(more ? items : []), ...page.items.filter(o => o.name !== prefix)];
      next = page.next;
      selected = new Set([...selected].filter(name => items.some(o => o.name === name)));
      draw();
    } catch (e) {
      if (n === seq) clear(body, empty(`Cannot list ${container}`, e.message, btn('Retry', () => load())));
    }
  }

  function draw() {
    count.textContent = plural(items.length, 'item') + (next ? ' so far' : '');
    if (!items.length) {
      clear(body, search ? h('div', { class: 'faint' }, 'No name starts with this')
        : empty(prefix ? 'This folder is empty' : `This ${r.one} is empty`, 'Drop files here, or upload them', add('filled')));
    } else {
      const all = h('input', { type: 'checkbox', class: 'cb', 'aria-label': 'Select all', checked: selected.size === items.length,
        indeterminate: selected.size > 0 && selected.size < items.length,
        onchange: () => { selected = new Set(all.checked ? items.map(o => o.name) : []); draw(); } });
      clear(body, h('table', { class: 'data' },
        h('thead', null, h('tr', null, h('th', { class: 'check' }, all), h('th', null, 'Name'), h('th', { class: 'num' }, 'Size'), h('th', null, 'Modified'), h('th', { class: 'acts' }))),
        h('tbody', null, items.map(row))),
      next && h('div', { class: 'loadmore' }, btn('Load more', () => load(true))));
    }
    selbar.hidden = !selected.size;
    clear(selbar, h('span', { class: 'label-l' }, `${selected.size} selected`),
      btn('Delete', () => removeObjects(key, container, items.filter(o => selected.has(o.name))), { kind: 'text', ico: 'trash' }),
      iconBtn('close', 'Clear selection', () => { selected.clear(); draw(); }));
  }

  function row(o) {
    const label = o.name.slice(prefix.length);
    const save = { href: objects.url(key, container, o.name), download: '' };
    const cb = h('input', { type: 'checkbox', class: 'cb', 'aria-label': `Select ${label}`, checked: selected.has(o.name),
      onchange: () => { cb.checked ? selected.add(o.name) : selected.delete(o.name); draw(); } });
    return h('tr', { class: selected.has(o.name) ? 'selected' : '' },
      h('td', { class: 'check' }, cb),
      h('td', null, h('a', { class: 'obj', title: o.name, ...(o.folder ? { href: href(o.name) } : save) }, icon(o.folder ? 'folder' : 'file'), label)),
      h('td', { class: 'num' }, o.folder ? '' : bytes(o.bytes)),
      h('td', { title: o.modified && new Date(utc(o.modified)).toLocaleString() }, ago(utc(o.modified))),
      h('td', { class: 'acts' }, h('div', { class: 'pair' },
        !o.folder && h('a', { class: 'icon-btn small', 'aria-label': 'Download', ...save, title: 'Download' }, icon('download')),
        iconBtn('trash', 'Delete', () => removeObjects(key, container, [o]), true))));
  }

  clear(body, h('div', { class: 'faint' }, 'Loading…'));
  const reload = () => load();
  views.add(reload);
  load();
  return () => { seq++; clearTimeout(timer); views.delete(reload); };
}
