//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

type dshLegacyFile struct {
	written   os.FileInfo
	name      string
	info      os.FileInfo
	raw, next []byte
}

func readDSHLegacyFile(directory, name string) (dshLegacyFile, error) {
	f := dshLegacyFile{name: name}
	_, err := os.Lstat(filepath.Join(directory, name))
	if os.IsNotExist(err) {
		return f, nil
	}
	failure := fmt.Errorf("无法安全读取 DSH 的 %s，请检查文件类型、大小和权限。", name)
	dir, err := os.OpenRoot(directory)
	if err != nil {
		return f, failure
	}
	defer dir.Close()
	f.info, f.raw, err = readDSHRegular(dir, name)
	if err != nil {
		return f, failure
	}
	return f, nil
}

func readDSHRegular(dir *os.Root, name string) (os.FileInfo, []byte, error) {
	const limit = 1 << 20
	f, info := evidence.OpenRegular(dir, name)
	if f == nil {
		return nil, nil, errDSHLegacyChanged
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, nil, errDSHLegacyChanged
	}
	return info, raw, nil
}

func stampDSHDirectory(h hash.Hash, path string, expected os.FileInfo) error {
	f, err := os.Open(path)
	if err != nil {
		return errDSHLegacyChanged
	}
	defer f.Close()
	info, err := f.Stat()
	id, _ := evidence.DirectoryIdentity(f)
	if err != nil || !os.SameFile(expected, info) || id == "" {
		return errDSHLegacyChanged
	}
	fmt.Fprintf(h, "%q %q", path, id)
	return nil
}

// The registration values have already been matched against their links.
// Cut just those tokens so even large numbers, escaping and whitespace in
// unrelated settings survive. JSON pointers disambiguate nested lookalikes.
func (s dshLegacyStatus) cleanLegacyManifest(raw []byte) ([]byte, error) {
	for _, item := range []struct {
		remove bool
		name   string
	}{
		{s.LegacyHostRegistration, dshPlugin},
		{s.LegacyPanelRegistration, dshPanel},
		{s.LegacyBundle, ""},
	} {
		if item.remove {
			var err error
			raw, err = removeDSHRegistration(raw, item.name)
			if err != nil {
				return nil, err
			}
		}
	}
	return raw, nil
}

func removeDSHRegistration(raw []byte, name string) ([]byte, error) {
	errInvalid := errors.New("DSH 的旧版依赖或组合包登记有歧义，请检查 package.json。")
	d := jsontext.NewDecoder(bytes.NewReader(raw))
	var clean []byte
	for {
		start := d.InputOffset()
		token, err := d.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errInvalid
		}
		if token.Kind() != '"' {
			continue
		}
		kind, count := d.StackIndex(d.StackDepth())
		parent := d.StackPointer().Parent()
		if name == "" {
			if kind != '[' || parent != "/dsh/profile/bundles" || token.String() != dshPlugin {
				continue
			}
		} else {
			if kind != '{' || count%2 == 0 || token.String() != name ||
				(parent != "/dependencies" && parent != "/devDependencies" && parent != "/optionalDependencies") {
				continue
			}
			if d.SkipValue() != nil {
				return nil, errInvalid
			}
		}
		if clean != nil {
			return nil, errInvalid
		}
		end := d.InputOffset()
		// start includes the separator preceding this item. The first
		// member instead owns the following comma, if one exists.
		if count == 1 {
			rest := bytes.TrimLeft(raw[end:], " \r\n\t")
			if len(rest) != 0 && rest[0] == ',' {
				end = int64(len(raw) - len(rest) + 1)
			}
		}
		clean = append(bytes.Clone(raw[:start]), raw[end:]...)
	}
	if clean == nil || !jsontext.Value(clean).IsValid() {
		return nil, errInvalid
	}
	return clean, nil
}
