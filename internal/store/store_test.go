package store_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aturatur/internal/db"
	"aturatur/internal/store"
	"aturatur/migrations"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(context.Background(), d, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return store.New(d)
}

func TestBoardLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	b1, err := s.CreateBoard(ctx, "  Alpha  ")
	if err != nil {
		t.Fatal(err)
	}
	if b1.Title != "Alpha" {
		t.Fatalf("title not trimmed: %q", b1.Title)
	}
	b2, _ := s.CreateBoard(ctx, "Beta")
	if b2.Position <= b1.Position {
		t.Fatalf("new board must go last: %v <= %v", b2.Position, b1.Position)
	}

	if _, err := s.CreateBoard(ctx, "   "); !errors.Is(err, store.ErrInvalidTitle) {
		t.Fatalf("want ErrInvalidTitle, got %v", err)
	}
	if _, err := s.CreateBoard(ctx, strings.Repeat("x", 201)); !errors.Is(err, store.ErrInvalidTitle) {
		t.Fatalf("want ErrInvalidTitle for long title, got %v", err)
	}

	title := "Alpha 2"
	got, err := s.UpdateBoard(ctx, b1.ID, store.BoardPatch{Title: &title})
	if err != nil || got.Title != "Alpha 2" {
		t.Fatalf("update: %v %+v", err, got)
	}

	archived := true
	if _, err := s.UpdateBoard(ctx, b2.ID, store.BoardPatch{Archived: &archived}); err != nil {
		t.Fatal(err)
	}
	boards, _ := s.ListBoards(ctx)
	if len(boards) != 1 || boards[0].ID != b1.ID {
		t.Fatalf("archived board must be hidden: %+v", boards)
	}

	if _, err := s.UpdateBoard(ctx, 9999, store.BoardPatch{Title: &title}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.DeleteBoard(ctx, b1.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBoard(ctx, b1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete: want ErrNotFound, got %v", err)
	}
}

func TestListsAndCardsOrderingAndCascade(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "Board")

	l1, err := s.CreateList(ctx, b.ID, "Todo")
	if err != nil {
		t.Fatal(err)
	}
	l2, _ := s.CreateList(ctx, b.ID, "Done")
	if l2.Position <= l1.Position {
		t.Fatal("lists must append")
	}
	if _, err := s.CreateList(ctx, 9999, "X"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("list on missing board: %v", err)
	}

	c1, err := s.CreateCard(ctx, l1.ID, "First")
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := s.CreateCard(ctx, l1.ID, "Second")
	if c2.Position <= c1.Position {
		t.Fatal("cards must append")
	}
	if _, err := s.CreateCard(ctx, 9999, "X"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("card on missing list: %v", err)
	}

	desc, done := "details", true
	c, err := s.UpdateCard(ctx, c1.ID, store.CardPatch{Description: &desc, Done: &done})
	if err != nil || c.Description != "details" || !c.Done || c.Title != "First" {
		t.Fatalf("update card: %v %+v", err, c)
	}
	long := strings.Repeat("x", 20001)
	if _, err := s.UpdateCard(ctx, c1.ID, store.CardPatch{Description: &long}); !errors.Is(err, store.ErrInvalidDescription) {
		t.Fatalf("want ErrInvalidDescription, got %v", err)
	}

	full, err := s.GetBoardFull(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Lists) != 2 || len(full.Lists[0].Cards) != 2 || len(full.Lists[1].Cards) != 0 {
		t.Fatalf("unexpected board shape: %+v", full)
	}
	if full.Lists[0].Cards[0].Title != "First" || full.Lists[0].Cards[1].Title != "Second" {
		t.Fatal("cards out of order")
	}

	archived := true
	s.UpdateCard(ctx, c2.ID, store.CardPatch{Archived: &archived})
	full, _ = s.GetBoardFull(ctx, b.ID)
	if len(full.Lists[0].Cards) != 1 {
		t.Fatal("archived card must be hidden")
	}

	if err := s.DeleteBoard(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCard(ctx, c1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cascade should have removed the card: %v", err)
	}
	if _, err := s.GetBoardFull(ctx, b.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func cardTitles(t *testing.T, s *store.Store, boardID int64) [][]string {
	t.Helper()
	full, err := s.GetBoardFull(context.Background(), boardID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([][]string, len(full.Lists))
	for i, l := range full.Lists {
		out[i] = []string{}
		for _, c := range l.Cards {
			out[i] = append(out[i], c.Title)
		}
	}
	return out
}

func eq(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") }

func id(v int64) *int64 { return &v }

func TestMoveCardWithinAndAcrossLists(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l1, _ := s.CreateList(ctx, b.ID, "L1")
	l2, _ := s.CreateList(ctx, b.ID, "L2")
	a, _ := s.CreateCard(ctx, l1.ID, "A")
	bb, _ := s.CreateCard(ctx, l1.ID, "B")
	c, _ := s.CreateCard(ctx, l1.ID, "C")

	// C goes between A and B (both neighbours given)
	if _, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l1.ID, AfterID: id(a.ID), BeforeID: id(bb.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := cardTitles(t, s, b.ID)[0]; !eq(got, []string{"A", "C", "B"}) {
		t.Fatalf("got %v", got)
	}

	// A to the end (no neighbours)
	if _, err := s.MoveCard(ctx, a.ID, store.MoveCardInput{ListID: l1.ID}); err != nil {
		t.Fatal(err)
	}
	if got := cardTitles(t, s, b.ID)[0]; !eq(got, []string{"C", "B", "A"}) {
		t.Fatalf("got %v", got)
	}

	// B to the top of L1 (before C only)
	if _, err := s.MoveCard(ctx, bb.ID, store.MoveCardInput{ListID: l1.ID, BeforeID: id(c.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := cardTitles(t, s, b.ID)[0]; !eq(got, []string{"B", "C", "A"}) {
		t.Fatalf("got %v", got)
	}

	// C to the empty list L2 (becomes list_id L2)
	moved, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l2.ID})
	if err != nil || moved.ListID != l2.ID {
		t.Fatalf("cross-list move: %v %+v", err, moved)
	}
	got := cardTitles(t, s, b.ID)
	if !eq(got[0], []string{"B", "A"}) || !eq(got[1], []string{"C"}) {
		t.Fatalf("got %v", got)
	}

	// A after C in L2 (after only)
	if _, err := s.MoveCard(ctx, a.ID, store.MoveCardInput{ListID: l2.ID, AfterID: id(c.ID)}); err != nil {
		t.Fatal(err)
	}
	got = cardTitles(t, s, b.ID)
	if !eq(got[0], []string{"B"}) || !eq(got[1], []string{"C", "A"}) {
		t.Fatalf("got %v", got)
	}
}

func TestMoveCardRejectsBadInput(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l1, _ := s.CreateList(ctx, b.ID, "L1")
	l2, _ := s.CreateList(ctx, b.ID, "L2")
	a, _ := s.CreateCard(ctx, l1.ID, "A")
	x, _ := s.CreateCard(ctx, l1.ID, "X")
	y, _ := s.CreateCard(ctx, l2.ID, "Y")

	cases := []struct {
		name string
		id   int64
		in   store.MoveCardInput
		want error
	}{
		{"missing card", 9999, store.MoveCardInput{ListID: l1.ID}, store.ErrNotFound},
		{"missing target list", a.ID, store.MoveCardInput{ListID: 9999}, store.ErrTargetNotFound},
		{"zero list id", a.ID, store.MoveCardInput{}, store.ErrInvalidMove},
		{"neighbour is itself", a.ID, store.MoveCardInput{ListID: l1.ID, AfterID: id(a.ID)}, store.ErrInvalidMove},
		{"neighbour in other list", a.ID, store.MoveCardInput{ListID: l1.ID, AfterID: id(y.ID)}, store.ErrInvalidMove},
		{"neighbour missing", a.ID, store.MoveCardInput{ListID: l1.ID, BeforeID: id(9999)}, store.ErrInvalidMove},
		{"inverted neighbours", y.ID, store.MoveCardInput{ListID: l1.ID, AfterID: id(x.ID), BeforeID: id(a.ID)}, store.ErrInvalidMove},
		{"same neighbour twice", y.ID, store.MoveCardInput{ListID: l1.ID, AfterID: id(a.ID), BeforeID: id(a.ID)}, store.ErrInvalidMove},
	}
	for _, c := range cases {
		if _, err := s.MoveCard(ctx, c.id, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", c.name, err, c.want)
		}
	}
	// a failed move must not change anything
	if got := cardTitles(t, s, b.ID); !eq(got[0], []string{"A", "X"}) || !eq(got[1], []string{"Y"}) {
		t.Fatalf("data changed by failed moves: %v", got)
	}
}

func TestMoveCardRebalancesWhenGapIsTooSmall(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	first, _ := s.CreateCard(ctx, l.ID, "first")
	last, _ := s.CreateCard(ctx, l.ID, "last")

	// Insert 40 cards, each directly after "first": the gap keeps halving
	// until it falls below the minimum and a rebalance must kick in.
	for i := 0; i < 40; i++ {
		c, _ := s.CreateCard(ctx, l.ID, "m")
		if _, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l.ID, AfterID: id(first.ID), BeforeID: nil}); err != nil {
			t.Fatalf("move %d: %v", i, err)
		}
	}
	full, _ := s.GetBoardFull(ctx, b.ID)
	cards := full.Lists[0].Cards
	if len(cards) != 42 || cards[0].ID != first.ID || cards[41].ID != last.ID {
		t.Fatalf("order broken after many inserts: first=%s last=%s n=%d",
			cards[0].Title, cards[len(cards)-1].Title, len(cards))
	}
	for i := 1; i < len(cards); i++ {
		if cards[i].Position <= cards[i-1].Position {
			t.Fatalf("positions not strictly increasing at %d", i)
		}
	}
}

func TestMoveList(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	other, _ := s.CreateBoard(ctx, "Other")
	l1, _ := s.CreateList(ctx, b.ID, "L1")
	l2, _ := s.CreateList(ctx, b.ID, "L2")
	l3, _ := s.CreateList(ctx, b.ID, "L3")
	foreign, _ := s.CreateList(ctx, other.ID, "F")

	names := func() []string {
		full, _ := s.GetBoardFull(ctx, b.ID)
		var out []string
		for _, l := range full.Lists {
			out = append(out, l.Title)
		}
		return out
	}

	if _, err := s.MoveList(ctx, l3.ID, store.MoveListInput{BeforeID: id(l1.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := names(); !eq(got, []string{"L3", "L1", "L2"}) {
		t.Fatalf("got %v", got)
	}
	if _, err := s.MoveList(ctx, l3.ID, store.MoveListInput{AfterID: id(l2.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := names(); !eq(got, []string{"L1", "L2", "L3"}) {
		t.Fatalf("got %v", got)
	}
	if _, err := s.MoveList(ctx, l1.ID, store.MoveListInput{AfterID: id(foreign.ID)}); !errors.Is(err, store.ErrInvalidMove) {
		t.Fatalf("list from another board must be rejected, got %v", err)
	}
	if _, err := s.MoveList(ctx, 9999, store.MoveListInput{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDueDateSetClearAndKeep(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")

	day := "2026-12-31"
	got, err := s.UpdateCard(ctx, c.ID, store.CardPatch{DueDate: store.OptionalString{Set: true, Value: &day}})
	if err != nil || got.DueDate == nil || *got.DueDate != day {
		t.Fatalf("set: %v %+v", err, got.DueDate)
	}
	// a patch that does not mention due_date keeps it
	title := "renamed"
	got, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{Title: &title})
	if got.DueDate == nil || *got.DueDate != day {
		t.Fatal("absent due_date must be kept")
	}
	// explicit null clears it
	got, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{DueDate: store.OptionalString{Set: true}})
	if got.DueDate != nil {
		t.Fatalf("null must clear, got %v", *got.DueDate)
	}
	bad := "31-12-2026"
	if _, err := s.UpdateCard(ctx, c.ID, store.CardPatch{DueDate: store.OptionalString{Set: true, Value: &bad}}); !errors.Is(err, store.ErrInvalidDate) {
		t.Fatalf("want ErrInvalidDate, got %v", err)
	}
}

func TestLabelsAttachAndBoardIsolation(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b1, _ := s.CreateBoard(ctx, "B1")
	b2, _ := s.CreateBoard(ctx, "B2")
	l1, _ := s.CreateList(ctx, b1.ID, "L")
	card, _ := s.CreateCard(ctx, l1.ID, "C")

	red, err := s.CreateLabel(ctx, b1.ID, store.LabelInput{Name: "Urgent", Color: "#ef4444"})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.CreateLabel(ctx, b2.ID, store.LabelInput{Color: "#3b82f6"})

	if _, err := s.CreateLabel(ctx, b1.ID, store.LabelInput{Color: "red"}); !errors.Is(err, store.ErrInvalidColor) {
		t.Fatalf("want ErrInvalidColor, got %v", err)
	}
	if _, err := s.CreateLabel(ctx, 9999, store.LabelInput{Color: "#ef4444"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	for i := 0; i < 2; i++ { // attaching twice is harmless
		if err := s.AttachLabel(ctx, card.ID, red.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AttachLabel(ctx, card.ID, other.ID); !errors.Is(err, store.ErrInvalidLabel) {
		t.Fatalf("label from another board: got %v", err)
	}
	if err := s.AttachLabel(ctx, card.ID, 9999); !errors.Is(err, store.ErrTargetNotFound) {
		t.Fatalf("missing label: got %v", err)
	}
	if err := s.AttachLabel(ctx, 9999, red.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing card: got %v", err)
	}

	full, _ := s.GetBoardFull(ctx, b1.ID)
	if len(full.Labels) != 1 || len(full.Lists[0].Cards[0].LabelIDs) != 1 || full.Lists[0].Cards[0].LabelIDs[0] != red.ID {
		t.Fatalf("board must expose labels: %+v", full)
	}

	name := "Penting"
	upd, err := s.UpdateLabel(ctx, red.ID, store.LabelPatch{Name: &name})
	if err != nil || upd.Name != "Penting" || upd.Color != "#ef4444" {
		t.Fatalf("update label: %v %+v", err, upd)
	}

	// deleting a label detaches it from cards
	if err := s.DeleteLabel(ctx, red.ID); err != nil {
		t.Fatal(err)
	}
	full, _ = s.GetBoardFull(ctx, b1.ID)
	if len(full.Labels) != 0 || len(full.Lists[0].Cards[0].LabelIDs) != 0 {
		t.Fatalf("label delete must cascade: %+v", full)
	}
	if err := s.DetachLabel(ctx, card.ID, red.ID); err != nil {
		t.Fatalf("detach must be idempotent: %v", err)
	}
}

func TestChecklistsCountsAndDetail(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	card, _ := s.CreateCard(ctx, l.ID, "C")
	plain, _ := s.CreateCard(ctx, l.ID, "no checklist")

	k, err := s.CreateChecklist(ctx, card.ID, "Persiapan")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateChecklist(ctx, 9999, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	i1, _ := s.CreateItem(ctx, k.ID, "Beli ESP32")
	i2, _ := s.CreateItem(ctx, k.ID, "Solder header")
	s.CreateItem(ctx, k.ID, "Uji")
	if i2.Position <= i1.Position {
		t.Fatal("items must append")
	}
	if _, err := s.CreateItem(ctx, k.ID, "  "); !errors.Is(err, store.ErrInvalidTitle) {
		t.Fatalf("want ErrInvalidTitle, got %v", err)
	}
	if _, err := s.CreateItem(ctx, 9999, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	done := true
	if it, err := s.UpdateItem(ctx, i1.ID, store.ItemPatch{Done: &done}); err != nil || !it.Done || it.Text != "Beli ESP32" {
		t.Fatalf("update item: %v %+v", err, it)
	}

	full, _ := s.GetBoardFull(ctx, b.ID)
	for _, c := range full.Lists[0].Cards {
		switch c.ID {
		case card.ID:
			if c.ChecklistTotal != 3 || c.ChecklistDone != 1 {
				t.Fatalf("counts %d/%d", c.ChecklistDone, c.ChecklistTotal)
			}
		case plain.ID:
			if c.ChecklistTotal != 0 {
				t.Fatal("card without checklist must have 0 items")
			}
		}
	}

	d, err := s.GetCardDetail(ctx, card.ID)
	if err != nil || len(d.Checklists) != 1 || len(d.Checklists[0].Items) != 3 || d.Card.ChecklistTotal != 3 || d.Card.ChecklistDone != 1 {
		t.Fatalf("detail: %v %+v", err, d)
	}
	if _, err := s.GetCardDetail(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	title := "Baru"
	if k2, err := s.UpdateChecklist(ctx, k.ID, title); err != nil || k2.Title != "Baru" {
		t.Fatalf("rename: %v %+v", err, k2)
	}

	// deleting the card cascades to checklists and items
	s.DeleteCard(ctx, card.ID)
	if err := s.DeleteItem(ctx, i1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("items must be gone with the card: %v", err)
	}
}

func TestMoveCardAcrossBoardsIsRejected(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b1, _ := s.CreateBoard(ctx, "B1")
	b2, _ := s.CreateBoard(ctx, "B2")
	l1, _ := s.CreateList(ctx, b1.ID, "L1")
	l2, _ := s.CreateList(ctx, b2.ID, "L2")
	c, _ := s.CreateCard(ctx, l1.ID, "C")
	if _, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l2.ID}); !errors.Is(err, store.ErrInvalidMove) {
		t.Fatalf("want ErrInvalidMove, got %v", err)
	}
}

func TestSearchCards(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	other, _ := s.CreateBoard(ctx, "Other")
	l, _ := s.CreateList(ctx, b.ID, "Todo")
	ol, _ := s.CreateList(ctx, other.ID, "X")

	c1, _ := s.CreateCard(ctx, l.ID, "Beli ESP32")
	c2, _ := s.CreateCard(ctx, l.ID, "Naskah")
	c3, _ := s.CreateCard(ctx, l.ID, "Uji")
	s.CreateCard(ctx, ol.ID, "ESP32 di board lain")
	d2, d3 := "100% selesai_sebagian", "solder ESP32 dulu sebelum diuji"
	s.UpdateCard(ctx, c2.ID, store.CardPatch{Description: &d2})
	s.UpdateCard(ctx, c3.ID, store.CardPatch{Description: &d3})
	k, _ := s.CreateChecklist(ctx, c2.ID, "k")
	s.CreateItem(ctx, k.ID, "cek kabel")

	titles := func(q string) []string {
		hits, err := s.SearchCards(ctx, b.ID, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range hits {
			out = append(out, h.Title)
		}
		return out
	}

	if got := titles("esp32"); !eq(got, []string{"Beli ESP32", "Uji"}) {
		t.Fatalf("title match must come first, other boards excluded: %v", got)
	}
	hits, _ := s.SearchCards(ctx, b.ID, "solder")
	if len(hits) != 1 || hits[0].CardID != c3.ID || hits[0].ListTitle != "Todo" || !strings.Contains(hits[0].Snippet, "solder") {
		t.Fatalf("description match with snippet: %+v", hits)
	}
	if got := titles("kabel"); !eq(got, []string{"Naskah"}) {
		t.Fatalf("checklist item match: %v", got)
	}
	if got := titles("%"); !eq(got, []string{"Naskah"}) {
		t.Fatalf("%% must be literal: %v", got)
	}
	if got := titles("_"); !eq(got, []string{"Naskah"}) {
		t.Fatalf("_ must be literal: %v", got)
	}
	if got := titles("zzz"); len(got) != 0 {
		t.Fatalf("no match: %v", got)
	}
	if got := titles(""); len(got) != 0 {
		t.Fatalf("empty query: %v", got)
	}
	archived := true
	s.UpdateCard(ctx, c1.ID, store.CardPatch{Archived: &archived})
	if got := titles("beli"); len(got) != 0 {
		t.Fatalf("archived cards must not appear: %v", got)
	}
	if _, err := s.SearchCards(ctx, b.ID, strings.Repeat("x", 101)); err == nil {
		t.Fatal("over-long query must be rejected")
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	got, err := s.GetSettings(ctx)
	if err != nil || got.Theme != nil || got.LastBoardID != nil {
		t.Fatalf("defaults must be empty: %v %+v", err, got)
	}
	dark, board := "dark", int64(7)
	got, err = s.UpdateSettings(ctx, store.SettingsPatch{Theme: &dark, LastBoardID: &board})
	if err != nil || got.Theme == nil || *got.Theme != "dark" || got.LastBoardID == nil || *got.LastBoardID != 7 {
		t.Fatalf("update: %v %+v", err, got)
	}
	light := "light"
	got, _ = s.UpdateSettings(ctx, store.SettingsPatch{Theme: &light}) // board untouched
	if *got.Theme != "light" || got.LastBoardID == nil || *got.LastBoardID != 7 {
		t.Fatalf("partial update: %+v", got)
	}
	bad := "neon"
	if _, err := s.UpdateSettings(ctx, store.SettingsPatch{Theme: &bad}); !errors.Is(err, store.ErrInvalidSetting) {
		t.Fatalf("want ErrInvalidSetting, got %v", err)
	}
	zero := int64(0)
	if _, err := s.UpdateSettings(ctx, store.SettingsPatch{LastBoardID: &zero}); !errors.Is(err, store.ErrInvalidSetting) {
		t.Fatalf("want ErrInvalidSetting, got %v", err)
	}
}

func TestDatesAndStatus(t *testing.T) {
	ctx := context.Background()
	store.Today = func() string { return "2026-12-18" }
	defer func() { store.Today = func() string { return time.Now().Format("2006-01-02") } }()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	if c.Status != store.StatusNotStarted || c.StartDate != nil || c.DoneAt != nil || c.OnHold {
		t.Fatalf("new card: %+v", c)
	}

	str := func(v string) store.OptionalString { return store.OptionalString{Set: true, Value: &v} }
	clear := store.OptionalString{Set: true}

	// start in the past -> in progress; in the future -> not started
	c, err := s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str("2026-12-10"), DueDate: str("2026-12-20")})
	if err != nil || c.Status != store.StatusInProgress {
		t.Fatalf("in progress: %v %+v", err, c)
	}
	c, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str("2026-12-19")})
	if c.Status != store.StatusNotStarted {
		t.Fatalf("future start: %s", c.Status)
	}

	// range and format validation; failed patches change nothing
	if _, err := s.UpdateCard(ctx, c.ID, store.CardPatch{DueDate: str("2026-12-01")}); !errors.Is(err, store.ErrInvalidDateRange) {
		t.Fatalf("due before stored start: %v", err)
	}
	if _, err := s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str("2026-02-30")}); !errors.Is(err, store.ErrInvalidDate) {
		t.Fatalf("impossible date: %v", err)
	}
	if _, err := s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str("2026-12-25"), DueDate: str("2026-12-24")}); !errors.Is(err, store.ErrInvalidDateRange) {
		t.Fatalf("start after due in one patch: %v", err)
	}
	// clearing the due date makes any start valid again
	c, err = s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str("2026-12-10"), DueDate: clear})
	if err != nil || c.DueDate != nil || *c.StartDate != "2026-12-10" {
		t.Fatalf("clear due: %v %+v", err, c)
	}

	// on hold, then done wins; done_at is set once and cleared on reopen
	yes, no := true, false
	c, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{OnHold: &yes})
	if c.Status != store.StatusOnHold {
		t.Fatalf("on hold: %s", c.Status)
	}
	c, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{Done: &yes})
	if c.Status != store.StatusDone || c.DoneAt == nil {
		t.Fatalf("done: %+v", c)
	}
	first := *c.DoneAt
	c, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{Done: &yes})
	if *c.DoneAt != first {
		t.Fatalf("done_at must not change when already done")
	}
	c, _ = s.UpdateCard(ctx, c.ID, store.CardPatch{Done: &no, OnHold: &no})
	if c.DoneAt != nil || c.Status != store.StatusInProgress {
		t.Fatalf("reopen: %+v", c)
	}

	// checklist items
	k, _ := s.CreateChecklist(ctx, c.ID, "k")
	it, _ := s.CreateItem(ctx, k.ID, "i")
	if it.Status != store.StatusNotStarted || it.DueDate != nil {
		t.Fatalf("new item: %+v", it)
	}
	it, err = s.UpdateItem(ctx, it.ID, store.ItemPatch{StartDate: str("2026-12-18"), DueDate: str("2026-12-18")})
	if err != nil || it.Status != store.StatusInProgress {
		t.Fatalf("item dates: %v %+v", err, it)
	}
	if _, err := s.UpdateItem(ctx, it.ID, store.ItemPatch{DueDate: str("2026-12-17")}); !errors.Is(err, store.ErrInvalidDateRange) {
		t.Fatalf("item range: %v", err)
	}
	it, _ = s.UpdateItem(ctx, it.ID, store.ItemPatch{Done: &yes})
	if it.Status != store.StatusDone || it.DoneAt == nil {
		t.Fatalf("item done: %+v", it)
	}
	d, _ := s.GetCardDetail(ctx, c.ID)
	got := d.Checklists[0].Items[0]
	if got.DueDate == nil || *got.DueDate != "2026-12-18" || got.Status != store.StatusDone {
		t.Fatalf("detail must carry item dates: %+v", got)
	}
}

func TestTransferCard(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, _ := s.CreateBoard(ctx, "A")
	b, _ := s.CreateBoard(ctx, "B")
	la, _ := s.CreateList(ctx, a.ID, "LA")
	lb, _ := s.CreateList(ctx, b.ID, "LB")
	la2, _ := s.CreateList(ctx, a.ID, "LA2")

	c, _ := s.CreateCard(ctx, la.ID, "Pindah")
	other, _ := s.CreateCard(ctx, la2.ID, "Lain")
	b1, _ := s.CreateCard(ctx, lb.ID, "B1")
	b2, _ := s.CreateCard(ctx, lb.ID, "B2")
	_ = other

	// labels: "Urgent/red" exists in B (different case of colour), "Baru/blue" does not
	red, _ := s.CreateLabel(ctx, a.ID, store.LabelInput{Name: "Urgent", Color: "#ff0000"})
	blue, _ := s.CreateLabel(ctx, a.ID, store.LabelInput{Name: "Baru", Color: "#0000ff"})
	bRed, _ := s.CreateLabel(ctx, b.ID, store.LabelInput{Name: "Urgent", Color: "#FF0000"})
	s.AttachLabel(ctx, c.ID, red.ID)
	s.AttachLabel(ctx, c.ID, blue.ID)
	k, _ := s.CreateChecklist(ctx, c.ID, "k")
	s.CreateItem(ctx, k.ID, "item")
	d := "2026-12-31"
	s.UpdateCard(ctx, c.ID, store.CardPatch{DueDate: store.OptionalString{Set: true, Value: &d}})

	res, err := s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: lb.ID, Place: "top"})
	if err != nil || !res.BoardChanged || res.LabelsCreated != 1 || res.Card.ListID != lb.ID {
		t.Fatalf("transfer: %v %+v", err, res)
	}
	full, _ := s.GetBoardFull(ctx, b.ID)
	var titles []string
	for _, cc := range full.Lists[0].Cards {
		titles = append(titles, cc.Title)
	}
	if !eq(titles, []string{"Pindah", "B1", "B2"}) {
		t.Fatalf("top placement: %v", titles)
	}
	moved := full.Lists[0].Cards[0]
	if len(moved.LabelIDs) != 2 || moved.ChecklistTotal != 1 || moved.DueDate == nil || *moved.DueDate != d {
		t.Fatalf("card must keep checklist, date and get 2 labels: %+v", moved)
	}
	if len(full.Labels) != 2 {
		t.Fatalf("B must have exactly one new label (+ the existing one): %+v", full.Labels)
	}
	hasExisting := false
	for _, id := range moved.LabelIDs {
		hasExisting = hasExisting || id == bRed.ID
	}
	if !hasExisting {
		t.Fatalf("existing matching label must be reused")
	}
	// the source board is untouched
	fa, _ := s.GetBoardFull(ctx, a.ID)
	if len(fa.Labels) != 2 {
		t.Fatalf("source labels must stay: %+v", fa.Labels)
	}
	_ = b1
	_ = b2

	// bottom of another list in the same board: no label work
	res, err = s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: lb.ID, Place: "bottom"})
	if err != nil || res.BoardChanged || res.LabelsCreated != 0 {
		t.Fatalf("same board: %v %+v", err, res)
	}
	full, _ = s.GetBoardFull(ctx, b.ID)
	if got := full.Lists[0].Cards[len(full.Lists[0].Cards)-1].Title; got != "Pindah" {
		t.Fatalf("bottom placement: %s", got)
	}

	// errors
	if _, err := s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: 9999}); !errors.Is(err, store.ErrTargetNotFound) {
		t.Fatalf("missing list: %v", err)
	}
	if _, err := s.TransferCard(ctx, 9999, store.TransferCardInput{ListID: lb.ID}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
	if _, err := s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: lb.ID, Place: "middle"}); !errors.Is(err, store.ErrInvalidMove) {
		t.Fatalf("bad place: %v", err)
	}
	// labels cannot be attached across boards any more than before
	if err := s.AttachLabel(ctx, c.ID, red.ID); !errors.Is(err, store.ErrInvalidLabel) {
		t.Fatalf("label of another board: %v", err)
	}
}

