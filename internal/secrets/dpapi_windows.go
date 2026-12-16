package secrets

// Windows: each secret is encrypted with DPAPI (CryptProtectData) for the
// Windows user the app runs as, and the encrypted blob is kept in
// secrets.dat in the app's folder. Only that user, signed in on this
// computer, can decrypt it: a copy of the folder, or another account on
// the same computer, gets nothing it can read.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dpapiFile is the file in the app's folder that holds the encrypted
// secrets.
const dpapiFile = "secrets.dat"

// entropy is mixed into every blob, so another program of the same user
// can't decrypt them without knowing it (it keeps casual tools out; it is
// not a key).
var entropy = []byte("Easy Game Server secrets")

// OS is this computer's secret store for the app's data folder dataDir:
// DPAPI-encrypted blobs in dataDir\secrets.dat.
func OS(dataDir string) Store { return &dpapi{path: filepath.Join(dataDir, dpapiFile)} }

type dpapi struct {
	path string
	mu   sync.Mutex
}

func (d *dpapi) Where() string { return "Windows' protected storage (" + dpapiFile + ")" }

// read is the file: name -> base64 of the encrypted blob.
func (d *dpapi) read() (map[string]string, error) {
	m := map[string]string{}
	b, err := os.ReadFile(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", dpapiFile, err)
	}
	return m, nil
}

func (d *dpapi) write(m map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := d.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.path)
}

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(out *windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}

func (d *dpapi) Get(name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, err := d.read()
	if err != nil {
		return "", err
	}
	enc, ok := m[name]
	if !ok {
		return "", ErrNotFound
	}
	sealed, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("%s: %s is damaged: %w", dpapiFile, name, err)
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(sealed), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("couldn't decrypt %s: %w", name, err)
	}
	return string(takeBlob(&out)), nil
}

func (d *dpapi) Set(name, value string) error {
	plain := []byte(value)
	desc, _ := windows.UTF16PtrFromString("Easy Game Server: " + name)
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(plain), desc, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return fmt.Errorf("couldn't encrypt %s: %w", name, err)
	}
	sealed := takeBlob(&out)
	d.mu.Lock()
	defer d.mu.Unlock()
	m, err := d.read()
	if err != nil {
		return err
	}
	m[name] = base64.StdEncoding.EncodeToString(sealed)
	return d.write(m)
}

func (d *dpapi) Delete(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, err := d.read()
	if err != nil {
		return err
	}
	if _, ok := m[name]; !ok {
		return nil
	}
	delete(m, name)
	return d.write(m)
}
