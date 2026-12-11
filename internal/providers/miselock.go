package providers

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// MiseLock is a mise lockfile (`mise.lock`) split into one block per tool: the `[[tools.NAME]]`
// entries and their `[tools.NAME."platforms.P"]` tables (ADR 0060). Umbra embeds the lock
// that `scripts/mise-lock.sh` makes for manifests/mise.toml and copies a tool's block into
// the user's global lockfile before `mise install --locked`, so the install needs no GitHub
// API. Only the layout `mise lock` writes is read: a preamble, then tables.
type MiseLock struct {
	preamble []string
	blocks   []lockBlock
	sidecars map[string]map[string][]byte // tool -> path relative to the lockfile's directory -> content
}

type lockBlock struct {
	tool  string // "" for a table that is not under [tools]
	lines []string
}

// ParseMiseLock splits a lockfile into its preamble and per-tool blocks.
func ParseMiseLock(b []byte) (*MiseLock, error) {
	l := &MiseLock{}
	cur := -1
	for n, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			tool, err := lockTableTool(t)
			if err != nil {
				return nil, fmt.Errorf("mise.lock line %d: %w", n+1, err)
			}
			if cur < 0 || tool == "" || l.blocks[cur].tool != tool {
				l.blocks = append(l.blocks, lockBlock{tool: tool})
				cur = len(l.blocks) - 1
			}
		}
		if cur < 0 {
			l.preamble = append(l.preamble, line)
		} else {
			l.blocks[cur].lines = append(l.blocks[cur].lines, line)
		}
	}
	return l, nil
}

// LoadMiseLock parses the lockfile at lockPath in fsys and reads the sidecar files of every
// tool with an `aube` entry: all files under the entry's `path` directory, which is relative
// to the lockfile's directory. It fails when such a directory is missing or empty.
func LoadMiseLock(fsys fs.FS, lockPath string) (*MiseLock, error) {
	b, err := fs.ReadFile(fsys, lockPath)
	if err != nil {
		return nil, err
	}
	l, err := ParseMiseLock(b)
	if err != nil {
		return nil, err
	}
	base := path.Dir(lockPath)
	for _, blk := range l.blocks {
		for _, line := range blk.lines {
			dir, ok := aubePath(line)
			if !ok {
				continue
			}
			if !validAubePath(dir) {
				return nil, fmt.Errorf("%s: sidecar path %q is not a directory under .mise/locks/<tool>/<version>", blk.tool, dir)
			}
			files := map[string][]byte{}
			root := path.Join(base, dir)
			err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				data, err := fs.ReadFile(fsys, p)
				if err != nil {
					return err
				}
				rel := strings.TrimPrefix(p, base+"/")
				if base == "." {
					rel = p
				}
				files[rel] = data
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("%s: sidecar directory %s: %w", blk.tool, dir, err)
			}
			if len(files) == 0 {
				return nil, fmt.Errorf("%s: sidecar directory %s is empty", blk.tool, dir)
			}
			if l.sidecars == nil {
				l.sidecars = map[string]map[string][]byte{}
			}
			if l.sidecars[blk.tool] == nil {
				l.sidecars[blk.tool] = map[string][]byte{}
			}
			for k, v := range files {
				l.sidecars[blk.tool][k] = v
			}
		}
	}
	return l, nil
}

// validAubePath reports whether an aube path, once cleaned, is strictly under .mise/locks/ with at
// least <tool>/<version> below it: anything shallower would make writeSidecars replace (remove) a
// directory that holds more than one tool version's sidecars, up to the global mise dir itself.
func validAubePath(dir string) bool {
	rest, ok := strings.CutPrefix(path.Clean(dir), sidecarRoot+"/")
	return ok && len(strings.Split(rest, "/")) >= 2
}

// sidecarRoot is where sidecar directories live, relative to the lockfile's directory.
const sidecarRoot = ".mise/locks"

