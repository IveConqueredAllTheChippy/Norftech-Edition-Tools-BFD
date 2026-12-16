// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2).

// Command sdk-tiles draws the Model Grid's tiles with the renderer ported from the Norftech
// edition of Filediver (8b piece 2). Slice A: the command-line route.
//
//	sdk-tiles render --data <build data folder> --cache <dir> [--only <hash,…>] [--size 140]
//
// It writes <cache>/tiles/<hash>.png for every unit that draws, and <cache>/report.json with the
// counts by result word. It reads the build read only and never writes beside it.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xypwn/filediver/catalogue/probe"
	"github.com/xypwn/filediver/cmd/sdk-tiles/previews"
	"github.com/xypwn/filediver/cmd/sdk-tiles/proto"
	"github.com/xypwn/filediver/stingray"
)

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "render" && os.Args[1] != "serve") {
		fmt.Fprintln(os.Stderr, "usage: sdk-tiles render --data <build data folder> --cache <dir> [--only <hash,…>] [--size 140]")
		fmt.Fprintln(os.Stderr, "       sdk-tiles serve --stdio --data <build data folder> --cache <dir>")
		fmt.Fprintln(os.Stderr, "environment: SDK_TILES_DEBUG_MATERIALS=1 prints each unit's materials to stderr (render only)")
		os.Exit(2)
	}
	run := render
	if os.Args[1] == "serve" {
		run = serve
	}
	if err := run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type tileResult struct {
	Hash   string `json:"hash"`
	Result string `json:"result"` // "drawn", an error word, or "slow" for a slow unit that was not drawn
	Source string `json:"source"` // drawn, cache, carried or slow-skipped
	Ms     int64  `json:"ms"`
	PeakMB int    `json:"peak_mb"`
	Slow   bool   `json:"slow,omitempty"`
}

