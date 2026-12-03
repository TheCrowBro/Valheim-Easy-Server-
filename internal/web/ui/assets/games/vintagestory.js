// Vintage Story's module for the control panel (games/README.md).
//
// - How friends join: the app turns the game's whitelist off and lets
//   friends in by the password. With no password the server is open to
//   anyone who has the address, so the card warns about that, and says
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
      h('p', null, h('strong', null, has ? 'Friends need the password and their own copy of the game. '
        : 'Friends need their own copy of the game. ')),
      h('p', { class: 'text-2' }, has ? 'Send them the password above.'
        : 'This server has no password, so anyone who has its address can join. Set a password on the Settings tab to keep strangers out.')));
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
