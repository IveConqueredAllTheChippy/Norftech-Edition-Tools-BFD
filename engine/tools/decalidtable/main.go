// Command decalidtable makes the table of which base materials' shaders use their
// decal_id variable. The reflection data that says so exists only in older builds'
// shaders (8.0.0's carry none), so the table is read once from such a build and
// carried forward. Two steps, so a build can be restored in pieces:
//
//	decalidtable bases --game <build folder>                 # base materials that have a decal_id setting
//	decalidtable archives --game <build> --bases <file>      # archive names whose GPU part is needed
//	decalidtable used --game <build> --bases <file> --out <file> --source <text>
//
// It reads game data only, writes only ids and one flag each, and needs no key.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit/material"
	d3dops "github.com/xypwn/filediver/stingray/unit/material/d3d/opcodes"
)

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		fatal(fmt.Errorf("usage: decalidtable bases|archives|used --game <build folder> ..."))
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	game := flags.String("game", "", "game folder (holds data/)")
	basesFile := flags.String("bases", "", "bases file (a JSON list of hashes)")
	out := flags.String("out", "", "output file")
	source := flags.String("source", "", "text for the table's source field")
	flags.Parse(os.Args[2:])
	data, err := stingray.OpenDataDir(context.Background(), *game+"/data", nil)
	if err != nil {
		fatal(err)
	}
	materialType := stingray.Sum("material")
	decalID := stingray.Sum("decal_id").Thin()
	switch os.Args[1] {
	case "bases":
		seen := map[uint64]bool{}
		counts := map[uint64]int{}
		for id := range data.Files {
			if id.Type != materialType {
				continue
			}
			func() {
				defer func() { _ = recover() }()
				raw, err := data.Read(id, stingray.DataMain)
				if err != nil {
					return
				}
				m, err := material.LoadMain(bytes.NewReader(raw))
				if err != nil {
					return
				}
				if _, ok := m.Settings[decalID]; ok && m.BaseMaterial.Value != 0 {
					seen[m.BaseMaterial.Value] = true
					counts[m.BaseMaterial.Value]++
				}
			}()
		}
		var list []string
		for v := range seen {
			list = append(list, fmt.Sprintf("%016x", v))
		}
		slices.Sort(list)
		for _, b := range list {
			fmt.Fprintf(os.Stderr, "base %s: %d materials\n", b, counts[parse(b).Value])
		}
		emit(*out, list)
	case "archives":
		var bases []string
		load(*basesFile, &bases)
		names := map[string]bool{}
		for _, b := range bases {
			id := stingray.NewFileID(parse(b), materialType)
			for _, f := range data.Files[id] {
				names[fmt.Sprintf("data/%016x.gpu_resources", f.ArchiveID.Value)] = true
			}
		}
		var list []string
		for n := range names {
			list = append(list, n)
		}
		slices.Sort(list)
		for _, n := range list {
			fmt.Println(n)
		}
	case "used":
		var bases []string
		load(*basesFile, &bases)
		table := map[string]any{}
		for _, b := range bases {
			id := stingray.NewFileID(parse(b), materialType)
			table["0x"+b] = baseUse(data, id, decalID)
		}
		emit(*out, map[string]any{"source": *source, "decal_id_used": table})
	}
}

// baseUse is true or false when the shader's reflection data says whether decal_id is used, and null when it cannot be read.
func baseUse(data *stingray.DataDir, id stingray.FileID, name stingray.ThinHash) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = nil
		}
	}()
	raw, err := data.Read(id, stingray.DataGPU)
	if err != nil {
		return nil
	}
	gpu, err := material.LoadGPU(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	found, used := false, false
	for _, block := range gpu.ShaderPrograms.ProgramBlocks {
		for _, program := range block.Programs {
			for _, shader := range []*material.Shader{program.VertexShader, program.PixelShader, program.DomainShader, program.HullShader, program.InstancedVertexShader} {
				if shader == nil {
					continue
				}
				for _, cbuf := range shader.ResourceDefinitions.ConstantBuffers {
					for _, v := range cbuf.Variables {
						if stingray.Sum(v.Name).Thin() == name {
							found = true
							used = used || v.Flags&d3dops.ShaderVariableFlags_Used != 0
						}
					}
				}
			}
		}
	}
	if !found {
		return nil
	}
	return used
}

func parse(h string) stingray.Hash {
	var v uint64
	fmt.Sscanf(h, "%x", &v)
	return stingray.Hash{Value: v}
}

func load(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		fatal(err)
	}
}

func emit(path string, v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	b = append(b, '\n')
	if path == "" {
		os.Stdout.Write(b)
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fatal(err)
	}
}