func TestAttachments(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	c2, _ := s.CreateCard(ctx, l.ID, "C2")

	stored := strings.Repeat("a", 32)
	f, err := s.AddFileAttachment(ctx, c.ID, "laporan.pdf", stored, "application/pdf", 1234)
	if err != nil || f.Kind != store.KindFile || f.URL != nil || f.StoredName != stored || f.Size != 1234 {
		t.Fatalf("file: %v %+v", err, f)
	}
	lk, err := s.AddLinkAttachment(ctx, c.ID, "https://example.com/x?y=1", "")
	if err != nil || lk.Kind != store.KindLink || lk.URL == nil || *lk.URL != "https://example.com/x?y=1" || lk.Title != "example.com" {
		t.Fatalf("link with default title: %v %+v", err, lk)
	}
	lk2, err := s.AddLinkAttachment(ctx, c.ID, "https://example.org", "  Dokumen  ")
	if err != nil || lk2.Title != "Dokumen" {
		t.Fatalf("link title: %v %+v", err, lk2)
	}

	for _, bad := range []string{"", "javascript:alert(1)", "ftp://x.com", "example.com", "https://u:p@x.com"} {
		if _, err := s.AddLinkAttachment(ctx, c.ID, bad, ""); !errors.Is(err, store.ErrInvalidURL) {
			t.Fatalf("%q must be an invalid url: %v", bad, err)
		}
	}
	if _, err := s.AddLinkAttachment(ctx, 9999, "https://a.com", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
	if _, err := s.AddFileAttachment(ctx, c.ID, "x", stored, "", 1); err == nil {
		t.Fatal("duplicate stored name must be rejected")
	}
	if _, err := s.AddFileAttachment(ctx, c.ID, "big", strings.Repeat("b", 32), "", 20*1024*1024+1); err == nil {
		t.Fatal("file over 20 MB must be rejected by the schema")
	}

	d, err := s.GetCardDetail(ctx, c.ID)
	if err != nil || len(d.Attachments) != 3 || d.Card.AttachmentCount != 3 || d.Attachments[0].ID != f.ID {
		t.Fatalf("detail: %v %+v", err, d.Attachments)
	}
	full, _ := s.GetBoardFull(ctx, b.ID)
	counts := map[string]int64{}
	for _, cc := range full.Lists[0].Cards {
		counts[cc.Title] = cc.AttachmentCount
	}
	if counts["C"] != 3 || counts["C2"] != 0 {
		t.Fatalf("board counts: %v", counts)
	}

	names, _ := s.StoredNames(ctx)
	if len(names) != 1 || !names[stored] {
		t.Fatalf("stored names: %v", names)
	}
	got, err := s.GetAttachment(ctx, f.ID)
	if err != nil || got.StoredName != stored {
		t.Fatalf("get: %v %+v", err, got)
	}

	del, err := s.DeleteAttachment(ctx, f.ID)
	if err != nil || del.StoredName != stored {
		t.Fatalf("delete returns the row so the file can be removed: %v %+v", err, del)
	}
	if _, err := s.DeleteAttachment(ctx, f.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}

	// attachments belong to the card: they go when the card goes, and travel when it moves board
	other, _ := s.CreateBoard(ctx, "Other")
	ol, _ := s.CreateList(ctx, other.ID, "OL")
	if _, err := s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: ol.ID}); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.GetCardDetail(ctx, c.ID); len(d.Attachments) != 2 {
		t.Fatalf("attachments must follow the card: %+v", d.Attachments)
	}
	_ = c2
	if err := s.DeleteCard(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if names, _ := s.StoredNames(ctx); len(names) != 0 {
		t.Fatalf("rows must cascade: %v", names)
	}
}

