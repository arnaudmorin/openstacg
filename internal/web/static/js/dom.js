import { icon } from './icons.js';
import { brand } from './brand.js';

export function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style') Object.assign(el.style, v);
    else if (k.startsWith('on')) el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === 'value') el.value = v;
    else if (k === 'checked' || k === 'disabled' || k === 'indeterminate') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  add(el, kids);
  return el;
}

function add(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}

export function clear(el, ...kids) {
  el.replaceChildren();
  add(el, kids);
  return el;
}

export function btn(label, onclick, { kind = 'outlined', ico, small, type = 'button', disabled, title } = {}) {
  return h('button', { class: `btn ${kind}${small ? ' small' : ''}`, type, onclick, disabled, title }, ico && icon(ico), label);
}

export function iconBtn(name, label, onclick, small) {
  return h('button', { class: 'icon-btn' + (small ? ' small' : ''), type: 'button', 'aria-label': label, title: label, onclick }, icon(name));
}

const OK = /^(active|available|in-use|up|online|enabled|running|success|complete|power on|ok)$/i;
const ERR = /error|fail|killed|degraded/i;
const BUSY = /^(build|rebuild|resize|migrating|reboot|hard_reboot|password|rescue|creating|attaching|detaching|deleting|downloading|uploading|extending|shrinking|queued.*|applying|denying|saving|importing|pending.*|backing-up|restoring.*|retyping|reserved|maintenance|reverting|uploading|awaiting.*|cleaning|clean wait|deploying|wait call-back|verifying|inspecting|inspect wait|adopting|rescuing|rescue wait|unrescuing|servicing|service wait)$/i;

export function tone(status, task) {
  const s = String(status ?? '');
  if (ERR.test(s)) return 'err';
  if (task || BUSY.test(s)) return 'busy';
  if (OK.test(s)) return 'ok';
  return 'off';
}

export function status(s, task) {
  if (s == null || s === '') return '';
  const t = task ? `${pretty(s)} · ${pretty(task)}` : pretty(s);
  return h('span', { class: 'st ' + tone(s, task) }, h('i'), t);
}

const ACRONYMS = /\b(id|ip|mtu|qos|dns|mac|az|vip|ttl|cidr|dhcp|url|tls|ssh|rbac|bgp|vpn|vnic|uuid|cpu|ram|ha)\b/g;

