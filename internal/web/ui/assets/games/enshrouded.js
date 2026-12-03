// Enshrouded's module for the control panel (games/README.md).
//
// - The Log tab's line styles and the feed icons for Enshrouded's own
//   events: a full server, a world that wouldn't load or save, the port
//   taken, no Steam, and a settings file the server couldn't read.
//
// Its join steps (the server list, or Steam's favourites, because the game
// has no box for an address) come from the app and are drawn by the shell.
// Enshrouded has no world import, so Worlds keeps the shell's defaults.

// Enshrouded's log: "[server] Player 'Alex' logged in with Permissions: …".
function logClass(text) {
  if (/\[server\] Player '.+' logged in/.test(text)) return 'join';
  if (/\[server\] Remove (Entity for )?Player '/.test(text)) return 'leave';
  if (/\[server\] Saved\b/.test(text)) return 'save';
  if (/Failed to [Ss]ave|Failed to load|Could not deserialize|Couldn't (create|bind)|failed to connect|lost connection to Steam|Config Error|Internal Error/.test(text)) return 'warn';
  return null;
}

export default {
  id: 'enshrouded',
  logClass,
  feedIcons: {
    server_full: ['users', 'warn'],
    load_failed: ['alert', 'bad'],
    world_error: ['alert', 'bad'],
    save_failed: ['save', 'bad'],
    port_in_use: ['network', 'bad'],
    no_steam: ['network', 'warn'],
    bad_config: ['alert', 'bad'],
  },
};
