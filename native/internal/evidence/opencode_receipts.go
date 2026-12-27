//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

// Never parse a truncated prefix as a successful command. For an oversized
// input, look for a possible task switch anywhere in the command in SQLite.
// Only those candidates survive the filter, with NULL as a private boundary.
const openCodeCommand = `CASE WHEN octet_length(json_extract(p.data,'$.state.input.command')) <= 4096
 THEN json_extract(p.data,'$.state.input.command') END`

// Keep the long-command hint in sync with relaySwitchHint. Normalize the
// entire value inside SQLite, including quotes, newlines and backslashes.
const openCodeCommandFilter = ` AND json_type(p.data,'$.state.input.command')='text'
 AND (octet_length(json_extract(p.data,'$.state.input.command')) BETWEEN 1 AND 4096
  OR EXISTS (
   SELECT 1 FROM (
    SELECT lower(replace(replace(replace(replace(json_extract(p.data,'$.state.input.command'),
     char(39),''),char(34),''),char(10),''),char(92),'')) AS hint LIMIT 1
   ) WHERE instr(hint,'specrune') > 0 AND instr(hint,'task') > 0
     AND (instr(hint,'start') > 0 OR instr(hint,'create') > 0)))`

// Test the outcome in SELECT, not WHERE. A failed assistant message or
// interrupted tool can have already switched the session to another task.
const openCodeSuccess = `json_extract(m.data,'$.error') IS NULL
 AND json_extract(p.data,'$.state.status') IS 'completed'
 AND json_type(p.data,'$.state.metadata.exit') IS 'integer' AND json_extract(p.data,'$.state.metadata.exit')=0`

const openCodeParts = `SELECT p.message_id,coalesce(json_extract(p.data,'$.callID'),''),json_extract(p.data,'$.tool'),
 ` + openCodeCommand + `, ` + openCodeSuccess + `,
 substr(json_extract(p.data,'$.state.output'),1,512),
 p.time_created,
 CASE WHEN json_type(p.data,'$.state.time.end')='integer' THEN json_extract(p.data,'$.state.time.end') ELSE 0 END,
 coalesce(json_extract(m.data,'$.path.cwd'),''),
 coalesce(json_extract(p.data,'$.state.input.cwd'),json_extract(m.data,'$.path.cwd'),''),
 coalesce(json_extract(p.data,'$.state.input.workdir'),json_extract(m.data,'$.path.cwd'),'')
 FROM part p JOIN message m ON m.id=p.message_id
 WHERE p.session_id=? AND m.session_id=p.session_id
 AND json_extract(m.data,'$.role')='assistant'
 AND json_extract(p.data,'$.type')='tool'
 AND json_extract(p.data,'$.tool') IN ('bash','powershell')
 ` + openCodeCommandFilter + `
 ORDER BY p.time_created DESC,p.id DESC LIMIT ?`

const openCodePartsV2 = `SELECT p.message_id,
 CASE WHEN p.call_id=json_extract(p.data,'$.id') THEN p.call_id ELSE '' END,json_extract(p.data,'$.name'),
 ` + openCodeCommand + `, ` + openCodeSuccess + `,
 (SELECT substr(json_extract(b.value,'$.text'),1,512)
  FROM json_each(p.data,'$.state.content') b
  WHERE json_extract(b.value,'$.type')='text' AND trim(json_extract(b.value,'$.text')) NOT LIKE '<tool-repair>%'
  LIMIT 1),
 p.time_created,
 CASE WHEN json_type(p.data,'$.time.completed')='integer' THEN json_extract(p.data,'$.time.completed') ELSE 0 END,s.directory,
 coalesce(json_extract(p.data,'$.state.input.cwd'),s.directory),
 coalesce(json_extract(p.data,'$.state.input.workdir'),s.directory)
 FROM session_part p JOIN session_message m ON m.id=p.message_id JOIN session_v2 s ON s.id=p.session_id
 WHERE p.session_id=? AND m.session_id=p.session_id AND m.type='assistant'
 AND p.type='tool'
 AND json_extract(p.data,'$.name') IN ('shell','bash','powershell')
 ` + openCodeCommandFilter + `
 ORDER BY p.time_created DESC,p.ordinal DESC LIMIT ?`

func readOpenCodeLog(ctx context.Context, q Query, prev *relayLog) *relayLog {
	if !openCodeID.MatchString(q.Session) {
		return nil
	}
	db, stamp, err := openCodeDB(q.Root)
	if err != nil {
		return nil
	}
	defer db.Close()
	wal, _ := os.Lstat(openCodePath() + "-wal")
	sameWal := func(other os.FileInfo) bool { return wal == nil && other == nil || wal != nil && unchanged(wal, other) }
	if prev != nil && unchanged(stamp, prev.file.stamp) && sameWal(prev.wal) && relayWorkspace(q.Root, prev.cwd) {
		return prev
	}
	ctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil
	}
	defer tx.Rollback()
	queries, err := openCodeQueriesFor(ctx, tx, q.Session)
	if err != nil {
		return nil
	}
	turn, err := scanOpenCodeTurn(tx.QueryRowContext(ctx, queries.turns+" AND s.id=?", q.Session))
	if err != nil || !relayWorkspace(q.Root, turn.cwd) {
		return nil
	}
	rows, err := tx.QueryContext(ctx, queries.parts, q.Session, receiptLimit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	l := &relayLog{file: LogVersion{stamp: stamp}, wal: wal, cwd: turn.cwd, started: turn.created}
	seen := make(map[[2]string]bool)
	var nextSwitch int64
	for len(l.events) < receiptLimit && rows.Next() {
		var msg, id, tool, cwd, inputCwd, workdir string
		var raw, output *string
		var success bool
		var requested, completed int64
		if err := rows.Scan(&msg, &id, &tool, &raw, &success, &output, &requested, &completed, &cwd, &inputCwd, &workdir); err != nil || requested < l.started {
			continue
		}
		cmd := foreignTaskSwitch
		if raw != nil {
			cmd = relayCommand(q, cwd, tool, *raw)
		}
		key := [2]string{msg, id}
		// Rows arrive newest first. A delayed result that spans another
		// switch cannot claim that later interval, even on a zero exit.
		verified := success && cmd != foreignTaskSwitch && msg != "" && id != "" && !seen[key] &&
			completed >= requested && (nextSwitch == 0 || completed < nextSwitch || completed == requested) &&
			output != nil && strings.TrimSpace(*output) != "" && !client.MissingStep(*output) &&
			(cwd == turn.cwd || sessionDirectory(turn.cwd, cwd)) &&
			(inputCwd == cwd || sessionDirectory(cwd, inputCwd)) &&
			(workdir == cwd || sessionDirectory(cwd, workdir))
		seen[key] = true
		if verified {
			l.add(cmd, completed, true)
		}
		if _, switches := boundary(cmd); switches {
			nextSwitch = requested
			if (!verified || requested < completed) && len(l.events) < receiptLimit {
				l.add(cmd, requested, false)
			}
		}
	}
	if rows.Err() != nil {
		return nil
	}
	// The limited query is newest-first. Keep execution order for ties.
	slices.Reverse(l.events)
	slices.SortStableFunc(l.events, func(a, b Event) int { return cmp.Compare(a.At, b.At) })
	return l
}
