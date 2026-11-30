package agents

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
	"lara4ever/internal/atomicfile"
)

func activityTestRootDACLs(t *testing.T) (userOnly, private string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	userACE := "(A;OICI;FA;;;" + user.User.Sid.String() + ")"
	return "D:P" + userACE, "D:P(A;OICI;FA;;;SY)" + userACE
}

func requireActivityRootDACL(t *testing.T, root, want string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	got, err := atomicfile.DACLString(sd)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := atomicfile.SameStagedDACL(want, got); err != nil || !same {
		t.Fatalf("activity root DACL = %q, want %q (comparison error %v)", got, want, err)
	}
}

func TestActivityRootCreatedPrivateBeforeLock(t *testing.T) {
	root := filepath.Join(t.TempDir(), "activity")
	if err := ensureActivityDirectory(root); err != nil {
		t.Fatal(err)
	}
	_, private := activityTestRootDACLs(t)
	requireActivityRootDACL(t, root, private)
	if _, err := os.Stat(filepath.Join(root, "registry.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a new root without a lock file, got %v", err)
	}
}

func TestActivityRootDACLRepairRequiresRegistryLock(t *testing.T) {
	root := t.TempDir()
	userOnly, private := activityTestRootDACLs(t)
	sd, err := windows.SecurityDescriptorFromString(userOnly)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	requireActivityRootDACL(t, root, userOnly)
	registry := NewActivityOwnerRegistry(root, nil)
	func() {
		path := filepath.Join(root, "registry.lock")
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		// The exclusive handle makes the contending attempt fail synchronously
		// while this owner holds the registry's actual byte-range lock.
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			t.Fatal(err)
		}
		lock := os.NewFile(uintptr(handle), path)
		defer lock.Close()
		if err := lockActivityFile(lock); err != nil {
			t.Fatal(err)
		}
		defer unlockActivityFile(lock)
		err = registry.locked(func() error { return errors.New("entered the held registry lock") })
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			t.Fatalf("expected the held lock to prevent access, got %v", err)
		}
		requireActivityRootDACL(t, root, userOnly)
	}()
	if err := registry.locked(func() error {
		requireActivityRootDACL(t, root, private)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
