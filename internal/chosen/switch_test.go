package chosen

import (
	"os"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Unset, the environment asks for the module that was added: susynth has
// no language of its own to fall back to.
func TestTheAddedModuleIsTheDefault(t *testing.T) {
	was, set := os.LookupEnv(Env)
	defer func() {
		if set {
			os.Setenv(Env, was)
		}
	}()
	os.Unsetenv(Env)
	if !Asked() {
		t.Error("unset, it does not ask for the added module")
	}
	t.Setenv("SUSYNTH_DATA", t.TempDir()) // no module added
	choose()
	if why == nil || module || Reader() == nil || Runner() == nil {
		t.Errorf("with no module added: why %v, module %v", why, module)
	}
	if _, err := Runner().Engine().Start(lang.Options{}); err == nil {
		t.Error("with no module added an engine started")
	}
}
