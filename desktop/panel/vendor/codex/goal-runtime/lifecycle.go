package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A crash may leave a progress marker. Only reconcile may clear that marker,
// and only after matching the original bytes or the completed operation.
func transition(s doc, progress string, action func(doc)) {
	s["beforeDigest"] = sha(read(filepath.Join(root, str(s["taskRef"]), "task.json")))
	delete(s, "candidateDigest")
	s["phase"] = progress
	save(s)
	defer func() {
		if failure := recover(); failure != nil {
			s["phase"], s["interrupted"] = "uncertain", progress
			save(s)
			panic(failure)
		}
	}()
	action(s)
	save(s)
}

var (
	lifecycleKey  = regexp.MustCompile(`\b(after_finish|after_archive)\b`)
	emptyHooks    = regexp.MustCompile(`^\s*(after_finish|after_archive):\s*\[\s*\]\s*(#.*)?$`)
	commitKey     = regexp.MustCompile(`\bsession_auto_commit\b`)
	autoCommit    = regexp.MustCompile(`(?i)^\s*["']?session_auto_commit["']?\s*:\s*["']?true["']?\s*(#.*)?$`)
	archivePrefix = regexp.MustCompile(`^\.specrune/tasks/archive/\d{4}-\d{2}/$`)
	gitObjectID   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

func checkConfigPolicy(name, allowed *regexp.Regexp, reason string) {
	config := safe(filepath.Join(spec, "config.yaml"))
	if !exists(config) {
		return
	}
	for _, line := range strings.Split(string(read(config)), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && name.MatchString(line) {
			require(allowed.MatchString(line), reason)
		}
	}
}

func denyCustomHooks() {
	// A partial worktree cannot safely run arbitrary project lifecycle hooks.
	checkConfigPolicy(lifecycleKey, emptyHooks, "custom lifecycle hooks require project-specific review")
}

func sessionPointer() string {
	return filepath.Join(runtimeDir, "sessions", key+".json")
}

func taskCache(ref string) string {
	return safe(filepath.Join(runtimeDir, "tasks", filepath.Base(ref), "body.md"))
}

// Validate every path, including ignored files and empty directories. A
// symlink below the task must not become an input to the staging worktree.
func walkTask(folder string, visit func(string)) {
	check(filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		safe(path)
		if !entry.IsDir() {
			require(entry.Type().IsRegular(), "unsafe task file")
			if visit != nil {
				visit(path)
			}
		}
		return nil
	}))
}

// Keep publication anchored to the inspected directory. A renamed or
// substituted pathname cannot redirect the atomic rename into another task.
func publishMetadata(folder string, instance any, before, after []byte) {
	dir := must(os.OpenRoot(safe(folder)))
	defer dir.Close()
	fd := must(dir.Open("."))
	defer fd.Close()
	require(equal(dirIdentity(must(fd.Stat())), instance), "task directory replaced during finish")
	const task = "task.json"
	old := must(dir.Lstat(task))
	require(old.Mode().IsRegular() && bytes.Equal(must(dir.ReadFile(task)), before), "task metadata changed during finish")

	var token [12]byte
	must(rand.Read(token[:]))
	name := ".goal-" + hex.EncodeToString(token[:]) + ".tmp"
	file := must(dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600))
	defer dir.Remove(name)
	defer file.Close()
	must(file.Write(after))
	check(file.Chmod(old.Mode().Perm()))
	check(file.Sync())
	check(file.Close())
	require(os.SameFile(old, must(dir.Lstat(task))) && bytes.Equal(must(dir.ReadFile(task)), before),
		"task metadata replaced during publication")
	check(dir.Rename(name, task))
	check(fd.Sync())
}

