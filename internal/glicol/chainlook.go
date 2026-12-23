package glicol

import "github.com/susynth/susynth-glicol/internal/songmodel"

// ChainLook is what a set says of one chain: what plays it, its gain, its
// effects in order, what it sends, what it ducks under, and how its notes
// are played (internal/songmodel gathers it, and writes the changes).
type ChainLook = songmodel.PartLook
