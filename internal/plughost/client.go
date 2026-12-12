package plughost

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/CurtisD4q/min-tools/action"
	"github.com/CurtisD4q/min-tools/helper"
	"github.com/susynth/susynth-sonicpi/internal/plugin/clap"
	"github.com/susynth/susynth-sonicpi/internal/plugin/vst3"
)

// HostConfig says how to run the plug-in host and what to tell susynth-sonicpi.
type HostConfig struct {
	// Path is the susynth-sonicpi-plughost program; Env its environment (nil:
	// a small clean one).
	Path string
	Env  []string
	// OnLine gets each line the host writes; OnRestart is called after it
	// has crashed and started again (the place to replay the journal);
	// OnFail when it has crashed too often and is given up on.
	OnLine    func(line string)
	OnRestart func(attempt int, why string)
	OnFail    func(why string)
	// Record, optional, keeps an entry for each crash.
	Record action.Recorder
}

// StartHost runs the plug-in host program through min-tools' helper, which
// checks its protocol and version, and restarts it when it crashes.
func StartHost(c HostConfig) (*helper.Helper, error) {
	return helper.Start(helper.Config{
		Name:         "plug-in host",
		Path:         c.Path,
		Env:          c.Env,
		Protocol:     Protocol,
		Version:      Version,
		StartTimeout: 10 * time.Second,
		OnLine:       c.OnLine,
		OnRestart:    c.OnRestart,
		OnFail:       c.OnFail,
		Record:       c.Record,
	})
}

// Find is the susynth-sonicpi-plughost program: beside the running program (as
// install puts it, and as a release archive has it), else on the PATH.
func Find() (string, error) {
	name := "susynth-sonicpi-plughost"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), name); fileExists(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", errors.New("susynth-sonicpi-plughost is not installed beside susynth-sonicpi (make build, or install a release)")
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// Supported says whether any plug-in format can be hosted on this system.
func Supported() bool { return clap.Supported || vst3.Supported }

// Open makes the Session a set's plug-ins play through, or says why there
// can be none here (the helper program is missing, or no plug-in format
// works on this system yet).
func Open(cfg SessionConfig) (*Session, error) {
	if !Supported() {
		return nil, errors.New("plug-ins are not supported on this system yet")
	}
	if cfg.Path == "" {
		p, err := Find()
		if err != nil {
			return nil, err
		}
		cfg.Path = p
	}
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	return NewSession(cfg), nil
}
