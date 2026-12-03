package action

import (
	"path/filepath"
	"strings"
)

// Changes says why c is known to change something, or "" when it is not
// known to. An action marked Read runs without asking, so Validate
// refuses one whose commands Changes names: a risk cannot be understated
// for a command on this list.
//
// It is a list of well-known commands, not a proof. A command it does not
// know is not thereby safe; the list catches the mistake of marking a
// familiar changing command as a read. It looks through sudo, doas, env,
// nice, nohup and timeout to the program they start.
func Changes(c Command) string {
	argv := unwrap(c.Argv)
	if len(argv) == 0 {
		return ""
	}
	prog := filepath.Base(argv[0])
	args := argv[1:]
	if why, ok := always[prog]; ok {
		return prog + " " + why
	}
	if f := byArgs[prog]; f != nil {
		if why := f(args); why != "" {
			return prog + " " + why
		}
	}
	return ""
}

// unwrap skips the programs that only start another one.
func unwrap(argv []string) []string {
	for len(argv) > 0 {
		switch filepath.Base(argv[0]) {
		case "sudo", "doas":
			argv = argv[1:]
			for len(argv) > 0 && strings.HasPrefix(argv[0], "-") {
				takes := argv[0] == "-u" || argv[0] == "-g" || argv[0] == "-C" || argv[0] == "-h" || argv[0] == "-p"
				end := argv[0] == "--"
				argv = argv[1:]
				if end {
					break
				}
				if takes && len(argv) > 0 {
					argv = argv[1:]
				}
			}
		case "env":
			argv = argv[1:]
			for len(argv) > 0 && (strings.Contains(argv[0], "=") || strings.HasPrefix(argv[0], "-")) {
				argv = argv[1:]
			}
		case "nohup":
			argv = argv[1:]
		case "nice":
			argv = argv[1:]
			if len(argv) > 1 && argv[0] == "-n" {
				argv = argv[2:]
			} else if len(argv) > 0 && strings.HasPrefix(argv[0], "-") {
				argv = argv[1:]
			}
		case "timeout":
			argv = argv[1:]
			for len(argv) > 0 && strings.HasPrefix(argv[0], "-") {
				argv = argv[1:]
			}
			if len(argv) > 0 { // the duration
				argv = argv[1:]
			}
		default:
			return argv
		}
	}
	return argv
}

// always are programs whose only use is to change something.
var always = map[string]string{
	"rm": "deletes files", "rmdir": "deletes folders", "shred": "destroys files", "unlink": "deletes a file",
	"mv": "moves files", "cp": "writes files", "install": "writes files", "ln": "makes links",
	"mkdir": "makes folders", "touch": "makes or changes files", "truncate": "cuts files short",
	"dd": "writes raw data", "mkswap": "formats swap", "wipefs": "erases signatures",
	"chmod": "changes permissions", "chown": "changes owners", "chgrp": "changes groups",
	"kill": "signals a process", "pkill": "signals processes", "killall": "signals processes", "renice": "changes priorities",
	"reboot": "restarts the machine", "shutdown": "stops the machine", "poweroff": "stops the machine", "halt": "stops the machine",
	"useradd": "adds an account", "userdel": "removes an account", "usermod": "changes an account",
	"groupadd": "adds a group", "groupdel": "removes a group", "groupmod": "changes a group",
	"passwd": "changes a password", "chpasswd": "changes passwords", "gpasswd": "changes a group",
	"mount": "mounts a filesystem", "umount": "unmounts a filesystem", "swapon": "turns swap on", "swapoff": "turns swap off",
}

