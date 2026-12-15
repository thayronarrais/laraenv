package ssh

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"lara4ever/internal/i18n"
)

// Hold both servers at file creation until the test has observed both uploads.
type pausedFileWriter struct {
	sftp.FileWriter
	ready  chan<- struct{}
	resume <-chan struct{}
}

func (w pausedFileWriter) Filewrite(req *sftp.Request) (io.WriterAt, error) {
	w.ready <- struct{}{}
	<-w.resume
	return w.FileWriter.Filewrite(req)
}

func memorySFTPClient(t *testing.T, ready chan<- struct{}, resume <-chan struct{}) *sftp.Client {
	t.Helper()
	handlers := sftp.InMemHandler()
	handlers.FilePut = pausedFileWriter{handlers.FilePut, ready, resume}
	local, remote := net.Pipe()
	server := sftp.NewRequestServer(remote, handlers)
	go server.Serve()
	t.Cleanup(func() {
		local.Close()
		server.Close()
	})
	client, err := sftp.NewClientPipe(local, local)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestSFTPConcurrentUploads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel string
	}{
		{"both finish", ""},
		{"cancel only the first", "first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready := make(chan struct{}, 2)
			resume := make(chan struct{})
			release := sync.OnceFunc(func() { close(resume) })
			defer release()
			done := make(chan SFTPProgress, 2)
			registry := NewSFTPRegistry(func(event string, p SFTPProgress) {
				if event != "sftp:progress:"+p.OpID {
					t.Errorf("unexpected channel %q for %s", event, p.OpID)
				}
				if p.Done {
					done <- p
				}
			})

			// The same destination path must refer to independent files.
			const dest = "/archive.zip"
			dir := t.TempDir()
			clients := make(map[string]*sftp.Client)
			for _, id := range []string{"first", "second"} {
				client := memorySFTPClient(t, ready, resume)
				clients[id] = client
				src := filepath.Join(dir, id)
				if err := os.WriteFile(src, bytes.Repeat([]byte(id), xferBuf), 0600); err != nil {
					t.Fatal(err)
				}
				go registry.Upload(client, id, src, dest)
			}

			timeout := time.After(5 * time.Second)
			for range clients {
				select {
				case <-ready:
				case <-timeout:
					t.Fatal("uploads did not reach both servers concurrently")
				}
			}
			if tc.cancel != "" {
				registry.Cancel(tc.cancel)
			}
			release()

			for len(clients) > 0 {
				var p SFTPProgress
				select {
				case p = <-done:
				case <-timeout:
					t.Fatal("missing terminal upload event")
				}
				client, ok := clients[p.OpID]
				if !ok {
					t.Fatalf("unexpected or duplicate final event: %+v", p)
				}
				delete(clients, p.OpID)
				if p.OpID == tc.cancel {
					if !p.Cancelled || p.Error != i18n.T("errors.ssh.transferCancelled", nil) {
						t.Errorf("expected cancellation: %+v", p)
					}
					continue
				}
				want := bytes.Repeat([]byte(p.OpID), xferBuf)
				if p.Cancelled || p.Error != "" || p.Current != dest || p.Bytes != int64(len(want)) || p.Total != p.Bytes {
					t.Errorf("incorrect final progress: %+v", p)
				}
				f, err := client.Open(dest)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(f)
				f.Close()
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s: wrong contents (%d bytes, err %v)", p.OpID, len(got), err)
				}
			}
		})
	}
}
