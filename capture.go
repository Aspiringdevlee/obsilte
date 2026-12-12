package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/kbinani/screenshot"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/image/draw"
)

const previewWidth = 854

type DisplayInfo struct {
	Index  int    `json:"index"`
	Label  string `json:"label"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CaptureService struct {
	app *application.App

	mu      sync.Mutex
	cancel  context.CancelFunc
	rec     *recorder
	recPath string

	cam       *camera
	camCorner string
	screenW   int
}

func (s *CaptureService) emit(name string, data any) {
	s.app.Event.Emit(name, data)
}

func (s *CaptureService) ListDisplays() []DisplayInfo {
	n := screenshot.NumActiveDisplays()
	out := make([]DisplayInfo, 0, n)
	for i := range n {
		b := screenshot.GetDisplayBounds(i)
		out = append(out, DisplayInfo{
			Index: i, Width: b.Dx(), Height: b.Dy(),
			Label: fmt.Sprintf("Display %d (%dx%d)", i+1, b.Dx(), b.Dy()),
		})
	}
	return out
}

func (s *CaptureService) StartPreview(display, fps int) error {
	if fps < 5 || fps > 60 {
		fps = 30
	}
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return fmt.Errorf("no such display: %d", display)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec != nil {
		return fmt.Errorf("stop recording before changing source of FPS")
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.screenW = screenshot.GetDisplayBounds(display).Dx()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.captureLoop(ctx, display, fps)
	return nil
}

func (s *CaptureService) StopPreview() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *CaptureService) StartRecording(fps int, micID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec != nil {
		return "", fmt.Errorf("already recording")
	}
	if s.cancel == nil {
		return "", fmt.Errorf("start the preview first")
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Videos", "OBSLite")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "rec-"+time.Now().Format("20060102-150405")+".mp4")
	r, err := newRecorder(path, fps, micID)
	if err != nil {
		return "", err
	}
	s.rec, s.recPath = r, path
	return path, nil
}

func (s *CaptureService) StopRecording() string {
	s.mu.Lock()
	r, path := s.rec, s.recPath
	s.rec, s.recPath = nil, ""
	s.mu.Unlock()
	if r == nil {
		return ""
	}
	if err := r.stop(); err != nil {
		s.emit("app:error", "ffmpeg: "+err.Error())
	}
	return path
}

func (s *CaptureService) shutdown() {
	s.StopRecording()
	s.StopPreview()
	s.stopCamera()
}

func (s *CaptureService) captureLoop(ctx context.Context, display, fps int) {
	t := time.NewTicker(time.Second / time.Duration(fps))
	defer t.Stop()
	previewEvery := max(fps/1, 1)
	bounds := screenshot.GetDisplayBounds(display)

	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		img, err := screenshot.CaptureRect(bounds)
		if err != nil {
			s.emit("app:error", "capture: "+err.Error())
			time.Sleep(500 * time.Millisecond)
			continue
		}
		s.mu.Lock()
		r, cam, corner := s.rec, s.cam, s.camCorner
		s.mu.Unlock()
		if cam != nil {
			overlay(img, cam.latest(), corner)
		}
		if r != nil {
			if err := r.write(img); err != nil {
				s.emit("app:error", "recording stopped: "+err.Error())
				s.StopRecording()
				s.emit("recording:stopped", "")
			}
		}
		if n%previewEvery == 0 {
			if b64, err := previewJPEG(img); err == nil {
				s.emit("frame", b64)
			}
		}
	}
}

func previewJPEG(src *image.RGBA) (string, error) {
	sb := src.Bounds()
	h := sb.Dy() * previewWidth / sb.Dx()
	dst := image.NewRGBA(image.Rect(0, 0, previewWidth, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, sb, draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 60}); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
