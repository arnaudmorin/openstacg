import { run } from '../api.js';
import { h, clear, snack, errSnack, confirm, cell } from '../dom.js';
import { utc } from '../resources.js';
import { refresh } from '../store.js';

export const section = (title, ...tail) => h('div', { class: 'section' }, h('h3', { class: 'title-m' }, title), ...tail);
export const table = (rows, cols) => rows.length
  ? h('table', { class: 'data' }, h('thead', null, h('tr', null, cols.map(c => h('th', { class: c.cls || '' }, c.t)))),
    h('tbody', null, rows.map(r => h('tr', null, cols.map(c => h('td', { class: c.cls || '' }, cell(c.v(r), c.t)))))))
  : null;
export const contents = () => h('div', { style: { display: 'contents' } });
export const when = s => s ? new Date(utc(s)).toLocaleString() : '';
export const faint = text => h('div', { class: 'faint' }, text);
export const link = (key, id, label) => h('a', { href: `#/${key}/${encodeURIComponent(id)}` }, label);

export async function del(argv, what, keys) {
  if (!await confirm({ title: `Delete ${what}?`, text: 'This cannot be undone.' })) return;
  try { await run(argv); snack(`Deleted ${what}`); } catch (e) { errSnack(e); }
  refresh(...keys);
}

// Fetches and draws into box, again after the delay that draw returns.
export function poller(box, fetch, draw) {
  let seq = 0, timer = 0;
  const reload = async () => {
    clearTimeout(timer);
    const n = ++seq;
    try {
      const data = await fetch();
      if (n !== seq) return;
      const delay = draw(data);
      if (delay) timer = setTimeout(reload, delay);
    } catch (e) { if (n === seq) clear(box, faint(e.message)); }
  };
  reload();
  return { reload, close: () => { seq++; clearTimeout(timer); } };
}

export async function act(argv, msg, keys) {
  try { await run(argv); snack(msg); } catch (e) { errSnack(e); }
  return refresh(...keys);
}
