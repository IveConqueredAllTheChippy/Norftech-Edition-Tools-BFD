// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2).

// Package ctx makes the OpenGL context the tile renderer draws in: a GLFW window made through
// cimgui-go's backend with its Visible flag cleared, so no window shows (8b spec 3.2).
package ctx

/*
typedef struct GLFWwindow GLFWwindow;
GLFWwindow *glfwGetCurrentContext();
void glfwMakeContextCurrent(GLFWwindow *window);
void glfwTerminate();
void glfwDestroyWindow(GLFWwindow *window);
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/glfwbackend"
	"github.com/go-gl/gl/v4.3-core/gl"
)

// ErrNoGL43 is returned when the context cannot be made or is older than OpenGL 4.3.
var ErrNoGL43 = errors.New("no-gl43")

// Context is a current OpenGL context on the calling thread.
type Context struct {
	win      *C.GLFWwindow
	Renderer string
	Version  string
}

// New makes the context and makes it current. The caller must stay on one OS thread:
// call runtime.LockOSThread first. hidden=false shows the window (for the fallback and debugging).
func New(hidden bool) (ctx *Context, err error) {
	runtime.LockOSThread()
	// The GLFW backend panics when it cannot start (no display, no GL driver); that is a no-gl43, not a crash.
	defer func() {
		if r := recover(); r != nil {
			ctx, err = nil, fmt.Errorf("%w: %v", ErrNoGL43, r)
		}
	}()
	b, err := backend.CreateBackend(glfwbackend.NewGLFWBackend())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoGL43, err)
	}
	c := &Context{}
	b.SetAfterCreateContextHook(func() { c.win = C.glfwGetCurrentContext() })
	if hidden {
		b.SetWindowFlags(glfwbackend.GLFWWindowFlagsVisible, 0)
	}
	b.CreateWindow("sdk-tiles", 64, 64)
	if c.win == nil {
		return nil, ErrNoGL43
	}
	C.glfwMakeContextCurrent(c.win)
	if err := gl.Init(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoGL43, err)
	}
	var major, minor int32
	gl.GetIntegerv(gl.MAJOR_VERSION, &major)
	gl.GetIntegerv(gl.MINOR_VERSION, &minor)
	if major < 4 || (major == 4 && minor < 3) {
		return nil, ErrNoGL43
	}
	// The state the fork's window sets up after gl.Init (imgui_wrapper); the render path relies on it.
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LESS)
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.Disable(gl.CULL_FACE)
	gl.FrontFace(gl.CW)
	c.Renderer = gl.GoStr(gl.GetString(gl.RENDERER))
	c.Version = gl.GoStr(gl.GetString(gl.VERSION))
	return c, nil
}

// Close destroys the window.
func (c *Context) Close() {
	if c.win != nil {
		C.glfwDestroyWindow(c.win)
		C.glfwTerminate()
	}
}
