package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// plugHelpers are the plug-in helper programs this susynth started.
func plugHelpers() []int {
	me := os.Getpid()
	dirs, _ := os.ReadDir("/proc")
	var out []int
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + d.Name() + "/stat")
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...: comm may hold spaces, so split after
		// its closing bracket
		s := string(b)
		open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if open < 0 || end < open {
			continue
		}
		comm, rest := s[open+1:end], strings.Fields(s[end+1:])
		if len(rest) < 2 || !strings.HasPrefix("susynth-plughost", comm) || len(comm) < 12 {
			continue
		}
		if ppid, _ := strconv.Atoi(rest[1]); ppid == me {
			out = append(out, pid)
		}
	}
	return out
}

// killHelper ends a helper at once, as a crash would.
func killHelper(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

// openFiles is how many files this program has open.
func openFiles() int {
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(fds)
}
