package term

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/CurtisD4q/min-base/util"
)

// The input log, for finding out what a terminal really sends.
//
// With MIN_INPUT_LOG set to a file's path, every byte read from the
// terminal, every event made of them, and a few notes from the screens
// are written to that file, each with the time since the program started.
// It is how "this key or this click does nothing here" is answered.
//
// It records everything typed, passwords too. It is off unless the
// variable is set, the file is private to the person, and it is for a
// short run to reproduce a problem and then delete.

var inputLog struct {
	once  sync.Once
	mu    sync.Mutex
	f     *os.File
	start time.Time
}

func inputLogFile() *os.File {
	inputLog.once.Do(func() {
		path := util.Getenv("MIN_INPUT_LOG")
		if path == "" {
			return
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return
		}
		inputLog.f, inputLog.start = f, time.Now()
		fmt.Fprintf(f, "# input log: %s, TERM=%s, %s. Everything typed is in this file; delete it afterwards.\n",
			time.Now().Format(time.RFC3339), os.Getenv("TERM"), DetectProgram())
	})
	return inputLog.f
}

// InputLogging reports whether MIN_INPUT_LOG is on.
func InputLogging() bool { return inputLogFile() != nil }

// LogNote writes a line to the input log, when it is on: what a screen
// did with an event.
func LogNote(format string, args ...any) {
	f := inputLogFile()
	if f == nil {
		return
	}
	inputLog.mu.Lock()
	defer inputLog.mu.Unlock()
	fmt.Fprintf(f, "%8.3f  %s\n", time.Since(inputLog.start).Seconds(), fmt.Sprintf(format, args...))
}

func logBytes(b []byte) {
	if len(b) == 0 || inputLogFile() == nil {
		return
	}
	LogNote("read  %s", strconv.QuoteToASCII(string(b)))
}

func logKey(k *Key) {
	if inputLogFile() == nil || k == nil || k == Swallowed {
		return
	}
	if m := k.Mouse; m != nil {
		LogNote("event mouse button=%d row=%d col=%d click=%v wheel=%v/%v", m.Btn, m.Row, m.Col, m.Click, m.WheelUp, m.WheelDown)
		return
	}
	LogNote("event key %s special=%v shift=%v alt=%v ctrl=%v paste=%d", strconv.QuoteToASCII(k.Name), k.Special, k.Shift, k.Alt, k.Ctrl, len(k.Pasted()))
}