func finish(s doc) {
	ref := str(s["taskRef"])
	bound(ref, "in_progress")
	folder := filepath.Join(root, ref)
	original := read(filepath.Join(folder, "task.json"))
	require(sha(original) == s["beforeDigest"], "source changed before finish")
	denyCustomHooks()
	pinnedID := s["pin"].(doc)["identity"].(doc)
	out, candidate := stageTask(s)
	obj := decode(candidate)
	require(obj["status"] == "completed" && !empty(obj["completedAt"]) && equal(identity(folder, obj), pinnedID),
		"unexpected task in isolated finish result")
	require(out["completed"] == true && out["previousRef"] == ref && equal(out["bypassed"], []any{}) && empty(out["warnings"]),
		"unexpected finish receipt")
	active(s, false)
	require(review(folder) == s["review"], "review changed while finishing")
	s["candidateDigest"] = sha(candidate)
	save(s)
	bound(ref, "in_progress")
	publishMetadata(folder, pinnedID["dir"], original, candidate)
	pinned, obj := inspect(ref, "completed")
	require(equal(pinned, s["pin"]) && !empty(obj["completedAt"]) && review(folder) == s["review"], "cannot verify finish")
	s["phase"], s["completedAt"] = "finished", obj["completedAt"]
}

// Mirror the CLI's NormalizeTaskRef and ResolveTaskRef rules for other
// sessions. Bare slugs resolve beneath tasks, even with a leading "./".
// Compare directory identity, too, for aliases on case-insensitive filesystems.
func sessionReferences(target any, folder string, current os.FileInfo) bool {
	name := strings.TrimSpace(str(target))
	require(name != "", "invalid session task reference")
	if !filepath.IsAbs(name) {
		name = strings.ReplaceAll(name, "\\", "/")
		for strings.HasPrefix(name, "./") {
			name = name[2:]
		}
		if strings.HasPrefix(name, "tasks/") {
			name = ".specrune/" + name
		}
		if !filepath.IsAbs(name) {
			base := tasks
			if strings.HasPrefix(name, ".specrune/") {
				base = root
			}
			name = filepath.Join(base, filepath.FromSlash(name))
		}
	}
	if filepath.Clean(name) == folder {
		return true
	}
	other, err := os.Stat(name)
	if os.IsNotExist(err) {
		return false
	}
	check(err)
	return os.SameFile(current, other)
}

func preArchive(s doc) {
	ref := str(s["taskRef"])
	folder := filepath.Join(root, ref)
	checkConfigPolicy(commitKey, autoCommit, "session_auto_commit does not allow an automatic archive commit")

	// A prior move can be awaiting a user-authorized commit or reconciliation.
	// Advancing HEAD here would consume the first-parent edge it must prove.
	own := filepath.Base(receipt(thread))
	for _, entry := range must(os.ReadDir(safe(stateDir))) {
		if entry.Name() == own || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		other := decode(read(filepath.Join(stateDir, entry.Name())))
		pending := other["phase"] == "archiving" ||
			(other["phase"] == "uncertain" && other["interrupted"] == "archiving")
		require(!pending, "another archive requires recovery before advancing HEAD")
	}

	// Archiving a shared task would silently detach another session.
	sessions := safe(filepath.Join(runtimeDir, "sessions"))
	current := must(os.Stat(safe(folder)))
	for _, entry := range must(os.ReadDir(sessions)) {
		if entry.Name() == key+".json" || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		target := decode(read(filepath.Join(sessions, entry.Name())))["current_task"]
		if empty(target) {
			continue
		}
		require(!sessionReferences(target, folder, current), "another session still points at this task")
	}
	dest := ".specrune/tasks/archive/" + time.Now().Format("2006-01") + "/" + filepath.Base(ref)
	safe(filepath.Join(root, dest))
	require(git("status", "--porcelain", "--untracked-files=all", "--", dest) == "", "archive destination has pending Git changes")
	require(len(archiveCandidates(ref)) == 0, "existing archive for this task directory")
	require(git("status", "--porcelain", "--untracked-files=all", "--", ref) == "", "commit task evidence first")
	require(git("ls-files", "-u") == "", "unresolved index conflicts")
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		require(!exists(git("rev-parse", "--git-path", marker)), "Git operation in progress")
	}
	walkTask(folder, nil)
	head := git("rev-parse", "HEAD")
	files := []string{"review.md", "task.json"}
	if s["pin"].(doc)["documents"].(doc)["mode"] == "local" {
		files = append(files, "prd.md")
	}
	for _, name := range files {
		git("cat-file", "-e", head+":"+ref+"/"+name)
	}
	s["parentCommit"] = head
	s["tree"] = git("rev-parse", head+":"+ref)
}

