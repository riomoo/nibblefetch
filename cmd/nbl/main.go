package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ANSI color codes
const (
	reset   = "\033[0m"
	bold    = "\033[1m"
	black   = "\033[30m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	blue    = "\033[34m"
	magenta = "\033[35m"
	cyan    = "\033[36m"
	white   = "\033[37m"

	brightBlack   = "\033[90m"
	brightRed     = "\033[91m"
	brightGreen   = "\033[92m"
	brightYellow  = "\033[93m"
	brightBlue    = "\033[94m"
	brightMagenta = "\033[95m"
	brightCyan    = "\033[96m"
	brightWhite   = "\033[97m"
)

// ─────────────────────────────────────────────
// Unicode-aware visual width
// ─────────────────────────────────────────────

func runeWidth(r rune) int {
	if r == 0 || (r >= 0x0300 && r <= 0x036F) ||
		(r >= 0x200B && r <= 0x200F) || r == 0xFEFF {
		return 0
	}
	if (r >= 0xE000 && r <= 0xF8FF) || r >= 0xF0000 {
		return 1
	}
	if (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0x303E) ||
		(r >= 0x3041 && r <= 0x33BF) ||
		(r >= 0x3400 && r <= 0xA4CF) ||
		(r >= 0xAC00 && r <= 0xD7FF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE6F) ||
		(r >= 0xFF01 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1F9FF) ||
		(r >= 0x20000 && r <= 0x3FFFD) {
		return 2
	}
	return 1
}

func visualWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

func padRight(s string, width int) string {
	vw := visualWidth(s)
	if vw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-vw)
}

// ─────────────────────────────────────────────
// Shared types
// ─────────────────────────────────────────────

type OSInfo struct {
	Name    string
	ID      string
	Version string
}

type SysInfo struct {
	OS           OSInfo
	Kernel       string
	Hostname     string
	Username     string
	Uptime       string
	Shell        string
	Display      string
	CPU          string
	Memory       string
	PackageCount string
	BigLogo      bool
}

type Theme struct {
	Primary   string
	Secondary string
	Tertiary  string
	Dim       string
}

type Logo struct {
	Lines      []string
	LineColors []string
	Theme      Theme
}

// ─────────────────────────────────────────────
// Shared helpers (used by platform files)
// ─────────────────────────────────────────────

func countLines(out string) string {
	if out == "" {
		return "0"
	}
	return strconv.Itoa(len(strings.Split(strings.TrimSpace(out), "\n")))
}

// uptimeFromProc reads /proc/uptime — used by Linux.
func uptimeFromProc() string {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return "Unknown"
	}
	parts := strings.Fields(string(data))
	if len(parts) == 0 {
		return "Unknown"
	}
	totalSecs, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return "Unknown"
	}
	d := time.Duration(totalSecs) * time.Second
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	} else if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

// ─────────────────────────────────────────────
// Shared system info (platform-independent)
// ─────────────────────────────────────────────

func getHostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "Unknown"
	}
	return h
}

func getUsername() string {
	for _, env := range []string{"USER", "LOGNAME", "USERNAME"} {
		if u := os.Getenv(env); u != "" {
			return u
		}
	}
	return "Unknown"
}

// ─────────────────────────────────────────────
// CPU formatting (shared)
// ─────────────────────────────────────────────

type CPUMode int

const (
	CPUFull     CPUMode = iota
	CPUNoFreq
	CPUShort
	CPUShortFreq
)

func abbreviateModel(vendor, model string) string {
	if vendor == "Intel" {
		model = strings.TrimPrefix(model, "Core ")
	}
	return strings.TrimSpace(model)
}

func shortenFreq(freq string) string {
	freq = strings.TrimSuffix(freq, "GHz")
	if strings.Contains(freq, ".") {
		freq = strings.TrimRight(freq, "0")
		freq = strings.TrimRight(freq, ".")
	}
	return freq + "GHz"
}

func getCPU(mode CPUMode) string {
	vendor, model, freq, cores := parseCPUModel()
	switch mode {
	case CPUNoFreq:
		return fmt.Sprintf("%s (%d)", strings.TrimSpace(vendor+" "+model), cores)
	case CPUShort:
		return fmt.Sprintf("%s (%d)", abbreviateModel(vendor, model), cores)
	case CPUShortFreq:
		short := abbreviateModel(vendor, model)
		if freq != "" {
			return fmt.Sprintf("%s @ %s (%d)", short, shortenFreq(freq), cores)
		}
		return fmt.Sprintf("%s (%d)", short, cores)
	default:
		full := strings.TrimSpace(vendor + " " + model)
		if freq != "" {
			return fmt.Sprintf("%s @ %s (%d)", full, freq, cores)
		}
		return fmt.Sprintf("%s (%d)", full, cores)
	}
}

// ─────────────────────────────────────────────
// Logos
// ─────────────────────────────────────────────

