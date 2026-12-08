package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".treenv.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingFileIsZeroConfig(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Install.Commands != nil {
		t.Errorf("Commands = %v, want nil", *cfg.Install.Commands)
	}
	if cfg.Ports.ExtraKeys != nil || cfg.Ports.SkipKeys != nil {
		t.Errorf("ports = %+v, want zero", cfg.Ports)
	}
}

func TestLoadSpecExample(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, `[ports]
extra_keys = ["VITE_HMR"]     # shift keys that don't end in PORT
skip_keys  = ["SMTP_PORT"]    # never shift these
[install]
commands = [["pnpm", "install"]]   # replaces detection; [] turns it off
`)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(cfg.Ports.ExtraKeys, []string{"VITE_HMR"}) {
		t.Errorf("ExtraKeys = %v", cfg.Ports.ExtraKeys)
	}
	if !reflect.DeepEqual(cfg.Ports.SkipKeys, []string{"SMTP_PORT"}) {
		t.Errorf("SkipKeys = %v", cfg.Ports.SkipKeys)
	}
	if cfg.Install.Commands == nil || !reflect.DeepEqual(*cfg.Install.Commands, [][]string{{"pnpm", "install"}}) {
		t.Errorf("Commands = %v", cfg.Install.Commands)
	}
}

func TestLoadEmptyCommandsMeansOff(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "[install]\ncommands = []\n")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Install.Commands == nil {
		t.Fatal("Commands = nil, want non-nil empty")
	}
	if len(*cfg.Install.Commands) != 0 {
		t.Errorf("len = %d, want 0", len(*cfg.Install.Commands))
	}
}

func TestLoadUnknownKeyIsError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "[ports]\nextra = []\n")
	_, err := Load(dir)
	if err == nil {
		t.Fatal("Load: no error for unknown key")
	}
	if !strings.Contains(err.Error(), "ports.extra") {
		t.Errorf("error %q does not contain ports.extra", err)
	}
}

func TestLoadUnreadableFileIsError(t *testing.T) {
	dir := t.TempDir()
	// A directory named .treenv.toml cannot be read as a file.
	if err := os.Mkdir(filepath.Join(dir, ".treenv.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("Load: no error for unreadable config")
	}
}
