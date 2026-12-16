package sourcecontrol

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// The UI supplies only the upstream label it reviewed. Resolve the actual
// fetch source and destination from Git, including nested branch names.
type pullTarget struct {
	remote, branch, tracking string
}

func (s *Service) pullTarget(ctx context.Context, a *authority, snap *Snapshot) (pullTarget, Result) {
	invalid := issue("invalid_path", errors.New("Pull requires one configured remote tracking branch"))
	r, problem := s.command(ctx, a, "for-each-ref", "--format=%(upstream)%00%(upstream:remotename)%00%(upstream:remoteref)", "refs/heads/"+snap.Branch)
	if problem.Code != "" {
		return pullTarget{}, problem
	}
	fields := strings.Split(strings.TrimSuffix(string(r.Stdout), "\n"), "\x00")
	if len(fields) != 3 {
		return pullTarget{}, invalid
	}
	target := pullTarget{remote: fields[1], branch: fields[2], tracking: fields[0]}
	if target.tracking != "refs/remotes/"+snap.Upstream || !strings.HasPrefix(target.tracking, "refs/remotes/"+target.remote+"/") ||
		!strings.HasPrefix(target.branch, "refs/heads/") ||
		!slices.ContainsFunc(snap.Remotes, func(remote Remote) bool { return remote.Name == target.remote }) {
		return pullTarget{}, invalid
	}
	for _, ref := range []string{target.branch, target.tracking} {
		if _, problem := s.command(ctx, a, "check-ref-format", ref); problem.Code != "" {
			return pullTarget{}, invalid
		}
	}
	// A symbolic destination (for example origin/HEAD) could redirect an
	// otherwise narrow fetch into a different branch.
	link, problem := s.command(ctx, a, "symbolic-ref", "--quiet", "--no-recurse", target.tracking)
	if problem.Code == "" {
		return pullTarget{}, invalid
	}
	// Exit 1 specifically means the ref is direct or not fetched yet.
	if problem.Code != "git_error" || !link.HasExitCode || link.ExitCode != 1 || link.Cancelled || link.TimedOut {
		return pullTarget{}, problem
	}
	// A branch can have multiple merge sources, while porcelain reports only
	// the first one. Never choose between them on the user's behalf.
	merge, problem := s.command(ctx, a, "config", "--null", "--get-all", "branch."+snap.Branch+".merge")
	if problem.Code != "" {
		return pullTarget{}, problem
	}
	if string(merge.Stdout) != target.branch+"\x00" {
		return pullTarget{}, invalid
	}
	return target, Result{}
}

func (s *Service) StartPull(ctx context.Context, req PullRequest) Result {
	if strings.TrimSpace(req.Upstream) == "" {
		return issue("invalid_path", errors.New("Set an upstream before pulling"))
	}
	return s.startOperation(ctx, req.Repository, "pull", 180*time.Second, func(ctx context.Context, a *authority, emit func(string, string)) (CommandResult, Result) {
		before := s.status(ctx, a)
		if before.Code != "ok" {
			return CommandResult{}, before
		}
		snap := before.Snapshot
		if !matchesExpectation(snap, req.Expected) || snap.Upstream != req.Upstream {
			return CommandResult{}, issue("stale_snapshot", errors.New("Reviewed repository or upstream changed"))
		}
		if snap.Detached || snap.Unborn || snap.Branch == "" {
			return CommandResult{}, issue("invalid_path", errors.New("Pull requires a current named branch with a commit"))
		}
		if snap.HasConflicts || snap.GitOperation != "" || len(snap.Entries) != 0 {
			return CommandResult{}, issue("conflict", errors.New("Pull requires a clean working tree and index with no Git operation in progress"))
		}
		diverged := issue("conflict", errors.New("Branches have diverged. Only fast-forward pulls are supported"))
		if snap.Ahead > 0 && snap.Behind > 0 {
			return CommandResult{}, diverged
		}
		target, problem := s.pullTarget(ctx, a, snap)
		if problem.Code != "" {
			return CommandResult{}, problem
		}

		// Limit the fetch to this one tracking ref. Ignore configured fetch
		// refspecs, tags, pruning and submodule recursion. Do not rely on a
		// shared FETCH_HEAD or merge a ref another fetch could move.
		fetch := []string{"-c", "credential.interactive=false", "fetch", "--porcelain", "--verbose",
			"--no-recurse-submodules", "--no-tags", "--no-prune", "--no-prune-tags",
			"--no-auto-maintenance", "--no-write-fetch-head", "--refmap=", "--",
			target.remote, target.branch + ":" + target.tracking}
		fetchCtx := context.WithValue(ctx, nonInteractiveFetch{}, true)
		fetched, problem := s.dispatchReviewed(fetchCtx, a, snap, fetch, nil, func(stream, chunk string) {
			if stream == "stderr" {
				emit(stream, chunk)
			}
		})
		if problem.Code != "" {
			return fetched, problem
		}
		// Porcelain: <flag> <old-oid> <new-oid> <local-ref>. The flag
		// itself is a space on fast-forward updates.
		line := strings.TrimSuffix(string(fetched.Stdout), "\n")
		if len(line) < 2 || !strings.ContainsRune(" =*+", rune(line[0])) || line[1] != ' ' {
			return fetched, issue("unsupported_format", errors.New("Missing Git fetch result"))
		}
		fields := strings.Split(line[2:], " ")
		if len(fields) != 3 || !validOID(fields[0]) || !validOID(fields[1]) || fields[2] != target.tracking {
			return fetched, issue("unsupported_format", errors.New("Unexpected Git fetch result"))
		}
		oid := fields[1]

		// The fetch legitimately changes ahead/behind counts, so the original
		// snapshot hash may no longer match. Recheck all local state instead.
		after := s.status(ctx, a)
		if after.Code != "ok" {
			return fetched, after
		}
		now := after.Snapshot
		if now.HeadOID != snap.HeadOID || now.Branch != snap.Branch || now.IndexRevision != snap.IndexRevision ||
			now.Upstream != snap.Upstream || !slices.Equal(now.Remotes, snap.Remotes) ||
			now.GitOperation != "" || now.HasConflicts || len(now.Entries) != 0 {
			return fetched, issue("stale_snapshot", errors.New("Local changes detected during fetch. Review the repository before pulling"))
		}
		current, problem := s.pullTarget(ctx, a, now)
		if problem.Code != "" {
			return fetched, problem
		}
		if current != target {
			return fetched, issue("stale_snapshot", errors.New("Upstream changed during fetch"))
		}
		if now.Ahead > 0 && now.Behind > 0 {
			return fetched, diverged
		}
		args := []string{"-c", "submodule.recurse=false", "merge", "--ff-only", "--no-autostash",
			"--no-edit", "--no-overwrite-ignore", "--no-squash", "--commit", "--", oid}
		native, problem := s.dispatchReviewed(ctx, a, now, args, nil, emit)
		native.ConsoleTruncated = native.ConsoleTruncated || fetched.ConsoleTruncated
		if problem.Snapshot != nil {
			problem.Operation = &Operation{Remote: target.remote, RemoteBranch: target.branch}
		}
		return native, problem
	})
}
