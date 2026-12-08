// The stdio protocol is adapted from an earlier Norftech bridge.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

type request struct {
	ID   string   `json:"id"`
	Cmd  string   `json:"cmd"`
	Args []string `json:"args"`
}

type reply struct {
	ID       string `json:"id,omitempty"`
	OK       bool   `json:"ok"`
	Manifest string `json:"manifest,omitempty"`
	Error    string `json:"error,omitempty"`
}

type requestStage struct {
	mu   sync.Mutex
	path string
}

func (stage *requestStage) create(ctx context.Context, root string) (string, error) {
	stage.mu.Lock()
	defer stage.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, err := os.MkdirTemp(root, "request-")
	if err == nil {
		stage.path = path
	}
	return path, err
}

func (stage *requestStage) discard() {
	stage.mu.Lock()
	defer stage.mu.Unlock()
	if stage.path != "" {
		_ = os.RemoveAll(stage.path)
	}
}

func serveStdio() error {
	imposeServeLimit()
	output := os.Stdout
	// Existing exporters may emit diagnostics on stdout.
	os.Stdout = os.Stderr
	return serve(os.Stdin, output, 10*time.Minute)
}

func serve(input io.Reader, output io.Writer, idle time.Duration) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines := make(chan request, 1)
	go func() {
		defer cancel()
		scan := bufio.NewScanner(input)
		scan.Buffer(make([]byte, 4096), 64*1024)
		for scan.Scan() {
			var req request
			// Keep decoding errors out of the user-supplied command.
			if err := json.Unmarshal(scan.Bytes(), &req); err != nil {
				req.Cmd = ""
			}
			select {
			case lines <- req:
			case <-ctx.Done():
				return
			}
		}
	}()
	encoder := json.NewEncoder(output)
	timer := time.NewTimer(idle)
	defer timer.Stop()
	engine := new(engine)
	for {
		var req request
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return nil
		case req = <-lines:
			timer.Stop()
		}
		stage := &requestStage{}
		completed := make(chan reply, 1)
		go func() {
			result := reply{ID: req.ID}
			if req.Cmd != "export-glb" && req.Cmd != "export-raw" {
				result.Error = "expected an export-glb or export-raw request"
			} else {
				path, err := engine.run(ctx, req.Cmd, req.Args, stage)
				if err != nil {
					result.Error = err.Error()
				} else {
					result.OK, result.Manifest = true, path
				}
			}
			completed <- result
		}()
		select {
		case <-ctx.Done():
			stage.discard()
			return nil
		case result := <-completed:
			if ctx.Err() != nil {
				stage.discard()
				return nil
			}
			if err := encoder.Encode(result); err != nil {
				stage.discard()
				return fmt.Errorf("writing export reply: %w", err)
			}
		}
		timer.Reset(idle)
	}
}