func getLogo(osID string, bigLogo bool) Logo {
	switch osID {

	case "void":
		t := Theme{Primary: brightGreen, Secondary: green, Tertiary: brightGreen, Dim: brightBlack}
		return Logo{
			Theme: t,
			LineColors: []string{brightGreen, brightGreen, brightGreen, brightGreen, brightGreen, brightGreen, brightGreen},
			Lines: []string{
				"    _______     ",
				"    \\_____ `-  ",
				" /\\   ___ `- \\ ",
				"| |  /   \\  | |",
				"| |  \\___/  | |",
				" \\ `-_____  \\/ ",
				"  `-______\\    ",
			},
		}

	case "artix":
		t := Theme{Primary: brightCyan, Secondary: cyan, Tertiary: brightCyan, Dim: brightBlack}
		return Logo{
			Theme: t,
			LineColors: []string{brightCyan, brightCyan, brightCyan, brightCyan, cyan, cyan, cyan},
			Lines: []string{
				"      /\\      ",
				"     /  \\     ",
				"    /`'.,\\    ",
				"   /     ',   ",
				"  /      ,`\\  ",
				" /   ,.'`.  \\ ",
				"/.,'`     `'.\\",
			},
		}

	case "gentoo":
		t := Theme{Primary: brightMagenta, Secondary: magenta, Tertiary: brightMagenta, Dim: brightBlack}
		return Logo{
			Theme: t,
			LineColors: []string{brightMagenta, brightMagenta, brightMagenta, magenta, magenta, magenta, magenta},
			Lines: []string{
				` _-----_   `,
				`(       \  `,
				`\    0   \ `,
				` \        )`,
				` /      _/ `,
				`(     _-   `,
				`\____-     `,
			},
		}

	case "alpine":
		t := Theme{Primary: brightBlue, Secondary: blue, Tertiary: brightBlue, Dim: brightBlack}
		return Logo{
			Theme: t,
			LineColors: []string{brightBlue, brightBlue, brightBlue, brightBlue, blue, blue, brightBlue},
			Lines: []string{
				`      /\      `,
				`     /  \     `,
				`    / /\ \    `,
				`   / /  \ \   `,
				`  / / /\ \ \  `,
				` /_/_/  \_\_\ `,
			},
		}

	case "devuan":
		t := Theme{Primary: brightRed, Secondary: red, Tertiary: brightRed, Dim: brightBlack}
		return Logo{
			Theme: t,
			LineColors: []string{brightRed, brightRed, brightRed, red, red, red, red, red},
			Lines: []string{
				"  .,,;::;,.     ",
				"       `'ddd:.  ",
				"            `b$$`.",
				"             ;$$$P",
				"          .:P$$b' ",
				"      ,:dP$$d:'   ",
				" ,db$$$$$b:'      ",
				" `'dbd:''         ",
			},
		}

	case "windows":
		t := Theme{Primary: brightCyan, Secondary: brightBlue, Tertiary: brightCyan, Dim: brightBlack}
		if !bigLogo {
			// compact box-drawing logo (--small-logo)
			return Logo{
				Theme: t,
				LineColors: []string{
					brightBlue, brightBlue, brightBlue,
					brightBlue,
					brightCyan, brightCyan, brightCyan,
				},
				Lines: []string{
					`┌─────┬─────┐`,
					`│     │     │`,
					`│     │     │`,
					`├─────┼─────┤`,
					`│     │     │`,
					`│     │     │`,
					`└─────┴─────┘`,
				},
			}
		}
		// default: full M-style logo
		return Logo{
			Theme: t,
			LineColors: []string{
				brightBlue,
				brightBlue, brightBlue,
				brightBlue, brightBlue,
				brightBlue, brightBlue,
				brightBlue, brightBlue,
				brightBlack,
				brightCyan, brightCyan,
				brightCyan, brightCyan,
				brightCyan, brightCyan,
				brightCyan, brightCyan,
			},
			Lines: []string{
				`                           .oodMMMM`,
				`                  .oodMMMMMMMMMMMMM`,
				`      ..oodMMM  MMMMMMMMMMMMMMMMMMM`,
				` oodMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				``,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				` MMMMMMMMMMMMMM  MMMMMMMMMMMMMMMMMMM`,
				" `^^^^^^MMMMMMM  MMMMMMMMMMMMMMMMMMM",
				"       ````^^^^  ^^MMMMMMMMMMMMMMMMM",
				"                      ````^^^^^^MMMM",
			},
		}

	default:
		t := Theme{Primary: brightWhite, Secondary: white, Tertiary: brightWhite, Dim: brightBlack}
		return Logo{
			Theme: t,
			Lines: []string{
				`  .---.  `,
				` /     \ `,
				`| LINUX |`,
				` \     / `,
				`  '---'  `,
			},
		}
	}
}

// ─────────────────────────────────────────────
// Render helpers
// ─────────────────────────────────────────────

func colorSwatch() string {
	normal := []int{0, 1, 2, 3, 4, 5, 6, 7}
	bright := []int{8, 9, 10, 11, 12, 13, 14, 15}
	build := func(codes []int) string {
		s := ""
		for _, c := range codes {
			s += fmt.Sprintf("\033[38;5;%dm\033[48;5;%dm   %s", c, c, reset)
		}
		return s
	}
	return build(normal) + "\n" + build(bright)
}

