// Vintage Story's module for the control panel (games/README.md).
//
// - How friends join: since Vintage Story 1.20 a server is invite-only
//   unless it has a password, and the app has no allow-list screen yet, so
//   the password is what lets friends in. The card says so, and that
//   every player must own the game.
// - The Log tab's line styles and the feed icons for its own events
//   (wrong password, a world that wouldn't load).
// - Worlds: where the owner's own saves are (one .vcdbs file each).

import { h, icon } from '../dom.js';

function joinExtras(game) {
  if (!game) return null;
  const has = !!(game.join && game.join.password);
  return h('div', { class: `callout ${has ? 'info' : 'warn'}`, 'data-key': 'vs-pass' }, icon('key'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'Friends need the password and their own copy of the game. ')),
      h('p', { class: 'text-2' }, has ? 'Send them the password above: it is the only way in.'
        : 'This server has no password, so nobody can join it. Set one on the Settings tab.')));
}

// Vintage Story's log: "Player Alex left." and "World saved! Saved …".
function logClass(text) {
  if (/ joins\.$/.test(text)) return 'join';
  if (/\bPlayer \S+ (left|got removed)\./.test(text)) return 'leave';
  if (/World saved! Saved /.test(text)) return 'save';
  if (/fails to join|Failed opening savegame|\[(Error|Fatal)\]/.test(text)) return 'warn';
  return null;
}

export default {
  id: 'vintagestory',
  joinExtras,
  logClass,
  feedIcons: {
    wrong_password: ['key', 'warn'],
    load_failed: ['alert', 'bad'],
  },
  worldsHelp: 'On a PC, Vintage Story keeps its saves in %appdata%\\VintagestoryData\\Saves. Each world is one file ending in .vcdbs.',
  uploadAccept: '.zip,.vcdbs',
};
