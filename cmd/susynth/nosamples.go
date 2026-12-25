package main

import (
	"fmt"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// noOwnSamples is what `susynth samples` says where a set's own samples
// would be listed and there are none: they come with a module, which one,
// and how to add it.
func noOwnSamples() string {
	for _, k := range modules.KnownModules() {
		if len(k.Samples) == 0 {
			continue
		}
		return fmt.Sprintf("Glicol's own samples (sp \\NAME) are not here: the %d of them come with the %s module, which is not added.\n"+
			"  to add it: git clone %s, then susynth modules add FOLDER", len(k.Samples), k.Name, k.Source)
	}
	return "Glicol's own samples (sp \\NAME) are not here: they come with a module, and none that brings them is added (susynth modules)"
}
