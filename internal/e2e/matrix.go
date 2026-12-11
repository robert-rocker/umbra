package e2e

import "github.com/robert-rocker/umbra/pkg/umbra"

// Images are the fresh images per distro (setup v2, D18).
var Images = map[string]string{
	"ubuntu": "ubuntu:24.04",
	"fedora": "fedora:latest",
	"arch":   "archlinux:latest",
}

// Case is one run: a distro's image, a profile and the run's number.
type Case struct {
	Distro, Image string
	Profile       umbra.Profile
	Run           int
}

// Matrix is the runs per distro (D27): the default profile defaultRepeats times, for its
// median, then minimal and full once. An unknown distro is used as its own image name.
func Matrix(distros []string, defaultRepeats int) []Case {
	var out []Case
	for _, d := range distros {
		img := Images[d]
		if img == "" {
			img = d
		}
		for i := 1; i <= defaultRepeats; i++ {
			out = append(out, Case{d, img, umbra.ProfileDefault, i})
		}
		out = append(out, Case{d, img, umbra.ProfileMinimal, 1}, Case{d, img, umbra.ProfileFull, 1})
	}
	return out
}
