package position

import "testing"

func f(v float64) *float64 { return &v }

func TestBetween(t *testing.T) {
	cases := []struct {
		name       string
		prev, next *float64
		want       float64
	}{
		{"empty list", nil, nil, Step},
		{"append at end", f(3000), nil, 3000 + Step},
		{"insert at start", nil, f(1024), 1024 - Step},
		{"middle", f(1024), f(2048), 1536},
		{"tiny gap still between", f(1), f(1.000002), 1.000001},
	}
	for _, c := range cases {
		got := Between(c.prev, c.next)
		if d := got - c.want; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
		if c.prev != nil && got <= *c.prev {
			t.Errorf("%s: result %v not after prev %v", c.name, got, *c.prev)
		}
		if c.next != nil && got >= *c.next {
			t.Errorf("%s: result %v not before next %v", c.name, got, *c.next)
		}
	}
}

func TestNeedsRebalance(t *testing.T) {
	if NeedsRebalance(nil, f(1)) || NeedsRebalance(f(1), nil) || NeedsRebalance(nil, nil) {
		t.Fatal("open-ended insert never needs rebalance")
	}
	if NeedsRebalance(f(1), f(2)) {
		t.Fatal("normal gap must not rebalance")
	}
	if !NeedsRebalance(f(1), f(1.0000001)) {
		t.Fatal("gap below MinGap must rebalance")
	}
	if !NeedsRebalance(f(5), f(5)) {
		t.Fatal("equal positions must rebalance")
	}
}

func TestRepeatedInsertionEventuallyTriggersRebalance(t *testing.T) {
	prev, next := f(1024), f(2048)
	for i := 0; i < 100; i++ {
		if NeedsRebalance(prev, next) {
			if i < 20 {
				t.Fatalf("rebalance too early at step %d", i)
			}
			return
		}
		mid := Between(prev, next)
		next = &mid // always insert just after prev: the gap halves every time
	}
	t.Fatal("rebalance never triggered")
}

func TestRenumber(t *testing.T) {
	got := Renumber(3)
	if len(got) != 3 || got[0] != Step || got[1] != 2*Step || got[2] != 3*Step {
		t.Fatalf("unexpected %v", got)
	}
	if len(Renumber(0)) != 0 {
		t.Fatal("zero items -> empty")
	}
}
