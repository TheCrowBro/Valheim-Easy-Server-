// Windrose's module for the control panel (games/README.md).
//
// - How friends join: the invite code. The shell draws the code, Copy and
//   the app's steps. Windrose needs no router ports (friends are
//   connected through the game's own online service), so the shell's
//   router note, which is where `join.manual` is normally shown, never
//   appears for it. This module shows that line instead.
// - The Log tab's line styles and the feed icons for Windrose's own
//   events (wrong password, another game version, a world that wouldn't
//   load or save).
//
// Windrose worlds can't be imported or renamed, so Worlds keeps the
// shell's defaults.

import { h, icon } from '../dom.js';

function joinExtras(game) {
  const j = game && game.join;
  if (!j || j.router || !j.manual) return null;
  return h('div', { class: 'callout info', 'data-key': 'wr-upnp' }, icon('router'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'No router ports to open. ')),
      h('p', { class: 'text-2' }, j.manual)));
}

// Windrose's log: "LogNet: Join succeeded: Alex", and its own lines for
// accounts and saves.
function logClass(text) {
  if (/LogNet: Join succeeded: |Account connected\./.test(text)) return 'join';
  if (/Account (was )?disconnected\./.test(text)) return 'leave';
  if (/Save backup has finished successfully/.test(text)) return 'save';
  if (/Client sent wrong password|DeploymentId mismatch|Cannot load island|Save backup finished with error|Server registration finished with error|(GcStream|GsStream) is broken/.test(text)) return 'warn';
  return null;
}

export default {
  id: 'windrose',
  joinExtras,
  logClass,
  feedIcons: {
    wrong_password: ['key', 'warn'],
    bad_version: ['alert', 'warn'],
    load_failed: ['alert', 'bad'],
    save_failed: ['save', 'bad'],
  },
};