func render(args []string) error {
	flags := flag.NewFlagSet("render", flag.ExitOnError)
	data := flags.String("data", "", "the build's data folder")
	cacheDir := flags.String("cache", "", "cache folder (tiles/, index.json and report.json go here)")
	previous := flags.String("previous", "", "the previous build's cache folder (read only): unchanged tiles are copied from it")
	only := flags.String("only", "", "comma-separated unit hashes (default: every unit)")
	all := flags.Bool("all", false, "every unit in the build (the default when neither --only nor --list is given)")
	list := flags.String("list", "", "a file with one unit hash per line")
	sample := flags.Int("sample", 0, "draw only this many units, picked with --seed from the list")
	seed := flags.Int64("seed", 1, "seed for --sample")
	size := flags.Int("size", 140, "tile size in pixels")
	redraw := flags.Bool("redraw", false, "empty the cache first")
	slow := flags.Bool("draw-slow", false, "draw slow units too (as a click does)")
	visible := flags.Bool("visible-window", false, "do not hide the window (for debugging)")
	flags.Parse(args)
	if *data == "" || *cacheDir == "" {
		return errors.New("--data and --cache are required")
	}
	if *size < proto.MinSize || *size > proto.MaxSize {
		return fmt.Errorf("--size must be from %d to %d", proto.MinSize, proto.MaxSize)
	}
	if *all && (*only != "" || *list != "") {
		return errors.New("--all cannot be used with --only or --list")
	}
	protocol := os.Stdout
	os.Stdout = os.Stderr
	sess, err := openSession(*data, *cacheDir, sessionOptions{visible: *visible, redraw: *redraw, previous: *previous})
	if err != nil {
		return err
	}
	defer sess.c.Close()
	defer sess.Close()
	fmt.Fprintf(os.Stderr, "gl: %s (%s), window %s\n", sess.c.Renderer, sess.c.Version, map[bool]string{true: "hidden", false: "visible"}[!*visible])

	var units []stingray.Hash
	switch {
	case *only != "":
		for _, s := range strings.Split(*only, ",") {
			h, err := stingray.ParseHash(strings.TrimPrefix(strings.TrimSpace(s), "0x"))
			if err != nil {
				return err
			}
			units = append(units, h)
		}
	case *list != "":
		b, err := os.ReadFile(*list)
		if err != nil {
			return err
		}
		for _, s := range strings.Fields(string(b)) {
			h, err := stingray.ParseHash(strings.TrimPrefix(s, "0x"))
			if err != nil {
				return err
			}
			units = append(units, h)
		}
	default:
		for id := range sess.dd.Files {
			if id.Type == stingray.Sum("unit") {
				units = append(units, id.Name)
			}
		}
		slices.SortFunc(units, stingray.Hash.Cmp)
	}
	if *sample > 0 && *sample < len(units) {
		rng := rand.New(rand.NewSource(*seed))
		picked := make([]stingray.Hash, 0, *sample)
		for _, i := range rng.Perm(len(units))[:*sample] {
			picked = append(picked, units[i])
		}
		units = picked
	}

	previews.SetViewportLook("Classic") // a flat grey background: blank tiles are detected against it
	counts := map[string]int{}
	var results []tileResult
	for _, id := range units {
		start := time.Now()
		hash := fmt.Sprintf("%016x", id.Value)
		t := sess.Render(hash, *size, *slow)
		res := tileResult{Hash: hash, Ms: time.Since(start).Milliseconds(), PeakMB: t.PeakMB, Slow: t.Slow, Source: sess.source}
		switch {
		case t.Error != "":
			res.Result = t.Error
		case t.PNG == "":
			res.Result = "slow"
		default:
			res.Result = "drawn"
		}
		if os.Getenv("SDK_TILES_DEBUG_MATERIALS") != "" {
			fmt.Fprint(os.Stderr, sess.th.HarnessMaterials(id))
		}
		counts[res.Result]++
		results = append(results, res)
		fmt.Fprintf(protocol, "%s\t%s\t%s\t%d ms\t%d MB\t%d MB resident\n", res.Hash, res.Result, res.Source, res.Ms, res.PeakMB, residentMB())
	}
	sess.Close()
	report, _ := json.MarshalIndent(map[string]any{
		"counts": counts, "tiles": results, "gl_renderer": sess.c.Renderer, "helper": helperVersion,
		"drawn_now": len(sess.stats.Drawn), "from_cache": len(sess.stats.Cached), "carried": len(sess.stats.Carried), "slow_skipped": len(sess.stats.SlowSkipped),
		"drawn_units": sess.stats.Drawn,
	}, "", "  ")
	return os.WriteFile(filepath.Join(*cacheDir, "report.json"), report, 0o644)
}

// drawOne draws one unit under its own recover. The result word is "drawn" or one of the fixed words
// of the protocol: no-view:<reason>, blank, black, frame-filling, panic.
func drawOne(th *previews.UnitThumbnails, prober *probe.UnitProber, id stingray.Hash, path string) (word string, nonBackground int, probeTime time.Duration) {
	defer func() {
		if r := recover(); r != nil {
			word, nonBackground = "panic", 0
		}
	}()
	probeStart := time.Now()
	p := prober.Probe(id)
	probeTime = time.Since(probeStart)
	if p.NoView != "" {
		return "no-view:" + p.NoView, 0, probeTime
	}
	pix, size, err := th.HarnessRender(id)
	if err != nil {
		return "no-view:render failed", 0, probeTime
	}
	n, dark := 0, 0
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i] != 51 || pix[i+1] != 51 || pix[i+2] != 51 {
			n++
		}
		if pix[i] < 12 && pix[i+1] < 12 && pix[i+2] < 12 {
			dark++
		}
	}
	total := size * size
	switch {
	case n == 0:
		return "blank", 0, probeTime
	case dark*100 >= total*95:
		return "black", n, probeTime
	case n*100 >= total*98:
		return "frame-filling", n, probeTime
	}
	img := &image.RGBA{Pix: pix, Stride: size * 4, Rect: image.Rect(0, 0, size, size)}
	f, err := os.Create(path)
	if err != nil {
		return "panic", n, probeTime
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return "panic", n, probeTime
	}
	return "drawn", n, probeTime
}