func validateDestination(ref, dest string) {
	name := filepath.Base(ref)
	prefix, ok := strings.CutSuffix(dest, name)
	require(ok && archivePrefix.MatchString(prefix), "invalid archive destination")
}

func checkMove(s doc) {
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	validateDestination(ref, dest)
	folder := safe(filepath.Join(root, dest))
	require(!exists(filepath.Join(root, ref)) && slices.Equal(archiveCandidates(ref), []string{folder}), "missing or ambiguous archive")
	obj := metadata(folder, "completed")
	require(equal(identity(folder, obj), s["pin"].(doc)["identity"]) && obj["completedAt"] == s["completedAt"] &&
		review(folder) == s["review"] && branch() == obj["branch"], "archive identity or review mismatch")
}

func verifyArchive(s doc) {
	checkMove(s)
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	parent, commit := str(s["parentCommit"]), str(s["commit"])
	require(gitObjectID.MatchString(parent) && gitObjectID.MatchString(commit), "invalid archive commits")
	git("merge-base", "--is-ancestor", commit, "HEAD")
	require(git("rev-list", "--parents", "-1", commit) == commit+" "+parent, "unexpected archive parent")
	paths := strings.Split(strings.TrimSuffix(git("diff", "--name-only", "--no-renames", "-z", parent, commit), "\x00"), "\x00")
	for _, path := range paths {
		require(strings.HasPrefix(path, ref+"/") || strings.HasPrefix(path, dest+"/"), "archive diff includes unexpected paths")
	}
	require(slices.Contains(paths, ref+"/task.json") && slices.Contains(paths, dest+"/task.json"), "archive diff missing task metadata")
	require(git("rev-parse", parent+":"+ref) == s["tree"] && git("rev-parse", commit+":"+dest) == s["tree"] &&
		git("rev-parse", "HEAD:"+dest) == s["tree"], "archived tree differs from the completed task")
	require(git("status", "--porcelain", "--untracked-files=all", "--", ref, dest) == "", "archive not clean")
}

// Only name files tracked by the original tree. In particular, a concurrent
// untracked file in the destination must never be included in this commit.
func commitArchive(s doc) {
	ref, dest := str(s["taskRef"]), str(s["archivedRef"])
	require(git("rev-parse", "HEAD") == s["parentCommit"], "HEAD changed before commit")
	tree := git("ls-tree", "-rz", str(s["tree"]))
	var files, hashes []string
	for _, entry := range strings.Split(strings.TrimSuffix(tree, "\x00"), "\x00") {
		info, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(info)
		require(ok && len(fields) == 3 && fields[1] == "blob" && filepath.IsLocal(name), "invalid archive file")
		path := dest + "/" + name
		stat := must(os.Lstat(safe(filepath.Join(root, path))))
		require(stat.Mode().IsRegular(), "missing or unsafe archive file")
		files = append(files, path)
		hashes = append(hashes, fields[2])
	}
	got := git(append([]string{"hash-object", "--"}, files...)...)
	require(slices.Equal(strings.Fields(got), hashes), "archive content changed before commit")
	git(append([]string{"add", "--intent-to-add", "--"}, files...)...)
	git(append([]string{"commit", "--only", "-m", "chore(task): archive " + filepath.Base(ref), "--", ref}, files...)...)
	s["commit"] = git("rev-parse", "HEAD")
	verifyArchive(s)
	unbound()
	s["phase"] = "archived"
}

