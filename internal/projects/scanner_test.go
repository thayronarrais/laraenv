package projects

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"lara4ever/internal/config"
)

func projectPathScanner(t testing.TB, root string) *Scanner {
	t.Helper()
	cfg, err := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	prefs := cfg.Get().Projects
	prefs.Root = root
	if err := cfg.SetProjects(prefs); err != nil {
		t.Fatal(err)
	}
	return NewScanner(cfg)
}

func TestScannerProjectPathOnlyExactDirectories(t *testing.T) {
	root := t.TempDir()
	scanner := projectPathScanner(t, root)
	project := filepath.Join(root, "Demo")
	if err := os.MkdirAll(filepath.Join(project, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := scanner.ProjectPath("Demo"); err != nil || got != project {
		t.Fatalf("ProjectPath(Demo) = %q, %v", got, err)
	}
	for _, name := range []string{"", ".", "..", "file", "missing", "demo", "Demo ", "./Demo", "Demo/nested", project} {
		if got, err := scanner.ProjectPath(name); got != "" || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("ProjectPath(%q) = %q, %v", name, got, err)
		}
	}
}

func TestScannerProjectPathRechecksReplacedDirectory(t *testing.T) {
	root := t.TempDir()
	scanner := projectPathScanner(t, root)
	project := filepath.Join(root, "demo")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ProjectPath("demo"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(project); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", project, outside).CombinedOutput(); err != nil {
			t.Skipf("junction creation unavailable: %v (%s)", err, out)
		}
	} else if err := os.Symlink(outside, project); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(project) })
	if got, err := scanner.ProjectPath("demo"); got != "" || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replaced directory resolved to %q, %v", got, err)
	}
}

func BenchmarkScannerProjectPath(b *testing.B) {
	root := b.TempDir()
	scanner := projectPathScanner(b, root)
	for i := range 50 {
		path := filepath.Join(root, fmt.Sprintf("app-%02d", i))
		if err := os.Mkdir(path, 0700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "package.json"), []byte("{}"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("List", func(b *testing.B) {
		for b.Loop() {
			if items, err := scanner.List(); err != nil || len(items) != 50 {
				b.Fatalf("List returned %d projects, %v", len(items), err)
			}
		}
	})
	b.Run("ProjectPath", func(b *testing.B) {
		for b.Loop() {
			if _, err := scanner.ProjectPath("app-49"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
