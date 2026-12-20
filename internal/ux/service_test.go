package ux

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallListAndUninstallService(t *testing.T) {
	dir := t.TempDir()
	var calls []string
	mockRun := func(name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return []byte("ok"), nil
	}

	path, err := InstallService(ServiceOptions{
		UnitDir:   dir,
		Binary:    "/usr/local/bin/vmx",
		Repo:      "https://github.com/alysnnix/vmx",
		ExtraArgs: []string{"--require-signed"},
		Run:       mockRun,
	})
	if err != nil {
		t.Fatalf("InstallService: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read unit: %v", err)
	}
	if !strings.Contains(string(data), "ExecStart=/usr/local/bin/vmx watch --require-signed https://github.com/alysnnix/vmx") {
		t.Fatalf("unexpected unit content:\n%s", string(data))
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 systemctl calls, got %v", calls)
	}

	units, err := ListServices(dir)
	if err != nil || len(units) != 1 || units[0] != "vmx-watch-alysnnix-vmx.service" {
		t.Fatalf("ListServices = %v, err=%v", units, err)
	}

	if _, err := UninstallService(ServiceOptions{UnitDir: dir, Repo: "alysnnix/vmx", Run: mockRun}); err != nil {
		t.Fatalf("UninstallService: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expected unit file removed")
	}
}

func TestServiceErrors(t *testing.T) {
	if _, err := UnitName("   "); err == nil {
		t.Fatal("expected invalid repo error")
	}
	if _, err := InstallService(ServiceOptions{UnitDir: t.TempDir(), Repo: ""}); err == nil {
		t.Fatal("expected error for empty repo")
	}
	if _, err := UninstallService(ServiceOptions{UnitDir: t.TempDir(), Repo: ""}); err == nil {
		t.Fatal("expected error for empty repo uninstall")
	}
	failReload := func(name string, args ...string) ([]byte, error) {
		return []byte("boom"), errors.New("exit 1")
	}
	if _, err := InstallService(ServiceOptions{UnitDir: t.TempDir(), Repo: "a/b", Run: failReload}); err == nil {
		t.Fatal("expected daemon-reload error")
	}
	failEnable := func(name string, args ...string) ([]byte, error) {
		if len(args) > 1 && args[1] == "enable" {
			return []byte("boom"), errors.New("exit 1")
		}
		return nil, nil
	}
	if _, err := InstallService(ServiceOptions{UnitDir: t.TempDir(), Repo: "a/b", Run: failEnable}); err == nil {
		t.Fatal("expected enable error")
	}
	list, err := ListServices(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(list) != 0 {
		t.Fatalf("missing ListServices = %v, err=%v", list, err)
	}
	fileAsDir := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(fileAsDir, []byte("x"), 0o644)
	if _, err := ListServices(fileAsDir); err == nil {
		t.Fatal("expected ListServices error on file")
	}
	if _, err := InstallService(ServiceOptions{UnitDir: fileAsDir, Repo: "a/b", Run: failReload}); err == nil {
		t.Fatal("expected InstallService error on file UnitDir")
	}
}
