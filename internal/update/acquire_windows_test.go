//go:build windows

package update

import (
	"strings"
	"testing"
)

func TestAcquireAcceptsCaseVariantOfCurrentExecutable(t *testing.T) {
	f := newFixture(t)
	f.publish("b1", "1.0.0", 1)
	if _, err := f.m.Apply(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	executable := f.m.path("current/" + componentFilename("astra"))
	lease, err := Acquire(strings.ToLower(executable))
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
}
