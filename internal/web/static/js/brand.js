import { drawing } from './icons.js';

const NS = 'http://www.w3.org/2000/svg';
const N = 200;
const FLAT = 'M2 30H54';
const FRAME = 'M2 30H16V9.6a4 4 0 0 1 4-4H36a4 4 0 0 1 4 4V30H54';
const rad = a => a * Math.PI / 180;

function fig({ x, back, front, arms, h = 1, lean = 0 }) {
  const Y = y => 30 - (30 - y) * h;
  const P = (px, py) => `${px.toFixed(2)} ${Y(py).toFixed(2)}`;
  const hip = [x, 21.5], sh = [x + .6 + lean, 15.2], neck = [x + .8 + lean, 13.6], r = 3.2 * h;
  const arm = ([a1, a2]) => {
    const e = [sh[0] + 5.2 * Math.cos(rad(a1)), sh[1] + 5.2 * Math.sin(rad(a1))];
    const w = [e[0] + 4.6 * Math.cos(rad(a2)), e[1] + 4.6 * Math.sin(rad(a2))];
    return `L${P(...e)}L${P(...w)}L${P(...e)}L${P(...sh)}`;
  };
  return `M2 30H${(x + back).toFixed(2)}L${P(...hip)}L${P(...sh)}L${P(...neck)}` +
    `a${r} ${r} 0 1 1 0 ${-2 * r}a${r} ${r} 0 1 1 0 ${2 * r}L${P(...sh)}` +
    arm(arms[0]) + arm(arms[1]) + `L${P(...hip)}L${(x + front).toFixed(2)} 30H54`;
}

const DOWN = [[98, 92], [82, 88]];
const FWD = [70, 40], BACK = [118, 112];
const stride = (x, i) => i % 2
  ? fig({ x, back: -1, front: 1.5, arms: DOWN, lean: .3 })
  : fig({ x, back: -4.5, front: 4.5, arms: i % 4 ? [BACK, FWD] : [FWD, BACK], lean: .6 });

const SCRIPT = [
  [FLAT, 700, 500],
  [fig({ x: 12, back: -1.5, front: 1.5, arms: DOWN, h: .45 }), 500, 0],
  [fig({ x: 12, back: -1.5, front: 1.5, arms: DOWN }), 450, 150],
  ...[1, 2, 3, 4, 5, 6, 7].map(i => [stride(12 + i * 2.3, i), 330, 0]),
  [fig({ x: 28, back: -3, front: 3, arms: [[-150, -115], [-30, -65]] }), 450, 900],
  [FRAME, 900, 2200, true],
  [FLAT, 800, 0],
];

function sample(d, svg) {
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('d', d);
  svg.append(p);
  const len = p.getTotalLength(), pts = [];
  for (let i = 0; i < N; i++) {
    const { x, y } = p.getPointAtLength(len * i / (N - 1));
    pts.push(x, y);
  }
  p.remove();
  return pts;
}

const ease = t => t < .5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
const toD = pts => 'M' + pts.map(v => v.toFixed(2)).join(' ').replace(/(\S+ \S+) /g, '$1L');

export function brand(el) {
  const svg = drawing(FRAME, '0 0 56 40');
  const logo = document.createElementNS(NS, 'image');
  for (const [k, v] of Object.entries({ href: '/static/openstack.png', x: 16, y: 6.2, width: 24, height: 23.4 })) logo.setAttribute(k, v);
  svg.append(logo);
  svg.classList.add('logo');
  el.append(svg);
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  let tries = 0;
  const boot = () => { if (svg.isConnected) animate(svg); else if (tries++ < 120) requestAnimationFrame(boot); };
  boot();
}

function animate(svg) {
  const line = svg.querySelector('path');
  const frames = SCRIPT.map(([d, dur, hold, img]) => ({ pts: sample(d, svg), dur, hold, img }));
  let i = frames.length - 2, from = frames[i].pts, start = performance.now(), running = false;
  const tick = now => {
    if (!svg.isConnected) { document.removeEventListener('visibilitychange', wake); return; }
    running = !document.hidden;
    if (!running) return;
    const f = frames[(i + 1) % frames.length];
    const t = Math.min(1, Math.max(0, (now - start) / f.dur));
    line.setAttribute('d', toD(from.map((v, j) => v + (f.pts[j] - v) * ease(t))));
    svg.classList.toggle('logo', !!f.img && t === 1 && now - start < f.dur + f.hold - 400);
    if (t === 1 && now - start >= f.dur + f.hold) {
      i = (i + 1) % frames.length;
      from = f.pts;
      start = now;
    }
    requestAnimationFrame(tick);
  };
  const wake = () => { if (!document.hidden && !running) { start = performance.now(); requestAnimationFrame(tick); } };
  document.addEventListener('visibilitychange', wake);
  requestAnimationFrame(tick);
}
