package manager

// Secrets out of the plain files: the Discord bot token and main webhook
// (settings.json), each game's own webhook (servers.json), the waker's
// sleep secret (jetkvm.json) and the app's key for the JetKVM
// (jetkvm-key.pem) are kept in the computer's secret store (Options.Secrets,
// through m.vault). In memory everything stays as it was: the secrets are
// filled in when a file is read and taken out when it is written, and the
// files keep their shape, with the field left empty. When the store can't
// be used they stay in the files, as before.
//
// For the first day (secretsGrace) after the app first keeps them in the
// store, every secret goes to both places: the store, and the files as
// before. An older version, which reads only the files, then still works
// when the app rolls itself back after a failed update, or the owner goes
// back by hand. Once the day is over (checked at each start and hourly),
// they leave the files (servers.json app.secretsMoved), and stay out.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"valheim-easy-server/internal/config"
	"valheim-easy-server/internal/servers"
)

// The secrets' names in the store.
const (
	secretBotToken = "discord-bot-token"
	secretWebhook  = "discord-webhook"
	secretSleep    = "waker-sleep-secret"
	secretJetKVM   = "jetkvm-key"
)

// secretGameWebhook is the name of a game's own webhook (servers.json).
func secretGameWebhook(id string) string { return "webhook." + id }

// --- settings.json ---------------------------------------------------------

// secretsGrace is how long the secrets stay in the plain files as well,
// after the app first keeps them in the store.
const secretsGrace = 24 * time.Hour

// startSecrets is what New does with the secrets, after reading every
// file: it copies those the files hold into the store and, when the day
// of grace is over, takes them out of the files.
func (m *Manager) startSecrets(now time.Time) {
	if !m.vault.Stored() {
		return
	}
	m.secretsPlain.Store(true)
	moved, over := m.secretsState(now)
	if moved || over {
		m.finishSecrets(moved)
		return
	}
	m.copySecrets() // to the store; the files keep them too
	if m.safeMode != "" {
		return // the day can't be recorded: they stay in the files too
	}
	if err := m.updateServers(func(f *servers.File) error {
		if f.App.SecretsKept == nil {
			t := now.UTC()
			f.App.SecretsKept = &t
		}
		return nil
	}); err != nil {
		m.log.Printf("secrets: %v", err)
	}
}

// secretsState is whether the secrets have left the files already, and
// whether the day of grace is over.
func (m *Manager) secretsState(now time.Time) (moved, over bool) {
	m.mu.Lock()
	app := m.servers.App
	safe := m.safeMode != ""
	m.mu.Unlock()
	if safe {
		return false, false
	}
	return app.SecretsMoved, app.SecretsKept != nil && now.Sub(*app.SecretsKept) >= secretsGrace
}

// copySecrets puts the secrets the files hold in the store. While the
// day of grace lasts, nothing changes in the files; after it, they leave
// the files (and servers.json's backup).
func (m *Manager) copySecrets() {
	m.mu.Lock()
	m.moveSettingsSecrets(m.paths.Settings, m.settings)
	wk := m.wk.file.Secret != ""
	m.mu.Unlock()
	if wk {
		m.saveWaker()
	}
	m.moveServersSecrets()
	m.moveJetKVMKey()
}

// finishSecrets ends the day of grace: from now on the secrets are only
// in the store. moved says servers.json already records it.
func (m *Manager) finishSecrets(moved bool) {
	m.vault.KeepPlain(false)
	m.secretsPlain.Store(false)
	if !moved {
		if err := m.updateServers(func(f *servers.File) error {
			f.App.SecretsMoved = true
			return nil
		}); err != nil {
			m.log.Printf("secrets: %v", err)
		}
	}
	m.copySecrets()
	if !moved {
		m.log.Printf("secrets: the Discord secrets and the JetKVM key are now only in %s", m.vaultWhere())
	}
}

// secretsLoop ends the day of grace while the app runs.
func (m *Manager) secretsLoop() {
	if !m.secretsPlain.Load() {
		return
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case now := <-t.C:
			if m.checkSecrets(now) {
				return
			}
		}
	}
}

// checkSecrets ends the day of grace when it is over, and says whether
// the secrets are out of the files now.
func (m *Manager) checkSecrets(now time.Time) bool {
	if !m.secretsPlain.Load() {
		return true
	}
	moved, over := m.secretsState(now)
	if !moved && !over {
		return false
	}
	m.finishSecrets(moved)
	return true
}

// revealSettings fills in the secrets settings.json leaves out.
func (m *Manager) revealSettings(s config.Settings) config.Settings {
	s.DiscordBotToken = m.vault.Reveal(secretBotToken, s.DiscordBotToken)
	s.DiscordWebhook = m.vault.Reveal(secretWebhook, s.DiscordWebhook)
	return s
}

// hideSettings is s as settings.json should hold it: the secrets the
// store now keeps left out. s itself is unchanged.
func (m *Manager) hideSettings(s config.Settings) config.Settings {
	s.DiscordBotToken = m.vault.Hide(secretBotToken, s.DiscordBotToken)
	s.DiscordWebhook = m.vault.Hide(secretWebhook, s.DiscordWebhook)
	return s
}

