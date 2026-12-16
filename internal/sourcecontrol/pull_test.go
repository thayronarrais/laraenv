package sourcecontrol

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func pullRequest(t *testing.T, snap *Snapshot) PullRequest {
	t.Helper()
	return PullRequest{Repository: snap.Repository, Expected: filesRequest(t, snap).Expected, Upstream: snap.Upstream}
}

// Update the bare repository from its own side. A push from the checkout
// can also advance its remote-tracking ref when Git recognizes the URL.
func pullFixture(t *testing.T) (*Service, string, *Snapshot, string) {
	t.Helper()
	s, source, dir := fixture(t)
	t.Cleanup(s.Close)
	remote := bareRemote(t, dir)
	gitFixture(t, dir, "push", "-u", "origin", "main:feature/topic")
	gitFixture(t, dir, "checkout", "-b", "next")
	writeFixture(t, dir, "tracked.txt", "incoming\n")
	gitFixture(t, dir, "commit", "-am", "incoming")
	gitFixture(t, remote, "fetch", "--no-tags", dir,
		"refs/heads/next:refs/heads/feature/topic", "refs/heads/next:refs/heads/other", "refs/heads/next:refs/tags/extra")
	incoming := strings.TrimSpace(string(gitFixture(t, dir, "rev-parse", "HEAD")))
	gitFixture(t, dir, "checkout", "main")
	snap := snapshot(t, s.Inspect(context.Background(), source))
	if snap.Upstream != "origin/feature/topic" || snap.Behind != 0 {
		t.Fatal("expected stale tracking branch", snap)
	}
	return s, dir, snap, incoming
}

func TestPullFastForwardsOnlyReviewedUpstream(t *testing.T) {
	s, dir, snap, incoming := pullFixture(t)
	gitFixture(t, dir, "config", "pull.rebase", "true")
	gitFixture(t, dir, "config", "merge.ff", "false")
	gitFixture(t, dir, "config", "merge.autoStash", "true")
	gitFixture(t, dir, "config", "submodule.recurse", "true")
	writeFixture(t, dir, ".git/FETCH_HEAD", "preserve\n")
	op := awaitOperation(t, s, s.StartPull(context.Background(), pullRequest(t, snap)))
	succeeded(t, op)
	if op.Kind != "pull" || !op.MutationObserved || op.Remote != "origin" || op.RemoteBranch != "refs/heads/feature/topic" ||
		op.AfterSnapshot.HeadOID != incoming || op.AfterSnapshot.Behind != 0 || op.AfterSnapshot.Ahead != 0 || len(op.AfterSnapshot.Entries) != 0 {
		t.Fatalf("unexpected fast-forward: %#v", op)
	}
	if got := strings.TrimSpace(string(gitFixture(t, dir, "for-each-ref", "--format=%(refname)", "refs/remotes", "refs/tags"))); got != "refs/remotes/origin/feature/topic" {
		t.Fatalf("unrelated refs fetched: %s", got)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".git/FETCH_HEAD")); err != nil || string(b) != "preserve\n" {
		t.Fatalf("FETCH_HEAD overwritten: %q, %v", b, err)
	}
	op = awaitOperation(t, s, s.StartPull(context.Background(), pullRequest(t, op.AfterSnapshot)))
	succeeded(t, op)
	if op.MutationObserved || op.AfterSnapshot.HeadOID != incoming {
		t.Fatal("up-to-date pull changed checkout", op)
	}
}

