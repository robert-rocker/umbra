package wsl

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

const onlineText = `The following is a list of valid distributions that can be installed.
Install using 'wsl.exe --install <Distro>'.

NAME              FRIENDLY NAME
archlinux         Arch Linux
Ubuntu-24.04      Ubuntu 24.04 LTS
Ubuntu-26.04      Ubuntu 26.04 LTS
`

var wantOnline = []Online{
	{"archlinux", "Arch Linux"},
	{"Ubuntu-24.04", "Ubuntu 24.04 LTS"},
	{"Ubuntu-26.04", "Ubuntu 26.04 LTS"},
}

func utf16le(s string, bom bool) string {
	var u []uint16
	if bom {
		u = append(u, 0xFEFF)
	}
	u = append(u, utf16.Encode([]rune(s))...)
	b := make([]byte, 0, 2*len(u))
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return string(b)
}

func TestParseOnline(t *testing.T) {
	for name, in := range map[string]string{
		"lf":   onlineText,
		"crlf": strings.ReplaceAll(onlineText, "\n", "\r\n"),
		"none": "",
	} {
		got := ParseOnline(in)
		want := wantOnline
		if name == "none" {
			want = nil
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
}

func TestParseOnlineUTF16(t *testing.T) {
	for _, bom := range []bool{false, true} {
		got := ParseOnline(utf16le(strings.ReplaceAll(onlineText, "\n", "\r\n"), bom))
		if !reflect.DeepEqual(got, wantOnline) {
			t.Errorf("bom=%v: got %v", bom, got)
		}
	}
}

func TestParseOnlineLocalized(t *testing.T) {
	in := "A continuación se muestra una lista de distribuciones válidas.\nInstale con 'wsl.exe --install <Distro>'.\n\nNOMBRE            NOMBRE DESCRIPTIVO\narchlinux         Arch Linux\nUbuntu-24.04      Ubuntu 24.04 LTS\nUbuntu-26.04      Ubuntu 26.04 LTS\n"
	if got := ParseOnline(in); !reflect.DeepEqual(got, wantOnline) {
		t.Errorf("got %v", got)
	}
}

func TestParseInstalled(t *testing.T) {
	in := "Ubuntu-24.04\r\n\r\narchlinux\r\n"
	want := []Installed{{Name: "Ubuntu-24.04"}, {Name: "archlinux"}}
	if got := ParseInstalled(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if got := ParseInstalled(utf16le(in, true)); !reflect.DeepEqual(got, want) {
		t.Errorf("utf16 got %v", got)
	}
	if got := ParseInstalled(""); got == nil || len(got) != 0 {
		t.Errorf("empty must be an empty non-nil slice, got %#v", got)
	}
}

func TestPickMore(t *testing.T) {
	on := []Online{{Name: "FedoraLinux-9"}, {Name: "FedoraLinux-43"}, {Name: "Ubuntu-26.04"}, {Name: "Ubuntu-24.04"}, {Name: "archlinux"}}
	if n, _, _ := Pick("fedora", on, nil); n != "FedoraLinux-43" {
		t.Errorf("got %s", n)
	}
	if n, _, _ := Pick("ubuntu", on, nil); n != "Ubuntu-26.04" {
		t.Errorf("got %s", n)
	}
	for f, in := range map[Family]string{"fedora": "fedoralinux-43", "arch": "ArchLinux", "ubuntu": "ubuntu-26.04"} {
		if _, ex, ok := Pick(f, on, []Installed{{Name: in}}); !ok || !ex {
			t.Errorf("%s: existing=%v ok=%v", f, ex, ok)
		}
	}
}

func TestPick(t *testing.T) {
	on := func(n ...string) []Online {
		var o []Online
		for _, x := range n {
			o = append(o, Online{Name: x})
		}
		return o
	}
	tests := []struct {
		f    Family
		on   []Online
		want string
		ok   bool
	}{
		{"ubuntu", on("Ubuntu-24.04", "Ubuntu-25.10", "Ubuntu-26.04", "Ubuntu-22.04", "archlinux"), "Ubuntu-26.04", true},
		{"ubuntu", on("Ubuntu-24.04", "Ubuntu-25.10"), "Ubuntu-24.04", true},
		{"ubuntu", on("archlinux"), "", false},
		{"fedora", on("FedoraLinux-42", "FedoraLinux-43", "Ubuntu-24.04"), "FedoraLinux-43", true},
		{"arch", on("archlinux", "Ubuntu-24.04"), "archlinux", true},
		{"arch", on("Ubuntu-24.04"), "", false},
		{"gentoo", on("archlinux"), "", false},
	}
	for _, tc := range tests {
		got, existing, ok := Pick(tc.f, tc.on, nil)
		if got != tc.want || ok != tc.ok || existing {
			t.Errorf("%s: got %q %v %v", tc.f, got, existing, ok)
		}
	}
}

func TestPickExistingDistro(t *testing.T) {
	on := []Online{{Name: "Ubuntu-24.04"}, {Name: "Ubuntu-26.04"}}
	got, existing, ok := Pick("ubuntu", on, []Installed{{Name: "Ubuntu-26.04"}})
	if got != "Ubuntu-26.04" || !existing || !ok {
		t.Errorf("got %q %v %v", got, existing, ok)
	}
}

// An installed distro of the family wins over the newest online one: Umbra never installs a
// second copy of what the person already has (final-review I3).
func TestPickExistingPlainUbuntu(t *testing.T) {
	on := []Online{{Name: "Ubuntu"}, {Name: "Ubuntu-24.04"}, {Name: "Ubuntu-26.04"}, {Name: "FedoraLinux-43"}, {Name: "archlinux"}}
	tests := []struct {
		f         Family
		installed []string
		want      string
	}{
		{"ubuntu", []string{"docker-desktop", "Ubuntu"}, "Ubuntu"},
		{"ubuntu", []string{"ubuntu"}, "ubuntu"},
		{"ubuntu", []string{"Ubuntu-22.04"}, "Ubuntu-22.04"},
		{"ubuntu", []string{"Ubuntu-24.04"}, "Ubuntu-24.04"},
		// The first installed one (wsl --list --quiet lists the default distro first).
		{"ubuntu", []string{"Ubuntu-22.04", "Ubuntu"}, "Ubuntu-22.04"},
		{"fedora", []string{"FedoraLinux-42"}, "FedoraLinux-42"},
		{"arch", []string{"archlinux"}, "archlinux"},
	}
	for _, tc := range tests {
		var in []Installed
		for _, n := range tc.installed {
			in = append(in, Installed{Name: n})
		}
		got, existing, ok := Pick(tc.f, on, in)
		if got != tc.want || !existing || !ok {
			t.Errorf("%s %v: got %q existing=%v ok=%v", tc.f, tc.installed, got, existing, ok)
		}
	}
	// Not of the family: the newest online one, to install.
	for _, other := range []string{"Ubuntu-Preview", "Debian", "FedoraLinux", "kali-linux"} {
		got, existing, ok := Pick("ubuntu", on, []Installed{{Name: other}})
		if got != "Ubuntu-26.04" || existing || !ok {
			t.Errorf("%s installed: got %q existing=%v ok=%v", other, got, existing, ok)
		}
	}
	// An installed one is reused even when the online list is empty (it could not be read).
	if got, existing, ok := Pick("ubuntu", nil, []Installed{{Name: "Ubuntu"}}); got != "Ubuntu" || !existing || !ok {
		t.Errorf("no online list: got %q existing=%v ok=%v", got, existing, ok)
	}
}

type rec struct {
	calls [][]string
	out   string
	err   error
}

func (r *rec) Run(_ context.Context, name string, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	return r.out, r.err
}
func (r *rec) LookPath(string) bool { return true }

func TestInstallArgs(t *testing.T) {
	r := &rec{}
	if err := (Client{R: r}).Install(context.Background(), "Ubuntu-26.04"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"wsl.exe", "--install", "Ubuntu-26.04", "--no-launch"}}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("got %v", r.calls)
	}
}

func TestTerminateEnabledAndLists(t *testing.T) {
	r := &rec{}
	c := Client{R: r}
	_ = c.Terminate(context.Background(), "x")
	if !c.Enabled(context.Background()) {
		t.Error("enabled")
	}
	r.err = errors.New("boom")
	if c.Enabled(context.Background()) {
		t.Error("must be disabled on error")
	}
	if _, err := c.Online(context.Background()); err == nil {
		t.Error("expected error")
	}
	want := [][]string{{"wsl.exe", "--terminate", "x"}, {"wsl.exe", "--status"}, {"wsl.exe", "--status"}, {"wsl.exe", "--list", "--online"}}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("got %v", r.calls)
	}
	r.err, r.out = nil, onlineText
	if o, err := c.Online(context.Background()); err != nil || len(o) != 3 {
		t.Errorf("%v %v", o, err)
	}
	r.out = "a\n"
	if i, err := c.Installed(context.Background()); err != nil || len(i) != 1 {
		t.Errorf("%v %v", i, err)
	}
}

