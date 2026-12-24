package live

import (
	"fmt"
	"os"

	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// EngineEnv is the environment variable that says where the engine that
// plays comes from. Unset, or "built-in": the one compiled in. "module":
// the engine file of the added module of the language (susynth modules
// add), checked against its sha256 as it is loaded; if there is none, or
// it is not the file its module says, nothing plays, and the reason is
// said.
const EngineEnv = "SUSYNTH_ENGINE"

// engineAsked is the engine EngineEnv asks for; nil: the one compiled in.
func engineAsked() (lang.Engine, error) {
	switch from := os.Getenv(EngineEnv); from {
	case "", "built-in":
		return nil, nil
	case "module":
		return ModuleEngine(modules.Dir())
	default:
		return nil, fmt.Errorf("%s is %q: built-in or module", EngineEnv, from)
	}
}

// ModuleEngine is the engine of the sequencer's language from the module
// of its name among those added to dir. The module is looked at now, so
// that one with no engine is said at once; each engine file is read, and
// held to its sha256, when an engine of its version is first started.
//
// The language's reader, and the road from a set to the code its engines
// are given, stay the ones compiled in: only the file that makes the
// sound comes from the module.
func ModuleEngine(dir string) (lang.Engine, error) {
	d := builtIn.Describe()
	m, err := modengine.Find(dir, d.Name)
	if err != nil {
		return nil, err
	}
	return engineOf(func(version string) ([]byte, error) {
		return modengine.Load(m, modengine.Role(version, d.Version))
	}), nil
}
