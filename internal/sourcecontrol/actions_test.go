package sourcecontrol

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Check the process count so timing noise on Windows doesn't hide a regression.
func TestFolderStageAndUnstageGitCalls(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, source, dir := fixture(t)
	defer s.Close()
	gitFixture(t, dir, "remote", "add", "origin", t.TempDir())
	const count = 120
	for i := 0; i < count; i++ {
		folder := filepath.Join(dir, "app", "src", fmt.Sprintf("group-%d", i/10))
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, folder, fmt.Sprintf("file-%03d.txt", i), "contents\n")
	}
	var calls atomic.Int32
	native := s.run
	s.run = func(ctx context.Context, root string, args []string, in []byte, limit int64, emit func(string, string)) CommandResult {
		calls.Add(1)
		return native(ctx, root, args, in, limit, emit)
	}
	ctx := context.Background()
	start := time.Now()
	checkCalls := func(name string, limit int32) {
		t.Helper()
		n := calls.Swap(0)
		t.Logf("%s: %d processes in %v", name, n, time.Since(start))
		if n > limit {
			t.Errorf("%s launched %d Git processes, want at most %d", name, n, limit)
		}
	}
	snap := snapshot(t, s.Inspect(ctx, source))
	checkCalls("inspect", 5)
	for _, step := range []struct {
		name string
		run  func(context.Context, FilesRequest) Result
	}{{"stage", s.StartStage}, {"unstage", s.StartUnstage}} {
		start = time.Now()
		snap = snapshot(t, s.Status(ctx, snap.Repository))
		checkCalls("status", 5)
		if len(snap.Entries) != count {
			t.Fatalf("got %d entries", len(snap.Entries))
		}
		req := filesRequest(t, snap)
		for _, e := range snap.Entries {
			req.Entries = append(req.Entries, EntrySelection{EntryID: e.ID})
		}
		start = time.Now()
		op := awaitOperation(t, s, step.run(ctx, req))
		checkCalls(step.name, 14)
		succeeded(t, op)
		if len(op.AfterSnapshot.Entries) != count {
			t.Fatalf("%s left %d entries", step.name, len(op.AfterSnapshot.Entries))
		}
		for _, e := range op.AfterSnapshot.Entries {
			if (step.name == "stage" && !e.CanUnstage) || (step.name == "unstage" && !e.CanStage) {
				t.Fatalf("unexpected %s result: %#v", step.name, e)
			}
		}
	}
}

func TestStageRechecksIndexBeforeDispatch(t *testing.T) {
	s, source, dir := fixture(t)
	defer s.Close()
	writeFixture(t, dir, "tracked.txt", "edited\n")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	native := s.run
	var reads atomic.Int32
	s.run = func(ctx context.Context, root string, args []string, in []byte, limit int64, emit func(string, string)) CommandResult {
		r := native(ctx, root, args, in, limit, emit)
		for _, arg := range args {
			if arg == "ls-files" && reads.Add(1) == 2 {
				r.Stdout = append(r.Stdout, "100644 "+strings.Repeat("a", 40)+" 0\texternal.txt\x00"...)
			}
		}
		return r
	}
	op := awaitOperation(t, s, s.StartStage(context.Background(), filesRequest(t, snap, "tracked.txt")))
	if op.ResultCode != "stale_snapshot" || string(gitFixture(t, dir, "show", ":tracked.txt")) != "base\n" {
		t.Fatalf("changed index accepted: %#v", op)
	}
}

