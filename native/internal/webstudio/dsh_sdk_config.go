//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var sdkPackageName = regexp.MustCompile(`^(@[a-zA-Z0-9._-]+/)?[a-zA-Z0-9_-][a-zA-Z0-9._-]*$`)

// Even --dump-config initializes the profile and rewrites cordis.yml.
// Compose from the selected client's bundled defaults and a private copy
// of just the user's declarative inputs. Never boot an SDK with these data,
// project links back to the live profile, or copy the session store.
func snapshotSDKConfig(home, dest string) error {
	const profile = "profiles/sdk"
	files, remaining := 256, int64(4<<20)
	copyFile := func(base, rel string) ([]byte, error) {
		if files == 0 || !filepath.IsLocal(rel) {
			return nil, errSDKDefaults
		}
		files--
		src := filepath.Join(home, base)
		info, err := os.Lstat(filepath.Join(src, rel))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
			return nil, errSDKDefaults
		}
		f, err := os.OpenInRoot(src, rel)
		if err != nil {
			return nil, errSDKDefaults
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, remaining+1))
		remaining -= int64(len(data))
		dst := filepath.Join(dest, base, rel)
		if err != nil || remaining < 0 || os.MkdirAll(filepath.Dir(dst), 0700) != nil || os.WriteFile(dst, data, 0600) != nil {
			return nil, errSDKDefaults
		}
		return data, nil
	}
	for _, rel := range []string{"cordis.patch.yml", profile + "/cordis.patch.yml", profile + "/compatibility.json"} {
		if _, err := copyFile("", rel); err != nil {
			return err
		}
	}
	raw, err := copyFile("", profile+"/package.json")
	if err != nil || raw == nil {
		return err
	}
	var manifest struct {
		DSH struct{ Profile struct{ Bundles []string } }
	}
	if json.Unmarshal(raw, &manifest) != nil {
		return errSDKDefaults
	}
	// A profile-local package may itself be a pnpm link. Open the package
	// as its own root, so patch paths cannot escape that directory.
	for _, name := range manifest.DSH.Profile.Bundles {
		if !sdkPackageName.MatchString(name) || !filepath.IsLocal(name) {
			return errSDKDefaults
		}
		dir := filepath.Join(profile, "node_modules", name)
		raw, err := copyFile(dir, "package.json")
		if err != nil {
			return err
		}
		if raw == nil { // Built-in bundles are resolved from the chosen CLI.
			continue
		}
		var pkg struct {
			DSH struct {
				Bundle struct{ Patch json.RawMessage }
			}
		}
		if json.Unmarshal(raw, &pkg) != nil {
			return errSDKDefaults
		}
		var patches []string
		if json.Unmarshal(pkg.DSH.Bundle.Patch, &patches) != nil {
			var file string
			if json.Unmarshal(pkg.DSH.Bundle.Patch, &file) != nil {
				return errSDKDefaults
			}
			patches = []string{file}
		}
		for _, patch := range patches {
			if _, err := copyFile(dir, patch); err != nil {
				return err
			}
		}
	}
	return nil
}
