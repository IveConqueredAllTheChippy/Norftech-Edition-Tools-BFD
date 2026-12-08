package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
	stingraystrings "github.com/xypwn/filediver/stingray/strings"
)

type indexArmorGroup struct {
	Kind   string     `json:"kind"`
	Source string     `json:"source"`
	SetID  uint32     `json:"set_id"`
	Kits   []indexKit `json:"kits"`
}

type indexKit struct {
	Name     string                       `json:"name"`
	ID       uint32                       `json:"id"`
	Type     datalib.CustomizationKitType `json:"type"`
	Archive  string                       `json:"archive"`
	Helmet   uint32                       `json:"helmet,omitempty"`
	Pieces   []indexPiece                 `json:"pieces"`
	Textures []string                     `json:"textures"`
}

type indexPiece struct {
	Unit   string                            `json:"unit"`
	Body   datalib.CustomizationKitBodyType  `json:"body"`
	Slot   datalib.CustomizationKitSlot      `json:"slot"`
	Type   datalib.CustomizationKitPieceType `json:"piece_type"`
	Weight datalib.CustomizationKitWeight    `json:"weight"`
}

type indexTables struct {
	dir string
	doc *indexDocument
}

func (t indexTables) plain(name string) ([]byte, error) {
	file, err := os.Open(filepath.Join(t.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("could not open table")
	}
	defer file.Close()

	var prefix [64]byte
	n, err := io.ReadFull(file, prefix[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errors.New("could not read table header")
	}
	header := prefix[:n]
	if !bytes.HasPrefix(header, []byte("LTLD")) && !bytes.Contains(header, []byte("LDLD")) {
		return nil, nil
	}
	data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header), file))
	if err != nil {
		return nil, errors.New("could not read table")
	}
	return data, nil
}

func (t indexTables) note(table string, err error) {
	t.doc.Notes = append(t.doc.Notes, fmt.Sprintf("%s: %v", table, err))
	if !slices.Contains(t.doc.FailedTables, table) {
		t.doc.FailedTables = append(t.doc.FailedTables, table)
	}
}

func (doc *indexDocument) addGroups(data *stingray.DataDir) {
	tables := indexTables{dir: filepath.Join(data.Path, "game"), doc: doc}
	library, err := tables.plain(indexTypeLibrary)
	if err != nil {
		tables.note(indexTypeLibrary, err)
		return
	}
	tables.addArmor(data, library)
	tables.addMounts(data, library)
}

func (t indexTables) addArmor(data *stingray.DataDir, library []byte) {
	armor, err := t.plain(indexArmorTable)
	if err != nil {
		t.note(indexArmorTable, err)
		return
	}
	source := "embedded"
	pieceSize := datalib.PieceInfoSize
	if armor != nil {
		source = "build"
		var ok bool
		pieceSize, ok = datalib.TypeSizeFromTypelib(library, datalib.Sum("HelldiverCustomizationPieceInfo"))
		if library == nil || !ok {
			t.note(indexTypeLibrary, errors.New("armor piece type is unavailable"))
			return
		}
	}
	english := indexArmorNames(data)
	kits, err := datalib.LoadOrderedArmorKits(armor, english, nil, pieceSize)
	if err != nil {
		t.note(indexArmorTable, err)
		return
	}
	kits = slices.DeleteFunc(kits, func(kit datalib.OrderedArmorKit) bool {
		if source == "embedded" && !indexKitAvailable(data, kit) {
			t.doc.Dropped.ArmourKits++
			return true
		}
		return false
	})
	helmetsByDLC := make(map[uint32][]datalib.OrderedArmorKit)
	for _, kit := range kits {
		if kit.Type == datalib.KitHelmet {
			helmetsByDLC[kit.DlcId] = append(helmetsByDLC[kit.DlcId], kit)
		}
	}
	slices.SortStableFunc(kits, func(a, b datalib.OrderedArmorKit) int {
		if order := cmp.Compare(a.SetId, b.SetId); order != 0 {
			return order
		}
		return a.Id.Cmp(b.Id)
	})

	var groups []indexArmorGroup
	for _, kit := range kits {
		last := len(groups) - 1
		if last < 0 || kit.SetId == 0 || groups[last].SetID != kit.SetId {
			groups = append(groups, indexArmorGroup{Kind: "armour_set", Source: source, SetID: kit.SetId})
			last++
		}
		group := &groups[last]
		row := indexKit{Name: kit.Name, ID: kit.Id.Value, Type: kit.Type, Archive: indexHash(kit.Archive), Pieces: []indexPiece{}, Textures: []string{}}
		if kit.Type == datalib.KitArmor {
			row.Helmet = matchingHelmet(kit.Name, helmetsByDLC[kit.DlcId])
		}
		for _, piece := range kit.Pieces {
			row.Pieces = append(row.Pieces, indexPiece{
				Unit: indexHash(piece.Unit), Body: piece.BodyType, Slot: piece.Slot, Type: piece.Type, Weight: piece.Weight,
			})
			textures := []stingray.Hash{piece.MaterialLut, piece.PatternLut, piece.CapeLut, piece.CapeGradient,
				piece.CapeNac, piece.DecalScalarFields, piece.DecalSheet}
			for _, camo := range piece.CamoflagePieces {
				textures = append(textures, camo.MaterialLut)
			}
			for _, texture := range textures {
				if texture.Value != 0 {
					row.Textures = append(row.Textures, indexHash(texture))
				}
			}
		}
		slices.Sort(row.Textures)
		row.Textures = slices.Compact(row.Textures)
		group.Kits = append(group.Kits, row)
	}

	for _, group := range groups {
		t.doc.Groups = append(t.doc.Groups, group)
	}
}

func matchingHelmet(name string, helmets []datalib.OrderedArmorKit) uint32 {
	if len(helmets) == 0 {
		return 0
	}
	for _, helmet := range helmets {
		if helmet.Name == name {
			return helmet.Id.Value
		}
	}
	return helmets[0].Id.Value
}

func indexKitAvailable(data *stingray.DataDir, kit datalib.OrderedArmorKit) bool {
	if _, ok := data.Archives[kit.Archive]; !ok {
		return false
	}
	for _, piece := range kit.Pieces {
		if piece.Unit.Value != 0 && !hasIndexUnit(data, piece.Unit) {
			return false
		}
	}
	return true
}

func indexArmorNames(data *stingray.DataDir) map[uint32]string {
	stringType := stingray.Sum("strings")
	english := stingray.Sum("us").Thin()
	var files []stingray.FileID
	for id := range data.Files {
		if id.Type == stringType {
			files = append(files, id)
		}
	}
	slices.SortFunc(files, stingray.FileID.Cmp)
	names := make(map[uint32]string)
	for _, id := range files {
		head, err := data.ReadAtMost(id, stingray.DataMain, 16)
		if err != nil {
			continue
		}
		header, err := stingraystrings.LoadHeader(bytes.NewReader(head))
		if err != nil || header.Language != english {
			continue
		}
		content, err := data.Read(id, stingray.DataMain)
		if err != nil {
			continue
		}
		table, err := stingraystrings.Load(bytes.NewReader(content))
		if err != nil {
			continue
		}
		for id, name := range table.Strings {
			if _, ok := names[id]; !ok {
				names[id] = name
			}
		}
	}
	return names
}

func hasIndexUnit(data *stingray.DataDir, name stingray.Hash) bool {
	_, ok := data.Files[stingray.NewFileID(name, stingray.Sum("unit"))]
	return ok
}
