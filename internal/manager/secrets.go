package manager

// Secrets out of the plain files: the Discord bot token and main webhook
// (settings.json), each game's own webhook (servers.json), the waker's
// sleep secret (jetkvm.json) and the app's key for the JetKVM
// (jetkvm-key.pem) are kept in the computer's secret store (Options.Secrets,
// through m.vault). In memory everything stays as it was: the secrets are
// filled in when a file is read and taken out when it is written, and the
// files keep their shape, with the field left empty. When the store can't
// be used they stay in the files, as before.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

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

func settingsHaveSecrets(s config.Settings) bool {
	return s.DiscordBotToken != "" || s.DiscordWebhook != ""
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
		return // the store took none of them: the file stays as it is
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
	if err == nil {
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
