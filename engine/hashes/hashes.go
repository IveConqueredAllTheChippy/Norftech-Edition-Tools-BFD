package hashes

import (
	_ "embed"
)

//go:embed hashes.txt
var upstreamHashes string

//go:embed material_textures.txt
var MaterialTextures string

//go:embed thinhashes.txt
var upstreamThinHashes string

//go:embed dl_type_names.txt
var DLTypeNames string

// The owner's names, found by name guessing. They are GPL-3.0-or-later; the upstream
// lists above are BSD-3-Clause (see the header of each file).
//
//go:embed norftech_names.txt
var NorftechNames string

//go:embed norftech_thinhashes.txt
var NorftechThinHashes string

// Hashes is the upstream name list followed by the owner's names. Every reader of
// the list sees both; the files stay separate on disk for their licences.
var Hashes = upstreamHashes + "\n" + NorftechNames

// ThinHashes is the upstream thin name list followed by the owner's thin names.
var ThinHashes = upstreamThinHashes + "\n" + NorftechThinHashes