// moveSettingsSecrets takes the secrets an earlier version left in
// settings.json out of it, once the store has them.
func (m *Manager) moveSettingsSecrets(path string, s config.Settings) {
	hidden := m.hideSettings(s)
	if hidden.DiscordBotToken == s.DiscordBotToken && hidden.DiscordWebhook == s.DiscordWebhook {
		return // they stay in the file too (the day of grace, or the store failed)
	}
	if err := config.Save(path, hidden); err != nil {
		m.log.Printf("secrets: couldn't take them out of settings.json: %v", err)
		return
	}
	m.log.Printf("secrets: moved the Discord secrets from settings.json to %s", m.vaultWhere())
}

func (m *Manager) vaultWhere() string {
	if m.opt.Secrets == nil {
		return "the app's files"
	}
	return m.opt.Secrets.Where()
}

// --- servers.json ----------------------------------------------------------

// revealServers fills in the games' own webhooks f leaves out.
func (m *Manager) revealServers(f *servers.File) {
	for i := range f.Instances {
		in := &f.Instances[i]
		if in.Discord == nil || in.Discord.Webhook != "" {
			continue
		}
		if w := m.vault.Reveal(secretGameWebhook(in.ID), ""); w != "" {
			d := *in.Discord
			d.Webhook = w
			in.Discord = &d
		}
	}
}

// hideServers takes out of f the games' webhooks the store now keeps, and
// says whether it changed anything. The Discord rules it changes are
// copied first, so a list sharing them is left as it was.
func (m *Manager) hideServers(f *servers.File) bool {
	changed := false
	for i := range f.Instances {
		in := &f.Instances[i]
		if in.Discord == nil {
			continue
		}
		if w := m.vault.Hide(secretGameWebhook(in.ID), in.Discord.Webhook); w != in.Discord.Webhook {
			d := *in.Discord
			d.Webhook = w
			in.Discord = &d
			changed = true
		}
	}
	return changed
}

// forgetServers forgets the stored webhooks of the games in before that
// after no longer lists (removed games).
func (m *Manager) forgetServers(before, after servers.File) {
	for _, in := range before.Instances {
		if in.Discord != nil && in.Discord.Webhook != "" && after.Instance(in.ID) == nil {
			m.vault.Hide(secretGameWebhook(in.ID), "")
		}
	}
}

// moveServersSecrets takes the games' webhooks an earlier version left in
// servers.json, and in its backup, out of them, once the store has them.
// The backup's are only left out when they are the ones the store has, so
// an older webhook there is never lost.
func (m *Manager) moveServersSecrets() {
	if !m.vault.Stored() || m.safeMode != "" {
		return
	}
	path := filepath.Join(m.opt.DataDir, servers.FileName)
	err := servers.Rewrite(path, func(f *servers.File) bool {
		m.revealServers(f)
		return m.hideServers(f)
	})
	if err == nil && !m.secretsPlain.Load() {
		err = servers.Rewrite(path+servers.BackupSuffix, func(f *servers.File) bool {
			changed := false
			for i := range f.Instances {
				in := &f.Instances[i]
				if in.Discord == nil || in.Discord.Webhook == "" {
					continue
				}
				if m.vault.Reveal(secretGameWebhook(in.ID), "") == in.Discord.Webhook {
					d := *in.Discord
					d.Webhook = ""
					in.Discord = &d
					changed = true
				}
			}
			return changed
		})
	}
	if err != nil {
		m.log.Printf("secrets: couldn't take the webhooks out of servers.json: %v", err)
	}
}

// --- jetkvm.json and jetkvm-key.pem ----------------------------------------

// loadJetKVMKey is the app's key for the JetKVM, PEM-encoded: from
// jetkvm-key.pem while there is one (moving it to the store when the store
// takes it), else from the store; nil when there is none yet.
func (m *Manager) loadJetKVMKey(path string) ([]byte, error) {
	pemKey, err := os.ReadFile(path)
	if err == nil {
		if m.vault.Stored() && m.vault.Hide(secretJetKVM, string(pemKey)) == "" {
			if err := os.Remove(path); err != nil {
				m.log.Printf("secrets: couldn't remove %s after moving it to %s: %v", filepath.Base(path), m.vaultWhere(), err)
			} else {
				m.log.Printf("secrets: moved the JetKVM key from %s to %s", filepath.Base(path), m.vaultWhere())
			}
		}
		return pemKey, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if s := m.vault.Reveal(secretJetKVM, ""); s != "" {
		return []byte(s), nil
	}
	if m.vault.Unreadable(secretJetKVM) {
		// Making a new key now would lock the app out of a JetKVM that
		// knows the old one.
		return nil, errors.New("it couldn’t be read from " + m.vaultWhere())
	}
	return nil, nil
}

// moveJetKVMKey moves the key an earlier version left in jetkvm-key.pem to
// the store when the app starts.
func (m *Manager) moveJetKVMKey() {
	if !m.vault.Stored() {
		return
	}
	if _, err := os.Stat(m.dataFile("jetkvm-key.pem")); err == nil {
		m.jetkvmKey()
	}
}

// saveJetKVMKey keeps a new key: in the store, or in path when the store
// can't take it.
func (m *Manager) saveJetKVMKey(path string, pemKey []byte) error {
	if m.vault.Hide(secretJetKVM, string(pemKey)) == "" {
		return nil
	}
	return writeFileAtomic(path, pemKey, 0o600)
}

// hideWaker is f as jetkvm.json should hold it.
func (m *Manager) hideWaker(f wakerFile) wakerFile {
	f.Secret = m.vault.Hide(secretSleep, f.Secret)
	return f
}

// cloneServers copies f deeply enough that hideServers on the copy
// leaves f as it is.
func cloneServers(f servers.File) servers.File {
	f.Instances = slices.Clone(f.Instances)
	return f
}
