//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func detectOS() OSInfo {
	info := OSInfo{}
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		info.Name = "Unknown Linux"
		return info
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]), `"`)
		switch key {
		case "NAME":
			info.Name = val
		case "ID":
			info.ID = strings.ToLower(val)
		case "VERSION_ID":
			info.Version = val
		}
	}
	return info
}

func countVoidPackages() string {
	out, err := runCommand("xbps-query", "-l")
	if err != nil {
		return "N/A"
	}
	return countLines(out) + " (xbps)"
}

func countArtixPackages() string {
	out, err := runCommand("pacman", "-Q")
	if err != nil {
		return "N/A"
	}
	return countLines(out) + " (pacman)"
}

func countGentooPackages() string {
	out, err := runCommand("qlist", "-I")
	if err != nil {
		out2, err2 := runCommand("sh", "-c", `ls /var/db/pkg/*/* -d 2>/dev/null | wc -l`)
		if err2 != nil {
			return "N/A"
		}
		return strings.TrimSpace(out2) + " (portage)"
	}
	return countLines(out) + " (portage)"
}

func countAlpinePackages() string {
	out, err := runCommand("apk", "info")
	if err != nil {
		return "N/A"
	}
	return countLines(out) + " (apk)"
}

func countDevuanPackages() string {
	out, err := runCommand("dpkg-query", "-f", ".\n", "-W")
	if err != nil {
		return "N/A"
	}
	return countLines(out) + " (dpkg)"
}

func countPackages(osInfo OSInfo) string {
	switch osInfo.ID {
	case "void":
		return countVoidPackages()
	case "artix":
		return countArtixPackages()
	case "gentoo":
		return countGentooPackages()
	case "alpine":
		return countAlpinePackages()
	case "devuan":
		return countDevuanPackages()
	default:
		for _, fn := range []func() string{
			countVoidPackages, countArtixPackages, countGentooPackages, countAlpinePackages, countDevuanPackages,
		} {
			if c := fn(); c != "N/A" {
				return c
			}
		}
		return "N/A"
	}
}

func detectWaylandCompositor() string {
	out, err := runCommand("sh", "-c", "ps aux 2>/dev/null")
	if err != nil {
		return ""
	}
	lower := strings.ToLower(out)
	for _, c := range []string{"sway", "hyprland", "weston", "mutter", "kwin_wayland", "river", "wayfire", "labwc", "cage"} {
		if strings.Contains(lower, c) {
			return c
		}
	}
	return ""
}

// detectXServer returns "XLibre", "X11", or "" by reading the X server log.
// The log is checked in order: user-local (~/.local/share/xorg/Xorg.0.log)
// then system-wide (/var/log/Xorg.0.log), both readable without root.
func detectXServer() string {
	candidates := []string{"/var/log/Xorg.0.log"}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append([]string{home + "/.local/share/xorg/Xorg.0.log"}, candidates...)
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// Only scan the first 50 lines — the server identifies itself right at the top
		lines := strings.SplitN(string(data), "\n", 51)
		for _, line := range lines {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "xlibre") {
				return "XLibre"
			}
			if strings.Contains(lower, "x.org x server") {
				return "X11"
			}
		}
	}
	return ""
}

// detectX11WM returns the name of a running X11 window manager, or "".
func detectX11WM() string {
	out, err := runCommand("sh", "-c", "ps aux 2>/dev/null")
	if err != nil {
		return ""
	}
	lower := strings.ToLower(out)
	for _, wm := range []string{
		"openbox", "i3", "bspwm", "dwm", "fluxbox", "icewm", "jwm",
		"herbstluftwm", "xfwm4", "kwin_x11", "metacity", "enlightenment",
		"fvwm", "awesome", "spectrwm", "qtile",
	} {
		if strings.Contains(lower, wm) {
			return wm
		}
	}
	return ""
}

