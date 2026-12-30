// Package sysuser is the user stage's system work, done as root on Linux (setup v2, D2): the
// user and its password, sudo for its group, the WSL default user, the temporary sudo grant for
// the run handed to that user, and Umbra's own files in the user's home.
//
// Every path under /etc is prefixed with root: "" is the real root, tests pass a temp dir.
// Passwords only ever go to chpasswd on stdin.
package sysuser

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Account is a user as the system knows it.
type Account struct {
	Name     string
	Home     string
	UID, GID int
}

// Lookup reads a user from the system's user database.
func Lookup(name string) (Account, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return Account{}, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return Account{}, fmt.Errorf("user %s: uid %q: %w", name, u.Uid, err)
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return Account{}, fmt.Errorf("user %s: gid %q: %w", name, u.Gid, err)
	}
	return Account{Name: name, Home: u.HomeDir, UID: uid, GID: gid}, nil
}

// validName is the manifest's rule for user.name (setupfile.Validate), checked again here
// because the name goes into sudoers files and command lines.
var validName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// CheckName checks a Linux user name against the manifest's rule (setupfile.Validate), because
// the name goes into sudoers files and command lines (including wsl.exe -u <user>).
func CheckName(name string) error {
	if name == "root" || strings.HasSuffix(name, "-") || !validName.MatchString(name) {
		return fmt.Errorf("user name %q is not valid", name)
	}
	return nil
}

func etc(root string, parts ...string) string {
	return filepath.Join(append([]string{root, "/etc"}, parts...)...)
}

// debianFamily and archFamily group the distros by their sudo group and package manager.
func debianFamily(d umbra.Distro) bool { return d == umbra.DistroUbuntu || d == umbra.DistroDebian }
func archFamily(d umbra.Distro) bool   { return d == umbra.DistroArch || d == umbra.DistroOmarchy }

// Exists reports whether the system has the user (`id -u <name>` succeeds).
func Exists(ctx context.Context, r providers.Runner, name string) bool {
	_, err := r.Run(ctx, "id", "-u", name)
	return err == nil
}

// Ensure makes sure the user exists and can use sudo: EnsureSudo, then, when the user does
// not exist, it creates it with a home, bash and the family's admin group (sudo on Debian and
// Ubuntu, wheel elsewhere). created reports whether the user was made now.
func Ensure(ctx context.Context, r providers.Runner, root string, family umbra.Distro, name string) (created bool, err error) {
	if err := CheckName(name); err != nil {
		return false, err
	}
	if err := EnsureSudo(ctx, r, root, family); err != nil {
		return false, err
	}
	if Exists(ctx, r, name) {
		return false, nil
	}
	group := "wheel"
	if debianFamily(family) {
		group = "sudo"
	}
	if _, err := r.Run(ctx, "useradd", "-m", "-s", "/bin/bash", "-G", group, name); err != nil {
		return false, fmt.Errorf("create user %s: %w", name, err)
	}
	return true, nil
}

// EnsureSudo makes sudo usable whoever the user is: it installs sudo when it is missing and,
// on Arch, enables the wheel group when no active %wheel line does.
func EnsureSudo(ctx context.Context, r providers.Runner, root string, family umbra.Distro) error {
	if !r.LookPath("sudo") {
		if err := installSudo(ctx, r, family); err != nil {
			return fmt.Errorf("install sudo: %w", err)
		}
	}
	if archFamily(family) {
		return enableWheel(ctx, r, root)
	}
	return nil
}

func installSudo(ctx context.Context, r providers.Runner, family umbra.Distro) error {
	return installPackage(ctx, r, family, "sudo")
}

// EnsureRunuser makes runuser usable: root hands the run to the user through it. It is in
// util-linux, which some images (Fedora's) split so that only util-linux-core is installed.
func EnsureRunuser(ctx context.Context, r providers.Runner, family umbra.Distro) error {
	if r.LookPath("runuser") {
		return nil
	}
	if err := installPackage(ctx, r, family, "util-linux"); err != nil {
		return fmt.Errorf("install runuser (util-linux): %w", err)
	}
	return nil
}

// installPackage installs pkg with the family's package manager.
func installPackage(ctx context.Context, r providers.Runner, family umbra.Distro, pkg string) error {
	var pm string
	switch {
	case debianFamily(family):
		pm = "apt"
	case archFamily(family):
		pm = "pacman"
	case family == umbra.DistroFedora:
		pm = "dnf"
	default:
		return fmt.Errorf("no package manager known for %q", family)
	}
	return providers.Registry(nil)[pm].Install(ctx, r, umbra.Environment{}, pkg)
}

