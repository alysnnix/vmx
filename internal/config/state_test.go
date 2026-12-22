package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStateDirHoldsEverything(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(StateDirEnv, dir)
	t.Setenv("XDG_DATA_HOME", "/elsewhere")
	p, err := DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []string{p.DataDir, p.ImagesDir, p.LogsDir, p.RunsDir, p.FirmwarePath, p.BaseImage, p.RunnerImage} {
		if got != dir && !strings.HasPrefix(got, dir+"/") {
			t.Errorf("%s is outside the state dir %s", got, dir)
		}
	}
}

func TestStateDirRefusesInsteadOfFallingBack(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "unmounted")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{missing, file, "relative/dir"} {
		t.Setenv(StateDirEnv, bad)
		if p, err := DefaultPaths(); err == nil {
			t.Errorf("%q accepted as %+v", bad, p)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("the missing state dir was created: %v", err)
	}
}

func TestRunsDefaultToTempDir(t *testing.T) {
	t.Setenv(StateDirEnv, "")
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	p, err := DefaultPaths()
	if err != nil || p.RunsDir != tmp {
		t.Fatalf("RunsDir = %q err=%v, want %q", p.RunsDir, err, tmp)
	}
}

func TestNice(t *testing.T) {
	for raw, want := range map[string]int{"": DefaultNice, "0": 0, "19": 19} {
		t.Setenv(NiceEnv, raw)
		if got, err := Nice(); err != nil || got != want {
			t.Errorf("Nice(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, bad := range []string{"-5", "20", "low"} {
		t.Setenv(NiceEnv, bad)
		if _, err := Nice(); err == nil {
			t.Errorf("%s=%q accepted", NiceEnv, bad)
		}
	}
}

func TestIsRAMBacked(t *testing.T) {
	if IsRAMBacked(filepath.Join(t.TempDir(), "missing")) {
		t.Error("a missing folder reported as RAM")
	}
	if _, err := os.Stat("/dev/shm"); err == nil && !IsRAMBacked("/dev/shm") {
		t.Error("/dev/shm not reported as RAM")
	}
}

func TestUnitEnvironment(t *testing.T) {
	t.Setenv(StateDirEnv, "/srv/ci 100%")
	t.Setenv(NiceEnv, "")
	if got, want := UnitEnvironment(), "Environment=\"VMX_STATE_DIR=/srv/ci 100%%\"\n"; got != want {
		t.Fatalf("UnitEnvironment() = %q, want %q", got, want)
	}
}