// byArgs are programs that read or change depending on their arguments.
// Each returns why the arguments change something, or "".
var byArgs = map[string]func(args []string) string{
	"systemctl": verbs("changes a service", "start", "stop", "restart", "try-restart", "reload", "reload-or-restart", "enable", "disable", "reenable",
		"mask", "unmask", "kill", "isolate", "daemon-reload", "daemon-reexec", "set-default", "edit", "revert", "reset-failed",
		"reboot", "poweroff", "halt", "suspend", "hibernate", "set-property", "link", "preset"),
	"service": func(a []string) string {
		if len(a) >= 2 {
			return verbs("changes a service", "start", "stop", "restart", "reload", "force-reload")(a[1:])
		}
		return ""
	},
	"apt-get": unless(flags("-s", "--simulate", "--dry-run", "--just-print", "--no-act", "--recon"),
		verbs("changes installed software", "install", "remove", "purge", "upgrade", "dist-upgrade", "full-upgrade", "autoremove", "autopurge", "update", "clean", "autoclean", "build-dep")),
	"apt": unless(flags("-s", "--simulate", "--dry-run", "--just-print", "--no-act"),
		verbs("changes installed software", "install", "remove", "purge", "upgrade", "full-upgrade", "autoremove", "update", "clean", "reinstall")),
	"dnf": unless(flags("--assumeno"),
		verbs("changes installed software", "install", "remove", "erase", "upgrade", "update", "autoremove", "downgrade", "reinstall", "clean", "distro-sync", "swap", "group")),
	"yum": unless(flags("--assumeno"),
		verbs("changes installed software", "install", "remove", "erase", "upgrade", "update", "autoremove", "downgrade", "reinstall", "clean")),
	"zypper": unless(flags("-D", "--dry-run"),
		verbs("changes installed software", "install", "in", "remove", "rm", "update", "up", "patch", "dist-upgrade", "dup", "refresh", "ref", "clean", "addrepo", "ar", "removerepo", "rr")),
	"pacman": pacman,
	"git": func(a []string) string {
		// options before the subcommand that take a value
		for len(a) > 0 && strings.HasPrefix(a[0], "-") {
			if (a[0] == "-C" || a[0] == "-c" || a[0] == "--git-dir" || a[0] == "--work-tree" || a[0] == "--namespace") && len(a) > 1 {
				a = a[1:]
			}
			a = a[1:]
		}
		// a dry run only reports: --dry-run anywhere, and -n for the
		// subcommands where -n means that (for commit it means --no-verify)
		for i, x := range a {
			if x == "--" {
				break
			}
			if x == "--dry-run" {
				return ""
			}
			if i > 0 && (a[0] == "clean" || a[0] == "add" || a[0] == "rm" || a[0] == "mv") &&
				len(x) >= 2 && x[0] == '-' && x[1] != '-' && strings.Contains(x, "n") {
				return ""
			}
		}
		return gitVerbs(a)
	},
	"docker": containers, "podman": containers,
	"ufw": verbs("changes the firewall", "enable", "disable", "allow", "deny", "reject", "limit", "delete", "insert", "reset", "reload", "default", "logging", "route"),
	"nft": verbs("changes the firewall", "add", "create", "delete", "destroy", "flush", "insert", "replace", "rename", "reset"),
	"firewall-cmd": func(a []string) string {
		for _, x := range a {
			for _, p := range []string{"--add-", "--remove-", "--set-", "--change-", "--new-", "--delete-", "--reload", "--complete-reload", "--runtime-to-permanent", "--panic-o", "--lockdown-o"} {
				if strings.HasPrefix(x, p) {
					return "changes the firewall"
				}
			}
		}
		return ""
	},
	"rsync": unless(flags("-n", "--dry-run", "--list-only"), func([]string) string { return "copies files" }),
	"crontab": func(a []string) string {
		for _, x := range a {
			if x == "-l" {
				return ""
			}
		}
		return "replaces or removes the crontab"
	},
	"sed": func(a []string) string {
		for _, x := range a {
			if x == "--in-place" || strings.HasPrefix(x, "--in-place=") || (strings.HasPrefix(x, "-") && !strings.HasPrefix(x, "--") && strings.Contains(x, "i")) {
				return "edits files in place"
			}
			if !strings.HasPrefix(x, "-") {
				break // the script: later arguments are files
			}
		}
		return ""
	},
	"tee": func(a []string) string {
		for _, x := range a {
			if x != "--" && !strings.HasPrefix(x, "-") || x == "-" {
				return "writes files"
			}
		}
		return ""
	},
	"sysctl": func(a []string) string {
		for _, x := range a {
			if x == "-w" || x == "--write" || x == "-p" || x == "--load" || x == "--system" || (!strings.HasPrefix(x, "-") && strings.Contains(x, "=")) {
				return "changes kernel settings"
			}
		}
		return ""
	},
}

// verbs names the first plain argument (the subcommand) when it is one of
// those that change something.
func verbs(why string, names ...string) func([]string) string {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return func(args []string) string {
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				continue
			}
			if set[a] {
				return a + ": " + why
			}
			return ""
		}
		return ""
	}
}

// flags reports whether one of the flags is among the arguments.
func flags(names ...string) func([]string) bool {
	return func(args []string) bool {
		for _, a := range args {
			for _, n := range names {
				if a == n {
					return true
				}
				// a short flag among others: -an holds -n
				if len(n) == 2 && len(a) > 2 && a[0] == '-' && a[1] != '-' && strings.Contains(a[1:], n[1:]) {
					return true
				}
			}
		}
		return false
	}
}

// unless lets a dry-run flag make a changing command a read.
func unless(dry func([]string) bool, f func([]string) string) func([]string) string {
	return func(args []string) string {
		if dry(args) {
			return ""
		}
		return f(args)
	}
}

// pacman's operation is one capital letter; small letters after it say
// whether it only looks (-Ss searches, -Qi shows, -Sp prints).
func pacman(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") || strings.HasPrefix(a, "--") || len(a) < 2 {
			continue
		}
		op, rest := a[1], a[2:]
		switch op {
		case 'S':
			if strings.ContainsAny(rest, "silgp") {
				return ""
			}
			return "changes installed software"
		case 'R', 'U':
			if strings.Contains(rest, "p") {
				return ""
			}
			return "changes installed software"
		case 'D':
			if strings.Contains(rest, "k") {
				return ""
			}
			return "changes the package database"
		}
	}
	return ""
}

func containers(args []string) string {
	if why := verbs("changes containers", "run", "start", "stop", "restart", "rm", "rmi", "kill", "pause", "unpause", "pull", "push", "build",
		"create", "exec", "commit", "tag", "load", "import", "rename", "update", "prune", "cp", "login", "logout")(args); why != "" {
		return why
	}
	// docker system prune, docker image rm, docker volume create …
	plain := []string{}
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			plain = append(plain, a)
		}
	}
	if len(plain) >= 2 {
		switch plain[0] {
		case "system", "image", "container", "volume", "network", "builder", "compose", "pod", "machine":
			return verbs("changes containers", "prune", "rm", "remove", "create", "up", "down", "start", "stop", "restart", "kill", "pull", "push", "build", "connect", "disconnect", "run", "exec")(plain[1:])
		}
	}
	return ""
}

var gitVerbs = verbs("changes the repository", "commit", "push", "pull", "fetch", "merge", "rebase", "reset", "checkout", "switch", "restore",
	"add", "rm", "mv", "clean", "cherry-pick", "revert", "am", "apply", "init", "clone", "gc", "prune")
