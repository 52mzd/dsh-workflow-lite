package main

import (
	"cmp"
	"errors"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
)

func nativeDialogs(cx *core.Scope) dialogHandler {
	return func(d dialogRequest, done func(any, error)) {
		picked := func(path string, err error) {
			if path == "" || err != nil {
				done(nil, err)
				return
			}
			done(path, nil)
		}
		switch d.Kind {
		case "folder":
			cx.PickDirectories(core.PickDirectoriesOptions{Title: d.Title, Write: true}, func(dirs []core.Directory, err error) {
				if len(dirs) == 1 {
					picked(dirs[0].Path, err)
				} else {
					done(nil, err)
				}
			})
		case "file":
			cx.PickFiles(core.PickFilesOptions{Title: d.Title}, func(files []core.File, err error) {
				if len(files) == 1 {
					picked(files[0].Path, err)
				} else {
					done(nil, err)
				}
			})
		case "save":
			cx.ChooseSaveDestination(core.SaveOptions{Name: filepath.Base(d.Name)}, picked)
		case "confirm":
			cx.ShowAlert(core.AlertConfig{Title: d.Title, Message: d.Message, Cancelable: true, Actions: []core.AlertAction{
				{Label: cmp.Or(d.Accept, "继续")},
				{Label: cmp.Or(d.Cancel, "取消"), Role: core.AlertCancel},
			}}, func(index int) { done(index == 0, nil) })
		default:
			done(nil, errors.New("不支持的对话框"))
		}
	}
}
