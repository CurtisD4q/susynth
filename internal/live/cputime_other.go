//go:build !linux && !darwin

package live

import "time"

func cpuTime() time.Duration { return -1 }
