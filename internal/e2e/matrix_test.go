package e2e

import (
	"fmt"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestMatrixPerDistro(t *testing.T) {
	got := Matrix([]string{"ubuntu"}, 3)
	want := []Case{
		{"ubuntu", "ubuntu:24.04", umbra.ProfileDefault, 1},
		{"ubuntu", "ubuntu:24.04", umbra.ProfileDefault, 2},
		{"ubuntu", "ubuntu:24.04", umbra.ProfileDefault, 3},
		{"ubuntu", "ubuntu:24.04", umbra.ProfileMinimal, 1},
		{"ubuntu", "ubuntu:24.04", umbra.ProfileFull, 1},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestMatrixImages(t *testing.T) {
	got := Matrix([]string{"fedora", "arch"}, 1)
	if len(got) != 6 || got[0].Image != "fedora:latest" || got[3].Image != "archlinux:latest" {
		t.Fatalf("got %v", got)
	}
}
