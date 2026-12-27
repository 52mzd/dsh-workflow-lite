package runner

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func registeredClients(engine string) []desktopClient {
	if engine == "dsh" {
		return registeredDSH()
	}
	if engine != "codex" {
		return nil
	}
	clients := privateCodex(filepath.Join(os.Getenv("LOCALAPPDATA"), "OpenAI/Codex/bin"))
	for _, root := range codexPackages() {
		clients = append(clients, storeCodex(root))
	}
	return clients
}

func storeCodex(root string) desktopClient {
	return desktopClient{filepath.Join(root, "app/resources/codex.exe"), root}
}

// The per-user NSIS installer allows a custom install folder. Only consume
// InstallLocation for this product, never an UninstallString or command.
func registeredDSH() []desktopClient {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer key.Close()
	names, _ := key.ReadSubKeyNames(-1)
	var results []desktopClient
	for _, name := range names {
		entry, err := registry.OpenKey(key, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		title, _, _ := entry.GetStringValue("DisplayName")
		version, _, _ := entry.GetStringValue("DisplayVersion")
		if strings.EqualFold(title, "DeepSeek Harness") || version != "" && strings.EqualFold(title, "DeepSeek Harness "+version) {
			if dir, _, err := entry.GetStringValue("InstallLocation"); err == nil && localDir(dir) {
				results = append(results, dshDesktop(dir))
			}
		}
		entry.Close()
	}
	return results
}

// Ask Windows for the current user's registered package, even if installed
// on another volume. Do not scan WindowsApps or rely on PowerShell or PATH.
func codexPackages() []string {
	dll := windows.NewLazySystemDLL("kernel32.dll")
	packages := dll.NewProc("GetPackagesByPackageFamily")
	location := dll.NewProc("GetPackagePathByFullName")
	if packages.Find() != nil || location.Find() != nil {
		return nil
	}
	family, _ := windows.UTF16PtrFromString("OpenAI.Codex_2p2nqsd0c76g0")
	var count, size uint32
	status, _, _ := packages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&size)), 0)
	if status != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || count == 0 || size == 0 {
		return nil
	}
	names := make([]*uint16, count)
	buf := make([]uint16, size)
	status, _, _ = packages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0])))
	if status != 0 {
		return nil
	}
	var dirs []string
	path := make([]uint16, 32768)
	for _, name := range names[:count] {
		length := uint32(len(path))
		status, _, _ = location.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&path[0])))
		if status == 0 {
			dirs = append(dirs, windows.UTF16ToString(path[:length]))
		}
	}
	return dirs
}
