//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	_ "modernc.org/sqlite"
)

// Only consult the local client store, never a path in a project or a
// session pointer. Opening with mode=ro prevents creation of a missing DB.
func openCodePath() string {
	base := home("XDG_DATA_HOME", ".local/share")
	if !filepath.IsAbs(base) {
		return ""
	}
	return filepath.Join(base, "opencode", "opencode.db")
}

func openCodeDB(workspace string) (*sql.DB, os.FileInfo, error) {
	path := openCodePath()
	if path == "" || (workspace != "" && inside(canonical(workspace), path)) {
		return nil, nil, ErrSessionUnknown
	}
	dir := filepath.Dir(path)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil, nil, ErrSessionUnknown
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	var stamp os.FileInfo
	var wal, shm bool
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		name := filepath.Base(path) + suffix
		if _, err := root.Lstat(name); suffix != "" && os.IsNotExist(err) {
			continue
		}
		f, st := OpenRegular(root, name)
		if f == nil {
			return nil, nil, ErrSessionUnknown
		}
		f.Close()
		switch suffix {
		case "":
			stamp = st
		case "-wal":
			wal = true
		case "-shm":
			shm = true
		case "-journal":
			return nil, nil, ErrSessionBusy
		}
	}
	if wal != shm {
		return nil, nil, ErrSessionBusy
	}
	name := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		if len(filepath.VolumeName(path)) != 2 {
			return nil, nil, ErrSessionUnknown
		}
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)"}
	// Reading a closed WAL database must not create sidecars in the user's
	// profile. If a writer is present, retain normal snapshot isolation.
	if !wal {
		u.RawQuery += "&immutable=1"
	}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	return db, stamp, nil
}

// Both the latest row and its state come from one read snapshot. A new
// process can report idle while the original client is still streaming.
const openCodeTurnSQL = `SELECT s.id, s.directory, s.time_created, m.id,
 max(m.time_created,m.time_updated),
 coalesce(json_extract(m.data,'$.time.completed'),0),
 coalesce(json_extract(m.data,'$.role'),''),
 coalesce(json_extract(m.data,'$.finish'),''),
 coalesce(json_extract(m.data,'$.path.cwd'),''),
 json_extract(m.data,'$.error') is null, s.time_compacting is null, 1, 1
 FROM session s JOIN message m ON m.id=(
  SELECT id FROM message WHERE session_id=s.id ORDER BY time_created DESC,id DESC LIMIT 1)
 WHERE m.session_id=s.id AND s.parent_id IS NULL AND s.time_archived IS NULL AND s.revert IS NULL`

// v2 records busy/idle independently of its message stream. 'idle' and
// metadata changes are separate entries, so select the last real turn.
// On first dispatch time_suspended may be set slightly after time_busy.
// Require actual newer message activity before treating it as live.
const openCodeTurnV2 = `SELECT s.id, s.directory, s.time_created, m.id,
 max(m.time_created,m.time_updated),
 coalesce(json_extract(m.data,'$.time.completed'),0),m.type,
 coalesce(json_extract(m.data,'$.finish'),''),s.directory,
 json_extract(m.data,'$.error') is null,
 coalesce(s.time_compacting IS NULL AND s.time_suspended IS NULL
  AND s.idle_outcome='succeeded' AND s.time_idle>=s.time_busy
  AND s.time_idle>=json_extract(m.data,'$.time.completed'),0),
 coalesce(s.time_busy>coalesce(s.time_idle,0)
  AND max(m.time_created,m.time_updated)>=coalesce(s.time_suspended,0),0), 2
 FROM session_v2 s JOIN session_message m ON m.id=(
  SELECT id FROM session_message WHERE session_id=s.id AND type IN ('user','assistant') ORDER BY seq DESC LIMIT 1)
 WHERE m.session_id=s.id AND s.parent_id IS NULL AND s.time_archived IS NULL AND s.revert IS NULL`

type openCodeQueries struct{ turns, parts string }
type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Detect the actual local store, independent of which CLI is on PATH.
// When both generations exist, never choose between two copies of an ID.
func openCodeQueriesFor(ctx context.Context, db rowQuery, id string) (openCodeQueries, error) {
	var v1, v2 bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='session'),
 EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='session_v2')`).Scan(&v1, &v2)
	if err != nil {
		return openCodeQueries{}, err
	}
	if v1 && v2 {
		if id == "" {
			return openCodeQueries{turns: openCodeTurnSQL + " AND s.time_updated>=?1 UNION ALL " + openCodeTurnV2}, nil
		}
		err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM session WHERE id=?1),EXISTS(SELECT 1 FROM session_v2 WHERE id=?1)`, id).Scan(&v1, &v2)
		if err != nil {
			return openCodeQueries{}, err
		}
	}
	if v1 == v2 {
		return openCodeQueries{}, ErrSessionUnknown
	}
	if v2 {
		return openCodeQueries{openCodeTurnV2, openCodePartsV2}, nil
	}
	return openCodeQueries{openCodeTurnSQL, openCodeParts}, nil
}

func scanOpenCodeTurn(row interface{ Scan(...any) error }) (storedTurn, error) {
	var s storedTurn
	var role, finish, cwd string
	var noError, ready, live bool
	err := row.Scan(&s.id, &s.cwd, &s.created, &s.message, &s.latest, &s.completed, &role, &finish, &cwd, &noError, &ready, &live, &s.store)
	if err != nil || !openCodeID.MatchString(s.id) || !filepath.IsAbs(s.cwd) || s.created <= 0 || s.message == "" || s.latest < s.created {
		return storedTurn{}, ErrSessionUnknown
	}
	if role == "assistant" && cwd != "" && filepath.Clean(cwd) != filepath.Clean(s.cwd) && !sessionDirectory(s.cwd, cwd) {
		return storedTurn{}, ErrSessionUnknown
	}
	s.done = ready && noError && role == "assistant" && cwd != "" && finish == "stop" && s.completed >= s.created
	s.active = live && noError && (role == "user" || role == "assistant" && (s.completed == 0 || finish == "tool-calls"))
	return s, nil
}

func openCodeSession(db *sql.DB, id string) (storedTurn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	queries, err := openCodeQueriesFor(ctx, db, id)
	if err != nil {
		return storedTurn{}, err
	}
	return scanOpenCodeTurn(db.QueryRowContext(ctx, queries.turns+" AND s.id=?", id))
}
