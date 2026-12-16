// SPDX-License-Identifier: BSD-3-Clause
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/widgets/previews/common), whose files derive from
// Filediver (BSD-3-Clause, Filediver contributors) with changes by IveConqueredAllTheChippy.
// BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

package common

import (
	"github.com/xypwn/filediver/catalogue/probe"
	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
)

type GetResourceFunc = probe.GetResourceFunc
type GetResourceGeneratorFunc func(allowOverrides bool) func(id stingray.FileID, typ stingray.DataType) (data []byte, exists bool, err error)

type ExtractorArmorParameters struct {
	ArmorSets        map[stingray.Hash]datalib.ArmorSet
	SelectedArchives func() []stingray.Hash
}
