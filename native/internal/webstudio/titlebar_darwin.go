//go:build darwin && !ios

package webstudio

import "github.com/ebitengine/purego/objc"

// Match NSGo's native title bar. Read on double-click so changes in System
// Settings take effect without restarting the app.
func titleBarDoubleClickAction() string {
	defaults := objc.ID(objc.GetClass("NSUserDefaults")).Send(objc.RegisterName("standardUserDefaults"))
	key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleActionOnDoubleClick")
	action := defaults.Send(objc.RegisterName("stringForKey:"), key)
	if action == 0 {
		return ""
	}
	return objc.Send[string](action, objc.RegisterName("UTF8String"))
}
