/**
 * Every line icon of the app, each name to its path data: one `d` string per `path` element.
 * Drawn on a 24 × 24 grid, stroked with the current colour.
 */
export const icons = {
  home: ["M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6h-6v6H4a1 1 0 0 1-1-1z"],
  settings: [
    "M4 6h10M18 6h2M4 12h2M10 12h10M4 18h10M18 18h2M16 4v4M8 10v4M16 16v4",
  ],
  puzzle: ["M4 6h4.5a2.5 2.5 0 1 1 5 0H18v4.5a2.5 2.5 0 1 1 0 5V20H4z"],
  plugin: ["M9 3v4M15 3v4M7 7h10v5a5 5 0 0 1-10 0zM12 17v4"],
  "chevron-left": ["M15 6l-6 6 6 6"],
  "chevron-right": ["M9 6l6 6-6 6"],
  "chevron-down": ["M6 9l6 6 6-6"],
  "chevron-up": ["M6 15l6-6 6 6"],
  panel: [
    "M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z",
    "M9 4v16",
  ],
  close: ["M6 6l12 12M18 6 6 18"],
  more: ["M5 12h.01", "M12 12h.01", "M19 12h.01"],
  tick: ["M5 12.5l4.5 4.5L19 7.5"],
  plus: ["M12 5v14M5 12h14"],
  search: ["M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13M16 16l4 4"],
  globe: [
    "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M3 12h18M12 3c2.5 2.7 2.5 15.3 0 18M12 3c-2.5 2.7-2.5 15.3 0 18",
  ],
  clock: ["M12 7v5l3 2M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18"],
  archive: ["M4 5h16v4H4zM5 9v10h14V9M10 13h4"],
  deposit: ["M12 5v14M6 13l6 6 6-6"],
  withdrawal: ["M12 19V5M6 11l6-6 6 6"],
  income: ["M12 5v14M5 12h14"],
  fee: ["M18 6 6 18M7 7h.01M17 17h.01"],
  buy: ["M4 5h2l2 10h10l2-7H7M10 20h.01M17 20h.01"],
  sell: ["M20 12 12 20 4 12V4h8zM8 8h.01"],
  transfer: ["M4 8h14l-4-4M20 16H6l4 4"],
  entry: ["M6 3h9l4 4v14H6zM14 3v5h5M9 13h7M9 17h5"],
  alert: [
    "M12 9v4M12 17h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0",
  ],
  pause: ["M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M10 9v6M14 9v6"],
  history: ["M3 12a9 9 0 1 0 2.6-6.4L3 8M3 3v5h5M12 7v5l3 2"],
  calendar: ["M4 6h16v14H4zM4 10h16M8 3v4M16 3v4"],
  repeat: [
    "M17 2l3 3-3 3M4 11V9a4 4 0 0 1 4-4h12M7 22l-3-3 3-3M20 13v2a4 4 0 0 1-4 4H4",
  ],
  hand: [
    "M8 13V5.5a1.5 1.5 0 0 1 3 0V11M11 10.5V4.5a1.5 1.5 0 0 1 3 0V11M14 10.5V6a1.5 1.5 0 0 1 3 0v8a6 6 0 0 1-6 6h-.5a6 6 0 0 1-4.9-2.5L3.3 14.3a1.5 1.5 0 0 1 2.4-1.8L8 15",
  ],
  update: ["M12 16V8M8 12l4-4 4 4M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18"],
  disk: ["M4 4h16v7H4zM4 13h16v7H4zM8 7.5h.01M8 16.5h.01"],
  cloud: ["M7 19a5 5 0 0 1-.6-9.96A6 6 0 0 1 18 9.5a4.5 4.5 0 0 1-.5 9.5z"],
  folder: [
    "M3 6a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z",
  ],
  lock: ["M6 11h12v10H6zM8 11V7a4 4 0 0 1 8 0v4"],
  unlock: ["M6 11h12v10H6zM8 11V7a4 4 0 0 1 7.5-2"],
  download: ["M12 4v11M7 10l5 5 5-5M5 20h14"],
  copy: ["M9 9h11v11H9zM5 15H4V4h11v1"],
  eye: [
    "M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6",
  ],
  info: ["M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18", "M12 11v5", "M12 7.5h.01"],
  pie: ["M12 3a9 9 0 1 0 9 9h-9z", "M15 3.3A9 9 0 0 1 20.7 9H15z"],
  list: [
    "M9 6h11",
    "M9 12h11",
    "M9 18h11",
    "M4 6h.01",
    "M4 12h.01",
    "M4 18h.01",
  ],
  sort: ["M9 6v12M5.5 9.5L9 6l3.5 3.5", "M15 18V6M11.5 14.5L15 18l3.5-3.5"],
  "arrow-down": ["M12 5v14M6 13l6 6 6-6"],
  "arrow-up": ["M12 19V5M6 11l6-6 6 6"],
  layers: ["M12 3 3 8l9 5 9-5-9-5", "M3 13l9 5 9-5"],
  target: [
    "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18",
    "M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10",
    "M12 11.5a.5.5 0 1 0 0 1 .5.5 0 0 0 0-1",
  ],
  "eye-off": [
    "M3 3l18 18",
    "M10.6 6.1A9.7 9.7 0 0 1 12 6c5.5 0 9 6 9 6a16 16 0 0 1-2.6 3.2",
    "M6.6 6.6C4.3 8.1 3 12 3 12s3.5 6 9 6a9 9 0 0 0 4.4-1.2",
    "M9.9 9.9a3 3 0 0 0 4.2 4.2",
  ],
} as const satisfies Record<string, readonly string[]>;
