package winutil

import (
	"os"
	"testing"
)

func TestTreeMemory(t *testing.T) {
	m := TreeMemory([]int{os.Getpid()})
	if n := m[os.Getpid()]; n < 1<<20 || n > 4<<30 {
		t.Fatalf("own memory %d bytes", n)
	}
	if used, total := Memory(); used == 0 || total < used {
		t.Fatalf("memory %d of %d", used, total)
	}
}
