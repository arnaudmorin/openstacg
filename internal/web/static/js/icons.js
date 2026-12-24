const P = {
  overview: 'M4 13a8 8 0 0 1 16 0M2 17h20M12 13l3.5-4',
  compute: 'M5 4h14a1 1 0 0 1 1 1v5H4V5a1 1 0 0 1 1-1ZM4 10h16v8a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-8M7.5 7h.01M7.5 14.5h.01M11 7h5M11 14.5h5',
  image: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18ZM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5M12 6a6 6 0 0 1 6 6',
  volume: 'M5 6c0-1.7 3.1-3 7-3s7 1.3 7 3-3.1 3-7 3-7-1.3-7-3ZM5 6v12c0 1.7 3.1 3 7 3s7-1.3 7-3V6M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3',
  share: 'M3 6a1 1 0 0 1 1-1h5l2 2.5h9a1 1 0 0 1 1 1V18a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1ZM12 11a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3M8.5 16.5c.6-1.6 1.9-2.5 3.5-2.5s2.9.9 3.5 2.5',
  bucket: 'M4 6c0-1.4 3.6-2.5 8-2.5s8 1.1 8 2.5-3.6 2.5-8 2.5S4 7.4 4 6ZM4 6l2 12.500c.2 1.1 2.8 2 6 2s5.8-.9 6-2L20 6',
  folder: 'M3 6a1 1 0 0 1 1-1h5l2 2.5h9a1 1 0 0 1 1 1V18a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Z',
  file: 'M6 3h9l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1ZM14 3v5h5',
  download: 'M12 4v11M7.5 11l4.5 4.5 4.5-4.500M5 20h14',
  upload: 'M12 16V5M7.5 9 12 4.5 16.5 9M5 20h14',
  network: 'M12 3a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM5 16a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM19 16a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM10.8 7.6 6.2 16.4M13.2 7.6l4.6 8.8M7.5 18.5h9',
  balancer: 'M4 12h5M9 12c4 0 4-6 8-6h3M9 12h11M9 12c4 0 4 6 8 6h3M17.5 4l2.5 2-2.5 2M17.5 10l2.5 2-2.5 2M17.5 16l2.5 2-2.5 2',
  dns: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18ZM3.5 9h17M3.5 15h17M12 3c-2.5 2.6-3.6 5.6-3.6 9s1.1 6.4 3.6 9M12 3c2.5 2.6 3.6 5.6 3.6 9s-1.1 6.4-3.6 9',
  workflow: 'M4 4h6v5H4zM14 9.5h6v5h-6zM4 15h6v5H4zM7 9v6M10 6.5h4.5a2 2 0 0 1 2 2v1M10 17.5h4.5a2 2 0 0 0 2-2v-1',
  pause: 'M8 5v14M16 5v14',
  identity: 'M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM4.5 20c.8-3.7 3.8-6 7.5-6s6.7 2.3 7.5 6',
  storage: 'M4 6h16v5H4zM4 13h16v5H4zM7.5 8.5h.01M7.5 15.5h.01',
  terminal: 'M4 5h16a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1ZM7 9.5l3 2.5-3 2.5M12.5 15h4.5',
  activity: 'M2 12h4l2.5-6 4 12 3-9 1.5 3H22',
  search: 'M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13ZM15.5 15.5 20 20',
  close: 'M6 6l12 12M18 6 6 18',
  plus: 'M12 5v14M5 12h14',
  more: 'M12 5.5h.01M12 12h.01M12 18.5h.01',
  copy: 'M9 9h10a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H9a1 1 0 0 1-1-1V10a1 1 0 0 1 1-1ZM5 15H4.5A1.5 1.5 0 0 1 3 13.5v-9A1.5 1.5 0 0 1 4.5 3h9A1.5 1.5 0 0 1 15 4.5V5',
  refresh: 'M20 5v5h-5M4 19v-5h5M5.6 9a7 7 0 0 1 12-2.2L20 10M4 14l2.4 3.2a7 7 0 0 0 12-2.2',
  play: 'M7 4.5v15l12-7.5Z',
  stop: 'M6.5 6.5h11v11h-11z',
  reboot: 'M12 3v6M7 5.5a8 8 0 1 0 10 0',
  trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12M9 7V4h6v3',
  console: 'M3 5h18v11H3zM8 20h8M12 16v4M7 9l2 1.5L7 12',
  link: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  chevron: 'M9 6l6 6-6 6',
  down: 'M6 9l6 6 6-6',
  back: 'M19 12H5M11 6l-6 6 6 6',
  external: 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
  key: 'M8 11a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM10.8 12.2 19 4M16 7l2.5 2.5M14 9l2 2',
  edit: 'M4 20h4L19 9l-4-4L4 16v4ZM13.5 6.5l4 4',
  shield: 'M12 3l7 3v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6l7-3Z',
  log: 'M6 3h9l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1ZM14 3v5h5M8.5 12h7M8.5 15.5h7',
  run: 'M6 4.5v15l6-4.5M13 7.5l6 4.5-6 4.5',
};

const NS = 'http://www.w3.org/2000/svg';

export function icon(name, cls = '') {
  const s = document.createElementNS(NS, 'svg');
  s.setAttribute('viewBox', '0 0 24 24');
  s.setAttribute('class', ('i ' + cls).trim());
  s.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('d', P[name] || P.more);
  s.append(p);
  return s;
}

export function drawing(d, viewBox = '0 0 200 96') {
  const s = document.createElementNS(NS, 'svg');
  s.setAttribute('viewBox', viewBox);
  s.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('d', d);
  s.append(p);
  return s;
}