// enableWheel writes 10-umbra-wheel unless /etc/sudoers or a drop-in already has an active
// %wheel line.
func enableWheel(ctx context.Context, r providers.Runner, root string) error {
	files := []string{etc(root, "sudoers")}
	if more, err := filepath.Glob(etc(root, "sudoers.d", "*")); err == nil {
		files = append(files, more...)
	}
	for _, f := range files {
		if wheelActive(f) {
			return nil
		}
	}
	return writeSudoers(ctx, r, etc(root, "sudoers.d", "10-umbra-wheel"), "%wheel ALL=(ALL:ALL) ALL\n")
}

func wheelActive(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) > 1 && f[0] == "%wheel" {
			return true
		}
	}
	return false
}

// checkSudoers checks a sudoers file's content with visudo, when it exists, in a temporary file:
// nothing broken is ever put where sudo reads it.
func checkSudoers(ctx context.Context, r providers.Runner, path, content string) error {
	if !r.LookPath("visudo") {
		return nil
	}
	chk, err := os.CreateTemp("", "umbra-sudoers-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(chk.Name()) }()
	_, err = chk.WriteString(content)
	if err = errors.Join(err, chk.Close()); err != nil {
		return err
	}
	if err := os.Chmod(chk.Name(), 0o440); err != nil {
		return err
	}
	if _, err := r.Run(ctx, "visudo", "-cf", chk.Name()); err != nil {
		return fmt.Errorf("%s does not pass visudo: %w", filepath.Base(path), err)
	}
	return nil
}

// writeSudoers writes a sudoers drop-in, mode 0440, once checkSudoers accepts it.
func writeSudoers(ctx context.Context, r providers.Runner, path, content string) error {
	if err := checkSudoers(ctx, r, path, content); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+filepath.Base(path)+".new")
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, []byte(content), 0o440); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o440); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		// Fallback for filesystems/environments where renaming a 0440 drop-in fails after visudo passed.
		_ = os.Remove(path)
		if werr := os.WriteFile(path, []byte(content), 0o440); werr != nil {
			return err
		}
		if cerr := os.Chmod(path, 0o440); cerr != nil {
			_ = os.Remove(path)
			return cerr
		}
	}
	return nil
}

// CheckPassword checks a password as chpasswd takes it, one name:password line: it is not
// empty and has no line break. The error never holds the password.
func CheckPassword(password string) error {
	if password == "" {
		return errors.New("the password is empty")
	}
	if strings.ContainsAny(password, "\r\n") {
		return errors.New("the password must be one line")
	}
	return nil
}

// SetPassword sets the user's password through chpasswd, the password on stdin only. An empty
// password, or one with a line break, is refused; no error ever holds the password.
func SetPassword(ctx context.Context, r providers.Runner, name, password string) error {
	if err := CheckPassword(password); err != nil {
		return err
	}
	if _, err := providers.RunInput(r, ctx, name+":"+password+"\n", "chpasswd"); err != nil {
		return fmt.Errorf("set the password of %s: %w", name, err)
	}
	return nil
}

// SetWSLDefault makes name the default user in /etc/wsl.conf: it sets default= in the [user]
// section (adding the section at the end when there is none) and leaves every other line alone.
func SetWSLDefault(root, name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	path := etc(root, "wsl.conf")
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := strings.SplitAfter(string(raw), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	entry := "default=" + name + "\n"
	section, done := "", false
	userHeader := -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			section = strings.TrimSpace(t[1 : len(t)-1])
			if section == "user" && userHeader < 0 {
				userHeader = i
			}
			continue
		}
		if section == "user" {
			if k, _, ok := strings.Cut(t, "="); ok && strings.TrimSpace(k) == "default" {
				lines[i] = entry
				done = true
				break
			}
		}
	}
	switch {
	case done:
	case userHeader >= 0:
		lines = append(lines[:userHeader+1], append([]string{entry}, lines[userHeader+1:]...)...)
	default:
		if n := len(lines); n > 0 {
			if !strings.HasSuffix(lines[n-1], "\n") {
				lines[n-1] += "\n"
			}
			lines = append(lines, "\n")
		}
		lines = append(lines, "[user]\n", entry)
	}
	out := strings.Join(lines, "")
	if out == string(raw) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFile(path, []byte(out), 0o644)
}

