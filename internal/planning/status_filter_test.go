package planning

import (
	"testing"
	"time"
)

func TestStatusFilters(t *testing.T) {
	v := snapshot()
	for _, k := range []string{"A", "B", "C"} {
		v.add(k, "", 1)
		v.state(k, "in_progress")
		v.Remote[k].Task["status"] = "review"
	}
	v.Remote["A"].Task["status"] = "testing"
	v.Remote["A"].Task["status_start_time"] = "2025-01-01T12:00:00+03:00"
	v.Remote["B"].Task["status_start_time"] = "2025-01-01T12:00:00+03:00"
	v.Local["B"]["status"] = "editing"
	if got := run(t, v, "list", "--published", "--status", "review").Tasks; len(got) != 2 {
		t.Fatal(got)
	}
	if got := run(t, v, "list", "--status", "review", "--status-age-over", "24h").Tasks; len(got) != 1 || got[0].Key != "B" {
		t.Fatal(got)
	}
	cutoff := time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC)
	r := row{StatusStartTime: v.Remote["A"].Task["status_start_time"]}
	if r.enteredBefore(cutoff) || !r.enteredBefore(cutoff.Add(time.Nanosecond)) {
		t.Fatal("expected a strict comparison including timezone")
	}
}
