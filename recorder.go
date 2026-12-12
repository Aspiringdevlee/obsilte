package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type recorder struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	in     io.WriteCloser
	stderr bytes.Buffer
	closed bool
}

func findFFmpeg() (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name = "ffmpeg.exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return exec.LookPath(name)
}

func micInput(id string) []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"-f", "dshow", "-i", "audio=" + id}
	case "darwin":
		return []string{"-f", "avfoundation", "-i", ":" + id}
	default:
		return []string{"-f", "pulse", "-i", id}
	}
}

func newRecorder(path string, fps int, micID string) (*recorder, error) {
	ff, err := findFFmpeg()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg not found: install it or place it next to the app")
	}
	args := []string{
		"-y", "-loglevel", "error",
		// Stamp frames by arrival time so slow capture doesn't speed the video up.
		"-use_wallclock_as_timestamps", "1",
		"-thread_queue_size", "512",
		"-f", "image2pipe", "-c:v", "mjpeg", "-i", "-",
	}
	if micID != "" {
		args = append(args, "-thread_queue_size", "512")
		args = append(args, micInput(micID)...)
	}
	args = append(
		args,
		"-vf", fmt.Sprintf("fps=%d,pad=ceil(iw/2)*2:ceil(ih/2)*2", fps),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart",
	)
	if micID != "" {
		args = append(args, "-map", "0:v", "-map", "1:a",
			"-c:a", "aac", "-b:a", "160k", "-af", "aresample=async=1")
	}
	args = append(args, path)

	r := &recorder{}
	r.cmd = exec.Command(ff, args...)
	hideWindow(r.cmd)
	r.cmd.Stderr = &r.stderr
	if r.in, err = r.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err = r.cmd.Start(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *recorder) write(img *image.RGBA) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	return jpeg.Encode(r.in, img, &jpeg.Options{Quality: 85})
}

func (r *recorder) stop() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.in.Close()
	r.mu.Unlock()
	if err := r.cmd.Wait(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(r.stderr.String()))
	}
	return nil
}
