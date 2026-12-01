package plugin

import (
	"time"

	"github.com/CurtisD4q/pmin-tools/action"
	"github.com/CurtisD4q/pmin-tools/helper"
	"github.com/susynth/susynth/internal/plughost"
)

// HostConfig says how to run the plug-in host and what to tell susynth.
type HostConfig struct {
	// Path is the susynth-plughost program; Env its environment (nil:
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

// StartHost runs the plug-in host through pmin-tools' helper, which checks
// its protocol and version, and restarts it when it crashes. Nothing calls
// it yet.
func StartHost(c HostConfig) (*helper.Helper, error) {
	return helper.Start(helper.Config{
		Name:         "plug-in host",
		Path:         c.Path,
		Env:          c.Env,
		Protocol:     plughost.Protocol,
		Version:      plughost.Version,
		StartTimeout: 10 * time.Second,
		OnLine:       c.OnLine,
		OnRestart:    c.OnRestart,
		OnFail:       c.OnFail,
		Record:       c.Record,
	})
}
