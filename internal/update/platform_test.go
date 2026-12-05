package update

import (
	"io/fs"
	"testing"
)

func TestComponentModeValidForOS(t *testing.T) {
	for _, test := range []struct {
		name string
		goos string
		mode fs.FileMode
		want bool
	}{
		{name: "windows writable", goos: "windows", mode: 0666, want: true},
		{name: "windows readonly", goos: "windows", mode: 0444, want: true},
		{name: "windows directory", goos: "windows", mode: fs.ModeDir | 0755, want: false},
		{name: "unix executable", goos: "linux", mode: 0755, want: true},
		{name: "unix missing execute bits", goos: "linux", mode: 0666, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := componentModeValidForOS(test.mode, test.goos); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestCheckInstallSupportForOS(t *testing.T) {
	if err := checkInstallSupportForOS("windows"); err == nil {
		t.Fatal("Windows install must fail before initialization until native ACL support lands")
	}
	for _, goos := range []string{"darwin", "linux"} {
		if err := checkInstallSupportForOS(goos); err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
	}
}
