//go:build !windows

package quicktunnel

import "os/exec"

func startProcess(cmd *exec.Cmd) (func(), error) {
	return func() {}, cmd.Start()
}
