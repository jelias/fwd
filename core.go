package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed core/fwd-core
var coreScript []byte

//go:embed core/notify-listener
var notifyScript []byte

func installCore(cfg Config) (string, error) {
	dir := filepath.Join(cfg.State, "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "fwd-core")
	if err := writeScript(path, coreScript); err != nil {
		return "", err
	}
	if err := writeScript(filepath.Join(dir, "notify-listener"), notifyScript); err != nil {
		return "", err
	}
	return path, nil
}

func writeScript(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	// Rename, never overwrite: bash reads a running script from disk as it goes.
	return os.Rename(tmp.Name(), path)
}
