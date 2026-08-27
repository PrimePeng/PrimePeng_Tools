package pluginmanager

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// PluginManifest is the metadata file bundled inside a plugin package
// (e.g. manifest.json at the archive root). The plugin's "name" here is the
// canonical identity used for the binary filename and host manifest key —
// the operator no longer types it by hand.
type PluginManifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Bin is the binary filename inside the package. Defaults to Name when
	// empty, so a plugin can ship a binary whose file name differs from its
	// logical name.
	Bin         string `json:"bin"`
	Description string `json:"description"`
	// Settings is the optional configuration schema. The host renders a form
	// from it, stores the user's values, and injects them into the plugin
	// subprocess as environment variables at startup.
	Settings []SettingField `json:"settings,omitempty"`
	// SettingsPage, when true, means the plugin ships its OWN settings UI
	// instead of relying on the host-rendered schema form. The host only
	// provides an entry point (a "设置" button that opens an iframe to the
	// plugin's settings route) and a token bridge (the gongju_token cookie)
	// so the plugin page can call the host settings API to persist values.
	// SettingsRoute is the in-plugin route that serves the page; it defaults
	// to "/settings" when empty. The plugin must still declare that route in
	// its Routes() (typically Public: true) so the host mounts it.
	SettingsPage  bool   `json:"settings_page,omitempty"`
	SettingsRoute string `json:"settings_route,omitempty"`
}

// DefaultSettingsRoute is used when a plugin enables SettingsPage but does
// not specify a SettingsRoute.
const DefaultSettingsRoute = "/settings"

// SettingField describes one configurable item in a plugin's settings page.
// The host owns storage and injection; the plugin only consumes the value
// (via GONGJU_PLUGIN_SETTINGS / PLUGIN_SETTING_<KEY> env vars).
//
// The host renders a standardized settings page from these fields. Supported
// types: text | password | textarea | number | boolean | select. The optional
// Group clusters fields into collapsible sections on the page; Options lists
// the selectable values for a "select" field.
type SettingField struct {
	Key        string   `json:"key"`                  // stable identifier, also the env var suffix
	Label      string   `json:"label"`                // human label shown in the form
	Type       string   `json:"type"`                 // text | password | textarea | number | boolean | select
	Group      string   `json:"group,omitempty"`      // section this field belongs to on the host page
	Required   bool     `json:"required"`             // non-empty enforced on save
	Secret     bool     `json:"secret"`               // mask the value in the UI (e.g. cookie/token)
	Help       string   `json:"help,omitempty"`       // helper text under the control
	Placeholder string  `json:"placeholder,omitempty"` // gray hint inside the control
	Default    string   `json:"default,omitempty"`    // initial value when none stored
	Options    []string `json:"options,omitempty"`    // choices for a "select" field
}

// detectArchive sniffs the upload magic bytes to decide how to extract it.
func detectArchive(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	magic := make([]byte, 4)
	n, _ := f.Read(magic)
	if n >= 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		return "tgz"
	}
	if n >= 4 && magic[0] == 'P' && magic[1] == 'K' && magic[2] == 0x03 && magic[3] == 0x04 {
		return "zip"
	}
	return "unknown"
}

// extractArchive unpacks a zip or tar.gz upload into dest. Both paths guard
// against path traversal (zip-slip) and skip symlinks / special files.
func extractArchive(src, dest string) error {
	switch detectArchive(src) {
	case "zip":
		return extractZip(src, dest)
	case "tgz":
		return extractTarGz(src, dest)
	default:
		return fmt.Errorf("不支持的安装包格式，请上传包含 manifest.json 的 .zip 或 .tar.gz 压缩包")
	}
}

func extractZip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, zf := range r.File {
		if err := extractZipItem(zf, dest); err != nil {
			return err
		}
	}
	return nil
}

func extractZipItem(zf *zip.File, dest string) error {
	target := filepath.Join(dest, zf.Name)
	if !within(dest, target) {
		return fmt.Errorf("压缩包含非法路径: %s", zf.Name)
	}
	if zf.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if zf.FileInfo().Mode()&os.ModeSymlink != 0 {
		return nil // skip symlinks entirely
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, rc); err != nil {
		return err
	}
	// Restore the unix mode stored in the zip's external attributes (Go's
	// reader does not apply it automatically).
	if zf.ExternalAttrs != 0 {
		mode := os.FileMode(zf.ExternalAttrs>>16) & 0o7777
		if mode != 0 {
			_ = os.Chmod(target, mode)
		}
	}
	return nil
}

func extractTarGz(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, hdr.Name)
		if !within(dest, target) {
			return fmt.Errorf("压缩包含非法路径: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		default:
			// skip symlinks, devices, etc.
		}
	}
	return nil
}

// findFile walks root and returns the first regular file whose base name
// matches base. This tolerates the package laying files out in subfolders.
func findFile(root, base string) (string, bool) {
	found := ""
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if filepath.Base(p) == base {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	if found == "" {
		return "", false
	}
	return found, true
}

// within reports whether target stays inside base (zip-slip guard).
func within(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	return target == base || strings.HasPrefix(target, base+string(os.PathSeparator))
}

// copyFile copies src to dst preserving nothing but content, then forces the
// executable bit so the plugin can be launched regardless of archive mode.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0o755)
}

// readPluginManifest locates and parses manifest.json inside an extracted
// package directory.
func readPluginManifest(root string) (*PluginManifest, error) {
	path, ok := findFile(root, "manifest.json")
	if !ok {
		return nil, fmt.Errorf("压缩包内未找到 manifest.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pm PluginManifest
	if err := json.Unmarshal(raw, &pm); err != nil {
		return nil, fmt.Errorf("manifest.json 解析失败: %w", err)
	}
	return &pm, nil
}
