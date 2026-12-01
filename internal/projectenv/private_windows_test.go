//go:build windows

package projectenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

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
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if acl == nil || acl.AceCount != 2 {
		t.Fatalf("expected exactly two snapshot grants: %s", sd.String())
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{system.String(), user.User.Sid.String()}
	var got []string
	// FILE_ALL_ACCESS in the Windows SDK includes all nine file-specific rights.
	const fullAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags != 0 || ace.Mask != fullAccess {
			t.Fatalf("unexpected snapshot grant: %s", sd.String())
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		got = append(got, sid.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("snapshot grants = %v, want %v", got, want)
	}
}
