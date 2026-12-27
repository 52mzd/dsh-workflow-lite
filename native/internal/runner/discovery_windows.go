package runner

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

func clientDirs() []string {
	return append(filepath.SplitList(os.Getenv("PATH")),
		filepath.Join(os.Getenv("APPDATA"), "npm"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "nodejs"),
		filepath.Join(os.Getenv("ProgramFiles"), "nodejs"),
		filepath.Join(os.Getenv("SystemRoot"), "System32"))
}

// Ignore relative entries, .ps1 and arbitrary extensions added to PATHEXT.
func programNames(engine string) []string {
	return []string{engine + ".exe", engine + ".cmd", engine + ".bat"}
}

func desktopClients(engine string) []desktopClient {
	if engine != "codex" && engine != "dsh" {
		return nil
	}
	local := os.Getenv("LOCALAPPDATA")
	roots := []string{filepath.Join(local, "Programs"), os.Getenv("ProgramFiles")}
	var clients []desktopClient
	if engine == "dsh" {
		for _, root := range roots {
			clients = append(clients, dshDesktop(filepath.Join(root, "DeepSeek Harness")))
		}
		return clients
	}
	for _, root := range roots {
		clients = append(clients, desktopClient{program: filepath.Join(root, "OpenAI/Codex/bin/codex.exe")})
		for _, name := range []string{"ChatGPT", "Codex"} {
			clients = append(clients, desktopClient{
				filepath.Join(root, name, "resources/codex.exe"), filepath.Join(root, name, name+".exe"),
			})
		}
	}
	return append(clients, desktopClient{program: filepath.Join(local, "OpenAI/Codex/bin/codex.exe")})
}

func dshDesktop(dir string) desktopClient {
	return desktopClient{filepath.Join(dir, "resources/runtime/cli/bin/dsh.cmd"), filepath.Join(dir, "DeepSeek Harness.exe")}
}

var runtimeVersion = regexp.MustCompile(`(?i)^[0-9a-f]{16}$`)

// Only look one level below the private runtime root. Failed app updates
// can leave many incomplete .staging-* folders alongside finished versions.
func privateCodex(dir string) []desktopClient {
	if !localDir(dir) {
		return nil
	}
	files, _ := os.ReadDir(dir)
	var versions []os.FileInfo
	for _, file := range files {
		if file.IsDir() && runtimeVersion.MatchString(file.Name()) {
			if info, err := file.Info(); err == nil {
				versions = append(versions, info)
			}
		}
	}
	slices.SortStableFunc(versions, func(a, b os.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	var result []desktopClient
	for _, v := range versions {
		result = append(result, desktopClient{program: filepath.Join(dir, v.Name(), "codex.exe")})
	}
	return result
}

func usableInterpreter(path string) bool {
	return regularFile(path) && (!strings.EqualFold(filepath.Ext(path), ".exe") || consoleProgram(path) == nil)
}

var (
	nodeLauncher = regexp.MustCompile(`(?i)(?:^|[\s@"=\\])node(?:\.exe)?(?:["\s]|$)`)
	npmScript    = regexp.MustCompile(`(?i)%(?:dp0%|~dp0)\\?(node_modules\\[^"\r\n]+\.[cm]?js)"`)
)

func (s clientSearch) checkProgram(path, real string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe":
		return consoleProgram(path)
	case ".bat", ".cmd":
		f, err := os.Open(path)
		if err != nil {
			return errClientPath
		}
		defer f.Close()
		var head [4096]byte
		n, _ := f.Read(head[:])
		body := head[:n]
		if bytes.Contains(body, []byte(`dsh-desktop-host\lib\cli.js`)) {
			resources := filepath.Join(filepath.Dir(real), "../../..")
			if !regularFile(filepath.Join(resources, "app.asar")) || !regularFile(filepath.Join(resources, "../DeepSeek Harness.exe")) {
				return errClientPath
			}
		} else if nodeLauncher.Match(body) {
			if !s.hasShimNode(path, real) {
				return errClientNode
			}
			if entry := npmScript.FindSubmatch(body); entry != nil {
				script := filepath.Join(filepath.Dir(path), string(entry[1]))
				target, err := filepath.EvalSymlinks(script)
				if err != nil || !s.outside(target) || !regularFile(target) {
					return errClientPath
				}
			}
		}
		return nil
	}
	return errClientPath
}

// Desktop Codex.exe and the bundled codex.exe have the same name. Require
// execute access and the PE console subsystem without running either file.
// Read only the fixed header fields, never symbol tables or image sections.
func consoleProgram(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return errClientPath
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.FILE_EXECUTE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return errClientPath
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return errClientPath
	}
	offset := binary.LittleEndian.Uint32(dos[60:])
	// Signature (4), COFF (20), then Subsystem at optional header +68
	// for both PE32 and PE32+.
	var header [94]byte
	if _, err := f.ReadAt(header[:], int64(offset)); err != nil || string(header[:4]) != "PE\x00\x00" {
		return errClientPath
	}
	if binary.LittleEndian.Uint16(header[92:]) != pe.IMAGE_SUBSYSTEM_WINDOWS_CUI {
		return errClientGUI
	}
	return nil
}
