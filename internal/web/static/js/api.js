export class ApiError extends Error {
  constructor(message, status, requestId) {
    super(message);
    this.status = status;
    this.requestId = requestId;
  }
}

let inflight = 0;
const busy = d => { inflight += d; document.body.classList.toggle('busy', inflight > 0); };

async function req(method, url, body, quiet) {
  const headers = { 'X-Openstacg': '1' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (!quiet) busy(1);
  try {
    const r = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    const text = await r.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    if (r.status === 401 && !/^\/api\/(os|objects)\//.test(url)) throw new ApiError('The session ended: open the link printed by openstacg web again.', 401);
    if (!r.ok) throw new ApiError(data?.error?.message || r.statusText || 'Request failed', r.status, data?.error?.requestId);
    return data;
  } catch (e) {
    if (e instanceof ApiError) throw e;
    throw new ApiError('openstacg is not reachable: is "openstacg web" still running?', 0);
  } finally {
    if (!quiet) busy(-1);
  }
}

const qs = q => {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q || {})) {
    if (v == null) continue;
    for (const x of [].concat(v)) p.append(k, x);
  }
  const s = p.toString();
  return s ? '?' + s : '';
};

const osURL = (svc, path, q) => `/api/os/${svc}${path.startsWith('/') ? '' : '/'}${path}${qs(q)}`;

export const os = {
  get: (svc, path, q) => req('GET', osURL(svc, path, q)),
  post: (svc, path, body) => req('POST', osURL(svc, path), body ?? {}),
  put: (svc, path, body) => req('PUT', osURL(svc, path), body ?? {}),
  patch: (svc, path, body) => req('PATCH', osURL(svc, path), body ?? {}),
  del: (svc, path) => req('DELETE', osURL(svc, path)),
};

// The query of the next page link, wherever the service puts it.
function nextQuery(data) {
  let href = null;
  for (const [k, v] of Object.entries(data || {})) {
    if (k.endsWith('_links') && Array.isArray(v)) href = v.find(l => l.rel === 'next')?.href || href;
  }
  if (!href && Array.isArray(data?.links)) href = data.links.find(l => l.rel === 'next')?.href;
  if (!href && data?.links?.next) href = data.links.next;
  if (!href && typeof data?.next === 'string') href = data.next;
  if (!href) return null;
  return Object.fromEntries(new URL(href, 'http://x').searchParams);
}

export async function listAll(svc, path, key, q = {}, pages = 50) {
  let out = [];
  let query = q;
  for (let page = 0; page < pages; page++) {
    const data = await os.get(svc, path, query);
    const items = data?.[key] || [];
    out = out.concat(items);
    const next = items.length ? nextQuery(data) : null;
    if (!next) break;
    query = { ...q, ...next };
  }
  return out;
}

const objURL = (store, op, q) => `/api/objects/${store}${op}${qs(q)}`;

export const objects = {
  containers: store => req('GET', objURL(store, '')),
  list: (store, container, prefix, marker) => req('GET', objURL(store, '/list', { container, prefix, marker })),
  count: async (store, container, prefix) => (await req('GET', objURL(store, '/count', { container, prefix }))).count,
  url: (store, container, name) => objURL(store, '/download', { container, name }),
  // fetch cannot tell the progress of an upload.
  upload(store, container, name, file, onprogress, signal) {
    return new Promise((resolve, reject) => {
      const x = new XMLHttpRequest();
      x.open('PUT', objURL(store, '/upload', { container, name }));
      x.setRequestHeader('X-Openstacg', '1');
      x.setRequestHeader('Content-Type', file.type || 'application/octet-stream');
      x.upload.onprogress = e => onprogress(e.loaded);
      x.onload = () => {
        if (x.status < 300) { resolve(); return; }
        let err;
        try { err = JSON.parse(x.responseText).error; } catch { /* no details */ }
        reject(new ApiError(`${name}: ${err?.message || x.statusText}`, x.status, err?.requestId));
      };
      x.onerror = () => reject(new ApiError(`${name}: the upload was interrupted`, 0));
      x.onabort = () => reject(signal.reason);
      signal.addEventListener('abort', () => x.abort());
      x.send(file);
    });
  },
};

export const whoami = () => req('GET', '/api/whoami');
export const spec = () => req('GET', '/api/spec');
export const activity = () => req('GET', '/api/activity', undefined, true);

export async function run(argv, files, id) {
  const res = await req('POST', '/api/run', { argv, files, id });
  if (res.code !== 0) {
    const lines = (res.stderr || 'Command failed').split('\n').filter(Boolean);
    const msg = (lines.find(l => l.startsWith('Error:')) || lines.pop()).replace(/^Error:\s*/, '');
    const e = new ApiError(msg, 0, (res.stderr.match(/Request-ID: ([\w-]+)/) || [])[1]);
    e.result = res;
    throw e;
  }
  return res;
}
