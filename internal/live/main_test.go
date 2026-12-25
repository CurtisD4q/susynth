package live

import (
	"testing"

	"github.com/CurtisD4q/susynth/internal/fxtest"
)

// The sets these tests play go through effects, which are the Sonic Pi
// module's and not susynth's own: the tests run with that module's
// helper, as a susynth with the module added does.
func TestMain(m *testing.M) { fxtest.Main(m) }

// main is the language the sets of the tests are in.
var main = mainLanguage()
