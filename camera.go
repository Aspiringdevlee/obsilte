package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

type camera struct {
	cancel context.CancelFunc
	done   chan struct{}
	mu     sync.RWMutex
	frame  image.Image
}

func cameraInput(id string) []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"-f", "dshow", "-framerate", "30", "-i", "video=" + id}
	case "darwin":
		return []string{"-f", "avfoundation", "-framerate", "30", "-i", id + ":none"}
	default:
		return []string{"-f", "v4l2", "-framerate", "30", "-i", id}
	}
}

func startCamera(id string, width int, onErr func(string)) (*camera, error) {
	ff, err := findFFmpeg()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg not found: install it or place it next to the app")
	}
	ctx, cancel := context.WithCancel(context.Background())
	args := append([]string{"-hide_banner", "-loglevel", "error"}, cameraInput(id)...)
	args = append(args, "-an", "-vf", fmt.Sprintf("scale=%d:-2", width), "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", "4", "-")
	cmd := exec.CommandContext(ctx, ff, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}

	c := &camera{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		br := bufio.NewReaderSize(out, 1<<20)
		for {
			img, err := jpeg.Decode(br)
			if err != nil {
				break
			}
			c.mu.Lock()
			c.frame = img
			c.mu.Unlock()
		}
		unexpected := ctx.Err() == nil
		cancel()
		cmd.Wait()
		if unexpected {
			onErr("camera stopped: " + strings.TrimSpace(stderr.String()))
		}
	}()
	return c, nil
}

func (c *camera) latest() image.Image {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.frame
}

func (c *camera) stop() {
	c.cancel()
	<-c.done
}

func overlay(dst *image.RGBA, f image.Image, corner string) {
	if f == nil {
		return
	}
	const margin = 24
	b, db := f.Bounds(), dst.Bounds()
	x, y := db.Min.X+margin, db.Min.Y+margin
	if corner == "tr" || corner == "br" {
		x = db.Max.X - b.Dx() - margin
	}
	if corner == "bl" || corner == "br" {
		y = db.Max.Y - b.Dy() - margin
	}
	r := image.Rect(x, y, x+b.Dx(), y+b.Dy()).Intersect(db)
	draw.Draw(dst, r, f, b.Min, draw.Src)
}

func (s *CaptureService) SetCamera(id, corner string, sizePct int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cam != nil {
		s.cam.stop()
		s.cam = nil
	}
	s.camCorner = corner
	if id == "" {
		return nil
	}
	if sizePct < 10 || sizePct > 50 {
		sizePct = 25
	}
	sw := s.screenW
	if sw == 0 {
		sw = 1920
	}
	w := (sw * sizePct / 100) &^ 1
	cam, err := startCamera(id, w, func(m string) { s.emit("app:error", m) })
	if err != nil {
		return err
	}
	s.cam = cam
	return nil
}

func (s *CaptureService) stopCamera() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cam != nil {
		s.cam.stop()
		s.cam = nil
	}
}
