import { run } from '../api.js';
import { h, clear, btn, sheet, field, input, textarea, select, cliLine, snack, errSnack, copy, status, kv, short, pretty } from '../dom.js';
import { nameOf } from '../resources.js';
import { refresh, watch } from '../store.js';
import { section, table, when, faint, link } from './parts.js';

const TYPES = ['opaque', 'passphrase', 'symmetric', 'private', 'public', 'certificate'];
const uuid = ref => String(ref || '').split('/').pop();

// The payload goes as a file: it must not show in the command line nor in the activity.
export function secretForm() {
  const v = { name: '', type: 'opaque', payload: '', expiration: '' };
  const s = sheet({ title: 'Create secret', sub: 'openstacg secret store', full: true });
  const line = cliLine();
  const argv = () => ['secret', 'store', ...(v.name ? ['--name', v.name] : []), '--secret-type', v.type,
    ...(v.expiration ? ['--expiration', new Date(v.expiration).toISOString().slice(0, 19)] : []), '--payload-content-type', 'text/plain'];
  const update = () => { payF.hint(); line.set([...argv(), '--file', '<file>']); };
  const text = textarea({ rows: 8, autocomplete: 'off', oninput: () => { v.payload = text.value; update(); } });
  const payF = field('Payload', text, { required: true, hint: 'Text only: a password, a key or a certificate in PEM format' });
  const submit = async () => {
    if (!v.payload) { payF.hint('Required', true); text.focus(); return; }
    save.disabled = true;
    try {
      const { data } = await run([...argv(), '--file', '<file>'], { '<file>': v.payload });
      s.close();
      refresh('secrets');
      const id = uuid(data?.['Secret href']);
      snack(`Created secret ${v.name || short(id)}`, id ? { action: { label: 'Open', run: () => { location.hash = `#/secrets/${id}`; } } } : {});
    } catch (e) {
      errSnack(e);
      save.disabled = false;
    }
  };
  const save = btn('Create', submit, { kind: 'filled', ico: 'check' });
  clear(s.body, h('div', { class: 'form' },
    field('Name', input({ oninput: e => { v.name = e.target.value.trim(); update(); } })),
    field('Type', select(TYPES.map(t => ({ value: t, label: pretty(t) })), v.type, x => { v.type = x; update(); })),
    payF,
    field('Expiration', input({ type: 'datetime-local', oninput: e => { v.expiration = e.target.value; update(); } }), { hint: 'Optional' })));
  s.foot(line, h('div', { class: 'acts' }, h('div', { class: 'grow' }), btn('Cancel', () => s.close(), { kind: 'text' }), save));
  update();
}

export function secrets(id, get, el) {
  const facts = h('div');
  const out = h('pre', { class: 'out', hidden: true });
  const fetchPayload = async () => {
    const type = get()?.content_types?.default || 'text/plain';
    return (await run(['secret', 'get', '--payload', '--payload_content_type', type, id])).data?.Payload ?? '';
  };
  const show = btn('Show', async () => {
    if (out.hidden) {
      try { out.textContent = await fetchPayload(); } catch (e) { errSnack(e); return; }
    } else out.textContent = '';
    out.hidden = !out.hidden;
    show.lastChild.textContent = out.hidden ? 'Show' : 'Hide';
  }, { kind: 'text', ico: 'key' });
  const none = h('div', { hidden: true }, faint('This secret has no payload'));
  const pay = section('Payload', show, btn('Copy', () => fetchPayload().then(copy, errSnack), { kind: 'text', ico: 'copy' }));
  const acl = h('div', null, faint('Loading access…'));
  clear(el, facts, pay, out, none, section('Access'), acl);
  let closed = false;
  run(['acl', 'get', id]).then(({ data }) => {
    if (closed) return;
    const a = [].concat(data || [])[0] || {};
    const users = [].concat(a.Users || []).filter(Boolean);
    clear(acl, faint(a['Project Access'] === false ? 'Only its creator and the users below can read it' : 'Every user of the project can read it'),
      users.length > 0 && h('div', { class: 'chips' }, users.map(u => h('span', { class: 'chip' }, nameOf('users', u)))));
  }, e => !closed && clear(acl, faint(e.message)));
  const update = o => {
    if (!o) return;
    clear(facts, kv({
      Status: status(o.status), Type: pretty(o.secret_type || ''), 'Content type': o.content_types?.default,
      Algorithm: [o.algorithm, o.bit_length, o.mode].filter(Boolean).join(' '), Expires: when(o.expiration), Created: when(o.created), Creator: nameOf('users', o.creator_id),
    }, { order: ['Status', 'Type', 'Content type', 'Algorithm', 'Expires', 'Created', 'Creator'] }));
    show.disabled = !o.content_types;
    none.hidden = !!o.content_types;
  };
  update(get());
  return { update, close: () => { closed = true; out.textContent = ''; } };
}

export function containers(id, get, el) {
  const secs = h('div');
  clear(el, section('Secrets'), secs);
  const update = o => o && clear(secs, table(o.secret_refs || [], [
    { t: 'Use', v: r => r.name || '—' },
    { t: 'Secret', v: r => link('secrets', uuid(r.secret_ref), nameOf('secrets', uuid(r.secret_ref))) },
  ]) || faint('No secret'));
  const unsub = watch('secrets', () => update(get()));
  return { update, close: unsub };
}
