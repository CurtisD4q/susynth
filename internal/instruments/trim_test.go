package instruments

import "testing"

func TestTrim(t *testing.T) {
	if TrimOf("rhodes") != -14 || TrimOf("piano") != 0 || TrimOf("bass") != 4 || TrimOf("drums") != 6 || TrimOf("bowed-bass") != 0 {
		t.Errorf("rhodes %v, piano %v; want -14 and 0", TrimOf("rhodes"), TrimOf("piano"))
	}
}
