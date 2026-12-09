package reader

import "testing"

func TestTrackedMessage(t *testing.T) {
	for _, c := range []struct {
		ins, del int
		want     string
	}{
		{1, 1, "1 insertion, 1 deletion; text is given with all changes accepted"},
		{0, 2, "0 insertions, 2 deletions; text is given with all changes accepted"},
		{3, 1, "3 insertions, 1 deletion; text is given with all changes accepted"},
	} {
		if got := trackedMessage(c.ins, c.del); got != c.want {
			t.Errorf("trackedMessage(%d, %d) = %q, want %q", c.ins, c.del, got, c.want)
		}
	}
}
