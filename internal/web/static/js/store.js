const defs = new Map();
const entries = new Map();
const FRESH = 20000;
const POLL = 3000;

export function define(key, def) { defs.set(key, def); }

function entry(key) {
  let e = entries.get(key);
  if (!e) entries.set(key, e = { data: undefined, error: null, at: 0, p: null, subs: new Set(), timer: 0 });
  return e;
}

const notify = key => { const e = entry(key); e.subs.forEach(fn => fn(e)); };

export const peek = key => entries.get(key)?.data;
export const state = key => entry(key);

export function load(key, force) {
  const e = entry(key);
  const def = defs.get(key);
  if (!def) return Promise.reject(new Error('unknown resource ' + key));
  if (e.p) return e.p;
  if (!force && e.data !== undefined && Date.now() - e.at < FRESH) return Promise.resolve(e.data);
  e.p = def.fetch()
    .then(d => { e.data = d; e.error = null; e.at = Date.now(); return d; },
      err => { e.error = err; throw err; })
    .finally(() => { e.p = null; notify(key); poll(key); });
  notify(key);
  return e.p;
}

// Lists with items in a transient state reload until they settle.
function poll(key) {
  const e = entry(key);
  const def = defs.get(key);
  clearTimeout(e.timer);
  if (!def.transient || !Array.isArray(e.data) || !e.data.some(def.transient)) return;
  e.timer = setTimeout(() => load(key, true).catch(() => {}), POLL);
}

export function watch(key, fn) {
  const e = entry(key);
  e.subs.add(fn);
  if (e.data !== undefined || e.error) fn(e);
  load(key).catch(() => {});
  return () => e.subs.delete(fn);
}

export function patch(key, fn) {
  const e = entry(key);
  if (e.data === undefined) return;
  e.data = fn(e.data);
  notify(key);
}

export const refresh = (...keys) => Promise.allSettled(keys.filter(k => defs.has(k)).map(k => load(k, true)));

export function known(key) { return defs.has(key); }
