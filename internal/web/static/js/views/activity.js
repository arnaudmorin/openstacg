import { activity as fetchActivity } from '../api.js';
import { h, clear, sheet, segmented, copyable, shellQuote, empty } from '../dom.js';

export function activity() {
  let tab = 'commands', data = null, timer = 0, open = true;
  const listEl = h('div', { class: 'act' });
  const s = sheet({ title: 'Activity', sub: 'What this page ran, newest first', onclose: () => { open = false; clearTimeout(timer); } });
  clear(s.body, h('div', { class: 'toolbar' }, segmented([{ value: 'commands', label: 'Commands' }, { value: 'calls', label: 'API calls' }], tab, v => { tab = v || 'commands'; draw(); })), listEl);

  const ms = d => d < 1 ? `${Math.round(d * 1000)} ms` : `${d.toFixed(1)} s`;
  const path = u => { try { const x = new URL(u); return x.host + x.pathname + x.search; } catch { return u; } };

  function draw() {
    if (tab === 'commands') {
      const runs = [...(data?.runs || [])].reverse();
      clear(listEl, runs.length ? runs.map(r => {
        const line = ['openstacg', ...r.argv].map(shellQuote).join(' ');
        return h('div', { class: 'e' + (r.code ? ' bad' : '') }, h('span', { class: 'm' }, r.running ? 'running' : r.code ? `exit ${r.code}` : 'ok'),
          copyable(line, line, 'u'), h('span', { class: 'd' }, r.running ? r.progress : ms(r.dur)));
      }) : empty('Nothing ran yet', 'Commands run from this page show up here'));
    } else {
      const calls = [...(data?.calls || [])].reverse();
      clear(listEl, calls.length ? calls.map(c => h('div', { class: 'e' + (c.status >= 400 ? ' bad' : '') },
        h('span', { class: 'm' }, `${c.method} ${c.status}`), h('span', { class: 'u' }, path(c.url)), h('span', { class: 'd' }, ms(c.dur))))
        : empty('No API call yet', null));
    }
  }

  async function tick() {
    try {
      const next = await fetchActivity();
      if (JSON.stringify(next) !== JSON.stringify(data)) { data = next; draw(); }
    } catch { /* keep the last list */ }
    if (open) timer = setTimeout(tick, 2000);
  }
  tick();
}
