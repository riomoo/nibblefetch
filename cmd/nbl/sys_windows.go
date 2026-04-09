//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ─────────────────────────────────────────────
// Registry helpers (stdlib syscall)
// ─────────────────────────────────────────────

func regGetString(root syscall.Handle, path, name string) (string, error) {
	var handle syscall.Handle
	pathPtr, _ := syscall.UTF16PtrFromString(path)
	err := syscall.RegOpenKeyEx(root, pathPtr, 0, syscall.KEY_READ, &handle)
	if err != nil {
		return "", err
	}
	defer syscall.RegCloseKey(handle)

	namePtr, _ := syscall.UTF16PtrFromString(name)
	var valType uint32
	var buf [512]uint16
	bufLen := uint32(len(buf) * 2)
	err = syscall.RegQueryValueEx(handle, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufLen)
	if err != nil {
		return "", err
	}
	return syscall.UTF16ToString(buf[:bufLen/2]), nil
}

func regGetDWORD(root syscall.Handle, path, name string) (uint64, error) {
	var handle syscall.Handle
	pathPtr, _ := syscall.UTF16PtrFromString(path)
	err := syscall.RegOpenKeyEx(root, pathPtr, 0, syscall.KEY_READ, &handle)
	if err != nil {
		return 0, err
	}
	defer syscall.RegCloseKey(handle)

	namePtr, _ := syscall.UTF16PtrFromString(name)
	var valType uint32
	var val uint64
	bufLen := uint32(8)
	err = syscall.RegQueryValueEx(handle, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&val)), &bufLen)
	if err != nil {
		return 0, err
	}
	return val, nil
}

func regEnumSubKeys(root syscall.Handle, path string) ([]string, error) {
	var handle syscall.Handle
	pathPtr, _ := syscall.UTF16PtrFromString(path)
	err := syscall.RegOpenKeyEx(root, pathPtr, 0, syscall.KEY_ENUMERATE_SUB_KEYS, &handle)
	if err != nil {
		return nil, err
	}
	defer syscall.RegCloseKey(handle)

	var keys []string
	var i uint32
	for {
		var nameBuf [256]uint16
		nameLen := uint32(len(nameBuf))
		err := syscall.RegEnumKeyEx(handle, i, &nameBuf[0], &nameLen, nil, nil, nil, nil)
		if err != nil {
			break
		}
		keys = append(keys, syscall.UTF16ToString(nameBuf[:nameLen]))
		i++
	}
	return keys, nil
}

// ─────────────────────────────────────────────
// Memory via GlobalMemoryStatusEx
// ─────────────────────────────────────────────

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

var (
	modKernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = modKernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64       = modKernel32.NewProc("GetTickCount64")
)

func getMemory() string {
	var ms memoryStatusEx
	ms.dwLength = uint32(unsafe.Sizeof(ms))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if ret == 0 {
		return "Unknown"
	}
	total := ms.ullTotalPhys / 1024 / 1024
	avail := ms.ullAvailPhys / 1024 / 1024
	used := total - avail
	return fmt.Sprintf("%d MiB / %d MiB", used, total)
}

// ─────────────────────────────────────────────
// Uptime via GetTickCount64
// ─────────────────────────────────────────────

