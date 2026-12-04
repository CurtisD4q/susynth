//go:build !unix

package run

import "os/exec"

func setGroup(*exec.Cmd) {}

func kill(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func signalOf(*exec.ExitError) int { return 0 }

func brokenPipe(error) bool { return false }
