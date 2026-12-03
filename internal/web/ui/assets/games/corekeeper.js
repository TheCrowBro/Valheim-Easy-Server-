// Core Keeper's module for the control panel (games/README.md).
//
// - How friends join: the Game ID. The shell draws the card (the ID large,
//   with Copy, and the app's steps); this module adds that the ID is the
//   only thing keeping strangers out, since Core Keeper has no password.
// - The Log tab's line styles and the feed icons for Core Keeper's own
//   events (a full server, Steam missing, Steam's relay unreachable, a
//   save skipped, the system check failing).
//
// Core Keeper's worlds can't be imported, so Worlds keeps the defaults.

import { h, icon } from '../dom.js';

function joinExtras(game) {
  if (!game) return null;
  return h('div', { class: 'callout info', 'data-key': 'ck-private' }, icon('key'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'Share the Game ID only with your friends. ')),
      h('p', { class: 'text-2' }, 'Core Keeper has no server password: anyone who has the Game ID can join. It stays the same every time the server starts.')));
}

// Core Keeper's log: "[userid:123] player Alex connected islocalplayer=False".
function logClass(text) {
  if (/\] player .+ connected islocalplayer=/.test(text)) return 'join';
  if (/^Disconnected from userid: ?\d+/.test(text)) return 'leave';
  if (/Skipping world save|Checking system requirements: FAIL|SteamNet Error|Not initializing Steam network/.test(text)) return 'warn';
  return null;
}

export default {
  id: 'corekeeper',
  joinExtras,
  logClass,
  feedIcons: {
    server_full: ['users', 'warn'],
    save_failed: ['save', 'bad'],
    no_steam: ['network', 'warn'],
    relay_failed: ['network', 'warn'],
    bad_graphics: ['alert', 'bad'],
  },
};
