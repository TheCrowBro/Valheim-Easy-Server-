package manager

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"valheim-easy-server/internal/config"
	"valheim-easy-server/internal/jetkvm"
	"valheim-easy-server/internal/secrets"
	"valheim-easy-server/internal/servers"
)

const (
	testToken = "test-token-not-real"
	testHook  = "https://discord.invalid/api/webhooks/1/main"
	testHook2 = "https://discord.invalid/api/webhooks/2/own"
	testSleep = "test-sleep-secret"
)

// plainFiles writes the files an earlier version left: every secret in
// them, and the legacy game's own webhook in servers.json and its backup.
func plainFiles(t *testing.T) (data string, key []byte) {
	t.Helper()
	data = t.TempDir()
	env := &testEnv{data: data}
	m := newTestManager(t, data, env) // no store: as before
	s := m.Settings()
	s.DiscordBotToken, s.DiscordWebhook = testToken, testHook
	if err := config.Save(filepath.Join(data, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "jetkvm.json"), []byte(`{"setup":{},"secret":"`+testSleep+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := jetkvm.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "jetkvm-key.pem"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, servers.FileName)
	for _, stopped := range []bool{true, false} { // twice, so the backup has the webhook too
		if err := servers.Update(path, func(f *servers.File) error {
			f.Instance(m.legacyID).Discord = &servers.Discord{On: true, Webhook: testHook2, Stopped: stopped}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	return data, key
}

func fileHas(t *testing.T, path, s string) bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(b), s)
}

func TestSecretsMoveToStore(t *testing.T) {
	data, key := plainFiles(t)
	store := secrets.NewMemory()
	env := &testEnv{data: data}
	m := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })

	// In memory, nothing changed.
	if s := m.Settings(); s.DiscordBotToken != testToken || s.DiscordWebhook != testHook {
		t.Fatalf("settings in memory lost their secrets: %q %q", s.DiscordBotToken, s.DiscordWebhook)
	}
	if m.wk.file.Secret != testSleep {
		t.Fatalf("sleep secret = %q", m.wk.file.Secret)
	}
	if d := m.serversEntry(m.legacyID).Discord; d == nil || d.Webhook != testHook2 {
		t.Fatalf("own webhook in memory = %+v", d)
	}
	if _, err := os.Stat(filepath.Join(data, "jetkvm-key.pem")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("jetkvm-key.pem is still there after the start: %v", err)
	}
	signer, err := m.jetkvmKey()
	if err != nil {
		t.Fatal(err)
	}
	if want := mustPublic(t, key); jetkvm.PublicKey(signer) != want {
		t.Fatal("the JetKVM key changed")
	}

	// In the store, and no longer in the files.
	for name, want := range map[string]string{secretBotToken: testToken, secretWebhook: testHook, secretSleep: testSleep,
		secretJetKVM: string(key), secretGameWebhook(m.legacyID): testHook2} {
		if got, ok := store.Has(name); !ok || got != want {
			t.Errorf("store %s = %q, %v", name, got, ok)
		}
	}
	for file, secret := range map[string]string{"settings.json": testToken, "jetkvm.json": testSleep,
		servers.FileName: testHook2, servers.FileName + servers.BackupSuffix: testHook2} {
		if fileHas(t, filepath.Join(data, file), secret) {
			t.Errorf("%s still holds its secret", file)
		}
	}
	if fileHas(t, filepath.Join(data, "settings.json"), testHook) {
		t.Error("settings.json still holds the webhook")
	}
	if _, err := os.Stat(filepath.Join(data, "jetkvm-key.pem")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("jetkvm-key.pem is still there: %v", err)
	}

	// Saving again neither writes them back nor asks the store again.
	sets := store.Sets
	s := m.Settings()
	s.ServerName = "Renamed"
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := m.updateServers(func(f *servers.File) error {
		if d := f.Instance(m.legacyID).Discord; d == nil || d.Webhook != testHook2 {
			t.Errorf("a change to servers.json sees webhook %+v", d)
		}
		f.Instance(m.legacyID).Discord.Daily = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.saveWaker()
	if store.Sets != sets {
		t.Errorf("the store was written %d more times", store.Sets-sets)
	}
	if fileHas(t, filepath.Join(data, "settings.json"), testToken) || fileHas(t, filepath.Join(data, servers.FileName), testHook2) ||
		fileHas(t, filepath.Join(data, "jetkvm.json"), testSleep) {
		t.Error("a save put a secret back in a file")
	}
	if d := m.serversEntry(m.legacyID).Discord; d == nil || d.Webhook != testHook2 || !d.Daily {
		t.Errorf("own webhook in memory after a change = %+v", d)
	}

	// The next start reads them from the store.
	m2 := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if s := m2.Settings(); s.DiscordBotToken != testToken || s.DiscordWebhook != testHook || s.ServerName != "Renamed" {
		t.Fatalf("after a restart: %q %q %q", s.DiscordBotToken, s.DiscordWebhook, s.ServerName)
	}
	if m2.wk.file.Secret != testSleep {
		t.Fatalf("sleep secret after a restart = %q", m2.wk.file.Secret)
	}
	if d := m2.serversEntry(m2.legacyID).Discord; d == nil || d.Webhook != testHook2 {
		t.Fatalf("own webhook after a restart = %+v", d)
	}
	if signer, err := m2.jetkvmKey(); err != nil || jetkvm.PublicKey(signer) != mustPublic(t, key) {
		t.Fatalf("JetKVM key after a restart: %v", err)
	}

	// Clearing one forgets it in the store too.
	s = m2.Settings()
	s.DiscordWebhook = ""
	if err := m2.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Has(secretWebhook); ok {
		t.Error("a cleared webhook stays in the store")
	}
}

// When the store fails, or gives back something else, every secret stays
// in its file, as before.
func TestSecretsStayWhenStoreFails(t *testing.T) {
	for name, broken := range map[string]func(*secrets.Memory){
		"fails":     func(s *secrets.Memory) { s.Fail = errors.New("locked") },
		"read-back": func(s *secrets.Memory) { s.BadReadBack = true },
	} {
		t.Run(name, func(t *testing.T) {
			data, key := plainFiles(t)
			store := secrets.NewMemory()
			broken(store)
			env := &testEnv{data: data}
			m := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
			if s := m.Settings(); s.DiscordBotToken != testToken || s.DiscordWebhook != testHook {
				t.Fatalf("settings lost their secrets: %q %q", s.DiscordBotToken, s.DiscordWebhook)
			}
			if signer, err := m.jetkvmKey(); err != nil || jetkvm.PublicKey(signer) != mustPublic(t, key) {
				t.Fatalf("JetKVM key: %v", err)
			}
			for file, secret := range map[string]string{"settings.json": testToken, "jetkvm.json": testSleep,
				servers.FileName: testHook2, "jetkvm-key.pem": "PRIVATE KEY"} {
				if !fileHas(t, filepath.Join(data, file), secret) {
					t.Errorf("%s lost its secret", file)
				}
			}
		})
	}
}

// A key the store can't read now is never replaced by a new one.
func TestSecretsUnreadableKeyNotReplaced(t *testing.T) {
	data := t.TempDir()
	store := secrets.NewMemory()
	store.Set(secretJetKVM, "a key")
	store.Fail = errors.New("locked")
	env := &testEnv{data: data}
	m := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if _, err := m.jetkvmKey(); err == nil {
		t.Fatal("a new key was made while the old one couldn't be read")
	}
	store.Fail = nil
	if got, _ := store.Has(secretJetKVM); got != "a key" {
		t.Fatalf("the stored key became %q", got)
	}
}

func mustPublic(t *testing.T, pemKey []byte) string {
	t.Helper()
	signer, err := ssh.ParsePrivateKey(pemKey)
	if err != nil {
		t.Fatal(err)
	}
	return jetkvm.PublicKey(signer)
}