// setupSudoPrefix names the temporary grant. sudo takes the last rule that matches and reads
// /etc/sudoers.d in lexical order, so the zz- puts the grant after every other drop-in: an
// earlier name lost to a later `%sudo ALL=(ALL) ALL`, which asks for the password.
// oldSetupSudoPrefix is the name it had, for the grants older versions left.
const (
	setupSudoPrefix    = "zz-umbra-setup-"
	oldSetupSudoPrefix = "umbra-setup-"
)

// setupSudoPaths are the files a setup grant for name can be in.
func setupSudoPaths(root, name string) []string {
	return []string{etc(root, "sudoers.d", setupSudoPrefix+name), etc(root, "sudoers.d", oldSetupSudoPrefix+name)}
}

// GrantSetupSudo lets the user run sudo without a password while the run handed to it lasts:
// /etc/sudoers.d/zz-umbra-setup-<name>, checked with visudo when it exists. revoke removes it.
func GrantSetupSudo(ctx context.Context, r providers.Runner, root, name string) (revoke func() error, err error) {
	if err := CheckName(name); err != nil {
		return nil, err
	}
	if err := ensureIncludeDir(ctx, r, root); err != nil {
		return nil, err
	}
	path := etc(root, "sudoers.d", setupSudoPrefix+name)
	if err := writeSudoers(ctx, r, path, name+" ALL=(ALL:ALL) NOPASSWD: ALL\n"); err != nil {
		return nil, err
	}
	return func() error {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("revoke the setup sudo grant: %w", err)
		}
		return nil
	}, nil
}

// CheckSetupSudo runs `sudo -n true` as name: whether the grant is the rule sudo ends up with.
func CheckSetupSudo(ctx context.Context, r providers.Runner, name string) error {
	if _, err := r.Run(ctx, "runuser", "-u", name, "--", "sudo", "-n", "true"); err != nil {
		return fmt.Errorf("sudo still asks %s for a password: look in /etc/sudoers for a rule for %s, or for a group of theirs, below the line that includes /etc/sudoers.d, and move it above that line: %w", name, name, err)
	}
	return nil
}

// ensureIncludeDir makes /etc/sudoers read /etc/sudoers.d, which a trimmed one may not. A system
// without /etc/sudoers (sudo-rs has its own defaults) is left alone.
func ensureIncludeDir(ctx context.Context, r providers.Runner, root string) error {
	path := etc(root, "sudoers")
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for l := range strings.Lines(string(raw)) {
		f := strings.Fields(l)
		if len(f) >= 2 && (f[0] == "@includedir" || f[0] == "#includedir") && strings.TrimRight(strings.Trim(f[1], `"`), "/") == "/etc/sudoers.d" {
			return nil
		}
	}
	out := string(raw)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += "@includedir /etc/sudoers.d\n"
	if err := checkSudoers(ctx, r, path, out); err != nil {
		return err
	}
	return writeFile(path, []byte(out), 0o440) // atomic: sudo never sees a partial one
}

// RemoveStaleSetupSudo removes every setup grant a run that died left behind.
func RemoveStaleSetupSudo(root string) error {
	for _, prefix := range []string{setupSudoPrefix, oldSetupSudoPrefix} {
		stale, err := filepath.Glob(etc(root, "sudoers.d", prefix+"*"))
		if err != nil {
			return err
		}
		for _, f := range stale {
			if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("remove the stale setup sudo grant %s: %w", f, err)
			}
		}
	}
	return nil
}

// SetupSudoLeft is the path of name's setup grant when one is in place (a root run that was
// killed before it could revoke it), else "". Two of them, from different versions, are joined
// with a space. A grant in a directory name cannot read is not seen.
func SetupSudoLeft(root, name string) string {
	if CheckName(name) != nil {
		return ""
	}
	var left []string
	for _, p := range setupSudoPaths(root, name) {
		if _, err := os.Lstat(p); err == nil {
			left = append(left, p)
		}
	}
	return strings.Join(left, " ")
}

