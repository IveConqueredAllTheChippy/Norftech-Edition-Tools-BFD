package material

import (
	"testing"

	"github.com/xypwn/filediver/stingray"
)

func TestCarriedDecalIDUseTable(t *testing.T) {
	// A base the table knows as unused, one it knows as used, and one it does not know.
	if used, known := carriedDecalIDUse(stingray.Hash{Value: 0x14fe61890edc2c32}); !known || used {
		t.Errorf("unused base: used=%v known=%v", used, known)
	}
	if used, known := carriedDecalIDUse(stingray.Hash{Value: 0xdafef1303e987a57}); !known || !used {
		t.Errorf("used base: used=%v known=%v", used, known)
	}
	if _, known := carriedDecalIDUse(stingray.Hash{Value: 1}); known {
		t.Error("an unknown base was reported known")
	}
	if len(decalIDUseTable) != 11 {
		t.Errorf("table has %d bases, want 11", len(decalIDUseTable))
	}
}
