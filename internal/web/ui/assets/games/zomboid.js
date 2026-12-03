// Project Zomboid's module for the control panel (games/README.md).
//
// - How friends join: they make their own account in the game the first
//   time they join (any name and password, then the same ones every
//   time). The card says so, because it is the part people trip on.
// - The Log tab's line styles and the feed icons for its own events
//   (the RCON port taken, the admin password prompt, a world that
//   wouldn't load).
//
// Zomboid has no world import (a single-player save is not a multiplayer
// save) and its console has no join or leave lines (the app asks the
// server over RCON who is on), so Worlds and Players keep the defaults.

import { h, icon } from '../dom.js';

function joinExtras(game) {
  if (!game) return null;
  return h('div', { class: 'callout info', 'data-key': 'pz-account' }, icon('users'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'Friends make their own account the first time they join. ')),
      h('p', { class: 'text-2' }, 'They pick any name and password in the game, and use the same ones every time after that. The server password is a separate one.')));
}

// Zomboid's log lines start with a level: "WARN  : Network …".
function logClass(text) {
  if (/^(ERROR|FATAL)\s*:|Server Terminated|RCON: error creating socket/.test(text)) return 'warn';
  if (/^Saving finish/.test(text)) return 'save';
  return null;
}

export default {
  id: 'zomboid',
  joinExtras,
  logClass,
  feedIcons: {
    rcon_failed: ['alert', 'warn'],
    admin_prompt: ['key', 'bad'],
    load_failed: ['alert', 'bad'],
  },
};
