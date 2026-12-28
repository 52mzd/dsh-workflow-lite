package hostkit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Only the hashes of files read from verified archives live in the process.
// Never trust a manifest restored from the writable installation directory.
type fileList map[string]struct {
	sum        [sha256.Size]byte
	size       int64
	executable bool
}

func (files fileList) verify(ctx context.Context, dir string) error {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("安装目录异常，请检查 %s", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	digest := sha256.New()
	buf := make([]byte, 32<<10)
	seen := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Name() == ".DS_Store" && entry.Type().IsRegular() {
			return nil
		}
		rel := filepath.FromSlash(path)
		want, ok := files[rel]
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !ok || !info.Mode().IsRegular() || info.Size() != want.size || (want.executable && runtime.GOOS != "windows" && info.Mode()&0100 == 0) {
			return fmt.Errorf("缓存文件已更改 %s", rel)
		}
		f, err := root.Open(rel)
		if err != nil {
			return err
		}
		digest.Reset()
		_, err = io.CopyBuffer(digest, io.LimitReader(f, want.size+1), buf)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		if !bytes.Equal(digest.Sum(nil), want.sum[:]) {
			return fmt.Errorf("缓存文件已更改 %s", rel)
		}
		seen++
		return nil
	})
	if err == nil && seen != len(files) {
		return errors.New("安装文件缺失")
	}
	return err
}

// Publish a complete installation in a single rename. A concurrent caller
// may have published the same release first. Never replace a running CLI.
func materialize(ctx context.Context, archive []byte, dest, name, cli string) (fileList, error) {
	files := make(fileList)
	if _, err := os.Lstat(dest); err == nil {
		if err := files.extract(ctx, archive, nil, name, cli); err != nil {
			return nil, err
		}
		return files, files.verify(ctx, dest)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	cache := filepath.Dir(dest)
	if err := os.MkdirAll(cache, 0700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(cache, ".stage-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	root, err := os.OpenRoot(stage)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(files.extract(ctx, archive, root, name, cli), root.Close()); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.Rename(stage, dest); err != nil {
		if _, statErr := os.Lstat(dest); statErr != nil {
			return nil, err
		}
		return files, files.verify(ctx, dest)
	}
	return files, nil
}

// Accept only ordinary package/ files. A nil stage computes the trusted file
// list for an existing installation without writing another copy.
func (files fileList) extract(ctx context.Context, archive []byte, stage *os.Root, name, cli string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var limit int64 = 20 << 20
	if name == "pnpm" {
		limit = 32 << 20
	}
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		total += h.Size
		rel, ok := strings.CutPrefix(h.Name, "package/")
		if h.Typeflag != tar.TypeReg || !ok || !fs.ValidPath(rel) || rel == "." || strings.ContainsAny(rel, "\\:") || !filepath.IsLocal(rel) || total > limit || len(files) >= 512 {
			return errors.New("宿主安装包结构不受支持")
		}
		if err := files.add(stage, filepath.FromSlash(rel), tr, h.Size, h.Mode&0111 != 0); err != nil {
			return err
		}
	}
	// Only installed bridges need a CLI record. The private Goal driver
	// shares the DSH package name but must retain its original contents.
	if _, ok := release.DSH[name]; ok && cli != "" {
		state, _ := json.Marshal(map[string]string{"cliPath": cli})
		if err := files.add(stage, "specrune-install.json", bytes.NewReader(state), int64(len(state)), false); err != nil {
			return err
		}
	}
	if files["package.json"].size == 0 || files["LICENSE"].size == 0 {
		return errors.New("缺少安装包清单或许可")
	}
	if name == "pnpm" {
		if files[filepath.Join("bin", "pnpm.mjs")].size == 0 {
			return errors.New("内置 pnpm 缺少启动文件")
		}
		// Windows ships a native launcher beside the application resources.
		if runtime.GOOS == "windows" {
			return nil
		}
		// The launcher is verified alongside the package on every use. Only
		// the child receives these paths, with no system PATH modification.
		launcher := filepath.Join("launcher", "pnpm")
		body := "#!/bin/sh\nexec \"$WORKFLOW_LITE_NODE\" \"$WORKFLOW_LITE_PNPM\" \"$@\"\n"
		return files.add(stage, launcher, strings.NewReader(body), int64(len(body)), true)
	}
	return nil
}

func (files fileList) add(stage *os.Root, rel string, data io.Reader, size int64, executable bool) error {
	file, exists := files[rel]
	if exists {
		return errors.New("安装包文件重名")
	}
	h := sha256.New()
	var dest io.Writer = h
	var out *os.File
	if stage != nil {
		if err := stage.MkdirAll(filepath.Dir(rel), 0700); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		if executable {
			mode = 0700
		}
		f, err := stage.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		out = f
		dest = io.MultiWriter(h, out)
	}
	_, err := io.CopyN(dest, data, size)
	if out != nil {
		err = errors.Join(err, out.Close())
	}
	if err != nil {
		return err
	}
	file.size, file.executable = size, executable
	h.Sum(file.sum[:0])
	files[rel] = file
	return nil
}
