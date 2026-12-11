package e2e

import (
	"errors"
	"strings"
	"testing"
)

func TestCLIRuntimeBuildsTheCommonSubset(t *testing.T) {
	var got []string
	rt := CLIRuntime("docker", func(name string, args ...string) ([]byte, error) {
		got = append([]string{name}, args...)
		return nil, nil
	})
	_, err := rt.Run(RunSpec{Image: "ubuntu:24.04", Mounts: map[string]string{"/h": "/umbra"}, Env: map[string]string{"A": "1"}, Cmd: []string{"bash", "/umbra/run.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "docker run --rm -v /h:/umbra -e A=1 ubuntu:24.04 bash /umbra/run.sh"; strings.Join(got, " ") != want {
		t.Fatalf("got %q\nwant %q", strings.Join(got, " "), want)
	}
	if err := rt.Pull("fedora:latest"); err != nil || strings.Join(got, " ") != "docker pull fedora:latest" {
		t.Fatalf("pull: %q %v", strings.Join(got, " "), err)
	}
}

func TestCLIRuntimeSortsMountsAndEnv(t *testing.T) {
	var got string
	rt := CLIRuntime("podman", func(name string, args ...string) ([]byte, error) {
		got = strings.Join(append([]string{name}, args...), " ")
		return nil, nil
	})
	_, _ = rt.Run(RunSpec{Image: "i", Mounts: map[string]string{"/b": "/2", "/a": "/1"}, Env: map[string]string{"Z": "1", "B": "2"}, Cmd: []string{"x"}})
	if want := "podman run --rm -v /a:/1 -v /b:/2 -e B=2 -e Z=1 i x"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func finds(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, x := range names {
			if x == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestFindRuntimeAutoOrder(t *testing.T) {
	if rt, err := FindRuntime("auto", finds("wslc")); err != nil || rt.Name() != "wslc" {
		t.Fatalf("wslc only: %v %v", rt, err)
	}
	if rt, err := FindRuntime("auto", finds("docker", "podman")); err != nil || rt.Name() != "podman" {
		t.Fatalf("docker and podman: %v %v", rt, err)
	}
	if rt, err := FindRuntime("docker", finds("docker", "podman")); err != nil || rt.Name() != "docker" {
		t.Fatalf("docker asked: %v %v", rt, err)
	}
}

func TestFindRuntimeNone(t *testing.T) {
	_, err := FindRuntime("auto", finds())
	for _, n := range []string{"podman", "docker", "wslc"} {
		if err == nil || !strings.Contains(err.Error(), n) {
			t.Fatalf("err = %v, want it to name %s", err, n)
		}
	}
	if _, err := FindRuntime("docker", finds("podman")); err == nil {
		t.Fatal("an asked-for runtime that is missing must fail")
	}
	if _, err := FindRuntime("lxc", finds("lxc")); err == nil {
		t.Fatal("an unknown runtime must fail")
	}
}