func infoRow(theme Theme, icon, label, value string) string {
	const labelWidth = 9
	combined := icon + " " + label
	padded := padRight(combined, labelWidth+visualWidth(icon)+1)
	labelPart := fmt.Sprintf("%s%s%s%s", bold, theme.Secondary, padded, reset)
	sep := fmt.Sprintf("%s:%s", theme.Dim, reset)
	valPart := fmt.Sprintf("%s%s%s", theme.Tertiary, value, reset)
	return fmt.Sprintf("%s%s %s", labelPart, sep, valPart)
}

// ─────────────────────────────────────────────
// Main Render
// ─────────────────────────────────────────────

func render(info SysInfo) {
	logo := getLogo(info.OS.ID, info.BigLogo)
	t := logo.Theme

	userLine := fmt.Sprintf("%s%s%s%s%s@%s%s%s%s",
		bold, t.Primary, info.Username,
		reset, t.Dim,
		reset, bold, t.Primary, info.Hostname,
	) + reset

	divLen := len(info.Username) + 1 + len(info.Hostname)
	divider := fmt.Sprintf("%s%s%s", t.Dim, strings.Repeat("─", divLen), reset)

	infoLines := []string{
		userLine,
		divider,
		infoRow(t, "", "OS",       info.OS.Name),
		infoRow(t, "", "Kernel",   info.Kernel),
		infoRow(t, "", "Uptime",   info.Uptime),
		infoRow(t, "", "Shell",    info.Shell),
		infoRow(t, "", "Display",  info.Display),
		infoRow(t, "", "CPU",      info.CPU),
		infoRow(t, "", "Memory",   info.Memory),
		infoRow(t, "", "Packages", info.PackageCount),
		"",
	}
	infoLines = append(infoLines, strings.Split(colorSwatch(), "\n")...)

	logoLines := logo.Lines
	totalLines := len(logoLines)
	if len(infoLines) > totalLines {
		totalLines = len(infoLines)
	}

	logoWidth := 0
	for _, l := range logoLines {
		if vw := visualWidth(l); vw > logoWidth {
			logoWidth = vw
		}
	}
	logoWidth += 2

	fmt.Println()
	for i := 0; i < totalLines; i++ {
		var logoLine string
		if i < len(logoLines) {
			raw := logoLines[i]
			padded := padRight(raw, logoWidth)
			c := t.Primary
			if logo.LineColors != nil && i < len(logo.LineColors) {
				c = logo.LineColors[i]
			}
			logoLine = fmt.Sprintf("%s%s%s%s", bold, c, padded, reset)
		} else {
			logoLine = strings.Repeat(" ", logoWidth)
		}

		infoLine := ""
		if i < len(infoLines) {
			infoLine = infoLines[i]
		}

		fmt.Printf("  %s   %s\n", logoLine, infoLine)
	}
	fmt.Println()
}

// ─────────────────────────────────────────────
// Entry Point
// ─────────────────────────────────────────────

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: nbl [OS] [flags]

  OS (optional, for testing):
    void | artix | gentoo | alpine | devuan | windows

  CPU flags (pick one):
    --no-freq          Strip frequency, keep full vendor+model
    --short-cpu, -s    Abbreviate vendor (e.g. i7-12700K instead of Intel Core i7-12700K)
    --short-freq-cpu   Abbreviate vendor and include compact frequency

  Other:
    --small-logo       Use compact box logo instead of full M logo (Windows only)
    -h, --help         Show this help

`)
}

func main() {
	osInfo := detectOS()
	cpuMode := CPUFull
	bigLogo := true

	osNames := map[string]string{
		"void":    "Void Linux",
		"artix":   "Artix Linux",
		"gentoo":  "Gentoo Linux",
		"alpine":  "Alpine Linux",
		"devuan":  "Devuan GNU+Linux",
		"windows": "Windows",
	}

	for _, arg := range os.Args[1:] {
		switch arg {
		case "--small-logo":
			bigLogo = false
		case "--no-freq":
			cpuMode = CPUNoFreq
		case "--short-cpu", "-s":
			cpuMode = CPUShort
		case "--short-freq-cpu":
			cpuMode = CPUShortFreq
		case "-h", "--help":
			usage()
			os.Exit(0)
		default:
			name, ok := osNames[strings.ToLower(arg)]
			if !ok {
				fmt.Fprintf(os.Stderr, "unknown argument %q\nRun nbl --help for usage.\n", arg)
				os.Exit(1)
			}
			osInfo.ID = strings.ToLower(arg)
			osInfo.Name = name
		}
	}

	info := SysInfo{
		OS:           osInfo,
		Kernel:       getKernel(),
		Hostname:     getHostname(),
		Username:     getUsername(),
		Uptime:       getUptime(),
		Shell:        getShell(),
		Display:      detectDisplay(),
		CPU:          getCPU(cpuMode),
		Memory:       getMemory(),
		PackageCount: countPackages(osInfo),
		BigLogo:      bigLogo,
	}
	render(info)
}