func TestDashboard(t *testing.T) {
	ctx := context.Background()
	store.Today = func() string { return "2026-12-18" }
	defer func() { store.Today = func() string { return time.Now().Format("2006-01-02") } }()
	s := newStore(t)
	str := func(v string) store.OptionalString { return store.OptionalString{Set: true, Value: &v} }
	yes := true

	b, _ := s.CreateBoard(ctx, "Robot")
	l, _ := s.CreateList(ctx, b.ID, "Todo")
	mk := func(title string, p store.CardPatch) store.Card {
		c, _ := s.CreateCard(ctx, l.ID, title)
		c, err := s.UpdateCard(ctx, c.ID, p)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	notStarted := mk("belum", store.CardPatch{})
	_ = notStarted
	future := mk("nanti", store.CardPatch{StartDate: str("2026-12-25"), DueDate: str("2026-12-30")})
	_ = future
	running := mk("jalan", store.CardPatch{StartDate: str("2026-12-10"), DueDate: str("2026-12-20")})
	late := mk("telat", store.CardPatch{StartDate: str("2026-12-01"), DueDate: str("2026-12-15")})
	hold := mk("tunda", store.CardPatch{OnHold: &yes, DueDate: str("2026-12-19")})
	done := mk("selesai", store.CardPatch{Done: &yes, DueDate: str("2026-12-01")})

	// items: one running + overdue, one not started, one done; one more on the finished card
	k, _ := s.CreateChecklist(ctx, running.ID, "k")
	i1, _ := s.CreateItem(ctx, k.ID, "solder")
	i2, _ := s.CreateItem(ctx, k.ID, "uji")
	i3, _ := s.CreateItem(ctx, k.ID, "beres")
	s.UpdateItem(ctx, i1.ID, store.ItemPatch{StartDate: str("2026-12-10"), DueDate: str("2026-12-17")})
	s.UpdateItem(ctx, i2.ID, store.ItemPatch{DueDate: str("2026-12-22")})
	s.UpdateItem(ctx, i3.ID, store.ItemPatch{Done: &yes, DueDate: str("2026-12-01")})
	kd, _ := s.CreateChecklist(ctx, done.ID, "kd")
	i4, _ := s.CreateItem(ctx, kd.ID, "di kartu selesai")
	s.UpdateItem(ctx, i4.ID, store.ItemPatch{DueDate: str("2026-12-02")})

	// archived stuff must not count: an archived card, a card in an archived list, a whole archived board
	arch := mk("arsip", store.CardPatch{Archived: &yes, DueDate: str("2026-12-01")})
	_ = arch
	al, _ := s.CreateList(ctx, b.ID, "Arsip")
	ac, _ := s.CreateCard(ctx, al.ID, "di list arsip")
	s.UpdateCard(ctx, ac.ID, store.CardPatch{DueDate: str("2026-12-01")})
	s.UpdateList(ctx, al.ID, store.ListPatch{Archived: &yes})
	ob, _ := s.CreateBoard(ctx, "Lama")
	ol, _ := s.CreateList(ctx, ob.ID, "X")
	oc, _ := s.CreateCard(ctx, ol.ID, "di board arsip")
	s.UpdateCard(ctx, oc.ID, store.CardPatch{DueDate: str("2026-12-01")})
	s.UpdateBoard(ctx, ob.ID, store.BoardPatch{Archived: &yes})

	sum, err := s.DashboardSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantCards := store.StatusCounts{NotStarted: 2, InProgress: 2, OnHold: 1, Done: 1, Total: 6}
	if sum.Cards != wantCards {
		t.Fatalf("cards: got %+v want %+v", sum.Cards, wantCards)
	}
	// items: i1 running, i2 not started, i3 done, i4 (on the done card) not started
	wantItems := store.StatusCounts{NotStarted: 2, InProgress: 1, Done: 1, Total: 4}
	if sum.Items != wantItems {
		t.Fatalf("items: got %+v want %+v", sum.Items, wantItems)
	}

	dl, err := s.Deadlines(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var items []string
	for _, d := range dl.Items {
		items = append(items, d.Title)
	}
	if !eq(items, []string{"solder", "uji"}) {
		t.Fatalf("item deadlines (done items and items of finished cards are left out): %v", items)
	}
	if dl.Items[0].ItemID != i1.ID || dl.Items[0].CardID != running.ID || dl.Items[0].CardTitle != "jalan" || dl.Items[0].Status != store.StatusInProgress {
		t.Fatalf("item details: %+v", dl.Items[0])
	}
	_ = late
	_ = hold

	if dl, _ := s.Deadlines(ctx, 1); len(dl.Items) != 1 || dl.Items[0].Title != "solder" {
		t.Fatalf("limit: %+v", dl.Items)
	}
}

func TestTimeline(t *testing.T) {
	ctx := context.Background()
	store.Today = func() string { return "2026-12-18" }
	defer func() { store.Today = func() string { return time.Now().Format("2006-01-02") } }()
	s := newStore(t)
	str := func(v string) store.OptionalString { return store.OptionalString{Set: true, Value: &v} }
	yes := true

	b, _ := s.CreateBoard(ctx, "Robot")
	l, _ := s.CreateList(ctx, b.ID, "Todo")
	mk := func(title string, p store.CardPatch) store.Card {
		c, _ := s.CreateCard(ctx, l.ID, title)
		c, err := s.UpdateCard(ctx, c.ID, p)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	running := mk("jalan", store.CardPatch{StartDate: str("2026-12-05"), DueDate: str("2026-12-12")})
	mk("lewat", store.CardPatch{StartDate: str("2026-12-01"), DueDate: str("2026-12-09")})
	mk("depan", store.CardPatch{StartDate: str("2026-12-31"), DueDate: str("2027-01-05")})
	mk("terbuka", store.CardPatch{StartDate: str("2026-12-15")})
	mk("selesai tanpa tenggat", store.CardPatch{Done: &yes, StartDate: str("2026-12-02")})
	mk("hanya tenggat", store.CardPatch{DueDate: str("2026-12-20")})
	mk("tanpa tanggal", store.CardPatch{})
	mk("diarsipkan", store.CardPatch{Archived: &yes, DueDate: str("2026-12-20")})
	hold := mk("tunda", store.CardPatch{OnHold: &yes, DueDate: str("2026-12-22")})
	viaItem := mk("lewat item", store.CardPatch{})

	k, _ := s.CreateChecklist(ctx, running.ID, "k")
	in, _ := s.CreateItem(ctx, k.ID, "dalam")
	out, _ := s.CreateItem(ctx, k.ID, "luar")
	s.UpdateItem(ctx, in.ID, store.ItemPatch{StartDate: str("2026-12-11"), DueDate: str("2026-12-12")})
	s.UpdateItem(ctx, out.ID, store.ItemPatch{StartDate: str("2026-12-01"), DueDate: str("2026-12-02")})
	kh, _ := s.CreateChecklist(ctx, hold.ID, "kh")
	ih, _ := s.CreateItem(ctx, kh.ID, "item ditunda")
	s.UpdateItem(ctx, ih.ID, store.ItemPatch{DueDate: str("2026-12-21")})
	kv, _ := s.CreateChecklist(ctx, viaItem.ID, "kv")
	iv, _ := s.CreateItem(ctx, kv.ID, "penyelamat")
	s.UpdateItem(ctx, iv.ID, store.ItemPatch{DueDate: str("2026-12-20")})

	tl, err := s.Timeline(ctx, "2026-12-10", "2026-12-30")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, c := range tl.Cards {
		titles = append(titles, c.Title)
	}
	want := []string{"jalan", "terbuka", "hanya tenggat", "tunda", "lewat item"}
	if !eq(titles, want) {
		t.Fatalf("cards in window: got %v want %v", titles, want)
	}
	if tl.Unscheduled != 1 || tl.Truncated {
		t.Fatalf("unscheduled=%d truncated=%v", tl.Unscheduled, tl.Truncated)
	}
	if tl.Cards[0].Status != store.StatusInProgress || tl.Cards[3].Status != store.StatusOnHold || tl.Cards[0].BoardTitle != "Robot" {
		t.Fatalf("card details: %+v", tl.Cards)
	}
	if len(tl.Cards[0].Items) != 1 || tl.Cards[0].Items[0].Text != "dalam" {
		t.Fatalf("only items inside the window: %+v", tl.Cards[0].Items)
	}
	if len(tl.Cards[3].Items) != 1 || tl.Cards[3].Items[0].Status != store.StatusOnHold {
		t.Fatalf("items of an on-hold card are on hold: %+v", tl.Cards[3].Items)
	}
	if len(tl.Cards[2].Items) != 0 || tl.Cards[2].Items == nil {
		t.Fatalf("items must be an empty list, not null: %#v", tl.Cards[2].Items)
	}

	// bad windows
	if _, err := s.Timeline(ctx, "2026-12-30", "2026-12-10"); !errors.Is(err, store.ErrInvalidDateRange) {
		t.Fatalf("reversed: %v", err)
	}
	if _, err := s.Timeline(ctx, "2026-13-01", "2026-12-10"); !errors.Is(err, store.ErrInvalidDate) {
		t.Fatalf("bad date: %v", err)
	}
	if _, err := s.Timeline(ctx, "2025-01-01", "2026-12-10"); !errors.Is(err, store.ErrInvalidDateRange) {
		t.Fatalf("too wide: %v", err)
	}
}

// A few thousand cards must not make the dashboard slow. Skipped with -short.
func TestLargeDataset(t *testing.T) {
	if testing.Short() {
		t.Skip("large dataset")
	}
	ctx := context.Background()
	store.Today = func() string { return "2026-12-18" }
	defer func() { store.Today = func() string { return time.Now().Format("2006-01-02") } }()
	s := newStore(t)
	str := func(v string) store.OptionalString { return store.OptionalString{Set: true, Value: &v} }

	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for bi := 0; bi < 5; bi++ {
		b, _ := s.CreateBoard(ctx, "Proyek")
		for li := 0; li < 6; li++ {
			l, _ := s.CreateList(ctx, b.ID, "List")
			for ci := 0; ci < 100; ci++ {
				c, err := s.CreateCard(ctx, l.ID, "Kartu")
				if err != nil {
					t.Fatal(err)
				}
				if ci%2 == 0 {
					start := base.AddDate(0, 0, (bi*37+li*11+ci)%90)
					due := start.AddDate(0, 0, ci%15)
					s.UpdateCard(ctx, c.ID, store.CardPatch{StartDate: str(start.Format("2006-01-02")), DueDate: str(due.Format("2006-01-02"))})
				}
				if ci%10 == 0 {
					k, _ := s.CreateChecklist(ctx, c.ID, "k")
					for j := 0; j < 5; j++ {
						it, _ := s.CreateItem(ctx, k.ID, "item")
						s.UpdateItem(ctx, it.ID, store.ItemPatch{DueDate: str(base.AddDate(0, 0, (ci+j*7)%90).Format("2006-01-02"))})
					}
				}
			}
		}
	}

	check := func(name string, fn func() error) {
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("%s took %v with 3000 cards", name, d)
		}
	}
	check("summary", func() error { _, err := s.DashboardSummary(ctx); return err })
	check("deadlines", func() error { _, err := s.Deadlines(ctx, 50); return err })
	check("timeline", func() error {
		tl, err := s.Timeline(ctx, "2026-11-18", "2027-01-17")
		if err == nil && len(tl.Cards) == 0 {
			t.Fatal("timeline should not be empty")
		}
		return err
	})
}

func TestItemDescription(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	k, _ := s.CreateChecklist(ctx, c.ID, "k")
	it, err := s.CreateItem(ctx, k.ID, "Solder header")
	if err != nil {
		t.Fatal(err)
	}
	if it.Description != "" {
		t.Fatalf("new item starts without a description: %q", it.Description)
	}

	text := "Pakai timah 0,8 mm.\nUrutan: GND dulu, lalu VCC."
	it, err = s.UpdateItem(ctx, it.ID, store.ItemPatch{Description: &text})
	if err != nil || it.Description != text || it.Text != "Solder header" {
		t.Fatalf("set: %+v %v", it, err)
	}
	// patching something else leaves the description alone
	yes := true
	it, err = s.UpdateItem(ctx, it.ID, store.ItemPatch{Done: &yes})
	if err != nil || it.Description != text || !it.Done {
		t.Fatalf("other field: %+v %v", it, err)
	}
	// it comes back with the card detail
	d, err := s.GetCardDetail(ctx, c.ID)
	if err != nil || len(d.Checklists) != 1 || len(d.Checklists[0].Items) != 1 || d.Checklists[0].Items[0].Description != text {
		t.Fatalf("detail: %+v %v", d, err)
	}
	// limit counts characters, not bytes: 5000 multi-byte characters are fine, 5001 are not
	ok := strings.Repeat("é", 5000)
	if _, err := s.UpdateItem(ctx, it.ID, store.ItemPatch{Description: &ok}); err != nil {
		t.Fatalf("5000 chars: %v", err)
	}
	tooLong := ok + "é"
	if _, err := s.UpdateItem(ctx, it.ID, store.ItemPatch{Description: &tooLong}); !errors.Is(err, store.ErrInvalidDescription) {
		t.Fatalf("5001 chars: %v", err)
	}
	// clear
	empty := ""
	it, err = s.UpdateItem(ctx, it.ID, store.ItemPatch{Description: &empty})
	if err != nil || it.Description != "" {
		t.Fatalf("clear: %+v %v", it, err)
	}
}

func TestDuplicateItemAndChecklist(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	str := func(v string) store.OptionalString { return store.OptionalString{Set: true, Value: &v} }
	yes := true
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	k, _ := s.CreateChecklist(ctx, c.ID, "Persiapan")
	k2, _ := s.CreateChecklist(ctx, c.ID, "Sesudah")
	a, _ := s.CreateItem(ctx, k.ID, "A")
	bb, _ := s.CreateItem(ctx, k.ID, "B")
	cc, _ := s.CreateItem(ctx, k.ID, "C")
	desc := "uraian\npanjang"
	s.UpdateItem(ctx, a.ID, store.ItemPatch{Description: &desc, Done: &yes, StartDate: str("2026-12-01"), DueDate: str("2026-12-05")})

	itemTexts := func(checklistID int64) []string {
		d, err := s.GetCardDetail(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, kk := range d.Checklists {
			if kk.ID == checklistID {
				var out []string
				for _, it := range kk.Items {
					out = append(out, it.Text)
				}
				return out
			}
		}
		t.Fatalf("checklist %d not found", checklistID)
		return nil
	}

	// item: lands right below the original, not done, no dates, text + description copied
	cp, err := s.DuplicateItem(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cp.ID == a.ID || cp.Text != "A" || cp.Description != desc || cp.Done || cp.DoneAt != nil || cp.StartDate != nil || cp.DueDate != nil || cp.ChecklistID != k.ID {
		t.Fatalf("copy: %+v", cp)
	}
	if got := itemTexts(k.ID); !eq(got, []string{"A", "A", "B", "C"}) {
		t.Fatalf("order after duplicating the first: %v", got)
	}
	// the original is untouched
	d, _ := s.GetCardDetail(ctx, c.ID)
	o := d.Checklists[0].Items[0]
	if o.ID != a.ID || !o.Done || o.DueDate == nil || *o.DueDate != "2026-12-05" || o.Description != desc {
		t.Fatalf("original changed: %+v", o)
	}
	// last item: the copy goes to the end
	if _, err := s.DuplicateItem(ctx, cc.ID); err != nil {
		t.Fatal(err)
	}
	if got := itemTexts(k.ID); !eq(got, []string{"A", "A", "B", "C", "C"}) {
		t.Fatalf("order after duplicating the last: %v", got)
	}
	// many copies in the same spot keep a strict order (forces a position rebalance)
	for i := 0; i < 60; i++ {
		if _, err := s.DuplicateItem(ctx, bb.ID); err != nil {
			t.Fatalf("copy %d: %v", i, err)
		}
	}
	d, _ = s.GetCardDetail(ctx, c.ID)
	items := d.Checklists[0].Items
	if len(items) != 65 {
		t.Fatalf("items: %d", len(items))
	}
	for i := 1; i < len(items); i++ {
		if items[i].Position <= items[i-1].Position {
			t.Fatalf("positions must increase strictly at %d: %v <= %v", i, items[i].Position, items[i-1].Position)
		}
	}
	if _, err := s.DuplicateItem(ctx, 99999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing item: %v", err)
	}

	// checklist: copy sits right below the original (before "Sesudah"), items copied
	title := "Persiapan (salinan)"
	kc, err := s.DuplicateChecklist(ctx, k.ID, &title)
	if err != nil {
		t.Fatal(err)
	}
	if kc.ID == k.ID || kc.Title != title || kc.CardID != c.ID || len(kc.Items) != 65 {
		t.Fatalf("checklist copy: %+v (items %d)", kc.Title, len(kc.Items))
	}
	for i, it := range kc.Items {
		if it.ChecklistID != kc.ID || it.Done || it.StartDate != nil || it.DueDate != nil || it.Text != items[i].Text || it.Description != items[i].Description {
			t.Fatalf("copied item %d: %+v", i, it)
		}
	}
	d, _ = s.GetCardDetail(ctx, c.ID)
	var names []string
	for _, kk := range d.Checklists {
		names = append(names, kk.Title)
	}
	if !eq(names, []string{"Persiapan", "Persiapan (salinan)", "Sesudah"}) {
		t.Fatalf("checklist order: %v", names)
	}
	if d.Card.ChecklistTotal != 65+65+0 || d.Card.ChecklistDone != 1 {
		t.Fatalf("counts: %+v", d.Card)
	}
	// no title -> same name; empty or too long title is refused; missing checklist is not found
	same, err := s.DuplicateChecklist(ctx, k2.ID, nil)
	if err != nil || same.Title != "Sesudah" || len(same.Items) != 0 || same.Items == nil {
		t.Fatalf("same name: %+v %v", same, err)
	}
	empty := "  "
	if _, err := s.DuplicateChecklist(ctx, k.ID, &empty); !errors.Is(err, store.ErrInvalidTitle) {
		t.Fatalf("empty title: %v", err)
	}
	if _, err := s.DuplicateChecklist(ctx, 99999, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing checklist: %v", err)
	}
	// deleting the card removes the copies too (cascade)
	if err := s.DeleteCard(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMoveItem(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	yes := true
	id := func(v int64) *int64 { return &v }
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	c2, _ := s.CreateCard(ctx, l.ID, "C2")
	k1, _ := s.CreateChecklist(ctx, c.ID, "K1")
	k2, _ := s.CreateChecklist(ctx, c.ID, "K2")
	empty, _ := s.CreateChecklist(ctx, c.ID, "Kosong")
	foreign, _ := s.CreateChecklist(ctx, c2.ID, "Lain")
	a, _ := s.CreateItem(ctx, k1.ID, "A")
	bb, _ := s.CreateItem(ctx, k1.ID, "B")
	x, _ := s.CreateItem(ctx, k2.ID, "X")
	y, _ := s.CreateItem(ctx, k2.ID, "Y")
	desc := "uraian"
	s.UpdateItem(ctx, a.ID, store.ItemPatch{Description: &desc, Done: &yes})

	texts := func(checklistID int64) []string {
		d, err := s.GetCardDetail(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, kk := range d.Checklists {
			if kk.ID == checklistID {
				for _, it := range kk.Items {
					out = append(out, it.Text)
				}
			}
		}
		return out
	}

	// to another checklist, between X and Y; everything else about the item is kept
	m, err := s.MoveItem(ctx, a.ID, store.MoveItemInput{ChecklistID: k2.ID, AfterID: id(x.ID), BeforeID: id(y.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if m.ChecklistID != k2.ID || m.Text != "A" || m.Description != desc || !m.Done {
		t.Fatalf("moved: %+v", m)
	}
	if got := texts(k1.ID); !eq(got, []string{"B"}) {
		t.Fatalf("source: %v", got)
	}
	if got := texts(k2.ID); !eq(got, []string{"X", "A", "Y"}) {
		t.Fatalf("target: %v", got)
	}
	// into an empty checklist, no neighbours
	if _, err := s.MoveItem(ctx, bb.ID, store.MoveItemInput{ChecklistID: empty.ID}); err != nil {
		t.Fatal(err)
	}
	if got := texts(empty.ID); !eq(got, []string{"B"}) || len(texts(k1.ID)) != 0 {
		t.Fatalf("empty target: %v / %v", got, texts(k1.ID))
	}
	// inside the same checklist: A to the top, then to the end
	if _, err := s.MoveItem(ctx, a.ID, store.MoveItemInput{ChecklistID: k2.ID, BeforeID: id(x.ID)}); err != nil {
		t.Fatal(err)
	}
	if got := texts(k2.ID); !eq(got, []string{"A", "X", "Y"}) {
		t.Fatalf("to top: %v", got)
	}
	if _, err := s.MoveItem(ctx, a.ID, store.MoveItemInput{ChecklistID: k2.ID}); err != nil {
		t.Fatal(err)
	}
	if got := texts(k2.ID); !eq(got, []string{"X", "Y", "A"}) {
		t.Fatalf("to end: %v", got)
	}
	// repeated moves into the same gap force a rebalance and must keep the order
	for i := 0; i < 60; i++ {
		if _, err := s.MoveItem(ctx, a.ID, store.MoveItemInput{ChecklistID: k2.ID, AfterID: id(x.ID), BeforeID: id(y.ID)}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.MoveItem(ctx, bb.ID, store.MoveItemInput{ChecklistID: k2.ID, AfterID: id(x.ID), BeforeID: id(a.ID)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := texts(k2.ID); !eq(got, []string{"X", "B", "A", "Y"}) {
		t.Fatalf("after many moves: %v", got)
	}
	// counts follow the item
	d, _ := s.GetCardDetail(ctx, c.ID)
	if d.Card.ChecklistTotal != 4 || d.Card.ChecklistDone != 1 {
		t.Fatalf("counts: %+v", d.Card)
	}

	for _, tc := range []struct {
		name string
		id   int64
		in   store.MoveItemInput
		want error
	}{
		{"zero checklist", a.ID, store.MoveItemInput{}, store.ErrInvalidMove},
		{"other card", a.ID, store.MoveItemInput{ChecklistID: foreign.ID}, store.ErrInvalidMove},
		{"missing checklist", a.ID, store.MoveItemInput{ChecklistID: 9999}, store.ErrTargetNotFound},
		{"missing item", 9999, store.MoveItemInput{ChecklistID: k2.ID}, store.ErrNotFound},
		{"neighbour is itself", a.ID, store.MoveItemInput{ChecklistID: k2.ID, AfterID: id(a.ID)}, store.ErrInvalidMove},
		{"neighbour in other checklist", a.ID, store.MoveItemInput{ChecklistID: k1.ID, AfterID: id(x.ID)}, store.ErrInvalidMove},
		{"neighbour missing", a.ID, store.MoveItemInput{ChecklistID: k2.ID, BeforeID: id(9999)}, store.ErrInvalidMove},
		{"inverted neighbours", a.ID, store.MoveItemInput{ChecklistID: k2.ID, AfterID: id(y.ID), BeforeID: id(x.ID)}, store.ErrInvalidMove},
	} {
		if _, err := s.MoveItem(ctx, tc.id, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestItemLinks(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	b, _ := s.CreateBoard(ctx, "B")
	l, _ := s.CreateList(ctx, b.ID, "L")
	c, _ := s.CreateCard(ctx, l.ID, "C")
	k, _ := s.CreateChecklist(ctx, c.ID, "K")
	k2, _ := s.CreateChecklist(ctx, c.ID, "K2")
	a, _ := s.CreateItem(ctx, k.ID, "A")
	bb, _ := s.CreateItem(ctx, k.ID, "B")

	// a fresh item has an empty (not null) list
	if a.Links == nil || len(a.Links) != 0 {
		t.Fatalf("new item links: %#v", a.Links)
	}
	l1, err := s.AddItemLink(ctx, a.ID, `"C:\Dokumen\Laporan Akhir.xlsx"`, "")
	if err != nil || l1.Kind != "path" || l1.Target != `C:\Dokumen\Laporan Akhir.xlsx` || l1.Title != "Laporan Akhir.xlsx" || l1.ItemID != a.ID {
		t.Fatalf("path link: %+v %v", l1, err)
	}
	l2, err := s.AddItemLink(ctx, a.ID, "https://example.com/doc", "Spesifikasi")
	if err != nil || l2.Kind != "url" || l2.Title != "Spesifikasi" {
		t.Fatalf("url link: %+v %v", l2, err)
	}
	if _, err := s.AddItemLink(ctx, a.ID, `\\server\share\folder`, ""); err != nil {
		t.Fatal(err)
	}

	// refusals
	for _, tc := range []struct {
		name, raw, title string
		item             int64
		want             error
	}{
		{"relative", `Dokumen\a.docx`, "", a.ID, store.ErrInvalidTarget},
		{"scheme", "javascript:alert(1)", "", a.ID, store.ErrInvalidTarget},
		{"exe", `C:\x\setup.exe`, "", a.ID, store.ErrBlockedTarget},
		{"double ext", `C:\x\foto.jpg.exe`, "", a.ID, store.ErrBlockedTarget},
		{"long title", `C:\x\a.docx`, strings.Repeat("x", 201), a.ID, store.ErrInvalidTitle},
		{"missing item", `C:\x\a.docx`, "", 9999, store.ErrNotFound},
	} {
		if _, err := s.AddItemLink(ctx, tc.item, tc.raw, tc.title); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}

	// card detail returns them in insertion order, only on their own item
	d, err := s.GetCardDetail(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	ia, ib := d.Checklists[0].Items[0], d.Checklists[0].Items[1]
	if len(ia.Links) != 3 || ia.Links[0].ID != l1.ID || ia.Links[1].ID != l2.ID || ia.Links[2].Kind != "path" {
		t.Fatalf("detail links: %+v", ia.Links)
	}
	if ib.Links == nil || len(ib.Links) != 0 || d.Checklists[1].Items == nil {
		t.Fatalf("other item: %#v", ib.Links)
	}

	// the limit: 20 per item
	for i := 0; i < 20; i++ {
		if _, err := s.AddItemLink(ctx, bb.ID, fmt.Sprintf(`C:\f\a%d.docx`, i), ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddItemLink(ctx, bb.ID, `C:\f\one-too-many.docx`, ""); !errors.Is(err, store.ErrTooManyLinks) {
		t.Fatalf("limit: %v", err)
	}

	// duplicates carry the links (new rows, same content)
	cp, err := s.DuplicateItem(ctx, a.ID)
	if err != nil || len(cp.Links) != 3 || cp.Links[0].ID == l1.ID || cp.Links[0].Target != l1.Target || cp.Links[1].Title != "Spesifikasi" {
		t.Fatalf("duplicate item links: %+v %v", cp.Links, err)
	}
	kc, err := s.DuplicateChecklist(ctx, k.ID, nil)
	if err != nil || len(kc.Items) != 3 { // A, the copy of A, B
		t.Fatalf("duplicate checklist: %+v %v", kc, err)
	}
	total := 0
	for _, it := range kc.Items {
		total += len(it.Links)
	}
	if total != 3+3+20 {
		t.Fatalf("copied links: %d", total)
	}
	if cp.Links == nil || kc.Items[0].Links == nil {
		t.Fatal("links must never be nil")
	}

	// moving an item keeps its links
	if _, err := s.MoveItem(ctx, a.ID, store.MoveItemInput{ChecklistID: k2.ID}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetCardDetail(ctx, c.ID)
	if got := len(d.Checklists[1].Items[0].Links); got != 3 {
		t.Fatalf("links after move: %d", got)
	}

	// delete one link; delete an unknown one; deleting the item removes its links
	if err := s.DeleteItemLink(ctx, l2.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteItemLink(ctx, l2.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete again: %v", err)
	}
	if _, err := s.GetItemLink(ctx, l2.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get deleted: %v", err)
	}
	if err := s.DeleteItem(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetItemLink(ctx, l1.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("link must go with its item: %v", err)
	}
}

func TestActivityLog(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	yes := true
	actions := func(page store.ActivityPage) []string {
		out := []string{}
		for i := len(page.Items) - 1; i >= 0; i-- { // oldest first reads like a story
			out = append(out, page.Items[i].Action)
		}
		return out
	}

	b, _ := s.CreateBoard(ctx, "B")
	b2, _ := s.CreateBoard(ctx, "B2")
	l, _ := s.CreateList(ctx, b.ID, "L")
	l2, _ := s.CreateList(ctx, b.ID, "L2")
	lo, _ := s.CreateList(ctx, b2.ID, "Lain")
	c, _ := s.CreateCard(ctx, l.ID, "K")
	if got := actions(mustBoardActivity(t, s, b.ID)); !eq(got, []string{"board_created", "list_created", "list_created", "card_created"}) {
		t.Fatalf("setup: %v", got)
	}

	k, _ := s.CreateChecklist(ctx, c.ID, "Persiapan")
	it, _ := s.CreateItem(ctx, k.ID, "A")
	title := "K baru"
	// separate calls: the triggers of one UPDATE fire in no promised order
	s.UpdateCard(ctx, c.ID, store.CardPatch{Title: &title})
	s.UpdateCard(ctx, c.ID, store.CardPatch{Done: &yes})
	s.UpdateItem(ctx, it.ID, store.ItemPatch{Done: &yes})
	if _, err := s.AddItemLink(ctx, it.ID, `C:\Dok\a.docx`, ""); err != nil {
		t.Fatal(err)
	}

	card := mustCardActivity(t, s, c.ID)
	want := []string{"card_created", "checklist_created", "item_created", "card_renamed", "card_done", "item_done", "link_added"}
	if got := actions(card); !eq(got, want) {
		t.Fatalf("card log: %v, want %v", got, want)
	}
	if last := card.Items[0]; last.Subject != "a.docx" || last.Context != "K baru" || last.CardID == nil || *last.CardID != c.ID {
		t.Fatalf("newest line: %+v", last)
	}
	if card.HasMore {
		t.Fatal("has_more")
	}

	// reordering inside a list writes nothing; a move to another list does
	before := len(mustBoardActivity(t, s, b.ID).Items)
	if _, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l.ID}); err != nil {
		t.Fatal(err)
	}
	if n := len(mustBoardActivity(t, s, b.ID).Items); n != before {
		t.Fatalf("same-list move logged: %d -> %d", before, n)
	}
	if _, err := s.MoveCard(ctx, c.ID, store.MoveCardInput{ListID: l2.ID}); err != nil {
		t.Fatal(err)
	}
	if first := mustBoardActivity(t, s, b.ID).Items[0]; first.Action != "card_moved" || first.Detail != "L\x1fL2" {
		t.Fatalf("move line: %+v", first)
	}

	// a transfer shows on both boards, and the label remap stays silent
	lab, _ := s.CreateLabel(ctx, b.ID, store.LabelInput{Name: "Penting", Color: "#ff0000"})
	if err := s.AttachLabel(ctx, c.ID, lab.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransferCard(ctx, c.ID, store.TransferCardInput{ListID: lo.ID, Place: store.PlaceBottom}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{b.ID, b2.ID} {
		if first := mustBoardActivity(t, s, id).Items[0]; first.Action != "card_transferred" || first.Detail != "B\x1fL2\x1fB2\x1fLain" {
			t.Fatalf("board %d first line: %+v", id, first)
		}
	}
	cardLog := actions(mustCardActivity(t, s, c.ID))
	if cardLog[len(cardLog)-1] != "card_transferred" || cardLog[len(cardLog)-2] != "label_added" {
		t.Fatalf("label remap must not be logged: %v", cardLog)
	}

	// duplicating a checklist with many items is one line
	for i := 0; i < 30; i++ {
		s.CreateItem(ctx, k.ID, "x")
	}
	s.DuplicateChecklist(ctx, k.ID, nil)
	last := mustCardActivity(t, s, c.ID).Items[0]
	if last.Action != "checklist_duplicated" || last.Subject != "Persiapan (salinan)" && last.Subject != "Persiapan" || !strings.HasSuffix(last.Detail, "\x1f31") {
		t.Fatalf("duplicate line: %+v", last)
	}

	// paging: newest first, `before` continues where the page ended
	all := mustBoardActivity(t, s, b2.ID)
	p1, err := s.CardActivity(ctx, c.ID, 5, 0)
	if err != nil || len(p1.Items) != 5 || !p1.HasMore {
		t.Fatalf("page 1: %+v %v", p1, err)
	}
	p2, err := s.CardActivity(ctx, c.ID, 5, p1.Items[4].ID)
	if err != nil || len(p2.Items) == 0 || p2.Items[0].ID >= p1.Items[4].ID {
		t.Fatalf("page 2: %+v %v", p2, err)
	}
	_ = all

	// deleting the card leaves one line on the board and nothing for the children
	if err := s.DeleteCard(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if first := mustBoardActivity(t, s, b2.ID).Items[0]; first.Action != "card_deleted" || first.CardID != nil {
		t.Fatalf("delete line: %+v", first)
	}
	if _, err := s.CardActivity(ctx, c.ID, 0, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("log of a deleted card: %v", err)
	}
	if _, err := s.BoardActivity(ctx, 9999, 0, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing board: %v", err)
	}
	// deleting a board removes its log
	if err := s.DeleteBoard(ctx, b2.ID); err != nil {
		t.Fatal(err)
	}
}

func mustBoardActivity(t *testing.T, s *store.Store, id int64) store.ActivityPage {
	t.Helper()
	p, err := s.BoardActivity(context.Background(), id, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mustCardActivity(t *testing.T, s *store.Store, id int64) store.ActivityPage {
	t.Helper()
	p, err := s.CardActivity(context.Background(), id, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