export function pretty(s) {
  s = String(s).replace(/[_-]/g, ' ').toLowerCase().replace(ACRONYMS, m => m.toUpperCase());
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function copyable(text, display, cls = '') {
  return h('span', {
    class: 'copy ' + cls, title: 'Copy', tabindex: 0,
    onclick: e => { e.stopPropagation(); copy(text); },
    onkeydown: e => { if (e.key === 'Enter') { e.stopPropagation(); copy(text); } },
  }, display ?? text);
}

export function copy(text) {
  navigator.clipboard?.writeText(text).then(() => snack('Copied'), () => snack('Cannot copy', { error: true }));
}

const snacks = () => document.querySelector('.snacks');

export function snack(msg, { error, detail, action, timeout } = {}) {
  const close = () => { el.classList.add('out'); setTimeout(() => el.remove(), 160); };
  const el = h('div', { class: 'snack' + (error ? ' err' : ''), role: error ? 'alert' : 'status' },
    h('div', { class: 'msg' }, msg, detail && h('small', null, detail)),
    action && btn(action.label, () => { action.run(); close(); }, { kind: 'text' }),
    error && iconBtn('close', 'Dismiss', close, true));
  snacks().append(el);
  setTimeout(close, timeout ?? (error ? 10000 : 4000));
  return close;
}

export function errSnack(err) {
  const msg = err?.message || String(err);
  return snack(msg, { error: true, detail: err?.requestId ? 'Request ' + err.requestId : null });
}

let layers = [];

function layer(el, scrim, onclose) {
  const prev = document.activeElement;
  const entry = { el, scrim, onclose, prev };
  layers.push(entry);
  document.body.append(scrim, el);
  scrim.addEventListener('click', () => closeLayer(entry));
  return () => closeLayer(entry);
}

function closeLayer(entry) {
  if (!layers.includes(entry)) return;
  layers = layers.filter(l => l !== entry);
  entry.el.classList.add('out');
  entry.scrim.classList.add('out');
  setTimeout(() => { entry.el.remove(); entry.scrim.remove(); }, 220);
  entry.onclose?.();
  entry.prev?.focus?.();
}

export function closeTop() {
  const top = layers[layers.length - 1];
  if (top) { closeLayer(top); return true; }
  return false;
}

export function closeAll() { while (closeTop()); }

export function sheet({ title, sub, wide, full, onclose }) {
  const t = h('div', { class: 't' }, h('div', { class: 'title-l' }, title), sub && h('div', { class: 'body-s muted' }, sub));
  const body = h('div', { class: 'body' });
  const footer = h('footer', { hidden: true });
  let close;
  const head = h('header', null, t, iconBtn('close', 'Close', () => close()));
  const el = h('aside', { class: 'sheet' + (wide ? ' wide' : '') + (full ? ' full' : ''), role: 'dialog', 'aria-modal': 'true', 'aria-label': title }, head, body, footer);
  close = layer(el, h('div', { class: 'scrim' }), onclose);
  requestAnimationFrame(() => (el.querySelector('input,select,textarea') || head.querySelector('button')).focus());
  return {
    el, body, footer, close,
    title: v => clear(t.firstChild, v),
    sub: v => { if (t.children[1]) clear(t.children[1], v); else t.append(h('div', { class: 'body-s muted' }, v)); },
    foot: (...kids) => { footer.hidden = false; clear(footer, ...kids); },
  };
}

export function dialog({ title, body, actions, cls = '' }) {
  const el = h('div', { class: 'dialog ' + cls, role: 'dialog', 'aria-modal': 'true', 'aria-label': title || 'Dialog' },
    title && h('h2', { class: 'headline-s' }, title), body);
  const close = layer(el, h('div', { class: 'scrim top' }));
  if (actions) el.append(h('div', { class: 'acts' }, actions(close)));
  requestAnimationFrame(() => (el.querySelector('input,.btn.filled,.btn.danger,button')).focus());
  return { el, close };
}

export function confirm({ title, text, ok = 'Delete', danger = true }) {
  return new Promise(resolve => {
    let done = false;
    const finish = v => { if (!done) { done = true; resolve(v); } };
    const d = dialog({
      title, body: h('div', { class: 'body-l muted' }, text),
      actions: close => [
        btn('Cancel', () => { finish(false); close(); }, { kind: 'text' }),
        btn(ok, () => { finish(true); close(); }, { kind: danger ? 'danger' : 'filled' }),
      ],
    });
    d.el.addEventListener('keydown', e => { if (e.key === 'Escape') finish(false); });
    new MutationObserver((_, o) => { if (!d.el.isConnected) { finish(false); o.disconnect(); } }).observe(document.body, { childList: true });
  });
}

export function field(label, control, { hint, required } = {}) {
  const target = control.matches?.('input,select,textarea') ? control : control.querySelector?.('input,select,textarea');
  if (target && !target.id) target.id = 'f' + Math.random().toString(36).slice(2, 9);
  const hintEl = h('div', { class: 'hint', hidden: !hint }, hint);
  const f = h('div', { class: 'field' },
    h('label', { for: target?.id }, [].concat(label)[0], required && h('span', { class: 'req', 'aria-hidden': 'true' }, '*'), [].concat(label).slice(1)),
    control, hintEl);
  f.hint = (text, err) => {
    clear(hintEl, text || hint || '');
    hintEl.hidden = !(text || hint);
    hintEl.classList.toggle('err', !!err);
  };
  return f;
}

export function input(props) { return h('input', { class: 'input', type: 'text', autocomplete: 'off', spellcheck: 'false', ...props }); }

export function textarea(props) { return h('textarea', { class: 'input', spellcheck: 'false', ...props }); }

export function select(options, value, onchange) {
  const s = h('select', { class: 'input', onchange: () => onchange(s.value) },
    options.map(o => h('option', { value: o.value ?? o, selected: (o.value ?? o) === value }, o.label ?? o)));
  return s;
}

export function toggle(label, checked, onchange) {
  const i = h('input', { type: 'checkbox', role: 'switch', checked, onchange: () => onchange(i.checked) });
  return h('label', { class: 'switch' }, i, h('span', null, label));
}

export function segmented(options, value, onchange) {
  const el = h('div', { class: 'segmented', role: 'group' });
  const draw = () => clear(el, options.map(o => h('button', {
    type: 'button', 'aria-pressed': String((o.value ?? o) === value),
    onclick: () => { value = (value === (o.value ?? o) && o.toggle) ? '' : (o.value ?? o); draw(); onchange(value); },
  }, o.label ?? o)));
  draw();
  return el;
}

export function chip(label, pressed, onclick) {
  return h('button', { type: 'button', class: 'chip', 'aria-pressed': String(!!pressed), onclick }, label);
}

export function empty(title, text, action) {
  const art = h('div', { class: 'mascot' });
  brand(art);
  return h('div', { class: 'empty-state' }, art,
    h('div', { class: 'title-m' }, title), text && h('div', { class: 'body-l muted' }, text), action);
}

export function kv(obj, { order } = {}) {
  const keys = order || Object.keys(obj).sort();
  return h('div', { class: 'kv' }, keys.filter(k => k in obj).map(k => [h('div', { class: 'k' }, k), h('div', null, value(obj[k], k))]));
}

const COPY_KEY = /(^|[\s_:-])(ids?|uuid|name|hostname|host|address(es)?|addr|ips?|cidr|mac|fingerprint|url|ref|email|network|subnet|image|flavor|keypair|key_name|zone|project|user|domain|router|server|volume|port|records?|gateway|prefix|device|pool|listener|policy)$/i;
const COPY_VAL = /^[0-9a-f]{8}-[0-9a-f]{4}-|^[0-9a-f]{32}$|^\d{1,3}(\.\d{1,3}){3}(\/\d+)?$|^[0-9a-f]{0,4}(:[0-9a-f]{0,4}){2,7}(\/\d+)?$|^([0-9a-f]{2}:){5}[0-9a-f]{2}$/i;
const MONO = /^[0-9a-f]{8}-[0-9a-f]{4}-|^[0-9a-f]{32}$|^[\d.:a-f/]+$/i;

// Names, IDs and addresses copy on click.
export function cell(v, k = '') {
  if ((typeof v !== 'string' && typeof v !== 'number') || v === '') return v;
  const s = String(v);
  if (typeof v === 'number' && !/(^|[\s_-])ids?$/i.test(k)) return v;
  if (s.includes(', ')) {
    const parts = s.split(', ');
    if (parts.some(x => COPY_VAL.test(x)) || COPY_KEY.test(k)) return h('span', null, parts.flatMap((x, i) => [i ? ', ' : '', cell(x, k)]));
  }
  if (!COPY_KEY.test(k) && !COPY_VAL.test(s)) return v;
  return copyable(s, s, MONO.test(s) ? 'mono' : '');
}

export function value(v, k = '') {
  if (v == null || v === '') return h('span', { class: 'faint' }, '—');
  if (v instanceof Node) return v;
  if (typeof v === 'object') {
    if (Array.isArray(v) && v.every(x => typeof x !== 'object')) {
      return v.length ? v.flatMap((x, i) => [i ? ', ' : '', cell(String(x), k)]) : h('span', { class: 'faint' }, '—');
    }
    return h('pre', null, JSON.stringify(v, null, 2));
  }
  const s = String(v);
  if (/^(status|state|provisioning_status|operating_status)$/i.test(k)) return status(s);
  return cell(s, k);
}

const SAFE = /^[A-Za-z0-9_@%+=:,./-]+$/;
export function shellQuote(a) {
  if (a === '') return "''";
  return SAFE.test(a) ? a : "'" + a.replace(/'/g, `'\\''`) + "'";
}

export function cliLine(argv) {
  const code = h('code');
  const el = h('div', { class: 'cli' }, code, iconBtn('copy', 'Copy command', () => copy(code.textContent), true));
  el.set = argv => clear(code, ['openstacg', ...argv].map(shellQuote).join(' '));
  if (argv) el.set(argv);
  return el;
}

export function ago(date) {
  const t = new Date(date).getTime();
  if (!t) return '';
  const s = (Date.now() - t) / 1000;
  const f = (n, u) => `${Math.floor(n)} ${u}${Math.floor(n) === 1 ? '' : 's'} ago`;
  if (s < 60) return 'just now';
  if (s < 3600) return f(s / 60, 'minute');
  if (s < 86400) return f(s / 3600, 'hour');
  if (s < 86400 * 45) return f(s / 86400, 'day');
  return new Date(t).toLocaleDateString();
}

export function bytes(n) {
  n = Number(n);
  if (!n && n !== 0) return '';
  const u = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n < 10 && i ? n.toFixed(1) : Math.round(n)} ${u[i]}`;
}

export function short(id) { return id ? String(id).slice(0, 8) : ''; }

export function popup(anchor, render) {
  const el = h('div', { class: 'menu', role: 'listbox' });
  const place = () => {
    const r = anchor.getBoundingClientRect();
    const below = window.innerHeight - r.bottom - 16;
    el.style.left = r.left + 'px';
    el.style.width = r.width + 'px';
    if (below < 200 && r.top > below) { el.style.top = ''; el.style.bottom = (window.innerHeight - r.top + 4) + 'px'; el.style.maxHeight = Math.min(320, r.top - 16) + 'px'; }
    else { el.style.bottom = ''; el.style.top = (r.bottom + 4) + 'px'; el.style.maxHeight = Math.min(320, below) + 'px'; }
  };
  document.body.append(el);
  place();
  const onScroll = e => { if (!el.contains(e.target)) place(); };
  window.addEventListener('scroll', onScroll, true);
  window.addEventListener('resize', place);
  render(el);
  return {
    el,
    update: () => { render(el); place(); },
    close: () => { window.removeEventListener('scroll', onScroll, true); window.removeEventListener('resize', place); el.remove(); },
  };
}

// Always-visible list with a filter, the same look everywhere a resource is picked.
export function pickList({ options = () => [], value, multi, onchange, loading, prepare, what = 'items', none }) {
  let values = [].concat(value ?? []).filter(x => x !== '');
  let q = '';
  const list = h('div', { class: 'picklist', role: 'listbox', 'aria-multiselectable': multi ? 'true' : null });
  const filter = h('input', { type: 'search', placeholder: `Filter ${what}`, 'aria-label': `Filter ${what}`, oninput: e => { q = e.target.value.trim(); draw(); } });
  const emit = () => onchange?.(multi ? [...values] : values[0] || '');
  const choose = v => {
    values = multi ? (values.includes(v) ? values.filter(x => x !== v) : [...values, v]) : (values[0] === v ? [] : [v]);
    emit();
    draw();
  };
  const row = (o, sub) => {
    const on = values.includes(o.value);
    return h('div', {
      class: 'opt', role: 'option', tabindex: 0, 'aria-selected': String(on), title: o.value,
      onclick: () => choose(o.value), onkeydown: e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); choose(o.value); } },
    }, h('div', { class: 'name-cell' }, h('span', null, o.label), (sub ?? o.sub) && h('span', { class: 'sub' }, sub ?? o.sub)),
    o.meta && h('span', { class: 'meta' }, o.meta), multi && icon(on ? 'check' : 'plus'));
  };
  const draw = () => {
    const all = options();
    const ql = q.toLowerCase();
    const typed = values.filter(v => !all.some(o => o.value === v)).map(v => row({ value: v, label: v }, 'typed value'));
    const shown = all.filter(o => values.includes(o.value) || !ql || `${o.label} ${o.value} ${o.sub || ''} ${o.meta || ''}`.toLowerCase().includes(ql));
    const exact = all.some(o => o.value === q || o.label === q) || values.includes(q);
    clear(list, none && !multi && row({ value: '', label: none }), typed, shown.map(o => row(o)),
      q && !exact && h('div', { class: 'opt use', role: 'option', tabindex: 0, onclick: () => { choose(q); filter.value = ''; q = ''; draw(); } }, icon('plus'), `Use “${q}”`),
      !shown.length && !typed.length && !q && (!none || loading?.()) && h('div', { class: 'empty' }, loading?.() ? 'Loading…' : 'Nothing to pick: type a value in the filter'));
    if (none && !multi) list.firstChild.setAttribute('aria-selected', String(!values.length));
  };
  const el = h('div', { class: 'pick' }, h('label', { class: 'filter' }, icon('search'), filter), list);
  el.refresh = () => { draw(); prepare?.().then(draw); };
  el.set = v => { values = [].concat(v ?? []).filter(x => x !== ''); draw(); };
  el.refresh();
  return el;
}