func archive(s doc) {
	ref := str(s["taskRef"])
	folder := filepath.Join(root, ref)
	denyCustomHooks()
	pointer := sessionPointer()
	originalPointer := read(pointer)
	cache := taskCache(ref)
	hasCache := exists(cache)
	var cached []byte
	if hasCache {
		cached = read(cache)
	}
	result, candidate := stageTask(s)
	require(result["committed"] == false && empty(result["warnings"]), "unexpected archive receipt")
	dest := str(result["archivedRef"])
	validateDestination(ref, dest)
	require(bytes.Equal(candidate, read(filepath.Join(folder, "task.json"))), "unexpected changes to archived task")
	active(s, true)
	validated := maps.Clone(s)
	preArchive(validated)
	require(equal(validated, s) && bytes.Equal(read(pointer), originalPointer), "workspace changed before archive publication")
	target := safe(filepath.Join(root, dest))
	require(!exists(target), "archive destination occupied")
	check(os.MkdirAll(filepath.Dir(target), 0755))
	s["archivedRef"] = dest
	save(s)
	bound(ref, "completed")
	obj := metadata(folder, "completed")
	require(equal(identity(folder, obj), s["pin"].(doc)["identity"]) &&
		sha(read(filepath.Join(folder, "task.json"))) == s["beforeDigest"], "task replaced before archive")
	require(review(folder) == s["review"] && bytes.Equal(read(pointer), originalPointer), "review or session changed before move")

	// Scope the rename to the project's task root even if its path is moved.
	taskRoot := must(os.OpenRoot(safe(tasks)))
	defer taskRoot.Close()
	require(!exists(safe(target)), "archive destination occupied")
	check(taskRoot.Rename(filepath.Base(ref), filepath.FromSlash(strings.TrimPrefix(dest, ".specrune/tasks/"))))
	checkMove(s)
	require(bytes.Equal(read(pointer), originalPointer), "session changed during move")
	check(os.Remove(pointer))
	if hasCache {
		require(bytes.Equal(read(cache), cached), "cache changed during move")
		check(os.Remove(cache))
	}
	unbound()
	save(s)
	commitArchive(s)
}

// Reconcile only provable state. Never replay an interrupted command or
// synthesize a commit from a partially published archive.
func reconcile(s doc) {
	interrupted := str(s["interrupted"])
	if interrupted == "" {
		interrupted = str(s["phase"])
	}
	ref := str(s["taskRef"])
	folder := filepath.Join(root, ref)
	if exists(folder) && (interrupted == "finishing" || interrupted == "archiving") {
		digest := sha(read(filepath.Join(folder, "task.json")))
		require(review(folder) == s["review"], "review changed during recovery")
		if interrupted == "finishing" && digest == s["candidateDigest"] {
			pinned, obj := inspect(ref, "completed")
			require(equal(pinned, s["pin"]) && !empty(obj["completedAt"]), "finish evidence differs")
			s["completedAt"], s["phase"] = obj["completedAt"], "finished"
		} else {
			require(digest == s["beforeDigest"], "task bytes changed during recovery")
			active(s, interrupted == "archiving")
			if interrupted == "archiving" {
				require(len(archiveCandidates(ref)) == 0 && git("rev-parse", "HEAD") == s["parentCommit"],
					"conflicting archive evidence")
				s["phase"] = "finished"
			} else {
				s["phase"] = "running"
			}
		}
	} else {
		parent := str(s["parentCommit"])
		require(interrupted == "archiving" && str(s["archivedRef"]) != "" && gitObjectID.MatchString(parent),
			"no published archive to reconcile")
		history := strings.Fields(git("rev-list", "--first-parent", "--reverse", parent+"..HEAD"))
		require(len(history) > 0, "no archive commit found. Inspect the move and index without repeating archive")
		s["commit"] = history[0]
		verifyArchive(s)
		unbound()
		s["phase"] = "archived"
	}
	delete(s, "interrupted")
	save(s)
}
