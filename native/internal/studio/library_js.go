package studio

import (
	"syscall/js"

	"github.com/nsgo-dev/nsgo/core"
)

// NSGo loads browser storage once per app. Acquire ownership before that
// first read so a stale tab cannot overwrite a newer copy of the library.
func Root(cx *core.Scope) core.Node {
	locks := js.Global().Get("navigator").Get("locks")
	if !locks.Truthy() {
		return libraryMessage("浏览器无法锁定本机资料库。请使用支持 Web Locks 的浏览器，通过 HTTPS 或 localhost 打开。")
	}
	state := core.NewSignal(cx, "opening")
	var unlock js.Value
	var granted, denied js.Func
	finish := func(result string) {
		granted.Release()
		denied.Release()
		cx.Post(func() { state.Set(result) })
	}
	granted = js.FuncOf(func(_ js.Value, args []js.Value) any {
		if !args[0].Truthy() || cx.Disposed() {
			finish("busy")
			return nil
		}
		hold := js.FuncOf(func(_ js.Value, callbacks []js.Value) any {
			unlock = callbacks[0]
			return nil
		})
		defer hold.Release()
		pending := js.Global().Get("Promise").New(hold)
		finish("ready")
		return pending
	})
	denied = js.FuncOf(func(js.Value, []js.Value) any {
		finish("denied")
		return nil
	})
	locks.Call("request", libraryKey, map[string]any{"ifAvailable": true}, granted).Call("catch", denied)
	cx.Cleanup(func() {
		if unlock.Truthy() {
			unlock.Invoke()
		}
	})
	return core.Dynamic(func(child *core.Scope) core.Node {
		switch state.Get() {
		case "ready":
			return core.Untracked(child, func() core.Node { return editorRoot(child) })
		case "busy":
			return libraryMessage("资料库已在其他标签页打开。关闭该标签页后，请刷新此页。")
		case "denied":
			return libraryMessage("浏览器未允许访问本机资料库。")
		default:
			return libraryMessage("正在打开资料库…")
		}
	})
}
