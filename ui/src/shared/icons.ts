export const icons = {
  menu: 'M4 6h16M4 12h16M4 18h16',
  sidebar: 'M3 5h18v14H3zM9 5v14',
  close: 'm6 6 12 12M18 6 6 18',
  search: 'M21 21l-4.3-4.3M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0Z',
  language: 'M2 5h12M8 2v3m3 0c0 5-3 8-8 11m1-8c2 3 4 5 7 7m2 5 5-12 5 12m-8-4h6',
  monitor: 'M3 4h18v12H3zM8 20h8m-4-4v4',
  sun: 'M12 18a6 6 0 1 0 0-12 6 6 0 0 0 0 12ZM12 2v1m0 18v1M2 12h1m18 0h1M5 5l.7.7m12.6 12.6.7.7M5 19l.7-.7M18.3 5.7 19 5',
  moon: 'M20.8 14a9 9 0 0 1-10.9-10.8A9 9 0 1 0 20.8 14Z',
  chevron: 'm9 18 6-6-6-6',
  down: 'm6 9 6 6 6-6',
  back: 'M19 12H5m6-6-6 6 6 6',
  plus: 'M12 5v14M5 12h14',
  check: 'm5 12 5 5L19 7',
  filters: 'M4 6h16M4 12h16M4 18h16M8 4v4m8 2v4m-5 2v4',
  refresh: 'M20 7v5h-5M4 17v-5h5m11 0A8 8 0 0 0 6 7m-2 5a8 8 0 0 0 14 5',
  eye: 'M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6S2 12 2 12Zm13 0a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
  pencil: 'm3 21 1-5L16 4l4 4L8 20zm11-15 4 4',
  trash: 'M4 7h16m-10 4v6m4-6v6M6 7l1 14h10l1-14M9 7V4h6v3',
  home: 'm3 10 9-7 9 7v10H3Zm6 10v-7h6v7',
  grid: 'M3 3h7v7H3zm11 0h7v7h-7zm0 11h7v7h-7zm-11 0h7v7H3z',
  profile: 'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM4 21v-2a5 5 0 0 1 5-5h6a5 5 0 0 1 5 5v2',
  lock: 'M5 11h14v10H5zM8 11V7a4 4 0 0 1 8 0v4m-4 4v2',
  settings: 'm10 3-.6 2.1-2 .9-2.1-1.1L3 7.3l1.1 2.1-.9 2L1 12l2.2 2.6.9 2L3 18.7l2.3 2.4L7.4 20l2 .9L10 23h4l.6-2.1 2-.9 2.1 1.1 2.3-2.4-1.1-2.1.9-2L23 12l-2.2-.6-.9-2L21 7.3l-2.3-2.4L16.6 6l-2-.9L14 3Zm6 9a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  logout: 'M10 17l5-5-5-5m5 5H2M8 4h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H8',
} as const
export type IconName = keyof typeof icons

export const modeIcons = { system: 'monitor', light: 'sun', dark: 'moon' } as const
