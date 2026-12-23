import { h, clear, btn, status, kv } from '../dom.js';
import { nameOf, gib } from '../resources.js';
import { peek, watch } from '../store.js';
import { openForm } from './commands.js';
import { section, table, contents, when, faint, link } from './parts.js';

export function volumes(id, get, el) {
  const facts = h('div');
  const parts = [['snapshots', 'Snapshots', 'volume snapshot create'], ['backups', 'Backups', 'volume backup create']].map(([key, title, cmd]) => {
    const box = h('div', null, faint(`Loading ${title.toLowerCase()}…`));
    const add = () => {
      const used = get()?.status === 'in-use' ? { '--force': true } : {};
      openForm(cmd, key === 'snapshots' ? { '--volume': id, ...used } : { volume: id, ...used });
    };
    const draw = e => clear(box, e.data === undefined ? faint(e.error?.message || 'Loading…') : table(e.data.filter(x => x.volume_id === id), [
      { t: 'Name', v: x => link(key, x.id, x.name || x.id) },
      { t: 'Status', v: x => status(x.status) },
      { t: 'Created', v: x => when(x.created_at) },
    ]) || faint(`No ${key.slice(0, -1)}`));
    return { key, draw, el: [section(title, btn('Create', add, { kind: 'text', ico: 'plus' })), box] };
  });
  clear(el, facts, parts.map(p => p.el));
  const update = o => o && clear(facts, kv({
    Status: status(o.status), Size: gib(o.size), Type: o.volume_type, Zone: o.availability_zone,
    'Attached to': o.attachments?.length ? h('span', null, o.attachments.flatMap((a, i) => [i ? ', ' : '', link('servers', a.server_id, nameOf('servers', a.server_id)), a.device && ` on ${a.device}`])) : null,
    Image: o.volume_image_metadata?.image_name, Description: o.description, Created: when(o.created_at),
  }, { order: ['Status', 'Size', 'Type', 'Zone', 'Attached to', 'Image', 'Description', 'Created'] }));
  update(get());
  const unsubs = [...parts.map(p => watch(p.key, p.draw)), ...(peek('servers') ? [] : [watch('servers', () => update(get()))])];
  return { update, close: () => unsubs.forEach(u => u()) };
}

export function backups(id, get, el) {
  const facts = h('div');
  const actions = contents();
  clear(actions, btn('Restore', () => openForm('volume backup restore', { backup: id }), { kind: 'filled', ico: 'back' }));
  clear(el, facts);
  const update = o => o && clear(facts, kv({
    Status: status(o.status), Volume: link('volumes', o.volume_id, nameOf('volumes', o.volume_id)), Size: gib(o.size),
    Incremental: o.is_incremental ? 'Yes' : 'No', Container: o.container, Description: o.description, Created: when(o.created_at),
  }, { order: ['Status', 'Volume', 'Size', 'Incremental', 'Container', 'Description', 'Created'] }));
  const unsub = watch('volumes', () => update(get()));
  return { actions, update, close: unsub };
}
