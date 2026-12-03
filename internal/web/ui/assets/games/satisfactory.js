// Satisfactory's module for the control panel (games/README.md).
//
// - How friends join: Satisfactory is joined from the game's Server
//   Manager, which a new server must first be "claimed" in. The app does
//   that itself through the server's API each time it starts, and keeps
//   the admin password it made (Settings, under More settings), so the
//   card says there is nothing to claim by hand.
// - The Log tab's line styles and the feed icon for the server taking
//   another port than the one chosen.
// - Worlds: a session's .sav files, and where the owner's own are kept.

import { h, icon } from '../dom.js';

const settingsHash = (game) => `#/game/${encodeURIComponent(game.id)}/settings`;

function joinExtras(game) {
  if (!game) return null;
  return h('div', { class: 'callout info', 'data-key': 'sf-claim' }, icon('shieldCheck'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'The app sets the server up for you. ')),
      h('p', { class: 'text-2' }, 'Each time it starts, the app claims the server and loads the world, so there is nothing to do in the game’s Server Manager first. '
        + 'To manage the server from the game as its administrator, use the admin password on the ',
      h('a', { href: settingsHash(game) }, 'Settings tab'), ' (under More settings).')));
}

// Satisfactory's log: "LogNet: Join succeeded: Alex".
function logClass(text) {
  if (/LogNet: Join succeeded: /.test(text)) return 'join';
  if (/LogNet: (UNetConnection::Close|UChannel::CleanUp)/.test(text)) return 'leave';
  if (/World Serialization \(save\)|saving game|game saved/i.test(text)) return 'save';
  if (/\bLog\w+: (Error|Fatal):/.test(text)) return 'warn';
  return null;
}

export default {
  id: 'satisfactory',
  joinExtras,
  logClass,
  feedIcons: {
    port_moved: ['network', 'bad'],
  },
  worldsHelp: 'On a PC, Satisfactory keeps its saves in %localappdata%\\FactoryGame\\Saved\\SaveGames (in a folder named after your Steam or Epic account). '
    + 'Each save is a .sav file. Add the .sav file, or a .zip of them.',
  uploadAccept: '.zip,.sav',
};