func filesRequest(t *testing.T, snap *Snapshot, paths ...string) FilesRequest {
	t.Helper()
	req := FilesRequest{Repository: snap.Repository, Expected: Expectation{SnapshotRevision: snap.SnapshotRevision, IndexRevision: snap.IndexRevision, HeadOID: snap.HeadOID, Branch: snap.Branch}}
	for _, path := range paths {
		d := diffRequest(t, snap, path, "worktree")
		req.Entries = append(req.Entries, EntrySelection{EntryID: d.EntryID})
	}
	return req
}
func awaitOperation(t *testing.T, s *Service, r Result) *Operation {
	t.Helper()
	if r.Code != "ok" || r.Operation == nil {
		t.Fatalf("start: %#v", r)
	}
	timeout := 15 * time.Second
	if r.Operation.Kind == "pull" {
		// Fetch and fast-forward each include a full recheck of the checkout.
		timeout = 45 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		got := s.GetOperation(r.Operation.ID)
		if got.Code != "ok" {
			t.Fatalf("get: %#v", got)
		}
		if got.Operation.FinishedAt != "" {
			return got.Operation
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("operation did not finish")
	return nil
}
func succeeded(t *testing.T, op *Operation) {
	t.Helper()
	if op.State != "succeeded" || op.ResultCode != "ok" || op.AfterSnapshot == nil {
		t.Fatalf("operation: %#v", op)
	}
}

// Catches broad staging, dropping a rename endpoint and worktree writes on unstage.
func TestStageExactPathsRenameAndDeletion(t *testing.T) {
	s, source, dir := fixture(t)
	writeFixture(t, dir, "delete.txt", "delete\n")
	gitFixture(t, dir, "add", "delete.txt")
	gitFixture(t, dir, "commit", "-m", "deletion fixture")
	gitFixture(t, dir, "mv", "tracked.txt", "renamed.txt")
	writeFixture(t, dir, "renamed.txt", "new disk\n")
	writeFixture(t, dir, "other.txt", "leave alone\n")
	if err := os.Remove(filepath.Join(dir, "delete.txt")); err != nil {
		t.Fatal(err)
	}
	snap := snapshot(t, s.Inspect(context.Background(), source))
	op := awaitOperation(t, s, s.StartStage(context.Background(), filesRequest(t, snap, "renamed.txt", "delete.txt")))
	succeeded(t, op)
	if !op.MutationObserved {
		t.Fatal("mutation was not observed")
	}
	if got := string(gitFixture(t, dir, "show", ":renamed.txt")); got != "new disk\n" {
		t.Fatalf("index %q", got)
	}
	if got := string(gitFixture(t, dir, "ls-files", "-z")); got != "renamed.txt\x00" {
		t.Fatalf("unselected paths staged: %q", got)
	}
	snap = snapshot(t, s.Status(context.Background(), snap.Repository))
	paths := []string{}
	for _, e := range snap.Entries {
		if e.CanUnstage {
			paths = append(paths, e.RelativePath)
		}
	}
	succeeded(t, awaitOperation(t, s, s.StartUnstage(context.Background(), filesRequest(t, snap, paths...))))
	if got := string(gitFixture(t, dir, "diff", "--cached", "--name-only")); got != "" {
		t.Fatalf("rename endpoints remain: %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "renamed.txt")); err != nil || string(got) != "new disk\n" {
		t.Fatalf("disk modified: %q %v", got, err)
	}
}

func TestStageAndUnstageCopyLeaveSourceAlone(t *testing.T) {
	s, source, dir := fixture(t)
	defer s.Close()
	gitFixture(t, dir, "config", "status.renames", "copies")
	writeFixture(t, dir, "copy.txt", "base\n")
	writeFixture(t, dir, "tracked.txt", "externally staged\n")
	gitFixture(t, dir, "add", "copy.txt", "tracked.txt")
	writeFixture(t, dir, "copy.txt", "base\n1\n")
	writeFixture(t, dir, "tracked.txt", "unselected edit\n")
	ctx := context.Background()
	snap := snapshot(t, s.Inspect(ctx, source))
	for _, step := range []struct {
		name string
		run  func(context.Context, FilesRequest) Result
	}{{"stage", s.StartStage}, {"unstage", s.StartUnstage}} {
		copyDetected := false
		for _, e := range snap.Entries {
			if e.RelativePath == "copy.txt" && e.OriginalPath == "tracked.txt" && e.IndexCode == "C" {
				copyDetected = true
			}
		}
		if !copyDetected {
			t.Fatalf("expected a detected copy before %s: %#v", step.name, snap.Entries)
		}
		op := awaitOperation(t, s, step.run(ctx, filesRequest(t, snap, "copy.txt")))
		succeeded(t, op)
		snap = op.AfterSnapshot
		if got := string(gitFixture(t, dir, "show", ":tracked.txt")); got != "externally staged\n" {
			t.Fatalf("%s changed the copy source: %q", step.name, got)
		}
	}
}

func TestUnstageDeletionPreservesRecreatedWorktreeFile(t *testing.T) {
	s, source, dir := fixture(t)
	defer s.Close()
	gitFixture(t, dir, "rm", "--cached", "tracked.txt")
	writeFixture(t, dir, "tracked.txt", "unselected replacement\n")
	ctx := context.Background()
	snap := snapshot(t, s.Inspect(ctx, source))
	op := awaitOperation(t, s, s.StartUnstage(ctx, filesRequest(t, snap, "tracked.txt")))
	succeeded(t, op)
	if got := string(gitFixture(t, dir, "show", ":tracked.txt")); got != "base\n" {
		t.Fatalf("index did not recover original: %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "tracked.txt")); err != nil || string(got) != "unselected replacement\n" {
		t.Fatalf("unstage changed the replacement: %q %v", got, err)
	}
}

func TestStageRecreatedRenameSourceRequiresExplicitSelection(t *testing.T) {
	s, source, dir := fixture(t)
	defer s.Close()
	gitFixture(t, dir, "mv", "tracked.txt", "renamed.txt")
	writeFixture(t, dir, "renamed.txt", "updated destination\n")
	writeFixture(t, dir, "tracked.txt", "unselected replacement\n")
	ctx := context.Background()
	snap := snapshot(t, s.Inspect(ctx, source))
	op := awaitOperation(t, s, s.StartStage(ctx, filesRequest(t, snap, "renamed.txt")))
	succeeded(t, op)
	if got := string(gitFixture(t, dir, "ls-files", "-z")); got != "renamed.txt\x00" {
		t.Fatalf("recreated rename source staged without selection: %q", got)
	}
	if got := string(gitFixture(t, dir, "show", ":renamed.txt")); got != "updated destination\n" {
		t.Fatalf("wrong destination contents: %q", got)
	}
	succeeded(t, awaitOperation(t, s, s.StartStage(ctx, filesRequest(t, op.AfterSnapshot, "tracked.txt"))))
	if got := string(gitFixture(t, dir, "show", ":tracked.txt")); got != "unselected replacement\n" {
		t.Fatalf("wrong replacement contents: %q", got)
	}
}

// Catches interpreting filenames as pathspec patterns or permitting nested/directory/ignored paths.
func TestStageLiteralNamesAndNestedRepo(t *testing.T) {
	s, source, dir := fixture(t)
	for _, name := range []string{"-dash.txt", "[abc].txt", "a.txt", "space name.txt"} {
		writeFixture(t, dir, name, name)
	}
	writeFixture(t, dir, ".gitignore", "ignored.txt\n")
	writeFixture(t, dir, "ignored.txt", "ignored")
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dir, "nested/inside.txt", "old")
	gitFixture(t, dir, "add", "nested/inside.txt")
	gitFixture(t, dir, "commit", "-m", "nested fixture")
	gitFixture(t, filepath.Join(dir, "nested"), "init")
	writeFixture(t, dir, "nested/inside.txt", "changed")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	succeeded(t, awaitOperation(t, s, s.StartStage(context.Background(), filesRequest(t, snap, "-dash.txt", "[abc].txt", "space name.txt"))))
	if got := string(gitFixture(t, dir, "diff", "--cached", "--name-only", "-z")); got != "-dash.txt\x00[abc].txt\x00space name.txt\x00" {
		t.Fatalf("not literal: %q", got)
	}
	for _, path := range []string{"nested/inside.txt", "nested", "ignored.txt"} {
		snap = snapshot(t, s.Status(context.Background(), snap.Repository))
		req := FilesRequest{Repository: snap.Repository, Expected: filesRequest(t, snap).Expected, Entries: []EntrySelection{{EntryID: digest(path, "")}}}
		r := s.StartStage(context.Background(), req)
		if r.Code == "ok" {
			op := awaitOperation(t, s, r)
			if op.State == "succeeded" {
				t.Fatalf("unsafe selection accepted %q", path)
			}
		}
	}
	if got := string(gitFixture(t, dir, "show", ":nested/inside.txt")); got != "old" {
		t.Fatalf("nested file staged: %q", got)
	}
}

// Catches rm without --cached/-f on unborn branches and removing unselected index entries.
func TestUnstageUnbornKeepsNewerDisk(t *testing.T) {
	s, source, dir := fixture(t)
	gitFixture(t, dir, "checkout", "--orphan", "unborn")
	gitFixture(t, dir, "rm", "-f", "tracked.txt")
	writeFixture(t, dir, "new.txt", "stage\n")
	writeFixture(t, dir, "keep.txt", "keep\n")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	succeeded(t, awaitOperation(t, s, s.StartStage(context.Background(), filesRequest(t, snap, "new.txt", "keep.txt"))))
	writeFixture(t, dir, "new.txt", "newer disk\n")
	snap = snapshot(t, s.Status(context.Background(), snap.Repository))
	succeeded(t, awaitOperation(t, s, s.StartUnstage(context.Background(), filesRequest(t, snap, "new.txt"))))
	if got, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil || string(got) != "newer disk\n" {
		t.Fatalf("disk changed: %q %v", got, err)
	}
	if got := string(gitFixture(t, dir, "ls-files", "-z")); got != "keep.txt\x00" {
		t.Fatalf("wrong index: %q", got)
	}
}

// Catches stale review dispatch, ignoring optional raw-byte disk revision and deleting external locks.
func TestStageExpectationDiskRevisionAndLock(t *testing.T) {
	s, source, dir := fixture(t)
	writeFixture(t, dir, "tracked.txt", "reviewed\n")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	req := filesRequest(t, snap, "tracked.txt")
	d := comparison(t, s.ReadDiff(context.Background(), diffRequest(t, snap, "tracked.txt", "worktree")))
	req.Entries[0].DiskRevision = d.Modified.Revision
	writeFixture(t, dir, "tracked.txt", "different\n")
	op := awaitOperation(t, s, s.StartStage(context.Background(), req))
	if op.ResultCode != "stale_snapshot" {
		t.Fatalf("disk review ignored: %#v", op)
	}
	snap = snapshot(t, s.Status(context.Background(), snap.Repository))
	req = filesRequest(t, snap, "tracked.txt")
	req.Expected.IndexRevision = "wrong"
	op = awaitOperation(t, s, s.StartStage(context.Background(), req))
	if op.ResultCode != "stale_snapshot" {
		t.Fatalf("expectation ignored: %#v", op)
	}
	writeFixture(t, dir, ".git/index.lock", "external lock")
	req = filesRequest(t, snap, "tracked.txt")
	op = awaitOperation(t, s, s.StartStage(context.Background(), req))
	if op.State != "failed" || op.ResultCode != "git_error" || !op.HasExitCode {
		t.Fatalf("lock ignored: %#v", op)
	}
	if got, err := os.ReadFile(filepath.Join(dir, ".git/index.lock")); err != nil || string(got) != "external lock" {
		t.Fatalf("external lock touched %q %v", got, err)
	}
	if got := string(gitFixture(t, dir, "show", ":tracked.txt")); !strings.Contains(got, "base") {
		t.Fatalf("unexpected mutation %q", got)
	}
}

// Multiple selections of the same entry must not bypass any supplied review.
func TestStageChecksEveryDiskReview(t *testing.T) {
	s, source, dir := fixture(t)
	writeFixture(t, dir, "tracked.txt", "disk\n")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	req := filesRequest(t, snap, "tracked.txt")
	req.Entries = append(req.Entries, EntrySelection{EntryID: req.Entries[0].EntryID, DiskRevision: strings.Repeat("a", 64)})
	op := awaitOperation(t, s, s.StartStage(context.Background(), req))
	if op.State != "failed" || op.ResultCode != "stale_snapshot" {
		t.Fatalf("review bypassed: %#v", op)
	}
	if got := string(gitFixture(t, dir, "show", ":tracked.txt")); got != "base\n" {
		t.Fatalf("index changed: %q", got)
	}
}