func TestHandoffArgsHaveNoDoubleQuotes(t *testing.T) {
	got := HandoffArgs("Ubuntu-26.04", "umbra setup --password-stdin")
	want := []string{"-d", "Ubuntu-26.04", "-u", "root", "--cd", "~", "--exec", "sh", "-c", "umbra setup --password-stdin"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	for _, a := range got {
		if strings.Contains(a, `"`) {
			t.Errorf("double quote in %q", a)
		}
	}
}

func TestInstallNamedSupportsNameAndAllExisting(t *testing.T) {
	r := &rec{}
	c := Client{R: r}
	if err := c.InstallNamed(context.Background(), "archlinux", "umbra-arch"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"wsl.exe", "--install", "archlinux", "--name", "umbra-arch", "--no-launch"}}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("got %v", r.calls)
	}
	r.out = "    --name <DistroName>\n"
	if !c.SupportsNameFlag(context.Background()) {
		t.Error("expected SupportsNameFlag true")
	}
	r.out = "WSL version: 3.0.5.0\r\nKernel version: 6.6.87\r\n"
	if got := c.Version(context.Background()); got != "3.0.5.0" {
		t.Errorf("version = %q, want 3.0.5.0", got)
	}
	got := AllExisting("ubuntu", []Installed{{Name: "Ubuntu-24.04"}, {Name: "docker-desktop"}, {Name: "Ubuntu"}})
	if !reflect.DeepEqual(got, []string{"Ubuntu-24.04", "Ubuntu"}) {
		t.Errorf("AllExisting = %v", got)
	}
}

func TestParseDefaultUser(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "arch wsl.conf",
			in:   "[boot]\nsystemd=true\n\n[user]\ndefault=rocker\n",
			want: "rocker",
		},
		{
			name: "case insensitive with spaces and comments",
			in:   "# header\n[BOOT]\n# default=wrong\ndefault=wrong\n[User]\n; comment\n  Default = alice \r\n",
			want: "alice",
		},
		{
			name: "missing user section",
			in:   "[boot]\nsystemd=true\n",
			want: "",
		},
		{
			name: "user section without default",
			in:   "[user]\n# default=bob\n",
			want: "",
		},
		{
			name: "empty",
			in:   "",
			want: "",
		},
	}
	for _, tc := range tests {
		if got := ParseDefaultUser(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