// aubePath reads the path out of an `aube = { path = "...", digest = "..." }` line.
func aubePath(line string) (string, bool) {
	k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok || strings.TrimSpace(k) != "aube" {
		return "", false
	}
	i := strings.Index(v, "path")
	if i < 0 {
		return "", false
	}
	rest := strings.TrimSpace(v[i+len("path"):])
	if !strings.HasPrefix(rest, "=") {
		return "", false
	}
	rest = strings.TrimSpace(rest[1:])
	if !strings.HasPrefix(rest, `"`) {
		return "", false
	}
	end := strings.Index(rest[1:], `"`)
	if end < 0 {
		return "", false
	}
	return rest[1 : end+1], true
}

// Sidecars returns the tool's sidecar files keyed by slash path relative to the lockfile's
// directory, or nil when the tool has no `aube` entry (or the lock came from ParseMiseLock).
func (l *MiseLock) Sidecars(tool string) map[string][]byte {
	return l.sidecars[tool]
}

// lockTableTool names the tool a table header belongs to: `[[tools.rg]]`,
// `[tools.rg."platforms.linux-x64"]` and `[[tools."npm:x"]]` give "rg", "rg" and "npm:x".
func lockTableTool(header string) (string, error) {
	rest := strings.TrimLeft(header, "[")
	if !strings.HasPrefix(rest, "tools.") {
		return "", nil
	}
	rest = strings.TrimPrefix(rest, "tools.")
	if strings.HasPrefix(rest, `"`) {
		end := strings.Index(rest[1:], `"`)
		if end < 0 {
			return "", fmt.Errorf("unterminated tool name in %s", header)
		}
		return rest[1 : end+1], nil
	}
	end := strings.IndexAny(rest, ".]")
	if end <= 0 {
		return "", fmt.Errorf("no tool name in %s", header)
	}
	return rest[:end], nil
}

// Version is the lockfile's format version ("4"), or "" when it has none.
func (l *MiseLock) Version() string {
	for _, line := range l.preamble {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == "lockfile_version" {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

// Tools lists the locked tools in file order.
func (l *MiseLock) Tools() []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range l.blocks {
		if b.tool != "" && !seen[b.tool] {
			seen[b.tool] = true
			out = append(out, b.tool)
		}
	}
	return out
}

// Has reports whether the lock has an entry for tool.
func (l *MiseLock) Has(tool string) bool {
	for _, b := range l.blocks {
		if b.tool == tool {
			return true
		}
	}
	return false
}

// Platforms lists the platforms ("linux-x64", …) the lock has a download URL for. Backends
// that lock only a version (rust, cargo, go) have none.
func (l *MiseLock) Platforms(tool string) []string {
	var out []string
	for _, b := range l.blocks {
		if b.tool != tool {
			continue
		}
		for _, line := range b.lines {
			t := strings.TrimSpace(line)
			i := strings.Index(t, `"platforms.`)
			if !strings.HasPrefix(t, "[") || i < 0 {
				continue
			}
			p := t[i+len(`"platforms.`):]
			if end := strings.Index(p, `"`); end > 0 {
				out = append(out, p[:end])
			}
		}
	}
	return out
}

// MergeMiseLock returns existing (a user's global lockfile, possibly empty) with tool's
// entries replaced by ours. Every other entry, and the preamble, stay as they were. It refuses
// a lockfile of another format version: mise would read the mixed file wrongly.
func MergeMiseLock(existing []byte, ours *MiseLock, tool string) ([]byte, error) {
	if !ours.Has(tool) {
		return nil, fmt.Errorf("%s is not in Umbra's mise.lock", tool)
	}
	cur, err := ParseMiseLock(existing)
	if err != nil {
		return nil, err
	}
	if v := cur.Version(); v != "" && v != ours.Version() {
		return nil, fmt.Errorf("the global mise.lock has lockfile_version %s, Umbra's has %s", v, ours.Version())
	}
	pre := trimBlank(cur.preamble)
	if cur.Version() == "" {
		pre = append([]string{"lockfile_version = " + ours.Version()}, pre...)
	}
	parts := []string{strings.Join(pre, "\n")}
	for _, b := range cur.blocks {
		if b.tool != tool {
			parts = append(parts, strings.Join(trimBlank(b.lines), "\n"))
		}
	}
	for _, b := range ours.blocks {
		if b.tool == tool {
			parts = append(parts, strings.Join(trimBlank(b.lines), "\n"))
		}
	}
	return []byte(strings.Join(parts, "\n\n") + "\n"), nil
}

func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