// RemoveOwnSetupSudo removes, as name and not as root, the setup grant a killed root run left
// for name: `sudo -n rm -f -- <path>` works while the grant is in place. left is what
// SetupSudoLeft returns when it is there and could not be removed. When the directory cannot be
// read (Arch keeps /etc/sudoers.d at 0750) the removal is tried all the same, and a failure means
// there was no grant to use.
func RemoveOwnSetupSudo(ctx context.Context, r providers.Runner, root, name string) (left string, err error) {
	if CheckName(name) != nil {
		return "", nil
	}
	var try []string
	for _, p := range setupSudoPaths(root, name) {
		if _, err := os.Lstat(p); err == nil || errors.Is(err, fs.ErrPermission) {
			try = append(try, p)
		}
	}
	if len(try) == 0 {
		return "", nil
	}
	if _, err := r.Run(ctx, "sudo", append([]string{"-n", "rm", "-f", "--"}, try...)...); err != nil {
		left = SetupSudoLeft(root, name)
		if left == "" {
			return "", nil
		}
		return left, fmt.Errorf("remove the setup sudo grant %s: %w", left, err)
	}
	return "", nil
}

// InstallFor gives the user its own Umbra: self (the running umbra, whatever its name) as
// ~/.local/bin/umbra, umbra-tui from beside it when present, the um link, and aiDir (without
// its .venv) in ~/.local/share/umbra/ai. Everything it writes, and the directories it makes,
// belong to uid:gid. self is required; an empty aiDir is left out.
func InstallFor(home string, uid, gid int, self, aiDir string) error {
	if self == "" {
		return errors.New("the path of the running umbra is unknown")
	}
	own := func(p string) error { return ChownUnder(home, p, uid, gid) }
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	if err := own(bin); err != nil {
		return err
	}
	for _, c := range []struct{ src, name string }{
		{self, "umbra"},
		{filepath.Join(filepath.Dir(self), "umbra-tui"), "umbra-tui"},
	} {
		if _, err := os.Stat(c.src); errors.Is(err, fs.ErrNotExist) && c.name != "umbra" {
			continue
		}
		dst := filepath.Join(bin, c.name)
		if err := copyFile(c.src, dst, 0o755); err != nil {
			return err
		}
		if err := os.Lchown(dst, uid, gid); err != nil {
			return err
		}
	}
	if err := linkUm(bin, uid, gid); err != nil {
		return err
	}
	if aiDir != "" {
		dst := filepath.Join(home, ".local", "share", "umbra", "ai")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		if err := own(dst); err != nil {
			return err
		}
		if err := copyTree(aiDir, dst, uid, gid); err != nil {
			return fmt.Errorf("copy the AI directory: %w", err)
		}
	}
	return nil
}

// linkUm links um to umbra when the name is free or already a link to an umbra, as install.sh
// does; anything else named um is left alone.
func linkUm(bin string, uid, gid int) error {
	um := filepath.Join(bin, "um")
	if target, err := os.Readlink(um); err == nil {
		if filepath.Base(target) != "umbra" {
			return nil
		}
		if err := os.Remove(um); err != nil {
			return err
		}
	} else if _, err := os.Lstat(um); err == nil {
		return nil
	}
	if err := os.Symlink("umbra", um); err != nil {
		return err
	}
	return os.Lchown(um, uid, gid)
}

// ChownUnder gives path, and each directory between it and home, to uid:gid. A path outside
// home is left alone.
func ChownUnder(home, path string, uid, gid int) error {
	home = filepath.Clean(home)
	for p := filepath.Clean(path); p != home && strings.HasPrefix(p, home+string(filepath.Separator)); p = filepath.Dir(p) {
		if err := os.Lchown(p, uid, gid); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies src into dst: directories, regular files and links, leaving out .venv.
func copyTree(src, dst string, uid, gid int) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() && d.Name() == ".venv" {
			return filepath.SkipDir
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(link, target); err != nil {
				return err
			}
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			if err := copyFile(p, target, info.Mode().Perm()); err != nil {
				return err
			}
		default:
			return nil
		}
		return os.Lchown(target, uid, gid)
	})
}

// copyFile copies src to dst through a temp file and a rename, so a running dst is replaced,
// not rewritten. A dst that is src is left alone.
func copyFile(src, dst string, perm fs.FileMode) error {
	if a, err := os.Stat(src); err != nil {
		return err
	} else if b, err := os.Stat(dst); err == nil && os.SameFile(a, b) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".umbra-tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeFile(path string, data []byte, perm fs.FileMode) error {
	tmp := path + ".umbra-tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
