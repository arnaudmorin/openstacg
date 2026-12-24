import { whoami } from './api.js';
import { h, clear, closeTop, closeAll, errSnack, icon, copyable } from './dom.js';
import { brand } from './brand.js';
import { R, me } from './resources.js';
import { load } from './store.js';
import { overview } from './views/overview.js';
import { list } from './views/list.js';
import { commands, palette } from './views/commands.js';
import { activity } from './views/activity.js';
import { browse } from './views/objects.js';

const SECTIONS = [
  { id: 'overview', label: 'Overview', icon: 'overview' },
  { id: 'compute', label: 'Compute', icon: 'compute', tabs: ['servers', 'flavors', 'keypairs', 'servergroups'] },
  { id: 'images', label: 'Images', icon: 'image', tabs: ['images'] },
  { id: 'volumes', label: 'Volumes', icon: 'volume', tabs: ['volumes', 'snapshots', 'backups', 'voltypes'] },
  { id: 'shares', label: 'Shares', icon: 'share', tabs: ['shares', 'ssnaps', 'sharenets'] },
  { id: 'objects', label: 'Objects', icon: 'bucket', tabs: ['swift', 's3'] },
  { id: 'network', label: 'Network', icon: 'network', tabs: ['networks', 'subnets', 'routers', 'ports', 'secgroups', 'fips'] },
  { id: 'lb', label: 'Balancers', icon: 'balancer', tabs: ['lbs'] },
  { id: 'dns', label: 'DNS', icon: 'dns', tabs: ['zones'] },
  { id: 'secrets', label: 'Secrets', icon: 'key', tabs: ['secrets', 'containers'] },
  { id: 'workflow', label: 'Workflows', icon: 'workflow', tabs: ['workflows', 'executions'] },
  { id: 'identity', label: 'Identity', icon: 'identity', tabs: ['projects', 'users'] },
  { id: 'admin', label: 'Admin', icon: 'shield', admin: true, tabs: ['hypervisors', 'computesvcs', 'aggregates', 'computemigs', 'bmnodes', 'bmports'] },
  { id: 'commands', label: 'Commands', icon: 'terminal' },
];

const $ = s => document.querySelector(s);
let sections = [];
let cleanup = null;
let current = '';

function nav() {
  clear($('.nav'), sections.map(s => h('a', { href: '#/' + (s.tabs?.[0] || (s.id === 'overview' ? '' : s.id)), 'data-id': s.id },
    h('span', { class: 'pill' }, icon(s.icon)), h('span', { class: 'label' }, s.label))));
}

function sectionOf(key) {
  if (!key) return sections[0];
  return sections.find(s => s.id === key || s.tabs?.includes(key)) || sections[0];
}

function route() {
  const [key = '', ...rest] = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  const sec = sectionOf(key);
  document.querySelectorAll('.nav a').forEach(a => a.dataset.id === sec.id ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current'));
  $('.nav a[aria-current=page]')?.scrollIntoView({ block: 'nearest' });
  clear($('.bar .title'), sec.label);
  document.title = `${sec.label} · openstacg`;
  line(true);
  const view = key + '|' + (key === 'commands' || R[key]?.store ? JSON.stringify(rest) : '');
  if (view === current && R[key]) { cleanup?.detail?.(rest[0]); return; }
  current = view;
  closeAll();
  if (typeof cleanup === 'function') cleanup();
  cleanup = null;
  const main = $('.content');
  clear(main);
  main.scrollTop = 0;
  if (sec.id === 'overview') cleanup = overview(main, sections);
  else if (sec.id === 'commands') cleanup = commands(main, rest[0]);
  else if (R[key].store && rest[0]) cleanup = browse(main, key, rest[0], rest[1]);
  else cleanup = list(main, key, sec.tabs, rest[0]);
}

// The line: the app bar horizon bends into a pocket around the active section.
let cy = null, anim = 0;
function line(animate) {
  const svg = $('#line');
  const active = $('.nav a[aria-current=page] .pill');
  const W = $('.rail').getBoundingClientRect().width, vw = innerWidth, vh = innerHeight, Y = 64;
  svg.setAttribute('viewBox', `0 0 ${vw} ${vh}`);
  const r = active?.getBoundingClientRect(), n = $('.nav').getBoundingClientRect();
  const target = r && r.top >= n.top - 1 && r.bottom <= n.bottom + 1 ? r.top + 16 : null;
  const d = c => c == null
    ? `M${vw} ${Y}H${W + 16}Q${W} ${Y} ${W} ${Y + 16}V${vh}`
    : `M${vw} ${Y}H${W + 16}Q${W} ${Y} ${W} ${Y + 16}V${c - 40}C${W} ${c - 24} ${W - 4} ${c - 16} ${W - 20} ${c - 16}H28A16 16 0 0 0 28 ${c + 16}H${W - 20}C${W - 4} ${c + 16} ${W} ${c + 24} ${W} ${c + 40}V${vh}`;
  const paint = c => svg.querySelectorAll('path').forEach(p => p.setAttribute('d', d(c)));
  cancelAnimationFrame(anim);
  if (!animate || cy == null || target == null || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    cy = target;
    paint(cy);
    return;
  }
  const from = cy, start = performance.now(), dur = 500;
  const step = now => {
    const t = Math.min(1, (now - start) / dur);
    cy = from + (target - from) * (1 - Math.pow(1 - t, 4));
    paint(cy);
    if (t < 1) anim = requestAnimationFrame(step);
  };
  anim = requestAnimationFrame(step);
}

async function boot() {
  brand($('.brand'));
  $('.activity').append(icon('activity'));
  $('.search').addEventListener('click', () => palette());
  $('.activity').addEventListener('click', () => activity());
  const pulse = $('#line .pulse');
  pulse.setAttribute('pathLength', '2000');
  pulse.style.strokeDasharray = '80 1920';
  let who;
  try {
    who = await whoami();
  } catch (e) {
    errSnack(e);
    return;
  }
  Object.assign(me, who);
  me.services = who.services || [];
  clear($('.who'),
    h('span', null, [who.userDescription || who.user, who.projectDescription || who.project].filter(Boolean).flatMap((x, i) => [i ? ' · ' : '', copyable(x)])),
    h('span', { class: 'faint' }, [who.cloud, who.region].filter(Boolean).join(' · ') || 'OpenStack'));
  const usable = t => me.services.includes(R[t].svc);
  sections = SECTIONS.filter(s => (!s.tabs || s.tabs.some(usable)) && (!s.admin || me.roles?.includes('admin')))
    .map(s => s.tabs ? { ...s, tabs: s.tabs.filter(usable) } : s);
  nav();
  addEventListener('hashchange', route);
  addEventListener('resize', () => line(false));
  $('.nav').addEventListener('scroll', () => line(false));
  route();
  const pre = ['flavors', 'images', 'networks', 'subnets', 'keypairs', 'secgroups', 'servers', 'volumes', 'fips', 'routers', 'azs', 'limits.compute', 'limits.volume', 'quota.network'];
  for (const k of pre) {
    const svc = R[k]?.svc || { azs: 'compute', 'limits.compute': 'compute', 'limits.volume': 'volume', 'quota.network': 'network' }[k];
    if (me.services.includes(svc)) load(k).catch(() => {});
  }
}

addEventListener('keydown', e => {
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName);
  if ((e.key === 'k' && (e.ctrlKey || e.metaKey)) || (e.key === '/' && !typing)) { e.preventDefault(); palette(); }
  else if (e.key === 'Escape' && closeTop()) e.preventDefault();
});

boot();
