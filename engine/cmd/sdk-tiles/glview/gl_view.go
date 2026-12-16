// SPDX-License-Identifier: BSD-3-Clause
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/widgets/gl_view.go), whose files derive from
// Filediver (BSD-3-Clause, Filediver contributors) with changes by IveConqueredAllTheChippy.
// BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

package glview

import (
	"errors"

	"github.com/go-gl/gl/v4.3-core/gl"
)

// GLViewState is an offscreen framebuffer with a colour texture and a depth-stencil renderbuffer.
type GLViewState struct {
	width     int32
	height    int32
	fbo       uint32 // frame buffer object
	textureID uint32
	rbo       uint32 // render buffer object
}

func NewGLView() (*GLViewState, error) {
	fb := &GLViewState{}
	gl.GenFramebuffers(1, &fb.fbo)
	gl.GenTextures(1, &fb.textureID)
	gl.GenRenderbuffers(1, &fb.rbo)

	return fb, nil
}

func (fb *GLViewState) Delete() {
	gl.DeleteFramebuffers(1, &fb.fbo)
	gl.DeleteTextures(1, &fb.textureID)
	gl.DeleteRenderbuffers(1, &fb.rbo)
}

func (fb *GLViewState) MaybeResize(newWidth, newHeight int32) error {
	if newWidth <= 0 || newHeight <= 0 {
		return nil
	}
	if fb.width != newWidth || fb.height != newHeight {
		return fb.Resize(newWidth, newHeight)
	} else {
		return nil
	}
}

func (fb *GLViewState) Resize(newWidth, newHeight int32) error {
	fb.width, fb.height = newWidth, newHeight

	gl.BindFramebuffer(gl.FRAMEBUFFER, fb.fbo)
	defer gl.BindFramebuffer(gl.FRAMEBUFFER, 0)

	gl.BindTexture(gl.TEXTURE_2D, fb.textureID)
	defer gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGB, fb.width, fb.height, 0, gl.RGB, gl.UNSIGNED_BYTE, nil)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, fb.textureID, 0)

	gl.BindRenderbuffer(gl.RENDERBUFFER, fb.rbo)
	defer gl.BindRenderbuffer(gl.RENDERBUFFER, 0)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH24_STENCIL8, fb.width, fb.height)
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_STENCIL_ATTACHMENT, gl.RENDERBUFFER, fb.rbo)

	if gl.CheckFramebufferStatus(gl.FRAMEBUFFER) != gl.FRAMEBUFFER_COMPLETE {
		return errors.New("framebuffer is incomplete")
	}

	return nil
}

// Bind makes the framebuffer the draw target.
func (fb *GLViewState) Bind() { gl.BindFramebuffer(gl.FRAMEBUFFER, fb.fbo) }

// Unbind returns drawing to the default framebuffer.
func (fb *GLViewState) Unbind() { gl.BindFramebuffer(gl.FRAMEBUFFER, 0) }
