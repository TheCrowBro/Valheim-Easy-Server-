package manager

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// plainIn lists the files (and servers.json's backup) that hold their
// secret in plain text.
func plainIn(t *testing.T, data string) []string {
	t.Helper()
	var in []string
	for _, c := range []struct{ file, secret string }{
		{"settings.json", testToken}, {"settings.json", testHook}, {"jetkvm.json", testSleep},
		{servers.FileName, testHook2}, {servers.FileName + servers.BackupSuffix, testHook2},
	} {
		if fileHas(t, filepath.Join(data, c.file), c.secret) {
			in = append(in, c.file)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "jetkvm-key.pem")); err == nil {
		in = append(in, "jetkvm-key.pem")
	}
	return in
}

// olderBuildSees is what a build from before the secret store finds: the
// files alone.
func olderBuildSees(t *testing.T, data, legacyID string) (token, hook, own string) {
	t.Helper()
	s, _, err := config.Load(filepath.Join(data, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	f, _, err := servers.Load(filepath.Join(data, servers.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if d := f.Instance(legacyID).Discord; d != nil {
		own = d.Webhook
	}
	return s.DiscordBotToken, s.DiscordWebhook, own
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
	checkStore := func(token, hook string) {
		t.Helper()
		for name, want := range map[string]string{secretBotToken: token, secretWebhook: hook, secretSleep: testSleep,
			secretJetKVM: string(key), secretGameWebhook(m.legacyID): testHook2} {
			if got, ok := store.Has(name); !ok || got != want {
				t.Errorf("store %s = %q, %v; want %q", name, got, ok, want)
			}
		}
	}

	// Within the day: in the store at once, and still in every file.
	checkStore(testToken, testHook)
	if got := plainIn(t, data); len(got) != 6 {
		t.Fatalf("within the day, the plain copies are in %q only", got)
	}
	if kept := m.serversEntry(m.legacyID); kept == nil || m.servers.App.SecretsKept == nil {
		t.Fatal("servers.json doesn't say when the secrets were first kept")
	}
	since := *m.servers.App.SecretsKept

	// A change within the day reaches both places.
	s := m.Settings()
	s.DiscordWebhook = testHook + "-new"
	if err := m.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	checkStore(testToken, testHook+"-new")
	if token, hook, own := olderBuildSees(t, data, m.legacyID); token != testToken || hook != testHook+"-new" || own != testHook2 {
		t.Fatalf("an older build would find %q %q %q", token, hook, own)
	}

	// A start within the day keeps the day where it began.
	m = newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if m.servers.App.SecretsKept == nil || !m.servers.App.SecretsKept.Equal(since) {
		t.Fatalf("the day restarted: %v", m.servers.App.SecretsKept)
	}
	if m.checkSecrets(since.Add(secretsGrace - time.Minute)) {
		t.Fatal("the day ended early")
	}
	if got := plainIn(t, data); len(got) != 6 {
		t.Fatalf("within the day, the plain copies are in %q only", got)
	}

	// After the day: out of the files.
	if !m.checkSecrets(since.Add(secretsGrace)) {
		t.Fatal("the day didn't end")
	}
	if got := plainIn(t, data); len(got) != 0 {
		t.Fatalf("after the day, still in plain text in %q", got)
	}
	if !m.servers.App.SecretsMoved {
		t.Error("servers.json doesn't record that the secrets left the files")
	}
	signer, err := m.jetkvmKey()
	if err != nil {
		t.Fatal(err)
	}
	if want := mustPublic(t, key); jetkvm.PublicKey(signer) != want {
		t.Fatal("the JetKVM key changed")
	}

	// Saving again neither writes them back nor asks the store again.
	sets := store.Sets
	s = m.Settings()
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
	if got := plainIn(t, data); len(got) != 0 || fileHas(t, filepath.Join(data, "settings.json"), testToken) {
		t.Fatalf("a save put a secret back in %q", got)
	}
	if d := m.serversEntry(m.legacyID).Discord; d == nil || d.Webhook != testHook2 || !d.Daily {
		t.Errorf("own webhook in memory after a change = %+v", d)
	}

	// The next start reads them from the store.
	m2 := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if s := m2.Settings(); s.DiscordBotToken != testToken || s.DiscordWebhook != testHook+"-new" || s.ServerName != "Renamed" {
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
	if got := plainIn(t, data); len(got) != 0 {
		t.Fatalf("after a restart, in plain text in %q", got)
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

// A start after the day takes the secrets out of the files at once.
func TestSecretsDayOverAtStart(t *testing.T) {
	data, _ := plainFiles(t)
	store := secrets.NewMemory()
	env := &testEnv{data: data}
	m := newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if err := m.updateServers(func(f *servers.File) error {
		t := f.App.SecretsKept.Add(-secretsGrace)
		f.App.SecretsKept = &t
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := plainIn(t, data); len(got) != 6 {
		t.Fatalf("within the day, the plain copies are in %q only", got)
	}
	m = newTestManager(t, data, env, func(o *Options) { o.Secrets = store })
	if got := plainIn(t, data); len(got) != 0 {
		t.Fatalf("after the day, still in plain text in %q", got)
	}
	if s := m.Settings(); s.DiscordBotToken != testToken {
		t.Fatalf("token = %q", s.DiscordBotToken)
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
