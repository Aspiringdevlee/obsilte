package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type Device struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Devices struct {
	Cameras []Device `json:"cameras"`
	Mics    []Device `json:"mics"`
}

func (s *CaptureService) ListDevices() Devices {
	var d Devices
	switch runtime.GOOS {
	case "windows":
		d = listDShow()
	case "darwin":
		d = listAVFoundation()
	default:
		d = listLinux()
	}
	if d.Cameras == nil {
		d.Cameras = []Device{}
	}
	if d.Mics == nil {
		d.Mics = []Device{}
	}
	return d
}

func ffmpegList(args ...string) string {
	ff, err := findFFmpeg()
	if err != nil {
		return ""
	}
	cmd := exec.Command(ff, append([]string{"hide_banner"}, args...)...)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput()
	return string(out)
}

var dshowLine = regexp.MustCompile(`^\[dshow @ [^\]]+\]\s+"([^"]+)"(?:\s+\(([^)]*)\))?\s*$`)

func listDShow() Devices {
	var d Devices
	seen := map[string]bool{}
	mode := ""
	for _, ln := range strings.Split(ffmpegList("-list_devices", "true", "-f", "dshow", "-i", "dummy"), "\n") {
		ln := strings.TrimRight(ln, "\r")
		switch {
		case strings.Contains(ln, "DirectShow video devices"):
			mode = "video"
			continue
		case strings.Contains(ln, "DirectShow audio devices"):
			mode = "audio"
			continue
		}
		m := dshowLine.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		name, kinds := m[1], m[2]
		isV, isA := strings.Contains(kinds, "video"), strings.Contains(kinds, "audio")
		if kinds == "" {
			isV, isA = mode == "video", mode == "audio"
		}
		if isV && !seen["v"+name] {
			seen["v"+name] = true
			d.Cameras = append(d.Cameras, Device{ID: name, Label: name})
		}
		if isA && !seen["a"+name] {
			seen["a"+name] = true
			d.Mics = append(d.Mics, Device{ID: name, Label: name})
		}
	}
	return d
}

var avfLine = regexp.MustCompile(`\[(\d+)\]\s+(.+?)\s*$`)

func listAVFoundation() Devices {
	var d Devices
	mode := ""
	for _, ln := range strings.Split(ffmpegList("f", "avfoundation", "-list_devices", "true", "-i", ""), "\n") {
		switch {
		case strings.Contains(ln, "AVFoundation video devices"):
			mode = "video"
			continue
		case strings.Contains(ln, "AVFoundation audio devices"):
			mode = "audio"
			continue
		}
		m := avfLine.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		dev := Device{ID: m[1], Label: m[2]}
		if mode == "video" && !strings.HasPrefix(m[2], "Capture screen") {
			d.Cameras = append(d.Cameras, dev)
		} else if mode == "audio" {
			d.Mics = append(d.Mics, dev)
		}
	}
	return d
}

func listLinux() Devices {
	var d Devices
	nodes, _ := filepath.Glob("/dev/video*")
	for _, n := range nodes {
		base := filepath.Base(n)
		if idx, err := os.ReadFile("/sys/class/video4linux/" + base + "/index"); err == nil &&
			strings.TrimSpace(string(idx)) != "0" {
			continue
		}
		label := n
		if name, err := os.ReadFile("/sys/class/video4linux/" + base + "/name"); err == nil {
			label = strings.TrimSpace(string(name)) + " (" + n + ")"
		}
		d.Cameras = append(d.Cameras, Device{ID: n, Label: label})
	}

	out, err := exec.Command("pactl", "list", "short", "sources").Output()
	if err != nil {
		d.Mics = []Device{{ID: "default", Label: "Default input"}}
		return d
	}
	for _, ln := range strings.Split(string(out), "\n") {
		f := strings.Split(ln, "\t")
		if len(f) < 2 {
			continue
		}
		label := f[1]
		if strings.HasSuffix(f[1], ".monitor") {
			label = "Desktop audio: " + strings.TrimSuffix(f[1], ".monitor")
		}
		d.Mics = append(d.Mics, Device{ID: f[1], Label: label})
	}

	return d
}
