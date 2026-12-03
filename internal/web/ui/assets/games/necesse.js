// Necesse's module for the control panel (games/README.md).
//
// - The Log tab's line styles and the feed icon for a player whose game
//   is another version than the server's.
// - Worlds: where the owner's own worlds are kept. Necesse keeps each
//   world as one .zip file.
//
// Its join steps (Direct join with the address and port) come from the
// app and are drawn by the shell, so nothing else is added.

// Necesse's console: `Client "Alex" connected on slot 1/10.`
function logClass(text) {
  if (/Client ".+" connected on slot /.test(text)) return 'join';
  if (/Player \d+ \(".*"\) disconnected/.test(text)) return 'leave';
  if (/Completed world save|Saved all data\./.test(text)) return 'save';
  if (/had wrong version|\b(error|exception|failed|crash)/i.test(text)) return 'warn';
  return null;
}

export default {
  id: 'necesse',
  logClass,
  feedIcons: {
    bad_version: ['alert', 'warn'],
  },
  worldsHelp: 'On a PC, Necesse keeps its worlds in %appdata%\\Necesse\\saves\\worlds; on a Mac, in ~/Library/Application Support/Necesse/saves/worlds. '
    + 'Each world is one .zip file.',
  uploadAccept: '.zip',
};
