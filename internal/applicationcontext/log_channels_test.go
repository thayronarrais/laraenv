package applicationcontext

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogsReadCustomChannelsAndMergeByEntryTime(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "storage/logs/payments.log", "[2026-11-15 12:02:00] payments.ERROR: Declined {\"order_id\":42,\"api_key\":\"private\"}\n[stacktrace]\n#0 payment.php:9\n")
	fixtureFile(t, root, "storage/logs/queue-2026-11-15.log", "[2026-11-15 12:01:00] queue.INFO: Processed\n")
	fixtureFile(t, root, "storage/logs/php-deprecation-warnings.log", "[2026-11-15 12:00:00] local.WARNING: Deprecated\n")
	fixtureFile(t, root, "storage/logs/laravel.log", "[2026-11-15 11:00:00] local.INFO: Started\n")
	for _, name := range []string{"payments.log.1", "queue.log.gz", ".gitignore", "nested/hidden.log", "directory.log/hidden.log"} {
		fixtureFile(t, root, "storage/logs/"+name, "SHOULD_NOT_BE_READ")
	}
	got, err := ReadLogs(context.Background(), root, 20)
	if err != nil || len(got.Sources) != 4 || len(got.Entries) != 4 || len(got.Errors) != 1 {
		t.Fatalf("custom channels not discovered: %+v %v", got, err)
	}
	if got.Entries[0].Message != "Started" || got.Entries[2].Source != "queue-2026-11-15.log" || got.Entries[3].Source != "payments.log" {
		t.Fatalf("entries not merged chronologically: %+v", got.Entries)
	}
	if child(t, got.Errors[0].Context, "api_key").Text != "[redacted]" || !strings.Contains(got.Errors[0].Stack, "payment.php") {
		t.Fatalf("custom channel lost context/stack: %+v", got.Errors[0])
	}
	if strings.Contains(strings.Join(got.Lines, "\n"), "SHOULD_NOT_BE_READ") {
		t.Fatal("read backup or nested file")
	}
}

func TestLogsSelectRecentlyModifiedFilesWithStableTies(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		// Names sort in the opposite order from modification times.
		name := fmt.Sprintf("storage/logs/channel-%02d.log", 9-i)
		fixtureFile(t, root, name, fmt.Sprintf("[2026-11-15 12:%02d:00] local.INFO: record-%d\n", i, i))
		stamp := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadLogs(context.Background(), root, 20)
	if err != nil || !got.Truncated || len(got.Sources) != 8 || got.Sources[0] != "channel-00.log" || got.Sources[7] != "channel-07.log" {
		t.Fatalf("newest files not selected: %+v %v", got, err)
	}
	for _, name := range got.Sources {
		if err := os.Chtimes(filepath.Join(root, "storage", "logs", name), base.Add(time.Hour), base.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, err = ReadLogs(context.Background(), root, 20)
	if err != nil || got.Sources[0] != "channel-07.log" || got.Sources[7] != "channel-00.log" {
		t.Fatalf("unstable tie ordering: %+v %v", got, err)
	}
}

func TestLogsDiscoverNewCustomDailyFileOnNextRead(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "storage/logs/audit-2026-11-14.log", "yesterday token=private\n")
	got, err := ReadLogs(context.Background(), root, 20)
	if err != nil || got.Status != "available" || len(got.Lines) != 1 || got.Lines[0] != "yesterday token=[redacted]" {
		t.Fatalf("raw custom channel: %+v %v", got, err)
	}
	fixtureFile(t, root, "storage/logs/audit-2026-11-15.log", "today\n")
	got, err = ReadLogs(context.Background(), root, 1)
	if err != nil || len(got.Sources) != 2 || len(got.Lines) != 1 || got.Lines[0] != "today" {
		t.Fatalf("new daily file not discovered: %+v %v", got, err)
	}
}

func TestLogsRejectCustomChannelOutsideProject(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	fixtureFile(t, root, "storage/logs/laravel.log", "safe\n")
	fixtureFile(t, outside, "private.log", "PRIVATE_OUTSIDE")
	if err := os.Symlink(filepath.Join(outside, "private.log"), filepath.Join(root, "storage", "logs", "payments.log")); err != nil {
		t.Skipf("symlink not permitted: %v", err)
	}
	if _, err := ReadLogs(context.Background(), root, 20); err == nil {
		t.Fatal("external custom channel accepted")
	}
}
