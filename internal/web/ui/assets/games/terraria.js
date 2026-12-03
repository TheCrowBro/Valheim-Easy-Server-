// Terraria's module for the control panel (games/README.md).
//
// - How friends join: Terraria only lets people in when their game is the
//   same version as the server, so the card says what to do after an
//   update (the steps themselves come from the app).
// - The Log tab's line styles and the feed icons for Terraria's own
//   events (wrong version, wrong password, a full server, a world that
//   wouldn't load).
// - Worlds: where the owner's own worlds are, and that a world is a .wld
//   file (its .bak copies are the game's own backups).

import { h, icon } from '../dom.js';

function joinExtras(game) {
  if (!game) return null;
  return h('div', { class: 'callout info', 'data-key': 'tr-version' }, icon('info'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'Everyone needs the same Terraria version as the server. ')),
      h('p', { class: 'text-2' }, 'If Terraria has just updated and a friend can’t join, restart the server here so it checks for the new version too.')));
}

// Terraria's console: "Alex has joined." and "Alex has left.".
function logClass(text) {
  if (/ has joined\.$/.test(text)) return 'join';
  if (/ has left\.$| was booted: /.test(text)) return 'leave';
  if (/^Saving world data: 100%|^Validating world save: 100%/.test(text)) return 'save';
  if (/\b(error|exception|failed|crash)/i.test(text)) return 'warn';
  return null;
}

export default {
  id: 'terraria',
  joinExtras,
  logClass,
  feedIcons: {
    bad_version: ['alert', 'warn'],
    wrong_password: ['key', 'warn'],
    server_full: ['users', 'warn'],
    load_failed: ['alert', 'bad'],
  },
  worldsHelp: 'On a PC, Terraria keeps its worlds in Documents\\My Games\\Terraria\\Worlds (worlds saved to Steam Cloud are in your Steam folder, '
    + 'under userdata, your account number, 105600, remote, worlds); on a Mac, in ~/Library/Application Support/Terraria/Worlds. '
    + 'A world is a file ending in .wld. The files ending in .bak are the game’s own older copies.',
  uploadAccept: '.zip,.wld',
};