export function combo({ options = () => [], value, multi, placeholder, onchange, loading, prepare }) {
  let values = multi ? [...(value || [])] : [];
  const inp = h('input', { type: 'text', autocomplete: 'off', spellcheck: 'false', placeholder, role: 'combobox', 'aria-expanded': 'false' });
  if (!multi) inp.value = value || '';
  const box = h('div', { class: 'chips' });
  const wrap = h('div', { class: 'combo' }, box);
  let pop = null, active = 0, list = [];
  const labelOf = v => options().find(o => o.value === v)?.label || v;
  const draw = () => {
    clear(box, multi && values.map(v => h('span', { class: 'chip input-chip' }, labelOf(v),
      h('button', { type: 'button', 'aria-label': 'Remove', onclick: () => { values = values.filter(x => x !== v); emit(); draw(); } }, icon('close')))), inp);
  };
  const emit = () => onchange?.(multi ? [...values] : inp.value.trim());
  const pick = o => {
    if (multi) { if (!values.includes(o.value)) values.push(o.value); inp.value = ''; draw(); inp.focus(); }
    else { inp.value = o.value; inp.title = o.label; }
    emit();
    if (multi) pop?.update(); else closePop();
  };
  const filter = () => {
    const q = inp.value.trim().toLowerCase();
    const all = options().filter(o => !multi || !values.includes(o.value));
    const exact = all.find(o => o.value === inp.value || o.label === inp.value);
    list = (!q || (exact && !multi) ? all : all.filter(o => (o.label + ' ' + o.value + ' ' + (o.sub || '')).toLowerCase().includes(q))).slice(0, 200);
  };
  const render = el => {
    filter();
    active = Math.min(active, Math.max(0, list.length - 1));
    clear(el, list.length ? list.map((o, i) => h('div', {
      class: 'opt' + (i === active ? ' active' : ''), role: 'option', 'aria-selected': String(multi ? false : o.value === inp.value),
      onmousedown: e => { e.preventDefault(); pick(o); },
    }, h('div', { class: 'name-cell' }, h('span', null, o.label), o.sub && h('span', { class: 'sub' }, o.sub)), o.meta && h('span', { class: 'meta' }, o.meta)))
      : h('div', { class: 'empty' }, loading?.() ? 'Loading…' : (inp.value ? 'No match: the text is used as is' : 'Nothing to pick: type a value')));
  };
  const openPop = () => { if (!pop) { pop = popup(box, render); inp.setAttribute('aria-expanded', 'true'); } else pop.update(); };
  const closePop = () => { pop?.close(); pop = null; inp.setAttribute('aria-expanded', 'false'); };
  inp.addEventListener('focus', () => { active = 0; openPop(); prepare?.().then(() => pop?.update()); });
  inp.addEventListener('blur', () => { closePop(); if (multi && inp.value.trim()) { values.push(inp.value.trim()); inp.value = ''; draw(); emit(); } });
  inp.addEventListener('input', () => { active = 0; openPop(); if (!multi) emit(); });
  inp.addEventListener('keydown', e => {
    if (e.key === 'ArrowDown') { e.preventDefault(); active = Math.min(active + 1, list.length - 1); pop?.update(); pop?.el.querySelector('.active')?.scrollIntoView({ block: 'nearest' }); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); active = Math.max(active - 1, 0); pop?.update(); pop?.el.querySelector('.active')?.scrollIntoView({ block: 'nearest' }); }
    else if (e.key === 'Enter' && pop && list[active]) { e.preventDefault(); pick(list[active]); }
    else if (e.key === 'Enter' && multi && inp.value.trim()) { e.preventDefault(); values.push(inp.value.trim()); inp.value = ''; draw(); emit(); }
    else if (e.key === 'Backspace' && multi && !inp.value && values.length) { values.pop(); draw(); emit(); }
    else if (e.key === 'Escape' && pop) { e.stopPropagation(); closePop(); }
  });
  draw();
  wrap.refresh = () => { draw(); pop?.update(); };
  wrap.set = v => { if (multi) values = [...(v || [])]; else inp.value = v || ''; draw(); };
  return wrap;
}

export { icon };
