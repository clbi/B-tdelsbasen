package desktop

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const keyringService = "Båtdelsbasen"

// UserSettings keeps the server address in a file in Dir and the session token
// in the operating system's keychain, which is Credential Manager on Windows.
type UserSettings struct{ Dir string }

type settingsFile struct {
	Server string `json:"server"`
}

func (s UserSettings) path() string { return filepath.Join(s.Dir, "settings.json") }

func (s UserSettings) Load() (server, token string, err error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", nil
	} else if err != nil {
		return "", "", err
	}
	var file settingsFile
	if err := json.Unmarshal(b, &file); err != nil {
		return "", "", nil // a damaged file means choosing the server again
	}
	token, err = keyring.Get(keyringService, "session")
	if errors.Is(err, keyring.ErrNotFound) {
		err = nil
	}
	return file.Server, token, err
}

func (s UserSettings) SaveServer(server string) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(settingsFile{server})
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(), b, 0o600)
}

func (s UserSettings) SaveToken(token string) error {
	if token != "" {
		return keyring.Set(keyringService, "session", token)
	}
	if err := keyring.Delete(keyringService, "session"); !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
