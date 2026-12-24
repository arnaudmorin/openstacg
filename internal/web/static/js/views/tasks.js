import { h, iconBtn } from '../dom.js';

const panel = h('div', { class: 'tasks', role: 'status' });
document.body.append(panel);

// A long job, shown in the corner of every page until its end.
export function task(label, cancel) {
  const text = h('span', { class: 'faint' });
  const bar = h('progress', { max: 1 });
  const el = h('div', { class: 'task' }, h('div', { class: 'top' }, h('span', { class: 'n', title: label }, label), text,
    cancel && iconBtn('close', 'Cancel', cancel, true)), bar);
  panel.append(el);
  return {
    text: v => { text.textContent = v; },
    progress: v => { bar.value = v; },
    end: () => el.remove(),
  };
}
