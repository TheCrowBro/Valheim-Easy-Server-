// Minecraft's module for the control panel (games/README.md).
//
// What only Minecraft has:
// - How friends join: the allow list. A friend who isn't on it is turned
//   away; the owner sees them in Activity and on the Players tab and
//   clicks Allow (the shell draws that button for the shared
//   `turned_away` kind and the Players tab lists them, so this module
//   only explains it).
// - Setup: the RCON port the app uses to count players and stop the
//   server gently.
// - The Log tab's line styles, the feed icons for Minecraft's own events,
//   and where the owner's own worlds are kept.
//
// The EULA is asked in Add a game by the shell when the adapter says it
// needs one. A server that never had it accepted (a list of games rebuilt
// from its folders) can't start, and the start fails with a message about
// the EULA; the Setup list then offers an "I agree" button, which sends
// the same answer as the box in Add a game.

import { h, icon, api, toast } from '../dom.js';

const EULA_LINK = 'https://aka.ms/MinecraftEULA';

// The Players tab for this instance. The id is encoded because it is a
// name the app made, never trusted as part of a path.
const playersHash = (game) => `#/game/${encodeURIComponent(game.id)}/players`;

function joinExtras(game) {
  if (!game) return null;
  return h('div', { class: 'callout info', 'data-key': 'mc-allow' }, icon('shieldCheck'),
    h('div', { class: 'body small' },
      h('p', null, h('strong', null, 'When the allow list is on, only people on it can join. ')),
      h('p', { class: 'text-2' }, 'The app may keep the list off until someone from the internet connects, and you can turn it off in Settings. A friend who is turned away shows up in Activity with an Allow button. You can also add names on the ',
        h('a', { href: playersHash(game) }, 'Players tab'), '.')));
}

// The app talks to the server over RCON on a port that is open on the
// home network, so the owner is told what protects it.
function checklist(game) {
  if (!game) return null;
  const out = [rconRow()];
  if (needsEULA(game)) out.unshift(eulaRow(game));
  return out;
}

// needsEULA: the last start was refused for want of the EULA.
const needsEULA = (game) => !!(game.job && game.job.error && /EULA/.test(game.job.error));

function eulaRow(game) {
  return h('div', { class: 'check-item', 'data-key': 'mc-eula' },
    h('div', { class: 'check-mark' }, icon('more')),
    h('div', { class: 'grow' },
      h('div', { class: 'title' }, 'Accept the Minecraft EULA'),
      h('div', { class: 'help' }, 'Minecraft’s server can’t start until you accept its licence. ',
        h('a', { href: EULA_LINK, target: '_blank', rel: 'noopener noreferrer' }, 'Read it'), '.')),
    h('button', {
      class: 'btn btn-sm btn-primary', type: 'button',
      onclick: async (e) => {
        const btn = e.currentTarget; // gone once the click handler has awaited
        btn.disabled = true;
        try {
          await api(`/api/games/${encodeURIComponent(game.id)}/settings`, { method: 'POST', body: { eula: true } });
          toast('Accepted. You can start the server now.', 'good');
        } catch (err) {
          toast(err.message || 'That didn’t work. Please try again.', 'bad');
          btn.disabled = false;
        }
      },
    }, 'I agree'));
}

function rconRow() {
  return h('div', { class: 'check-item done', 'data-key': 'mc-rcon' },
    h('div', { class: 'check-mark' }, icon('check')),
    h('div', { class: 'grow' },
      h('div', { class: 'title' }, 'The RCON port is only for this app'),
      h('div', { class: 'help' }, 'The app uses it to count players and to save and stop the server. It can be reached from your home network, and it has a new random password every time the server starts.')));
}

// Minecraft's log: "[12:00:01] [Server thread/INFO]: Alex joined the game".
function logClass(text) {
  if (/\b(ERROR|FATAL)\]|Can't keep up!|Unable to initialise RCON|You need to agree to the EULA/.test(text)) return 'warn';
  if (/ joined the game$/.test(text)) return 'join';
  if (/ left the game$|lost connection:/.test(text)) return 'leave';
  if (/Saving (chunks|players|worlds|the game)|Saved the game/.test(text)) return 'save';
  return null;
}

export default {
  id: 'minecraft',
  joinExtras,
  checklist,
  logClass,
  feedIcons: {
    allow_list_on: ['shieldCheck', 'accent'],
    rcon_failed: ['alert', 'warn'],
  },
  worldsHelp: 'On a PC, Minecraft keeps its worlds in %appdata%\\.minecraft\\saves; on a Mac, in ~/Library/Application Support/minecraft/saves. '
    + 'Each world is a folder with a level.dat file inside. Add that folder, or a .zip of it.',
  uploadAccept: '.zip',
};
