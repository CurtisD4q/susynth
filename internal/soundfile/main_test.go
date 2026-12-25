package soundfile

import (
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

func TestMain(m *testing.M) {
	glicoltest.Use()
	m.Run()
}
