package secrets

// The macOS login Keychain, through /usr/bin/security: the app is built
// without cgo, so it can't call the Security framework itself.
//
// A secret never goes on a command line, where any user's `ps` could see
// it: it is added with `security -i`, which reads the command from its
// standard input, and read with `find-generic-password -w`, which prints
// it on its standard output. Both are pipes only this app holds. In the
// Keychain the secret is kept base64-encoded (so it is plain printable
// text whatever it holds, and -w prints it as it is) and is handed over
// hex-encoded (-X), so nothing in it can upset the command's parsing.
// `security -i` doesn't say whether a command failed, which is fine: the
// vault reads every secret back before it trusts the Keychain with it.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const securityTool = "/usr/bin/security"

// keychainService is what the app's items are listed under in Keychain
// Access: the app's bundle identifier.
const keychainService = "com.thecrowbro.valheimeasyserver"

// OS is this computer's secret store for the app's data folder dataDir:
// the login Keychain.
func OS(dataDir string) Store {
	sum := sha256.Sum256([]byte(dataDir))
	return keychain{folder: hex.EncodeToString(sum[:4])}
}

// keychain keeps each secret as a generic password: the app's service,
// and an account made of the secret's name and a short fingerprint of the
// data folder, so a second copy of the app with its own folder (a
// developer's) keeps its own.
type keychain struct{ folder string }

func (k keychain) Where() string { return "the macOS Keychain" }

func (k keychain) account(name string) (string, error) {
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return "", fmt.Errorf("bad secret name %q", name)
		}
	}
	return name + "." + k.folder, nil
}

func run(stdin string, args ...string) (stdout string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, securityTool, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 { // errSecItemNotFound
			return "", ErrNotFound
		}
		if msg := strings.TrimSpace(errOut.String()); msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	return out.String(), nil
}

func (k keychain) Get(name string) (string, error) {
	acct, err := k.account(name)
	if err != nil {
		return "", err
	}
	out, err := run("", "find-generic-password", "-s", keychainService, "-a", acct, "-w")
	if err != nil {
		return "", err
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
	if err != nil {
		return "", fmt.Errorf("the Keychain item for %s isn't the app's: %w", name, err)
	}
	return string(b), nil
}

func (k keychain) Set(name, value string) error {
	acct, err := k.account(name)
	if err != nil {
		return err
	}
	data := hex.EncodeToString([]byte(base64.StdEncoding.EncodeToString([]byte(value))))
	// -U updates the item when there is one already.
	_, err = run("add-generic-password -U -s "+keychainService+" -a "+acct+" -X "+data+"\n", "-i")
	return err
}

func (k keychain) Delete(name string) error {
	acct, err := k.account(name)
	if err != nil {
		return err
	}
	if _, err := run("", "delete-generic-password", "-s", keychainService, "-a", acct); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}
