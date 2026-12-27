package main

import (
	"encoding/json"
	"errors"
)

// client speaks the same desktop commands as the canvas. Only RPC results
// have the inner {ok,value,error} envelope from the workflow service.
type client struct{ host *host }

func (c client) call(cmd string, args any, out any, done func(error)) {
	if args == nil {
		args = struct{}{}
	}
	data, err := json.Marshal(args)
	if err != nil {
		done(err)
		return
	}
	c.host.request(cmd, data, func(value json.RawMessage, problem string) {
		if problem != "" {
			done(errors.New(problem))
			return
		}
		if out != nil {
			done(json.Unmarshal(value, out))
			return
		}
		done(nil)
	})
}

func (c client) rpc(root, target string, args any, out any, done func(error)) {
	if args == nil {
		args = struct{}{}
	}
	var resp struct {
		OK    bool
		Value json.RawMessage
		Error struct{ Message string }
	}
	c.call("workflow_request", map[string]any{
		"root": root, "request": map[string]any{"method": "rpc", "target": target, "args": args},
	}, &resp, func(err error) {
		if err != nil {
			done(err)
			return
		}
		if !resp.OK {
			if resp.Error.Message == "" {
				resp.Error.Message = "工作流服务没有返回结果。"
			}
			done(errors.New(resp.Error.Message))
			return
		}
		if out != nil {
			done(json.Unmarshal(resp.Value, out))
			return
		}
		done(nil)
	})
}
