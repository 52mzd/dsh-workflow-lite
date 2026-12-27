//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import "context"

// VisitBatch lives inside one authorization check for the native history
// panel. Repeated visits to one session must see the same immutable log.
type VisitBatch struct {
	logs  *DialogueReader
	root  string
	files map[string]*dialogueLog
}

func (logs *DialogueReader) Batch(root string) *VisitBatch {
	return &VisitBatch{logs: logs, root: root, files: make(map[string]*dialogueLog)}
}

func (b *VisitBatch) ReadVisitAt(ctx context.Context, version *LogVersion, root, key, task string, at, until int64, initial bool) ([]Message, bool) {
	if root != b.root || ctx.Err() != nil || at <= 0 || until < at || task == "" {
		return nil, false
	}
	read := VisitRead{Logs: b.logs, Automatic: true}
	c, ok := b.files[key]
	if !ok {
		if len(b.files) >= DialogueFileLimit {
			return nil, false
		}
		// Optional excerpts must not force a rescan of an oversized file.
		c = read.load(ctx, root, key, version)
		b.files[key] = c
	}
	return read.visit(c, task, at, until, initial)
}
