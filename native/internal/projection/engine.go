//go:build windows || (darwin && !ios) || (linux && !android)

package projection

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// The only executable source is compiled at development time from repository
// files. The VM has no require, host bindings, filesystem, or network access.
//
//go:embed projection.generated.js
var source string

var compiled = sync.OnceValues(func() (*goja.Program, error) {
	return goja.Compile("projection.generated.js", source, true)
})

type Engine struct {
	mu      sync.Mutex
	vm      *goja.Runtime
	project goja.Callable
}

func New() (*Engine, error) {
	program, err := compiled()
	if err != nil {
		return nil, err
	}
	vm := goja.New()
	if _, err = vm.RunProgram(program); err != nil {
		return nil, err
	}
	project, ok := goja.AssertFunction(vm.Get("projection").ToObject(vm).Get("project"))
	if !ok {
		return nil, errors.New("缺少原版 SpecRune 投影入口")
	}
	return &Engine{vm: vm, project: project}, nil
}

func (e *Engine) Project(in Input) (Result, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return Result{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	// Stop a pathological projection without leaving a pending interrupt
	// for the next workspace on this engine.
	stopped := make(chan struct{})
	timer := time.AfterFunc(3*time.Second, func() {
		e.vm.Interrupt("SpecRune 投影处理超时")
		close(stopped)
	})
	defer func() {
		if !timer.Stop() {
			<-stopped
			e.vm.ClearInterrupt()
		}
	}()
	// JSON is a value boundary: neither host objects nor callbacks are exposed.
	v, err := e.project(goja.Undefined(), e.vm.ToValue(string(raw)))
	if err != nil {
		return Result{}, err
	}
	// The async plugin functions only await in-memory facts. Goja drains
	// their microtasks before giving control back to Go.
	p, ok := v.Export().(*goja.Promise)
	if !ok || p.State() == goja.PromiseStatePending {
		return Result{}, errors.New("SpecRune 投影未返回结果")
	}
	if p.State() == goja.PromiseStateRejected {
		return Result{}, fmt.Errorf("SpecRune 投影失败，%s", p.Result())
	}
	var result Result
	if err := json.Unmarshal([]byte(p.Result().String()), &result); err != nil {
		return Result{}, err
	}
	return result, nil
}
