package rotate

import (
	"reflect"
	"testing"
)

func TestOldest(t *testing.T) {
	names := []string{"app-20261218.db", "app-20261215.db", "app-20261217.db", "app-20261216.db"}
	if got := Oldest(names, 2); !reflect.DeepEqual(got, []string{"app-20261215.db", "app-20261216.db"}) {
		t.Fatalf("got %v", got)
	}
	if got := Oldest(names, 4); got != nil {
		t.Fatalf("nothing to delete, got %v", got)
	}
	if got := Oldest(names, 10); got != nil {
		t.Fatalf("keep > len, got %v", got)
	}
	if got := Oldest(names, 0); len(got) != 4 {
		t.Fatalf("keep 0 deletes all, got %v", got)
	}
	if names[0] != "app-20261218.db" {
		t.Fatal("input must not be modified")
	}
}
