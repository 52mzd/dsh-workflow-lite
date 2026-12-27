//go:build windows && integration

package webstudio

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const studioMemoryTimeout = 3 * time.Minute
const studioMemoryRounds = 8

func studioMemoryCheck() bool { return os.Getenv("WL_STUDIO_MEMORY") == "1" }

// Run each pass in a fresh scope, inside the same WebView. Sample only after
// returning to classic so the test itself no longer owns the previous canvas.
var repeatStudio = `
const pass = async () => {` + exerciseStudio + `}
const sample = async (name,ms) => {
  await new Promise(resolve=>setTimeout(resolve,ms))
  nsgo.postMessage("studio-phase:sample "+name)
}
await wait(()=>document.querySelector('[data-testid=home-ring]'))
await sample("cold",3000)
for(let n=1;n<=` + strconv.Itoa(studioMemoryRounds) + `;n++){
  await pass()
  await sample("return "+n,1600)
}
await sample("idle",15000)
`

var processInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")
var errNoPrivateCommit = errors.New("the operating system did not return private memory counters")

// PROCESS_MEMORY_COUNTERS_EX. Private commit avoids counting shared working
// set pages once per renderer. It does not measure GPU memory or physical RAM.
func privateCommit(pid uint32) (uint64, error) {
	if err := processInfo.Find(); err != nil {
		return 0, err
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var counters struct {
		size, faults                                  uint32
		workingSet, pagedPool, nonPagedPool, pagefile [2]uintptr
		privateUsage                                  uintptr
	}
	counters.size = uint32(unsafe.Sizeof(counters))
	ok, _, err := processInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if ok == 0 {
		return 0, err
	}
	if counters.size < uint32(unsafe.Sizeof(counters)) || counters.privateUsage == 0 {
		return 0, errNoPrivateCommit
	}
	return uint64(counters.privateUsage), nil
}

// The isolated profile starts its own browser. Limit measurements to that
// process tree. Never add another application's WebView or Node processes.
func studioProcesses() (map[uint32]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	type child struct {
		pid  uint32
		name string
	}
	children := make(map[uint32][]child)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(snapshot, &p); err == nil; err = windows.Process32Next(snapshot, &p) {
		name := strings.ToLower(windows.UTF16ToString(p.ExeFile[:]))
		switch name {
		case "msedgewebview2.exe", "wl-node.exe", "node.exe":
			children[p.ParentProcessID] = append(children[p.ParentProcessID], child{p.ProcessID, name})
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	root := windows.GetCurrentProcessId()
	group := map[uint32]string{root: "host"}
	queue := []uint32{root}
	for len(queue) > 0 {
		for _, c := range children[queue[0]] {
			if _, added := group[c.pid]; !added {
				group[c.pid] = c.name
				queue = append(queue, c.pid)
			}
		}
		queue = queue[1:]
	}
	return group, nil
}

func sampleStudioMemory() error {
	processes, err := studioProcesses()
	if err != nil {
		return err
	}
	result, err := totalStudioMemory(processes, privateCommit)
	if err == nil {
		fmt.Printf("private commit %.1f MiB (host + %d WebView2 + %d Node)\n", float64(result.total)/(1<<20), result.web, result.node)
	}
	return err
}

type studioSample struct {
	total     uint64
	web, node int
}

func totalStudioMemory(processes map[uint32]string, read func(uint32) (uint64, error)) (studioSample, error) {
	var result studioSample
	var skipped int
	for pid, name := range processes {
		n, err := read(pid)
		if err != nil || n == 0 {
			skipped++
			continue
		}
		switch name {
		case "msedgewebview2.exe":
			result.web++
		case "wl-node.exe", "node.exe":
			result.node++
		}
		result.total += n
	}
	if skipped > 0 || result.web == 0 || result.node == 0 {
		return studioSample{}, fmt.Errorf("incomplete memory sample: WebView2=%d Node=%d unreadable=%d", result.web, result.node, skipped)
	}
	return result, nil
}

func TestStudioProcessSample(t *testing.T) {
	group, err := studioProcesses()
	if err != nil || group[windows.GetCurrentProcessId()] != "host" {
		t.Fatalf("test process missing: %v", err)
	}
	if n, err := privateCommit(windows.GetCurrentProcessId()); errors.Is(err, errNoPrivateCommit) {
		t.Skip(err)
	} else if err != nil || n == 0 {
		t.Fatalf("cannot read host private commit: %d, %v", n, err)
	}
}

func TestStudioRejectsPartialMemory(t *testing.T) {
	group := map[uint32]string{1: "host", 2: "wl-node.exe", 3: "msedgewebview2.exe", 4: "msedgewebview2.exe"}
	read := func(uint32) (uint64, error) { return 1 << 20, nil }
	if got, err := totalStudioMemory(group, read); err != nil || got != (studioSample{total: 4 << 20, web: 2, node: 1}) {
		t.Fatalf("incomplete totals: %+v, %v", got, err)
	}
	if _, err := totalStudioMemory(group, func(pid uint32) (uint64, error) {
		if pid == 4 {
			return 0, errNoPrivateCommit
		}
		return read(pid)
	}); err == nil {
		t.Fatal("reported a partial process tree as complete")
	}
	delete(group, 2)
	if _, err := totalStudioMemory(group, read); err == nil {
		t.Fatal("reported a sample without Node")
	}
}