func detectDisplay() string {
	if wp := os.Getenv("WAYLAND_DISPLAY"); wp != "" {
		if c := detectWaylandCompositor(); c != "" {
			return "Wayland (" + c + ")"
		}
		return "Wayland"
	}
	if os.Getenv("DISPLAY") != "" {
		out, err := runCommand("sh", "-c", "ps aux 2>/dev/null | grep -i xwayland | grep -v grep")
		if err == nil && out != "" {
			return "X11 (XWayland)"
		}
		xs := detectXServer()
		wm := detectX11WM()
		if wm != "" && xs != "" {
			return wm + " + " + xs
		}
		if wm != "" {
			return wm
		}
		if xs != "" {
			return xs
		}
		return "X11"
	}
	out, _ := runCommand("sh", "-c", "ps aux 2>/dev/null | grep -E '(Xorg|Xlibre|x11|wayland|sway|hyprland|weston|kwin_wayland|mutter|openbox|i3|bspwm)' | grep -v grep | head -3")
	if out != "" {
		lower := strings.ToLower(out)
		for _, line := range strings.Split(lower, "\n") {
			if strings.Contains(line, "wayland") || strings.Contains(line, "sway") || strings.Contains(line, "hyprland") {
				return "Wayland"
			}
			if strings.Contains(line, "xlibre") {
				return "XLibre"
			}
			if strings.Contains(line, "xorg") || strings.Contains(line, "x11") {
				return "X11"
			}
		}
	}
	return "None / TTY"
}

func getKernel() string {
	out, err := runCommand("uname", "-r")
	if err != nil {
		return "Unknown"
	}
	return out
}

func getShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		parts := strings.Split(s, "/")
		return parts[len(parts)-1]
	}
	return "Unknown"
}

func getUptime() string {
	return uptimeFromProc()
}

// ─────────────────────────────────────────────
// Memory (Linux /proc/meminfo)
// ─────────────────────────────────────────────

func getMemory() string {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return "Unknown"
	}
	var memTotal, memAvailable int64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			memTotal = val
		case "MemAvailable:":
			memAvailable = val
		}
	}
	used := (memTotal - memAvailable) / 1024
	total := memTotal / 1024
	return fmt.Sprintf("%d MiB / %d MiB", used, total)
}

// ─────────────────────────────────────────────
// CPU (Linux /proc/cpuinfo)
// ─────────────────────────────────────────────

func parseCPUModel() (vendor, model, freq string, cores int) {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "", runtime.GOARCH, "", runtime.NumCPU()
	}
	raw := ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") && raw == "" {
			if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
				raw = strings.TrimSpace(parts[1])
			}
		}
		if strings.HasPrefix(line, "processor") {
			cores++
		}
	}
	if raw == "" {
		return "", runtime.GOARCH, "", runtime.NumCPU()
	}
	raw = strings.ReplaceAll(raw, "(R)", "")
	raw = strings.ReplaceAll(raw, "(TM)", "")
	raw = strings.TrimSpace(raw)

	for _, suffix := range []string{
		" with Radeon Graphics",
		" with Radeon Vega Mobile Gfx",
		" with Radeon RX Vega Mobile Gfx",
		" APU with AMD Radeon",
		" APU with Radeon HD Graphics",
	} {
		if idx := strings.Index(raw, suffix); idx != -1 {
			raw = strings.TrimSpace(raw[:idx])
		}
	}
	if idx := strings.Index(raw, " @ "); idx != -1 {
		freq = strings.TrimSpace(raw[idx+3:])
		raw = strings.TrimSpace(raw[:idx])
	}
	raw = strings.TrimSuffix(raw, " CPU")
	raw = strings.TrimSpace(raw)

	for _, v := range []string{"Intel", "AMD", "ARM", "Apple", "Qualcomm", "NVIDIA"} {
		if strings.HasPrefix(raw, v) {
			vendor = v
			raw = strings.TrimSpace(raw[len(v):])
			break
		}
	}
	model = raw
	return
}
