// Package wsl is a client for wsl.exe: status, online and installed distros, install without
// launching, terminate, and the handoff argv. Every call goes through a providers.Runner.
package wsl

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/robert-rocker/umbra/internal/providers"
)

const exe = "wsl.exe"

// Family is a distro family the user can choose: "ubuntu", "fedora" or "arch".
type Family string

// Online is a row of `wsl --list --online`.
type Online struct{ Name, Friendly string }

// Installed is a row of `wsl --list --quiet`; Version is 0 (unknown).
type Installed struct {
	Name    string
	Version int
}

// Client runs wsl.exe through R.
type Client struct{ R providers.Runner }

// Enabled reports whether `wsl.exe --status` ran without error (verify at G-C1).
func (c Client) Enabled(ctx context.Context) bool {
	_, err := c.R.Run(ctx, exe, "--status")
	return err == nil
}

// Online lists the distros that can be installed.
func (c Client) Online(ctx context.Context) ([]Online, error) {
	out, err := c.R.Run(ctx, exe, "--list", "--online")
	if err != nil {
		return nil, err
	}
	return ParseOnline(out), nil
}

// Installed lists the installed distros.
func (c Client) Installed(ctx context.Context) ([]Installed, error) {
	out, err := c.R.Run(ctx, exe, "--list", "--quiet")
	if err != nil {
		return nil, err
	}
	return ParseInstalled(out), nil
}

// Install installs the online distro without launching it; the installed name is the online name.
func (c Client) Install(ctx context.Context, online string) error {
	_, err := c.R.Run(ctx, exe, "--install", online, "--no-launch")
	return err
}

// InstallNamed installs the online distro under a custom WSL name (WSL 2.4.4+ `--name`).
// When name is empty or equals online, it falls back to Install.
func (c Client) InstallNamed(ctx context.Context, online, name string) error {
	if name == "" || strings.EqualFold(name, online) {
		return c.Install(ctx, online)
	}
	_, err := c.R.Run(ctx, exe, "--install", online, "--name", name, "--no-launch")
	return err
}

// SupportsNameFlag reports whether the installed wsl.exe advertises `--name` in `--help`.
func (c Client) SupportsNameFlag(ctx context.Context) bool {
	out, err := c.R.Run(ctx, exe, "--help")
	if err != nil && out == "" {
		return false
	}
	return strings.Contains(decode(out), "--name")
}

var wslVerRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+){0,2}`)

// Version returns the first numeric version reported by `wsl.exe --version`, or "".
func (c Client) Version(ctx context.Context) string {
	out, err := c.R.Run(ctx, exe, "--version")
	if err != nil && out == "" {
		return ""
	}
	for _, line := range strings.Split(decode(out), "\n") {
		if m := wslVerRe.FindString(line); m != "" {
			return m
		}
	}
	return ""
}

// Terminate stops the named distro.
func (c Client) Terminate(ctx context.Context, name string) error {
	_, err := c.R.Run(ctx, exe, "--terminate", name)
	return err
}

var (
	ubuntuRe = regexp.MustCompile(`(?i)^Ubuntu-(\d+)\.04$`)
	fedoraRe = regexp.MustCompile(`(?i)^FedoraLinux-(\d+)$`)
)

// inFamily reports whether an installed distro name belongs to family f: Ubuntu or
// Ubuntu-NN.04, FedoraLinux-NN, or archlinux (case-insensitive).
func inFamily(f Family, name string) bool {
	switch f {
	case "ubuntu":
		return strings.EqualFold(name, "Ubuntu") || ubuntuRe.MatchString(name)
	case "fedora":
		return fedoraRe.MatchString(name)
	case "arch":
		return strings.EqualFold(name, "archlinux")
	}
	return false
}

// AllExisting returns every installed distro belonging to family f, in `wsl --list --quiet` order.
func AllExisting(f Family, installed []Installed) []string {
	var out []string
	for _, i := range installed {
		if inFamily(f, i.Name) {
			out = append(out, i.Name)
		}
	}
	return out
}

// Pick chooses the distro of family f. An installed one of the family wins (the first that
// `wsl --list --quiet` lists, which puts the default distro first), with existing true: Umbra
// never installs a second copy of what the person already has. Otherwise it is the newest
// online one: the newest Ubuntu LTS (Ubuntu-NN.04, NN even), the highest FedoraLinux-NN, or
// archlinux.
func Pick(f Family, online []Online, installed []Installed) (name string, existing bool, ok bool) {
	for _, i := range installed {
		if inFamily(f, i.Name) {
			return i.Name, true, true
		}
	}
	best := -1
	for _, o := range online {
		switch f {
		case "ubuntu":
			if m := ubuntuRe.FindStringSubmatch(o.Name); m != nil {
				if n, _ := strconv.Atoi(m[1]); n%2 == 0 && n > best {
					best, name = n, o.Name
				}
			}
		case "fedora":
			if m := fedoraRe.FindStringSubmatch(o.Name); m != nil {
				if n, _ := strconv.Atoi(m[1]); n > best {
					best, name = n, o.Name
				}
			}
		case "arch":
			if strings.EqualFold(o.Name, "archlinux") {
				name, best = o.Name, 0
			}
		}
	}
	if best < 0 {
		return "", false, false
	}
	return name, false, true
}

// HandoffArgs is the wsl.exe argv (without the program name) that runs script as root in the
// distro's home. No argument holds a double quote (ADR 0042).
func HandoffArgs(name string, script string) []string {
	return []string{"-d", name, "-u", "root", "--cd", "~", "--exec", "sh", "-c", script}
}

// decode turns wsl.exe output into text: UTF-16LE (NUL bytes, optional BOM) or UTF-8.
func decode(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		b := []byte(s)
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
		s = string(utf16.Decode(u))
	}
	s = strings.TrimPrefix(s, "\ufeff")
	return strings.ReplaceAll(s, "\r", "")
}

var (
	cols    = regexp.MustCompile(`\s{2,}`)
	nameTok = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// ParseOnline parses `wsl --list --online` without relying on localized words: a row is a line
// whose first field is a distro-name token followed by a gap of 2+ spaces and the friendly name.
// The first such line is the header and is skipped; explanatory sentences have no such gap.
func ParseOnline(out string) []Online {
	var res []Online
	header := true
	for _, line := range strings.Split(decode(out), "\n") {
		line = strings.TrimSpace(line)
		parts := cols.Split(line, 2)
		if len(parts) < 2 || !nameTok.MatchString(parts[0]) {
			continue
		}
		if header {
			header = false
			continue
		}
		res = append(res, Online{Name: parts[0], Friendly: strings.TrimSpace(parts[1])})
	}
	return res
}

// ParseInstalled parses `wsl --list --quiet`: one distro name per line.
func ParseInstalled(out string) []Installed {
	res := []Installed{}
	for _, line := range strings.Split(decode(out), "\n") {
		if n := strings.TrimSpace(line); n != "" {
			res = append(res, Installed{Name: n})
		}
	}
	return res
}

// ParseDefaultUser reads the default= value from the [user] section of /etc/wsl.conf.
// It returns "" when the section or key is absent.
func ParseDefaultUser(wslConf string) string {
	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(wslConf, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "user" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "default") {
			continue
		}
		return strings.TrimSpace(v)
	}
	return ""
}
