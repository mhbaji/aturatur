package textutil

import (
	"strings"
	"testing"
)

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike(`100%_ok\`); got != `100\%\_ok\\` {
		t.Fatalf("got %q", got)
	}
	if EscapeLike("plain") != "plain" {
		t.Fatal("plain text must be unchanged")
	}
}

func TestSnippet(t *testing.T) {
	text := "Beli ESP32 dan header pin, lalu solder semuanya sebelum hari Jumat supaya sempat diuji"
	got := Snippet(text, "solder", 10)
	if !strings.Contains(got, "solder") || !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("unexpected snippet %q", got)
	}
	if Snippet(text, "SOLDER", 10) != got {
		t.Fatal("search must be case-insensitive")
	}
	if Snippet(text, "tidak ada", 10) != "" {
		t.Fatal("no match -> empty")
	}
	if Snippet(text, "", 10) != "" {
		t.Fatal("empty query -> empty")
	}
	if got := Snippet("pendek", "pen", 40); got != "pendek" {
		t.Fatalf("short text must not get ellipses: %q", got)
	}
	if got := Snippet("baris satu\n\nbaris   dua", "dua", 30); strings.ContainsAny(got, "\n") || got != "baris satu baris dua" {
		t.Fatalf("whitespace must collapse: %q", got)
	}
	if got := Snippet("ÉCOLE café", "café", 3); !strings.Contains(got, "café") {
		t.Fatalf("unicode: %q", got)
	}
}
