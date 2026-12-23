import { h, clear, btn, bytes, copyable } from '../dom.js';
import { R, me } from '../resources.js';
import { watch, state } from '../store.js';
import { launch } from './launch.js';
import { openForm, palette } from './commands.js';

const NS = 'http://www.w3.org/2000/svg';
const svg = (tag, attrs) => {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
};

function meter(label, used, max, fmt = String) {
  const unl = max == null || max < 0;
  const pct = unl ? 0 : max === 0 ? 100 : Math.min(100, (used / max) * 100);
  const s = svg('svg', { role: 'img', 'aria-label': `${label}: ${fmt(used)} of ${unl ? 'unlimited' : fmt(max)}` });
  s.append(svg('line', { class: 'track', x1: '0', x2: '100%', y1: '6', y2: '6', 'stroke-dasharray': unl ? '2 6' : 'none' }));
  if (!unl && pct > 0) {
    s.append(svg('line', { class: 'used', x1: '0', x2: pct + '%', y1: '6', y2: '6' }));
    s.append(svg('line', { class: 'tick', x1: pct + '%', x2: pct + '%', y1: '0', y2: '12' }));
  }
  return h('div', { class: 'meter' + (!unl && used >= max && max >= 0 ? ' full' : '') },
    h('div', { class: 'label-l muted' }, label),
    h('div', { class: 'top' }, h('b', null, fmt(used ?? 0)), h('small', null, unl ? 'no limit' : `of ${fmt(max)}`)), s);
}

export function overview(main, sections) {
  const meters = h('div', { class: 'meters' });
  const tiles = h('div', { class: 'tiles' });
  const has = svc => me.services.includes(svc);

  clear(main,
    h('div', { class: 'hello' },
      h('div', { class: 'label' }, 'Project'),
      h('h1', { class: 'display-s' }, me.projectDescription || me.project || me.projectId ? copyable(me.projectDescription || me.project || me.projectId) : 'OpenStack'),
      h('dl', { class: 'facts' }, [
        ['Project name', me.projectDescription && me.project], ['Project ID', me.projectId, 'mono'], ['User', me.userDescription || me.user], ['User name', me.userDescription && me.user], ['User ID', me.userId, 'mono'],
        ['Domain', me.domain], ['Region', me.region], ['Cloud', me.cloud],
      ].filter(([, v]) => v).map(([t, v, cls]) => h('div', null, h('dt', { class: 'label' }, t), h('dd', null, copyable(v, v, cls || '')))))),
    h('div', { class: 'quick' },
      has('compute') && btn('Launch server', () => launch(), { kind: 'filled', ico: 'plus' }),
      has('network') && btn('Create network', () => openForm('network create'), { ico: 'network' }),
      has('volume') && btn('Create volume', () => openForm('volume create'), { ico: 'volume' }),
      btn('Run a command', () => palette(), { ico: 'terminal' })),
    h('div', { class: 'section' }, h('h2', { class: 'headline-s' }, 'Usage')), meters,
    h('div', { class: 'section' }, h('h2', { class: 'headline-s' }, 'Resources')), tiles);

  const draw = () => {
    const c = state('limits.compute').data || {};
    const v = state('limits.volume').data || {};
    const n = state('quota.network').data || {};
    const f = state('limits.share').data || {};
    const nq = k => n[k] && meter(...nqArgs(k));
    const nqArgs = k => [{ floatingip: 'Floating IPs', network: 'Networks', router: 'Routers', port: 'Ports', security_group: 'Security groups' }[k], n[k].used, n[k].limit];
    const ms = [
      has('compute') && c.maxTotalInstances != null && meter('Servers', c.totalInstancesUsed, c.maxTotalInstances),
      has('compute') && c.maxTotalCores != null && meter('vCPUs', c.totalCoresUsed, c.maxTotalCores),
      has('compute') && c.maxTotalRAMSize != null && meter('RAM', c.totalRAMUsed, c.maxTotalRAMSize, x => bytes(x * 1048576)),
      has('volume') && v.maxTotalVolumes != null && meter('Volumes', v.totalVolumesUsed, v.maxTotalVolumes),
      has('volume') && v.maxTotalVolumeGigabytes != null && meter('Storage', v.totalGigabytesUsed, v.maxTotalVolumeGigabytes, x => `${x} GiB`),
      has('volume') && v.maxTotalSnapshots != null && meter('Snapshots', v.totalSnapshotsUsed, v.maxTotalSnapshots),
      has('shared-file-system') && f.maxTotalShares != null && meter('Shares', f.totalSharesUsed, f.maxTotalShares),
      has('shared-file-system') && f.maxTotalShareGigabytes != null && meter('Share storage', f.totalShareGigabytesUsed, f.maxTotalShareGigabytes, x => `${x} GiB`),
      has('network') && nq('floatingip'), has('network') && nq('network'), has('network') && nq('router'),
      has('network') && nq('port'), has('network') && nq('security_group'),
    ].filter(Boolean);
    const loading = ['limits.compute', 'limits.volume', 'limits.share', 'quota.network'].some(k => state(k).p);
    clear(meters, ms.length ? ms : h('div', { class: 'faint' }, loading ? 'Loading quotas…' : 'No quota information'));

    clear(tiles, sections.flatMap(s => s.tabs || []).filter(k => ['servers', 'volumes', 'images', 'networks', 'routers', 'fips', 'secgroups', 'keypairs', 'shares', 'lbs', 'zones'].includes(k))
      .map(k => {
        const d = state(k).data;
        return h('a', { class: 'tile', href: '#/' + k }, h('b', null, d ? d.length : '–'), h('span', { class: 'muted' }, R[k].title));
      }));
  };
  const keys = ['limits.compute', 'limits.volume', 'limits.share', 'quota.network', 'servers', 'volumes', 'images', 'networks', 'routers', 'fips', 'secgroups', 'keypairs', 'shares', 'lbs', 'zones']
    .filter(k => has(R[k]?.svc || { 'limits.compute': 'compute', 'limits.volume': 'volume', 'limits.share': 'shared-file-system', 'quota.network': 'network' }[k]));
  const unsubs = keys.map(k => watch(k, draw));
  draw();
  return () => unsubs.forEach(u => u());
}
