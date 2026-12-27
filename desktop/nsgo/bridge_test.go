package main

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	webui "github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo/core"
)

func TestBundledPage(t *testing.T) {
	serve := webui.Assets(fstest.MapFS{
		"index.html":       {Data: []byte("editor")},
		"assets/app.js":    {Data: []byte("script")},
		"preferences.json": {Data: []byte("private")},
	})
	get := func(url string) *core.WebSchemeResponse {
		return serve(&core.WebSchemeRequest{URL: url, Method: "GET"})
	}
	page := get(webui.StartPage)
	if page == nil || string(page.Body) != "editor" || page.Header("Content-Security-Policy") == "" {
		t.Fatal("missing protected page")
	}
	if js := get(webui.Origin + "/assets/app.js?v=2"); js == nil || !strings.Contains(js.Header("Content-Type"), "javascript") {
		t.Fatal("missing JavaScript module")
	}
	for _, url := range []string{"https://localhost/index.html", "workflow://other/index.html", webui.Origin + "/preferences.json", webui.Origin + "/assets/%2e%2e/index.html"} {
		if get(url) != nil {
			t.Errorf("unexpected resource: %s", url)
		}
	}
}

func testBridge(t *testing.T) (*bridge, *[]webReply) {
	h := &host{out: make(chan any, 2), pending: make(map[uint64]reply)}
	var replies []webReply
	b := &bridge{host: h, post: func(text string) {
		var r webReply
		if err := json.Unmarshal([]byte(text), &r); err != nil {
			t.Fatal(err)
		}
		replies = append(replies, r)
	}}
	return b, &replies
}

func TestPrivateDialogAndOutOfOrderReplies(t *testing.T) {
	b, replies := testBridge(t)
	h := b.host
	b.message(`{"id":"a","cmd":"choose_project","args":{},"dialog":7,"result":"/fake"}`)
	b.message(`{"id":"b","cmd":"live_runs","args":{}}`)
	a := (<-h.out).(hostRequest)
	next := (<-h.out).(hostRequest)
	if a.Cmd != "choose_project" || a.ID == next.ID || string(a.Args) != "{}" {
		t.Fatal(a)
	}
	var respond func(any, error)
	h.dialog = func(d dialogRequest, done func(any, error)) { respond = done }
	input := `{"dialog":7,"kind":"folder"}
{"id":2,"result":"` + strings.Repeat("x", 100000) + `"}
`
	readMessages(strings.NewReader(input), h.receive)
	if len(*replies) != 1 || (*replies)[0].ID != "b" || len((*replies)[0].Result) != 100002 {
		t.Fatal("large reply was lost while picking a folder")
	}
	respond(nil, nil)
	if r := (<-h.out).(dialogReply); r.Dialog != 7 || r.Result != nil {
		t.Fatal(r)
	}
	h.disconnect()
	if len(*replies) != 2 || (*replies)[1].ID != "a" || (*replies)[1].Error != disconnected {
		t.Fatal("missing disconnect error")
	}
}

func TestQuitRequiresFreshSaveAndHostApproval(t *testing.T) {
	b, replies := testBridge(t)
	var exits []bool
	begin := func(id string) {
		b.closing = &quitAttempt{id: id, done: func(exit bool) { exits = append(exits, exit) }}
	}
	begin("one")
	b.message(`{"id":"1","cmd":"prepare_quit","args":{}}`)
	b.message(`{"id":"2","cmd":"workflow_close_result","args":{"id":"old","saved":true}}`)
	b.message(`{"id":"3","cmd":"workflow_close_result","args":{"id":"one","saved":false}}`)
	if len(exits) != 1 || exits[0] || len(b.host.out) > 0 || (*replies)[0].Error == "" {
		t.Fatal("quit without save")
	}
	for _, answer := range []string{"false", "true"} {
		begin(answer)
		ack := `{"id":"4","cmd":"workflow_close_result","args":{"id":"` + answer + `","saved":true}}`
		b.message(ack)
		b.message(ack)
		if len(b.host.out) != 1 {
			t.Fatal("duplicate stop request")
		}
		req := (<-b.host.out).(hostRequest)
		if req.Cmd != "prepare_quit" {
			t.Fatal(req)
		}
		b.host.receive(hostMessage{ID: req.ID, Result: json.RawMessage(answer)})
		if exits[len(exits)-1] != (answer == "true") || b.closing != nil {
			t.Fatal(exits)
		}
	}
}
