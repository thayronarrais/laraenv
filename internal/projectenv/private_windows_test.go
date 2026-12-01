//go:build windows

package projectenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestProjectAndBackupPathsRefuseJunctions(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	junction := filepath.Join(dir, "linked")
	if output, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
		t.Skipf("junction unavailable: %v %s", err, output)
	}
	if err := os.Mkdir(filepath.Join(target, "project"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(target, "project"), ".env", "INSIDE=private")
	s := Service{ProjectDir: filepath.Join(junction, "project"), BackupDir: t.TempDir()}
	if _, err := s.Read(".env"); err == nil {
		t.Fatal("read through project parent junction")
	}
	s.ProjectDir = filepath.Join(target, "project")
	s.BackupDir = filepath.Join(junction, "backups")
	doc, err := s.Read(".env")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(".env", "CHANGED=1", doc.Revision, true); err == nil {
		t.Fatal("wrote through backup junction")
	}
	if _, err := os.Stat(filepath.Join(target, "backups")); !os.IsNotExist(err) {
		t.Fatal("created backup through junction")
	}
	data, err := os.ReadFile(filepath.Join(s.ProjectDir, ".env"))
	if err != nil || string(data) != doc.Content {
		t.Fatal("target changed after backup failure")
	}
}

func TestSnapshotHasOwnerAndSystemOnlyProtectedDACL(t *testing.T) {
	s := Service{ProjectDir: t.TempDir(), BackupDir: t.TempDir()}
	writeFixture(t, s.ProjectDir, ".env", "ORIGINAL=private")
	orig, err := s.Read(".env")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.Save(".env", "CURRENT=private", orig.Revision, true)
	if err != nil {
		t.Fatal(err)
	}
	root, err := directory(s.ProjectDir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	scope, err := projectScope(root)
	if err != nil {
		t.Fatal(err)
	}
	backups, err := s.backupRoot(scope, ".env", false)
	if err != nil {
		t.Fatal(err)
	}
	defer backups.Close()
	f, err := backups.Open(doc.Backups[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("snapshot DACL is inheritable from its parent")
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	dacl := sd.String()
	if strings.Count(dacl, "(A;") != 2 || !strings.Contains(dacl, ";;;SY)") || !strings.Contains(dacl, ";;;"+user.User.Sid.String()+")") {
		t.Fatalf("unexpected snapshot access: %s", dacl)
	}
}
