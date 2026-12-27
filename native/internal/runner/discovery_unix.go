//go:build !windows

package runner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func clientDirs() []string {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{".local/bin", ".npm-global/bin", ".volta/bin", ".cargo/bin"} {
			dirs = append(dirs, filepath.Join(home, sub))
		}
	}
	return append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
}

func programNames(engine string) []string { return []string{engine} }

func desktopClients(engine string) []desktopClient {
	if runtime.GOOS != "darwin" || engine != "codex" && engine != "dsh" {
		return nil
	}
	home, _ := os.UserHomeDir()
	var clients []desktopClient
	for _, root := range []string{filepath.Join(home, "Applications"), "/Applications"} {
		if engine == "dsh" {
			app := filepath.Join(root, "DeepSeek Harness.app")
			clients = append(clients, desktopClient{filepath.Join(app, "Contents/Resources/runtime/cli/bin/dsh"), app})
			continue
		}
		for _, name := range []string{"ChatGPT.app", "Codex.app"} {
			app := filepath.Join(root, name)
			for _, sub := range []string{"codex-cli/CodexCLI.app/Contents/MacOS/codex", "codex"} {
				clients = append(clients, desktopClient{filepath.Join(app, "Contents/Resources", sub), app})
			}
		}
	}
	return clients
}

func usableInterpreter(path string) bool {
	_, err := exec.LookPath(path)
	return err == nil && regularFile(path)
}

func (s clientSearch) checkProgram(path, real string) error {
	// The nested CodexCLI bundle contains the command. The outer bundle's
	// MacOS executable starts the GUI, even on a case-insensitive volume.
	dir := strings.ToLower(filepath.Dir(real))
	if strings.HasSuffix(dir, ".app/contents/macos") && !strings.HasSuffix(dir, "/codexcli.app/contents/macos") {
		return errClientGUI
	}
	if _, err := exec.LookPath(path); err != nil {
		return errClientPath
	}
	f, err := os.Open(path)
	if err != nil {
		return errClientPath
	}
	defer f.Close()
	// pnpm may put a long NODE_PATH before its interpreter selection.
	var head [8192]byte
	n, _ := f.Read(head[:])
	line, _, _ := bytes.Cut(head[:n], []byte("\n"))
	if !bytes.HasPrefix(line, []byte("#!")) {
		if n < 4 || !binaryProgram(head[:4]) {
			return errClientPath
		}
		return nil
	}
	fields := strings.Fields(string(line[2:]))
	if len(fields) == 0 || !filepath.IsAbs(fields[0]) || !usableInterpreter(fields[0]) {
		return errClientPath
	}
	if target, err := filepath.EvalSymlinks(fields[0]); err != nil || !s.outside(target) {
		return errProjectCLI
	}
	if filepath.Base(fields[0]) == "env" {
		fields = fields[1:]
		if len(fields) > 0 && fields[0] == "-S" {
			fields = fields[1:]
		}
		if len(fields) == 0 || filepath.Base(fields[0]) != fields[0] {
			return errClientPath
		}
		if !s.hasInterpreter(path, fields[0]) {
			if fields[0] == "node" {
				return errClientNode
			}
			return errClientPath
		}
	}
	nodeShim := bytes.Contains(head[:n], []byte("exec node ")) || bytes.Contains(head[:n], []byte(`"$basedir/node"`))
	if nodeShim && !s.hasShimNode(path, real) {
		return errClientNode
	}
	if bytes.Contains(head[:n], []byte("dsh-desktop-host/lib/cli.js")) {
		resources := filepath.Join(filepath.Dir(real), "../../..")
		if !usableInterpreter(filepath.Join(resources, "../MacOS/DeepSeek Harness")) || !regularFile(filepath.Join(resources, "app.asar")) {
			return errClientPath
		}
	}
	return nil
}

func binaryProgram(magic []byte) bool {
	switch string(magic) {
	case "\x7fELF":
		return runtime.GOOS == "linux"
	case "\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\xca\xfe\xba\xbf":
		return runtime.GOOS == "darwin"
	}
	return false
}

func registeredClients(string) []desktopClient { return nil }
