import { run } from '../api.js';
import { h, clear, btn, sheet, field, input, textarea, toggle, pickList, cliLine, snack, errSnack } from '../dom.js';
import { R, getOne, options } from '../resources.js';
import { load, peek, refresh } from '../store.js';

const FILE = '<file>';

const TEMPLATE = `version: '2.0'

hello_world:
  description: Say hello
  input:
    - name: World
  output:
    message: <% $.message %>
  tasks:
    say_hello:
      action: std.echo
      input:
        output: Hello <% $.name %>!
      publish:
        message: <% task().result %>
`;

const parse = v => {
  if (typeof v !== 'string') return v;
  try { return JSON.parse(v); } catch { return v; }
};

export function prettyJSON(v) {
  v = parse(v);
  if (v == null) return '';
  return typeof v === 'string' ? v : JSON.stringify(v, null, 2);
}

export function workflowForm(wf, onsaved) {
  const v = { text: wf?.definition ?? TEMPLATE, isPublic: wf?.scope === 'public', namespace: wf?.namespace || '' };
  const s = sheet({ title: wf ? `Edit ${wf.name}` : 'Create workflow', sub: 'Mistral workflow definition (YAML)', full: true });
  const line = cliLine();
  const argv = () => ['workflow', wf ? 'update' : 'create', FILE, ...(wf ? ['--id', wf.id] : []),
    ...(v.namespace ? ['--namespace', v.namespace] : []), ...(v.isPublic ? ['--public'] : [])];
  const update = () => { defF.hint(); line.set(argv()); };
  const text = textarea({ value: v.text, rows: 24, oninput: () => { v.text = text.value; update(); } });
  const defF = field('Definition', text, { required: true, hint: wf ? null : 'Paste your YAML here, or start from this hello world' });
  const filled = () => { if (v.text.trim()) return true; defF.hint('Required', true); text.focus(); return false; };

  const validate = async () => {
    if (!filled()) return;
    try {
      const { data } = await run(['workflow', 'validate', FILE], { [FILE]: v.text });
      if (data?.valid) { defF.hint(); snack('The definition is valid'); } else defF.hint(data?.error || 'Invalid definition', true);
    } catch (e) { errSnack(e); }
  };
  const submit = async () => {
    if (!filled()) return;
    save.disabled = true;
    try {
      const { data } = await run(argv(), { [FILE]: v.text });
      s.close();
      refresh('workflows');
      const made = data || [];
      if (wf) snack(`Updated ${wf.name}`);
      else snack(`Created ${made.map(w => w.Name).join(', ')}`, made.length === 1 && { action: { label: 'Open', run: () => { location.hash = `#/workflows/${made[0].ID}`; } } } || {});
      onsaved?.().catch(errSnack);
    } catch (e) {
      defF.hint(e.message, true);
      errSnack(e);
      save.disabled = false;
    }
  };
  const save = btn(wf ? 'Save' : 'Create', submit, { kind: 'filled', ico: 'check' });

  clear(s.body, h('div', { class: 'form' }, defF,
    !wf && field('Namespace', input({ oninput: e => { v.namespace = e.target.value.trim(); update(); } }), { hint: 'Optional' }),
    toggle('Public: visible to all projects', v.isPublic, x => { v.isPublic = x; update(); })));
  s.foot(line, h('div', { class: 'acts' }, btn('Validate', validate, { ico: 'check' }), h('div', { class: 'grow' }),
    btn('Cancel', () => s.close(), { kind: 'text' }), save));
  update();
}

export function runForm(wf, preset) {
  const v = { id: wf?.id || '', input: prettyJSON(preset) || '{}', description: '' };
  let touched = preset != null;
  const s = sheet({ title: wf?.name ? `Run ${wf.name}` : 'Run workflow', sub: 'Creates a workflow execution', full: true });
  const line = cliLine();
  const parsed = () => {
    const o = v.input.trim() ? parse(v.input) : {};
    return o && typeof o === 'object' && !Array.isArray(o) ? o : null;
  };
  const argv = () => {
    const o = parsed();
    return ['workflow', 'execution', 'create', v.id || '<workflow>', ...(!o || Object.keys(o).length ? [o ? JSON.stringify(o) : v.input] : []),
      ...(v.description ? ['--description', v.description] : [])];
  };
  const update = () => line.set(argv());
  const text = textarea({ value: v.input, rows: 8, oninput: () => { touched = true; v.input = text.value; inputF.hint(accepts); update(); } });
  let accepts = '';
  const inputF = field('Input', text, { hint: 'JSON object' });

  const describe = async () => {
    const id = v.id;
    if (!id) return;
    try {
      const full = await getOne(R.workflows, id);
      if (id !== v.id) return;
      const params = parse(full.interface)?.input || [];
      const required = params.filter(p => typeof p === 'string');
      const optional = params.filter(p => typeof p === 'object').flatMap(p => Object.entries(p)).map(([k, x]) => `${k} (default ${JSON.stringify(x)})`);
      accepts = ['JSON object', required.length && `required: ${required.join(', ')}`, optional.length && `optional: ${optional.join(', ')}`].filter(Boolean).join(' · ');
      inputF.hint(accepts);
      if (!touched) { v.input = text.value = prettyJSON(Object.fromEntries(required.map(k => [k, '']))); update(); }
    } catch (e) { errSnack(e); }
  };

  const submit = async () => {
    if (!v.id) { pickF.hint('Required', true); return; }
    if (!parsed()) { inputF.hint('Not a valid JSON object', true); text.focus(); return; }
    go.disabled = true;
    try {
      const { data } = await run(argv());
      s.close();
      snack('Execution started');
      refresh('executions');
      location.hash = `#/executions/${data.id}`;
    } catch (e) {
      errSnack(e);
      go.disabled = false;
    }
  };
  const go = btn('Run', submit, { kind: 'filled', ico: 'play' });

  const pickF = !wf && field('Workflow', pickList({
    what: 'workflows', loading: () => !peek('workflows'), prepare: () => load('workflows').catch(() => {}),
    options: () => options('workflows').map((o, i) => ({ ...o, value: peek('workflows')[i].id, sub: peek('workflows')[i].id })),
    onchange: x => { v.id = x; pickF.hint(); update(); describe(); },
  }), { required: true });
  clear(s.body, h('div', { class: 'form' }, pickF, inputF,
    field('Description', input({ oninput: e => { v.description = e.target.value; update(); } }), { hint: 'Optional' })));
  s.foot(line, h('div', { class: 'acts' }, h('div', { class: 'grow' }), btn('Cancel', () => s.close(), { kind: 'text' }), go));
  update();
  describe();
}
