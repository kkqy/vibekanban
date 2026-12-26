// 全部图标随应用一起分发，离线环境也可以使用。
const paths = {
  board: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16M15 4v16"/>',
  list: '<path d="M8 6h13M8 12h13M8 18h13M3 6h.6M3 12h.6M3 18h.6"/>',
  history: '<path d="M3 11a9 9 0 1 1 2.3 7M3 4v7h6M12 7v5l3.5 2"/>',
  robot: '<rect x="4" y="7" width="16" height="13" rx="4"/><path d="M9 13v2m6-2v2M12 7V3h-2M2 12v3m20-3v3"/>',
  blocks:
    '<rect x="3" y="4" width="7" height="7" rx="1.5"/><rect x="3" y="15" width="7" height="6" rx="1.5"/><rect x="14" y="15" width="7" height="6" rx="1.5"/><path d="m17 2 5 5-5 5-5-5z"/>',
  keyboard:
    '<rect x="2" y="5" width="20" height="14" rx="3"/><path d="M6 9h.1m3.9 0h.1m3.9 0h.1m3.9 0h.1M6 12h.1m3.9 0h.1m3.9 0h.1m3.9 0h.1M8 15h8"/>',
  moon: '<path d="M20.8 14.3A9 9 0 0 1 9.7 3.2a9 9 0 1 0 11.1 11.1Z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5"/>',
  search: '<circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 5 5"/>',
  filter:
    '<path d="M3 7h5m4 0h9M3 17h10m4 0h4"/><circle cx="10" cy="7" r="2"/><circle cx="15" cy="17" r="2"/>',
  plus: '<path d="M5 12h14M12 5v14"/>',
  close: '<path d="m6 6 12 12M6 18 18 6"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  right: '<path d="m9 6 6 6-6 6"/>',
  up: '<path d="m6 15 6-6 6 6"/>',
  arrow: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
  todo: '<circle cx="12" cy="12" r="9" stroke-dasharray="3.6 3.45"/>',
  running:
    '<circle cx="12" cy="12" r="9"/><path d="M12 6a6 6 0 0 1 0 12z" fill="currentColor" stroke="none"/>',
  review: '<path d="m12 3 9 9-9 9-9-9z"/><circle cx="12" cy="12" r="1.8" fill="currentColor"/>',
  done: '<circle cx="12" cy="12" r="9" fill="currentColor"/><path d="m8.5 12 2.4 2.5 4.7-5" stroke="var(--paper)"/>',
  check: '<path d="m5 12 4.5 4.5L19 7"/>',
  inbox: '<path d="m3 13 3.5-8h11L21 13v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-5Zm0 0h5l1.7 3h4.6l1.7-3h5"/>',
  eye: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>',
  flag: '<path d="M5 21V4c4-3 8 3 14 0v10c-6 3-10-3-14 0"/>',
  folder: '<path d="M3 18V6a2 2 0 0 1 2-2h4l3 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>',
  git: '<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="5" r="2"/><path d="M6 7v10M6 17c0-6 12-2 12-10"/>',
  people:
    '<circle cx="9" cy="8" r="3.3"/><path d="M2 20v-1a6 5 0 0 1 6-5h2a6 5 0 0 1 6 5v1m0-15a3 3 0 0 1 0 6m2 3a5 5 0 0 1 4 5v1"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  bolt: '<path d="m14 2-11 12h8l-1 8 11-12h-8z"/>',
  pause: '<path d="M8 6v12M16 6v12" stroke-width="4"/>',
  stop: '<rect x="5" y="5" width="14" height="14" rx="2.5"/>',
  play: '<path d="M6 4v16l14-8z" fill="currentColor"/>',
  edit: '<path d="M15 5 4 16l-1 5 5-1L19 9m-4-4 2-2a2 2 0 0 1 3 0l1 1a2 2 0 0 1 0 3l-2 2z"/>',
  trash: '<path d="M3 6h18M9 6V3h6v3M5 6l1 13q0 2 2 2h8q2 0 2-2l1-13M10 10v7m4-7v7"/>',
  file: '<path d="M14 3H6v18h13V8zm0 0v5h5M9 12h6m-6 4h5"/>',
  download: '<path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5"/>',
  upload: '<path d="M12 16V3m-5 5 5-5 5 5M4 15v5h16v-5"/>',
  more: '<circle cx="5" cy="12" r="1" fill="currentColor"/><circle cx="12" cy="12" r="1" fill="currentColor"/><circle cx="19" cy="12" r="1" fill="currentColor"/>',
  error: '<circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 3v.2"/>',
  copy: '<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 4V3H4v12h1"/>',
  plug: '<path d="m15 7 4-4m-1 8 4-4M9 9l7 7m-5-9 7 7-3 3a5 5 0 0 1-7-7zM7 17l-4 4"/>',
  skill: '<path d="M5 4h14v16H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Zm-2 14q0-2 2-2h14M8 8h6m-6 4h4"/>',
  refresh: '<path d="M4 10a8 8 0 0 1 14-4l2 3V4m0 5h-5M20 14a8 8 0 0 1-14 4l-2-3v5m0-5h5"/>',
  terminal: '<rect x="2" y="4" width="20" height="16" rx="3"/><path d="m6 9 3 3-3 3m6 0h5"/>',
  settings:
    '<circle cx="12" cy="12" r="4"/><path d="m9 3 1.5-1h3L15 5l3-.5 2 3-.8 2.8L22 12l-1 3-2.5 1-.5 3-3 1-3-1-3 1-3-1-.5-3L3 15l-1-3 2.8-1.7L4 7.5l2-3 3 .5z"/>',
  activity: '<path d="M2 12h5l3-9 4 18 3-9h5"/>',
  network:
    '<rect x="9" y="3" width="6" height="6" rx="1.5"/><rect x="3" y="15" width="6" height="6" rx="1.5"/><rect x="15" y="15" width="6" height="6" rx="1.5"/><path d="M12 9v3m-6 3v-3h12v3"/>',
  layers: '<path d="m3 7 9-4 9 4-9 4-9-4Zm0 5 9 4 9-4M3 17l9 4 9-4"/>',
}

export function icon(name, size = 18) {
  return `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${paths[name] || ''}</svg>`
}
