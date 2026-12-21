package workflow

import "slices"

// History stores a bounded stack of independent snapshots for each direction.
// Its zero value is ready to use. Push once before a user action, grouping
// intermediate events such as the moves in a single drag.
type History struct {
	past, future []Document
}

const historyLimit = 100

func (h *History) Push(d Document) {
	if len(h.past) == historyLimit {
		h.past = slices.Delete(h.past, 0, 1)
	}
	h.past = append(h.past, d.Clone())
	h.future = nil
}

func (h *History) CanUndo() bool         { return len(h.past) != 0 }
func (h *History) CanRedo() bool         { return len(h.future) != 0 }
func (h *History) Clear()                { *h = History{} }
func (h *History) Undo(d *Document) bool { return restore(d, &h.past, &h.future) }
func (h *History) Redo(d *Document) bool { return restore(d, &h.future, &h.past) }

func restore(d *Document, from, to *[]Document) bool {
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, d.Clone())
	i := len(*from) - 1
	*d = (*from)[i]
	(*from)[i] = Document{}
	*from = (*from)[:i]
	return true
}
