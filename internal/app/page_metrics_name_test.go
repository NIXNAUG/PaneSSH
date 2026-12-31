package app

import "testing"

func TestSystemName(t *testing.T) {
	for in, want := range map[string][2]string{
		"Debian GNU/Linux 12 (bookworm)": {"Debian GNU/Linux 12", "bookworm"},
		"Ubuntu 24.04.1 LTS":             {"Ubuntu 24.04.1 LTS", ""},
		"(odd)":                          {"(odd)", ""},
		"":                               {"", ""},
	} {
		if name, release := systemName(in); name != want[0] || release != want[1] {
			t.Errorf("%q: %q, %q", in, name, release)
		}
	}
}