func getUptime() string {
	ret, _, _ := procGetTickCount64.Call()
	d := time.Duration(uint64(ret)) * time.Millisecond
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
// CPU via registry
// ─────────────────────────────────────────────

func parseCPUModel() (vendor, model, freq string, cores int) {
	raw, err := regGetString(syscall.HKEY_LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`,
		"ProcessorNameString")
	if err != nil {
		return "", "Unknown", "", 1
	}

	raw = strings.ReplaceAll(raw, "(R)", "")
	raw = strings.ReplaceAll(raw, "(TM)", "")
	raw = strings.TrimSpace(raw)

	for _, suffix := range []string{
		" with Radeon Graphics",
		" with Radeon Vega Mobile Gfx",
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

	for _, v := range []string{"Intel", "AMD", "ARM", "Apple", "Qualcomm"} {
		if strings.HasPrefix(raw, v) {
			vendor = v
			raw = strings.TrimSpace(raw[len(v):])
			break
		}
	}
	model = raw

	// Count logical processors from registry
	i := 0
	for {
		path := fmt.Sprintf(`HARDWARE\DESCRIPTION\System\CentralProcessor\%d`, i)
		var h syscall.Handle
		p, _ := syscall.UTF16PtrFromString(path)
		if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, p, 0, syscall.KEY_READ, &h) != nil {
			break
		}
		syscall.RegCloseKey(h)
		i++
	}
	if i == 0 {
		i = 1
	}
	cores = i
	return
}

// ─────────────────────────────────────────────
// OS detection via registry
// ─────────────────────────────────────────────

func detectOS() OSInfo {
	name, err := regGetString(syscall.HKEY_LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`,
		"ProductName")
	if err != nil {
		return OSInfo{Name: "Windows", ID: "windows"}
	}
	name = strings.TrimPrefix(name, "Microsoft ")
	if name == "" {
		name = "Windows"
	}
	return OSInfo{Name: name, ID: "windows"}
}

// ─────────────────────────────────────────────
// Kernel version via registry
// ─────────────────────────────────────────────

func getKernel() string {
	const base = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	major, _ := regGetDWORD(syscall.HKEY_LOCAL_MACHINE, base, "CurrentMajorVersionNumber")
	minor, _ := regGetDWORD(syscall.HKEY_LOCAL_MACHINE, base, "CurrentMinorVersionNumber")
	build, _ := regGetString(syscall.HKEY_LOCAL_MACHINE, base, "CurrentBuildNumber")
	ubr, _ := regGetDWORD(syscall.HKEY_LOCAL_MACHINE, base, "UBR")
	return fmt.Sprintf("NT %d.%d.%s.%d", major, minor, build, ubr)
}

// ─────────────────────────────────────────────
// Package counting (concurrent, no subprocesses)
// ─────────────────────────────────────────────

func countPackages(_ OSInfo) string {
	type result struct{ label string; count int }
	ch := make(chan result, 3)

	// Registry-installed programs (covers winget, MSI, NSIS installers)
	go func() {
		seen := make(map[string]bool)
		roots := []struct {
			hive syscall.Handle
			path string
		}{
			{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
			{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
			{syscall.HKEY_CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		}
		for _, r := range roots {
			subkeys, err := regEnumSubKeys(r.hive, r.path)
			if err != nil {
				continue
			}
			for _, sub := range subkeys {
				dn, err := regGetString(r.hive, r.path+`\`+sub, "DisplayName")
				if err == nil && dn != "" {
					seen[dn] = true
				}
			}
		}
		if len(seen) > 0 {
			ch <- result{"installed", len(seen)}
		} else {
			ch <- result{"", 0}
		}
	}()

	// Scoop — just count directories
	go func() {
		home, _ := os.UserHomeDir()
		if home == "" {
			ch <- result{"", 0}
			return
		}
		entries, err := os.ReadDir(home + `\scoop\apps`)
		if err != nil {
			ch <- result{"", 0}
			return
		}
		count := len(entries) - 1 // subtract "scoop" meta-entry
		if count > 0 {
			ch <- result{"scoop", count}
		} else {
			ch <- result{"", 0}
		}
	}()

	// Choco — just count directories
	go func() {
		entries, err := os.ReadDir(`C:\ProgramData\chocolatey\lib`)
		if err != nil {
			ch <- result{"", 0}
			return
		}
		if len(entries) > 0 {
			ch <- result{"choco", len(entries)}
		} else {
			ch <- result{"", 0}
		}
	}()

	var parts []string
	for i := 0; i < 3; i++ {
		r := <-ch
		if r.label != "" && r.count > 0 {
			parts = append(parts, fmt.Sprintf("%d (%s)", r.count, r.label))
		}
	}
	if len(parts) == 0 {
		return "N/A"
	}
	return strings.Join(parts, ", ")
}

// ─────────────────────────────────────────────
// Display / Shell
// ─────────────────────────────────────────────

func detectDisplay() string {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return "Wayland (WSL)"
	}
	if os.Getenv("DISPLAY") != "" {
		return "X11 (WSL/XServer)"
	}
	return "Win32 (DWM)"
}

func getShell() string {
	if os.Getenv("PSModulePath") != "" {
		pshome := strings.ToLower(os.Getenv("PSHOME"))
		if strings.Contains(pshome, `powershell\7`) || strings.Contains(pshome, `powershell\6`) {
			return "pwsh"
		}
		return "powershell"
	}
	if os.Getenv("BASH_VERSION") != "" {
		return "bash"
	}
	if os.Getenv("ZSH_VERSION") != "" {
		return "zsh"
	}
	return "cmd"
}