func TestPullRejectsUnsafeState(t *testing.T) {
	// Each checkout runs real Git processes. Bound the number of concurrent
	// Windows process trees even on builders with a high logical CPU count.
	slots := make(chan struct{}, 4)
	for _, mode := range []string{"dirty", "untracked", "staged", "merge", "rebase", "conflict", "detached", "missing-upstream", "wrong-upstream", "multiple", "symbolic", "dangling", "remote", "stale", "diverged"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			s, dir, snap, _ := pullFixture(t)
			switch mode {
			case "dirty":
				writeFixture(t, dir, "tracked.txt", "local\n")
			case "untracked":
				writeFixture(t, dir, "local.txt", "untracked\n")
			case "staged", "diverged", "conflict":
				stageCommitFixture(t, s, dir)
				if mode != "staged" {
					gitFixture(t, dir, "commit", "-m", "local")
				}
				if mode == "conflict" {
					gitFixture(t, dir, "read-tree", "-m", "main~1", "main", "next")
				}
			case "merge":
				writeFixture(t, dir, ".git/MERGE_HEAD", snap.HeadOID+"\n")
			case "rebase":
				if err := os.Mkdir(filepath.Join(dir, ".git/rebase-merge"), 0700); err != nil {
					t.Fatal(err)
				}
			case "detached":
				gitFixture(t, dir, "checkout", "--detach")
			case "missing-upstream":
				gitFixture(t, dir, "branch", "--unset-upstream")
			case "multiple":
				gitFixture(t, dir, "config", "--add", "branch.main.merge", "refs/heads/other")
			case "symbolic":
				gitFixture(t, dir, "symbolic-ref", "refs/remotes/origin/feature/topic", "refs/heads/main")
			case "dangling":
				gitFixture(t, dir, "symbolic-ref", "refs/remotes/origin/feature/topic", "refs/heads/absent")
			}
			snap = snapshot(t, s.Status(context.Background(), snap.Repository))
			if mode == "conflict" && !snap.HasConflicts {
				t.Fatal("expected unresolved index entries")
			}
			req := pullRequest(t, snap)
			switch mode {
			case "wrong-upstream":
				req.Upstream = "origin/other"
			case "remote":
				gitFixture(t, dir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "other"))
			case "stale":
				req.Expected.HeadOID = strings.Repeat("0", 40)
			}
			before := string(gitFixture(t, dir, "status", "--porcelain"))
			result := s.StartPull(context.Background(), req)
			if result.Code == "ok" {
				op := awaitOperation(t, s, result)
				if op.State != "failed" || op.MutationObserved || (mode == "diverged" && op.ResultCode != "conflict") {
					t.Fatalf("unsafe pull: %#v", op)
				}
			} else if result.Code != "invalid_path" || req.Upstream != "" {
				t.Fatal(result)
			}
			if got := strings.TrimSpace(string(gitFixture(t, dir, "rev-parse", "HEAD"))); got != snap.HeadOID {
				t.Fatalf("HEAD moved: %s", got)
			}
			if got := string(gitFixture(t, dir, "status", "--porcelain")); got != before {
				t.Fatalf("status changed: %q -> %q", before, got)
			}
		})
	}
}

func TestPullRechecksChangesAndCancellationAfterFetch(t *testing.T) {
	for _, mode := range []string{"dirty", "untracked", "branch", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			s, dir, snap, _ := pullFixture(t)
			native := s.run
			fetched, resume := make(chan struct{}), make(chan struct{})
			defer close(resume)
			s.run = func(ctx context.Context, root string, args []string, in []byte, limit int64, emit func(string, string)) CommandResult {
				r := native(ctx, root, args, in, limit, emit)
				if slices.Contains(args, "fetch") {
					close(fetched)
					select {
					case <-ctx.Done():
					case <-resume:
					}
				}
				return r
			}
			start := s.StartPull(context.Background(), pullRequest(t, snap))
			if start.Code != "ok" {
				t.Fatal(start)
			}
			select {
			case <-fetched:
			case <-time.After(45 * time.Second):
				t.Fatal("fetch did not begin", s.GetOperation(start.Operation.ID))
			}
			switch mode {
			case "dirty":
				writeFixture(t, dir, "tracked.txt", "local\n")
			case "untracked":
				writeFixture(t, dir, "new.txt", "new\n")
			case "branch":
				gitFixture(t, dir, "checkout", "-b", "other")
			case "cancel":
				if got := s.StartPull(context.Background(), pullRequest(t, snap)); got.Code != "busy" {
					t.Fatal("competing operation admitted", got)
				}
				s.CancelOperation(start.Operation.ID)
			}
			if mode != "cancel" {
				resume <- struct{}{}
			}
			op := awaitOperation(t, s, start)
			if op.AfterSnapshot == nil || op.AfterSnapshot.HeadOID != snap.HeadOID || op.MutationObserved ||
				(mode == "cancel" && op.State != "cancelled") || (mode != "cancel" && op.ResultCode != "stale_snapshot") {
				t.Fatalf("concurrent change not respected: %#v", op)
			}
		})
	}
}
