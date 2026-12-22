package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"aturatur/internal/attach"
	"aturatur/internal/opener"
	"aturatur/internal/store"
)

// fakeStore overrides only the methods a test needs; others panic via the nil interface.
type fakeStore struct {
	Store
	createBoard func(title string) (store.Board, error)
	deleteCard  func(id int64) error
	createList  func(boardID int64, title string) (store.List, error)
	updateCard  func(id int64, p store.CardPatch) (store.Card, error)
	moveCard    func(id int64, in store.MoveCardInput) (store.Card, error)
	moveList    func(id int64, in store.MoveListInput) (store.List, error)
	transfer    func(id int64, in store.TransferCardInput) (store.TransferResult, error)
}

func (f fakeStore) CreateBoard(_ context.Context, t string) (store.Board, error) {
	return f.createBoard(t)
}
func (f fakeStore) DeleteCard(_ context.Context, id int64) error { return f.deleteCard(id) }
func (f fakeStore) CreateList(_ context.Context, b int64, t string) (store.List, error) {
	return f.createList(b, t)
}
func (f fakeStore) UpdateCard(_ context.Context, id int64, p store.CardPatch) (store.Card, error) {
	return f.updateCard(id, p)
}

func (f fakeStore) MoveCard(_ context.Context, id int64, in store.MoveCardInput) (store.Card, error) {
	return f.moveCard(id, in)
}
func (f fakeStore) MoveList(_ context.Context, id int64, in store.MoveListInput) (store.List, error) {
	return f.moveList(id, in)
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct {
		Error struct{ Code string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return b.Error.Code
}

func newAPI(f fakeStore) http.Handler {
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	return New(Deps{DB: fakeDB{}, Store: f, Web: web})
}

func TestCreateBoardSuccess(t *testing.T) {
	h := newAPI(fakeStore{createBoard: func(title string) (store.Board, error) {
		return store.Board{ID: 7, Title: title}, nil
	}})
	rec := do(h, "POST", "/api/boards", `{"title":"Proyek"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var b store.Board
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if b.ID != 7 || b.Title != "Proyek" {
		t.Fatalf("unexpected board %+v", b)
	}
}

func TestCreateBoardInvalidTitleMapsTo400(t *testing.T) {
	h := newAPI(fakeStore{createBoard: func(string) (store.Board, error) {
		return store.Board{}, store.ErrInvalidTitle
	}})
	rec := do(h, "POST", "/api/boards", `{"title":""}`)
	if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_title" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestBadBodyAndUnknownFields(t *testing.T) {
	h := newAPI(fakeStore{})
	for _, body := range []string{`not json`, `{"title":"x","evil":1}`, ``} {
		rec := do(h, "POST", "/api/boards", body)
		if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
			t.Fatalf("body %q: got %d %s", body, rec.Code, rec.Body)
		}
	}
}

func TestInvalidIDIs400(t *testing.T) {
	h := newAPI(fakeStore{})
	for _, id := range []string{"abc", "0", "-3"} {
		rec := do(h, "DELETE", "/api/cards/"+id, "")
		if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
			t.Fatalf("id %q: got %d %s", id, rec.Code, rec.Body)
		}
	}
}

func TestNotFoundCodesPerResource(t *testing.T) {
	h := newAPI(fakeStore{
		deleteCard: func(int64) error { return store.ErrNotFound },
		createList: func(int64, string) (store.List, error) { return store.List{}, store.ErrNotFound },
	})
	rec := do(h, "DELETE", "/api/cards/5", "")
	if rec.Code != http.StatusNotFound || errCode(t, rec) != "card_not_found" {
		t.Fatalf("card: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "POST", "/api/boards/5/lists", `{"title":"A"}`)
	if rec.Code != http.StatusNotFound || errCode(t, rec) != "board_not_found" {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteReturns204(t *testing.T) {
	h := newAPI(fakeStore{deleteCard: func(int64) error { return nil }})
	if rec := do(h, "DELETE", "/api/cards/5", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPatchCardPassesPartialFields(t *testing.T) {
	var got store.CardPatch
	h := newAPI(fakeStore{updateCard: func(id int64, p store.CardPatch) (store.Card, error) {
		got = p
		return store.Card{ID: id}, nil
	}})
	rec := do(h, "PATCH", "/api/cards/9", `{"done":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if got.Done == nil || !*got.Done || got.Title != nil || got.Description != nil {
		t.Fatalf("unexpected patch %+v", got)
	}
}

func TestInternalErrorsDoNotLeakDetails(t *testing.T) {
	h := newAPI(fakeStore{deleteCard: func(int64) error { return context.DeadlineExceeded }})
	rec := do(h, "DELETE", "/api/cards/1", "")
	if rec.Code != http.StatusInternalServerError || errCode(t, rec) != "internal_error" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "deadline") {
		t.Fatal("internal error text leaked to client")
	}
}

func TestMoveCardPassesNeighbours(t *testing.T) {
	var got store.MoveCardInput
	var gotID int64
	h := newAPI(fakeStore{moveCard: func(id int64, in store.MoveCardInput) (store.Card, error) {
		gotID, got = id, in
		return store.Card{ID: id, ListID: in.ListID}, nil
	}})
	rec := do(h, "POST", "/api/cards/4/move", `{"list_id":2,"after_id":7,"before_id":9}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if gotID != 4 || got.ListID != 2 || got.AfterID == nil || *got.AfterID != 7 || got.BeforeID == nil || *got.BeforeID != 9 {
		t.Fatalf("unexpected input %d %+v", gotID, got)
	}

	rec = do(h, "POST", "/api/cards/4/move", `{"list_id":2}`)
	if rec.Code != http.StatusOK || got.AfterID != nil || got.BeforeID != nil {
		t.Fatalf("optional neighbours must stay nil: %d %+v", rec.Code, got)
	}
}

func TestMoveErrorMapping(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{store.ErrInvalidMove, http.StatusBadRequest, "invalid_move"},
		{store.ErrTargetNotFound, http.StatusNotFound, "list_not_found"},
		{store.ErrNotFound, http.StatusNotFound, "card_not_found"},
	}
	for _, c := range cases {
		err := c.err
		h := newAPI(fakeStore{moveCard: func(int64, store.MoveCardInput) (store.Card, error) { return store.Card{}, err }})
		rec := do(h, "POST", "/api/cards/1/move", `{"list_id":1}`)
		if rec.Code != c.status || errCode(t, rec) != c.code {
			t.Errorf("%v: got %d %s", c.err, rec.Code, rec.Body)
		}
	}
}

func TestMoveListNotFoundAndBody(t *testing.T) {
	h := newAPI(fakeStore{moveList: func(int64, store.MoveListInput) (store.List, error) {
		return store.List{}, store.ErrNotFound
	}})
	rec := do(h, "POST", "/api/lists/3/move", `{"after_id":1}`)
	if rec.Code != http.StatusNotFound || errCode(t, rec) != "list_not_found" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "POST", "/api/lists/3/move", `{"list_id":1}`) // unknown field for list moves
	if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

// extra fake hooks for the card-detail endpoints
type detailFake struct {
	fakeStore
	attach       func(cardID, labelID int64) error
	createLabel  func(boardID int64, in store.LabelInput) (store.Label, error)
	createItem   func(checklistID int64, text string) (store.CheckItem, error)
	updateItem   func(id int64, p store.ItemPatch) (store.CheckItem, error)
	getCard      func(id int64) (store.CardDetail, error)
	createChecks func(cardID int64, title string) (store.Checklist, error)
}

func (f detailFake) AttachLabel(_ context.Context, c, l int64) error { return f.attach(c, l) }
func (f detailFake) CreateLabel(_ context.Context, b int64, in store.LabelInput) (store.Label, error) {
	return f.createLabel(b, in)
}
func (f detailFake) CreateItem(_ context.Context, c int64, t string) (store.CheckItem, error) {
	return f.createItem(c, t)
}
func (f detailFake) UpdateItem(_ context.Context, id int64, p store.ItemPatch) (store.CheckItem, error) {
	return f.updateItem(id, p)
}
func (f detailFake) GetCardDetail(_ context.Context, id int64) (store.CardDetail, error) {
	return f.getCard(id)
}
func (f detailFake) CreateChecklist(_ context.Context, c int64, t string) (store.Checklist, error) {
	return f.createChecks(c, t)
}

func newDetailAPI(f detailFake) http.Handler {
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	return New(Deps{DB: fakeDB{}, Store: f, Web: web})
}

func TestAttachLabelErrorCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{nil, http.StatusNoContent, ""},
		{store.ErrNotFound, http.StatusNotFound, "card_not_found"},
		{store.ErrTargetNotFound, http.StatusNotFound, "label_not_found"},
		{store.ErrInvalidLabel, http.StatusBadRequest, "invalid_label"},
	}
	for _, c := range cases {
		err := c.err
		h := newDetailAPI(detailFake{attach: func(int64, int64) error { return err }})
		rec := do(h, "POST", "/api/cards/3/labels/8", "")
		if rec.Code != c.status || (c.code != "" && errCode(t, rec) != c.code) {
			t.Errorf("%v: got %d %s", c.err, rec.Code, rec.Body)
		}
	}
	h := newDetailAPI(detailFake{})
	if rec := do(h, "POST", "/api/cards/3/labels/zzz", ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
		t.Fatalf("bad label id: %d %s", rec.Code, rec.Body)
	}
}

func TestCreateLabelColorError(t *testing.T) {
	h := newDetailAPI(detailFake{createLabel: func(_ int64, in store.LabelInput) (store.Label, error) {
		if in.Color == "red" {
			return store.Label{}, store.ErrInvalidColor
		}
		return store.Label{ID: 1, Name: in.Name, Color: in.Color}, nil
	}})
	if rec := do(h, "POST", "/api/boards/1/labels", `{"name":"x","color":"red"}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_color" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/boards/1/labels", `{"name":"x","color":"#ef4444"}`); rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestDueDateAbsentVsNullVsValue(t *testing.T) {
	var got store.CardPatch
	h := newAPI(fakeStore{updateCard: func(_ int64, p store.CardPatch) (store.Card, error) {
		got = p
		return store.Card{}, nil
	}})
	do(h, "PATCH", "/api/cards/1", `{"title":"x"}`)
	if got.DueDate.Set {
		t.Fatal("absent due_date must not be Set")
	}
	do(h, "PATCH", "/api/cards/1", `{"due_date":null}`)
	if !got.DueDate.Set || got.DueDate.Value != nil {
		t.Fatalf("null must be Set with nil value: %+v", got.DueDate)
	}
	do(h, "PATCH", "/api/cards/1", `{"due_date":"2026-12-31"}`)
	if !got.DueDate.Set || got.DueDate.Value == nil || *got.DueDate.Value != "2026-12-31" {
		t.Fatalf("value not passed: %+v", got.DueDate)
	}
	if rec := do(h, "PATCH", "/api/cards/1", `{"due_date":5}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-string due_date must be rejected, got %d", rec.Code)
	}
}

func TestChecklistEndpoints(t *testing.T) {
	h := newDetailAPI(detailFake{
		createChecks: func(c int64, title string) (store.Checklist, error) {
			return store.Checklist{ID: 1, CardID: c, Title: title, Items: []store.CheckItem{}}, nil
		},
		createItem: func(c int64, text string) (store.CheckItem, error) {
			if text == "" {
				return store.CheckItem{}, store.ErrInvalidTitle
			}
			return store.CheckItem{ID: 2, ChecklistID: c, Text: text}, nil
		},
		updateItem: func(id int64, p store.ItemPatch) (store.CheckItem, error) {
			return store.CheckItem{}, store.ErrNotFound
		},
	})
	if rec := do(h, "POST", "/api/cards/4/checklists", `{"title":"Persiapan"}`); rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/checklists/1/items", `{"text":"Beli"}`); rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/checklists/1/items", `{"text":""}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_title" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/api/items/9", `{"done":true}`); rec.Code != http.StatusNotFound || errCode(t, rec) != "item_not_found" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestGetCardDetailNotFound(t *testing.T) {
	h := newDetailAPI(detailFake{getCard: func(int64) (store.CardDetail, error) { return store.CardDetail{}, store.ErrNotFound }})
	if rec := do(h, "GET", "/api/cards/5", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "card_not_found" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

type miscFake struct {
	fakeStore
	search   func(boardID int64, q string) ([]store.SearchHit, error)
	settings func(p store.SettingsPatch) (store.Settings, error)
}

func (f miscFake) SearchCards(_ context.Context, b int64, q string) ([]store.SearchHit, error) {
	return f.search(b, q)
}
func (f miscFake) UpdateSettings(_ context.Context, p store.SettingsPatch) (store.Settings, error) {
	return f.settings(p)
}

func newMiscAPI(f miscFake) http.Handler {
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	return New(Deps{DB: fakeDB{}, Store: f, Web: web})
}

func TestSearchEndpoint(t *testing.T) {
	var gotBoard int64
	var gotQ string
	h := newMiscAPI(miscFake{search: func(b int64, q string) ([]store.SearchHit, error) {
		gotBoard, gotQ = b, q
		return []store.SearchHit{{CardID: 1, Title: "ESP32", ListTitle: "Todo"}}, nil
	}})
	rec := do(h, "GET", "/api/search?board=3&q=%20esp32%20", "")
	if rec.Code != http.StatusOK || gotBoard != 3 || gotQ != "esp32" {
		t.Fatalf("got %d board=%d q=%q %s", rec.Code, gotBoard, gotQ, rec.Body)
	}
	var hits []store.SearchHit
	_ = json.Unmarshal(rec.Body.Bytes(), &hits)
	if len(hits) != 1 || hits[0].Title != "ESP32" {
		t.Fatalf("unexpected hits %+v", hits)
	}
	if rec := do(h, "GET", "/api/search?q=x", ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
		t.Fatalf("missing board: %d %s", rec.Code, rec.Body)
	}
	long := strings.Repeat("a", 101)
	if rec := do(h, "GET", "/api/search?board=1&q="+long, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_query" {
		t.Fatalf("long query: %d %s", rec.Code, rec.Body)
	}
}

func TestPutSettings(t *testing.T) {
	var got store.SettingsPatch
	h := newMiscAPI(miscFake{settings: func(p store.SettingsPatch) (store.Settings, error) {
		got = p
		if p.Theme != nil && *p.Theme == "neon" {
			return store.Settings{}, store.ErrInvalidSetting
		}
		return store.Settings{Theme: p.Theme}, nil
	}})
	if rec := do(h, "PUT", "/api/settings", `{"theme":"dark"}`); rec.Code != http.StatusOK || got.Theme == nil || *got.Theme != "dark" || got.LastBoardID != nil {
		t.Fatalf("got %d %s %+v", rec.Code, rec.Body, got)
	}
	if rec := do(h, "PUT", "/api/settings", `{"theme":"neon"}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_setting" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", "/api/settings", `{"unknown":1}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestDateRangeErrorMapping(t *testing.T) {
	h := newAPI(fakeStore{updateCard: func(int64, store.CardPatch) (store.Card, error) {
		return store.Card{}, store.ErrInvalidDateRange
	}})
	rec := do(h, "PATCH", "/api/cards/1", `{"start_date":"2026-12-10","due_date":"2026-12-01"}`)
	if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_date_range" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func (f fakeStore) TransferCard(_ context.Context, id int64, in store.TransferCardInput) (store.TransferResult, error) {
	return f.transfer(id, in)
}

func TestTransferCardEndpoint(t *testing.T) {
	var gotID int64
	var got store.TransferCardInput
	h := newAPI(fakeStore{transfer: func(id int64, in store.TransferCardInput) (store.TransferResult, error) {
		gotID, got = id, in
		switch in.ListID {
		case 404:
			return store.TransferResult{}, store.ErrTargetNotFound
		case 400:
			return store.TransferResult{}, store.ErrInvalidMove
		}
		return store.TransferResult{BoardChanged: true, LabelsCreated: 2}, nil
	}})
	rec := do(h, "POST", "/api/cards/5/transfer", `{"list_id":9,"place":"top"}`)
	if rec.Code != http.StatusOK || gotID != 5 || got.ListID != 9 || got.Place != "top" {
		t.Fatalf("got %d %s %+v", rec.Code, rec.Body, got)
	}
	var res store.TransferResult
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if !res.BoardChanged || res.LabelsCreated != 2 {
		t.Fatalf("result: %+v", res)
	}
	if rec := do(h, "POST", "/api/cards/5/transfer", `{"list_id":404}`); rec.Code != http.StatusNotFound || errCode(t, rec) != "list_not_found" {
		t.Fatalf("missing list: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/cards/5/transfer", `{"list_id":400}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_move" {
		t.Fatalf("invalid: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/cards/x/transfer", `{}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
		t.Fatalf("bad id: %d %s", rec.Code, rec.Body)
	}
}

// ---------- attachments ----------

type attachFake struct {
	fakeStore
	rows   map[int64]store.Attachment
	nextID int64
	names  map[string]bool
}

func newAttachFake() *attachFake {
	return &attachFake{rows: map[int64]store.Attachment{}, names: map[string]bool{}, nextID: 1}
}

func (f *attachFake) AddFileAttachment(_ context.Context, cardID int64, title, stored, mime string, size int64) (store.Attachment, error) {
	if cardID == 404 {
		return store.Attachment{}, store.ErrNotFound
	}
	a := store.Attachment{ID: f.nextID, CardID: cardID, Kind: store.KindFile, Title: title, Mime: mime, Size: size, StoredName: stored}
	f.rows[a.ID] = a
	f.names[stored] = true
	f.nextID++
	return a, nil
}
func (f *attachFake) AddLinkAttachment(_ context.Context, cardID int64, raw, title string) (store.Attachment, error) {
	clean, err := attach.CleanURL(raw)
	if err != nil {
		return store.Attachment{}, store.ErrInvalidURL
	}
	a := store.Attachment{ID: f.nextID, CardID: cardID, Kind: store.KindLink, Title: title, URL: &clean}
	f.rows[a.ID] = a
	f.nextID++
	return a, nil
}
func (f *attachFake) GetAttachment(_ context.Context, id int64) (store.Attachment, error) {
	a, ok := f.rows[id]
	if !ok {
		return a, store.ErrNotFound
	}
	return a, nil
}
func (f *attachFake) DeleteAttachment(_ context.Context, id int64) (store.Attachment, error) {
	a, ok := f.rows[id]
	if !ok {
		return a, store.ErrNotFound
	}
	delete(f.rows, id)
	delete(f.names, a.StoredName)
	return a, nil
}
func (f *attachFake) StoredNames(context.Context) (map[string]bool, error) { return f.names, nil }

func newAttachAPI(t *testing.T) (http.Handler, *attachFake, *attach.Storage, *[]string) {
	t.Helper()
	fs := newAttachFake()
	files := attach.NewStorage(filepath.Join(t.TempDir(), "att"))
	var opened []string
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	h := New(Deps{DB: fakeDB{}, Store: fs, Web: web, Files: files,
		OpenURL: func(u string) error { opened = append(opened, u); return nil }})
	return h, fs, files, &opened
}

func upload(h http.Handler, path, field, filename string, content []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("note", "ignored")
	fw, _ := mw.CreateFormFile(field, filename)
	fw.Write(content)
	mw.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUploadDownloadDelete(t *testing.T) {
	h, fs, files, _ := newAttachAPI(t)
	content := []byte("<html><script>alert(1)</script></html>")
	rec := upload(h, "/api/cards/7/attachments", "file", `C:\fake\dir\Laporan Akhir.html`, content)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var a store.Attachment
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	if a.Title != "Laporan Akhir.html" || a.Kind != "file" || a.Size != int64(len(content)) || a.CardID != 7 {
		t.Fatalf("response: %+v", a)
	}
	if strings.Contains(rec.Body.String(), fs.rows[a.ID].StoredName) {
		t.Fatalf("the stored file name must not be exposed: %s", rec.Body)
	}

	dl := do(h, "GET", "/api/attachments/1/download", "")
	if dl.Code != http.StatusOK || dl.Body.String() != string(content) {
		t.Fatalf("download: %d %q", dl.Code, dl.Body)
	}
	for k, want := range map[string]string{
		"Content-Type":            "application/octet-stream",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox; default-src 'none'",
	} {
		if got := dl.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if cd := dl.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "Laporan Akhir.html") {
		t.Errorf("Content-Disposition = %q", cd)
	}

	// delete removes the row and the file on disk
	stored := fs.rows[a.ID].StoredName
	if rec := do(h, "DELETE", "/api/attachments/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if _, err := files.Open(stored); !os.IsNotExist(err) {
		t.Fatalf("file must be gone: %v", err)
	}
	if rec := do(h, "GET", "/api/attachments/1/download", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "attachment_not_found" {
		t.Fatalf("after delete: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/api/attachments/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", rec.Code)
	}
}

func TestUploadRules(t *testing.T) {
	h, fs, _, _ := newAttachAPI(t)

	for _, name := range []string{"setup.exe", "RUN.BAT", "x.cmd", "s.ps1", "i.msi", "w.scr", "app.js", "v.vbs", "photo.jpg.exe", "x.exe "} {
		rec := upload(h, "/api/cards/1/attachments", "file", name, []byte("x"))
		if rec.Code != http.StatusUnsupportedMediaType || errCode(t, rec) != "attachment_type_blocked" {
			t.Errorf("%q: %d %s", name, rec.Code, rec.Body)
		}
	}
	if len(fs.rows) != 0 {
		t.Fatalf("a blocked file must not create a row: %v", fs.rows)
	}

	// over 20 MB: refused, nothing left on disk, nothing in the database
	big := bytes.Repeat([]byte("a"), attach.MaxFileSize+1)
	rec := upload(h, "/api/cards/1/attachments", "file", "big.bin", big)
	if rec.Code != http.StatusRequestEntityTooLarge || errCode(t, rec) != "attachment_too_large" {
		t.Fatalf("too large: %d %s", rec.Code, rec.Body)
	}
	// exactly 20 MB is accepted
	ok := upload(h, "/api/cards/1/attachments", "file", "limit.bin", big[:attach.MaxFileSize])
	if ok.Code != http.StatusCreated {
		t.Fatalf("exactly 20 MB: %d %s", ok.Code, ok.Body)
	}
	if len(fs.rows) != 1 {
		t.Fatalf("rows: %d", len(fs.rows))
	}
	// wrong field name, no multipart, unknown card
	if rec := upload(h, "/api/cards/1/attachments", "other", "a.txt", []byte("x")); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_upload" {
		t.Fatalf("wrong field: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/cards/1/attachments", `{"a":1}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_upload" {
		t.Fatalf("not multipart: %d %s", rec.Code, rec.Body)
	}
	before := len(fs.rows)
	if rec := upload(h, "/api/cards/404/attachments", "file", "a.txt", []byte("x")); rec.Code != http.StatusNotFound || errCode(t, rec) != "card_not_found" {
		t.Fatalf("unknown card: %d %s", rec.Code, rec.Body)
	}
	if len(fs.rows) != before {
		t.Fatalf("unknown card must not add a row")
	}
}

func TestUploadLeavesNoOrphanFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "att")
	fs := newAttachFake()
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	h := New(Deps{DB: fakeDB{}, Store: fs, Web: web, Files: attach.NewStorage(dir)})
	upload(h, "/api/cards/404/attachments", "file", "a.txt", []byte("x"))                                     // unknown card
	upload(h, "/api/cards/1/attachments", "file", "big.bin", bytes.Repeat([]byte("a"), attach.MaxFileSize+1)) // too large
	upload(h, "/api/cards/1/attachments", "file", "bad.exe", []byte("x"))                                     // blocked
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("no file may be left behind, found %d", len(entries))
	}
}

func TestLinks(t *testing.T) {
	h, _, _, opened := newAttachAPI(t)
	rec := do(h, "POST", "/api/cards/3/links", `{"url":"https://example.com/a?b=1","title":"Contoh"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add link: %d %s", rec.Code, rec.Body)
	}
	var a store.Attachment
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	if a.Kind != "link" || a.URL == nil || *a.URL != "https://example.com/a?b=1" {
		t.Fatalf("link: %+v", a)
	}
	for _, bad := range []string{"javascript:alert(1)", "file:///c:/x", "example.com", ""} {
		body, _ := json.Marshal(map[string]string{"url": bad})
		if rec := do(h, "POST", "/api/cards/3/links", string(body)); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_url" {
			t.Errorf("%q: %d %s", bad, rec.Code, rec.Body)
		}
	}
	// opening uses the saved address only; the request carries no url
	if rec := do(h, "POST", "/api/attachments/1/open", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("open: %d %s", rec.Code, rec.Body)
	}
	if len(*opened) != 1 || (*opened)[0] != "https://example.com/a?b=1" {
		t.Fatalf("opened: %v", *opened)
	}
	// a link has no file to download; unknown ids
	if rec := do(h, "GET", "/api/attachments/1/download", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("download a link: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/attachments/99/open", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("open unknown: %d", rec.Code)
	}
}

func TestOpenIsOnlyForLinks(t *testing.T) {
	h, _, _, opened := newAttachAPI(t)
	upload(h, "/api/cards/1/attachments", "file", "a.txt", []byte("x"))
	if rec := do(h, "POST", "/api/attachments/1/open", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("a file must not be 'opened' on the server: %d", rec.Code)
	}
	if len(*opened) != 0 {
		t.Fatalf("nothing may be launched: %v", *opened)
	}
}

func TestSweepAfterCardDelete(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "att")
	files := attach.NewStorage(dir)
	fs := &sweepFake{attachFake: newAttachFake()}
	web := fstest.MapFS{"index.html": {Data: []byte("x")}}
	h := New(Deps{DB: fakeDB{}, Store: fs, Web: web, Files: files})

	stored, _, _, _ := files.Save(strings.NewReader("data"))
	orphan := filepath.Join(dir, stored)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(orphan, old, old) // old enough to be swept; no row refers to it
	if rec := do(h, "DELETE", "/api/cards/5", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete card: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("the orphan must be swept after a card delete: %v", err)
	}
}

type sweepFake struct{ *attachFake }

func (sweepFake) DeleteCard(context.Context, int64) error { return nil }

type dashFake struct {
	fakeStore
	limit    int
	from, to string
}

func (dashFake) DashboardSummary(context.Context) (store.DashboardSummary, error) {
	return store.DashboardSummary{Cards: store.StatusCounts{InProgress: 2, Total: 5}}, nil
}
func (f *dashFake) Deadlines(_ context.Context, limit int) (store.Deadlines, error) {
	f.limit = limit
	return store.Deadlines{Items: []store.Deadline{{Title: "A", DueDate: "2026-12-20"}}}, nil
}

func (f *dashFake) Timeline(_ context.Context, from, to string) (store.Timeline, error) {
	f.from, f.to = from, to
	if from > to {
		return store.Timeline{}, store.ErrInvalidDateRange
	}
	return store.Timeline{From: from, To: to, Cards: []store.TimelineCard{}, Unscheduled: 2}, nil
}

func TestTimelineEndpoint(t *testing.T) {
	f := &dashFake{}
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})

	rec := do(h, "GET", "/api/dashboard/timeline?from=2026-12-01&to=2026-12-31", "")
	if rec.Code != http.StatusOK || f.from != "2026-12-01" || f.to != "2026-12-31" ||
		!strings.Contains(rec.Body.String(), `"unscheduled":2`) || !strings.Contains(rec.Body.String(), `"cards":[]`) {
		t.Fatalf("timeline: %d %s", rec.Code, rec.Body)
	}
	for _, url := range []string{"", "?from=2026-12-01", "?to=2026-12-01"} {
		if rec := do(h, "GET", "/api/dashboard/timeline"+url, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_date" {
			t.Fatalf("missing %q: %d %s", url, rec.Code, rec.Body)
		}
	}
	if rec := do(h, "GET", "/api/dashboard/timeline?from=2026-12-31&to=2026-12-01", ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_date_range" {
		t.Fatalf("reversed: %d %s", rec.Code, rec.Body)
	}
}

func TestDashboardEndpoints(t *testing.T) {
	f := &dashFake{}
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})

	rec := do(h, "GET", "/api/dashboard/summary", "")
	var sum store.DashboardSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &sum)
	if rec.Code != http.StatusOK || sum.Cards.InProgress != 2 || sum.Cards.Total != 5 {
		t.Fatalf("summary: %d %s", rec.Code, rec.Body)
	}

	rec = do(h, "GET", "/api/dashboard/deadlines", "")
	if rec.Code != http.StatusOK || f.limit != 0 || !strings.Contains(rec.Body.String(), `"items":[{`) || strings.Contains(rec.Body.String(), `"cards"`) {
		t.Fatalf("deadlines default: %d limit=%d %s", rec.Code, f.limit, rec.Body)
	}
	if rec = do(h, "GET", "/api/dashboard/deadlines?limit=3", ""); rec.Code != http.StatusOK || f.limit != 3 {
		t.Fatalf("limit: %d %d", rec.Code, f.limit)
	}
	for _, bad := range []string{"0", "-1", "abc"} {
		if rec := do(h, "GET", "/api/dashboard/deadlines?limit="+bad, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_limit" {
			t.Fatalf("limit=%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
}

func TestItemDescriptionPatch(t *testing.T) {
	var got store.ItemPatch
	var fail error
	h := newDetailAPI(detailFake{updateItem: func(id int64, p store.ItemPatch) (store.CheckItem, error) {
		got = p
		return store.CheckItem{ID: id, Text: "x", Description: "uraian\nbaris dua"}, fail
	}})

	rec := do(h, "PATCH", "/api/items/3", `{"description":"uraian\nbaris dua"}`)
	if rec.Code != http.StatusOK || got.Description == nil || *got.Description != "uraian\nbaris dua" || got.Text != nil || got.Done != nil {
		t.Fatalf("patch: %d %s %+v", rec.Code, rec.Body, got)
	}
	if !strings.Contains(rec.Body.String(), `"description":"uraian\nbaris dua"`) {
		t.Fatalf("response must carry the description: %s", rec.Body)
	}
	// clearing is an explicit empty string; an absent field leaves it alone
	if rec := do(h, "PATCH", "/api/items/3", `{"description":""}`); rec.Code != http.StatusOK || got.Description == nil || *got.Description != "" {
		t.Fatalf("clear: %d %+v", rec.Code, got)
	}
	if rec := do(h, "PATCH", "/api/items/3", `{"done":true}`); rec.Code != http.StatusOK || got.Description != nil {
		t.Fatalf("absent: %d %+v", rec.Code, got)
	}
	fail = store.ErrInvalidDescription
	if rec := do(h, "PATCH", "/api/items/3", `{"description":"x"}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_description" {
		t.Fatalf("too long: %d %s", rec.Code, rec.Body)
	}
}

type dupFake struct {
	fakeStore
	itemID   int64
	checkID  int64
	title    *string
	titleSet bool
	err      error
}

func (f *dupFake) DuplicateItem(_ context.Context, id int64) (store.CheckItem, error) {
	f.itemID = id
	return store.CheckItem{ID: id + 100, Text: "copy"}, f.err
}
func (f *dupFake) DuplicateChecklist(_ context.Context, id int64, title *string) (store.Checklist, error) {
	f.checkID, f.title, f.titleSet = id, title, true
	return store.Checklist{ID: id + 100, Title: "copy", Items: []store.CheckItem{{ID: 1, Text: "a"}}}, f.err
}

func TestDuplicateEndpoints(t *testing.T) {
	f := &dupFake{}
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})

	rec := do(h, "POST", "/api/items/7/duplicate", "")
	if rec.Code != http.StatusCreated || f.itemID != 7 || !strings.Contains(rec.Body.String(), `"id":107`) {
		t.Fatalf("item: %d %s", rec.Code, rec.Body)
	}
	// checklist: no body -> original name kept; with a title -> passed on
	rec = do(h, "POST", "/api/checklists/4/duplicate", "")
	if rec.Code != http.StatusCreated || f.checkID != 4 || f.title != nil || !strings.Contains(rec.Body.String(), `"items":[{`) {
		t.Fatalf("checklist, no body: %d %s title=%v", rec.Code, rec.Body, f.title)
	}
	rec = do(h, "POST", "/api/checklists/4/duplicate", `{"title":"Persiapan (salinan)"}`)
	if rec.Code != http.StatusCreated || f.title == nil || *f.title != "Persiapan (salinan)" {
		t.Fatalf("checklist, title: %d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{`{"title":`, `{"judul":"x"}`, `[]`} {
		if rec := do(h, "POST", "/api/checklists/4/duplicate", bad); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
			t.Fatalf("body %q: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if rec := do(h, "POST", "/api/items/abc/duplicate", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", rec.Code)
	}
	cases := []struct {
		path string
		err  error
		code int
		name string
	}{
		{"/api/items/7/duplicate", store.ErrNotFound, 404, "item_not_found"},
		{"/api/checklists/4/duplicate", store.ErrNotFound, 404, "checklist_not_found"},
		{"/api/checklists/4/duplicate", store.ErrInvalidTitle, 400, "invalid_title"},
	}
	for _, c := range cases {
		f.err = c.err
		if rec := do(h, "POST", c.path, ""); rec.Code != c.code || errCode(t, rec) != c.name {
			t.Fatalf("%s %v: %d %s", c.path, c.err, rec.Code, rec.Body)
		}
	}
}

type moveItemFake struct {
	fakeStore
	id  int64
	in  store.MoveItemInput
	err error
}

func (f *moveItemFake) MoveItem(_ context.Context, id int64, in store.MoveItemInput) (store.CheckItem, error) {
	f.id, f.in = id, in
	return store.CheckItem{ID: id, ChecklistID: in.ChecklistID, Text: "x"}, f.err
}

func TestMoveItemEndpoint(t *testing.T) {
	f := &moveItemFake{}
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})

	rec := do(h, "POST", "/api/items/7/move", `{"checklist_id":3,"after_id":5,"before_id":6}`)
	if rec.Code != http.StatusOK || f.id != 7 || f.in.ChecklistID != 3 ||
		f.in.AfterID == nil || *f.in.AfterID != 5 || f.in.BeforeID == nil || *f.in.BeforeID != 6 {
		t.Fatalf("move: %d %s %+v", rec.Code, rec.Body, f.in)
	}
	rec = do(h, "POST", "/api/items/7/move", `{"checklist_id":3}`)
	if rec.Code != http.StatusOK || f.in.AfterID != nil || f.in.BeforeID != nil {
		t.Fatalf("no neighbours: %d %+v", rec.Code, f.in)
	}
	if rec := do(h, "POST", "/api/items/abc/move", `{"checklist_id":3}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/items/7/move", `{"checklist":3}`); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
		t.Fatalf("unknown field: %d %s", rec.Code, rec.Body)
	}
	cases := []struct {
		err  error
		code int
		msg  string
	}{
		{store.ErrNotFound, http.StatusNotFound, "item_not_found"},
		{store.ErrTargetNotFound, http.StatusNotFound, "checklist_not_found"},
		{store.ErrInvalidMove, http.StatusBadRequest, "invalid_move"},
	}
	for _, c := range cases {
		f.err = c.err
		if rec := do(h, "POST", "/api/items/7/move", `{"checklist_id":3}`); rec.Code != c.code || errCode(t, rec) != c.msg {
			t.Fatalf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
	}
}

type linkFake struct {
	fakeStore
	link    store.ItemLink
	getErr  error
	addErr  error
	gotItem int64
	gotRaw  string
	gotName string
	deleted int64
}

func (f *linkFake) AddItemLink(_ context.Context, itemID int64, raw, title string) (store.ItemLink, error) {
	f.gotItem, f.gotRaw, f.gotName = itemID, raw, title
	return store.ItemLink{ID: 9, ItemID: itemID, Kind: "path", Target: raw, Title: "a.docx"}, f.addErr
}
func (f *linkFake) GetItemLink(context.Context, int64) (store.ItemLink, error) {
	return f.link, f.getErr
}
func (f *linkFake) DeleteItemLink(_ context.Context, id int64) error {
	f.deleted = id
	return f.getErr
}

func TestItemLinkEndpoints(t *testing.T) {
	f := &linkFake{}
	var openedURL, openedPath string
	var openErr error
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}},
		OpenURL:  func(u string) error { openedURL = u; return openErr },
		OpenPath: func(p string) error { openedPath = p; return openErr }})

	// add: the body is passed on unchanged; the store does the cleaning
	rec := do(h, "POST", "/api/items/7/links", `{"target":"C:\\Dok\\a.docx","title":"Notulen"}`)
	if rec.Code != http.StatusCreated || f.gotItem != 7 || f.gotRaw != `C:\Dok\a.docx` || f.gotName != "Notulen" || !strings.Contains(rec.Body.String(), `"item_id":7`) {
		t.Fatalf("add: %d %s (%q %q)", rec.Code, rec.Body, f.gotRaw, f.gotName)
	}
	for _, bad := range []string{`{"url":"x"}`, `{"target":`, `[]`} {
		if rec := do(h, "POST", "/api/items/7/links", bad); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_body" {
			t.Fatalf("body %q: %d %s", bad, rec.Code, rec.Body)
		}
	}
	for _, c := range []struct {
		err  error
		code int
		msg  string
	}{
		{store.ErrNotFound, http.StatusNotFound, "item_not_found"},
		{store.ErrInvalidTarget, http.StatusBadRequest, "invalid_target"},
		{store.ErrBlockedTarget, http.StatusBadRequest, "blocked_target"},
		{store.ErrTooManyLinks, http.StatusBadRequest, "too_many_links"},
		{store.ErrInvalidTitle, http.StatusBadRequest, "invalid_title"},
	} {
		f.addErr = c.err
		if rec := do(h, "POST", "/api/items/7/links", `{"target":"x"}`); rec.Code != c.code || errCode(t, rec) != c.msg {
			t.Fatalf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
	}
	f.addErr = nil

	// open: the target comes from the database; a path goes to OpenPath, a url to OpenURL
	f.link = store.ItemLink{ID: 3, Kind: "path", Target: `C:\Dok\a.docx`}
	if rec := do(h, "POST", "/api/item-links/3/open", `{"target":"C:\\Windows\\evil.exe"}`); rec.Code != http.StatusNoContent || openedPath != `C:\Dok\a.docx` || openedURL != "" {
		t.Fatalf("open path: %d %q %q", rec.Code, openedPath, openedURL)
	}
	f.link = store.ItemLink{ID: 4, Kind: "url", Target: "https://example.com"}
	if rec := do(h, "POST", "/api/item-links/4/open", ""); rec.Code != http.StatusNoContent || openedURL != "https://example.com" {
		t.Fatalf("open url: %d %q", rec.Code, openedURL)
	}
	f.link = store.ItemLink{ID: 3, Kind: "path", Target: `C:\Dok\a.docx`}
	for _, c := range []struct {
		err  error
		code int
		msg  string
	}{
		{opener.ErrPathMissing, http.StatusNotFound, "path_not_found"},
		{attach.ErrBlockedTarget, http.StatusBadRequest, "blocked_target"},
		{context.DeadlineExceeded, http.StatusInternalServerError, "open_failed"},
	} {
		openErr = c.err
		if rec := do(h, "POST", "/api/item-links/3/open", ""); rec.Code != c.code || errCode(t, rec) != c.msg {
			t.Fatalf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
	}
	openErr = nil
	f.getErr = store.ErrNotFound
	if rec := do(h, "POST", "/api/item-links/3/open", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "link_not_found" {
		t.Fatalf("missing link: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/api/item-links/3", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "link_not_found" {
		t.Fatalf("delete missing: %d %s", rec.Code, rec.Body)
	}
	f.getErr = nil
	if rec := do(h, "DELETE", "/api/item-links/3", ""); rec.Code != http.StatusNoContent || f.deleted != 3 {
		t.Fatalf("delete: %d", rec.Code)
	}
	// no opener configured -> open_failed, never a crash
	h2 := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})
	if rec := do(h2, "POST", "/api/item-links/3/open", ""); rec.Code != http.StatusInternalServerError || errCode(t, rec) != "open_failed" {
		t.Fatalf("no opener: %d %s", rec.Code, rec.Body)
	}
}

type activityFake struct {
	fakeStore
	id, before int64
	limit      int
	err        error
	which      string
}

func (f *activityFake) BoardActivity(_ context.Context, id int64, limit int, before int64) (store.ActivityPage, error) {
	f.which, f.id, f.limit, f.before = "board", id, limit, before
	return store.ActivityPage{Items: []store.Activity{{ID: 5, Action: "card_created", Subject: "K"}}, HasMore: true}, f.err
}

func (f *activityFake) CardActivity(_ context.Context, id int64, limit int, before int64) (store.ActivityPage, error) {
	f.which, f.id, f.limit, f.before = "card", id, limit, before
	return store.ActivityPage{Items: []store.Activity{}}, f.err
}

func TestActivityEndpoints(t *testing.T) {
	f := &activityFake{}
	h := New(Deps{DB: fakeDB{}, Store: f, Web: fstest.MapFS{"index.html": {Data: []byte("x")}}})

	rec := do(h, "GET", "/api/boards/3/activity?limit=20&before=90", "")
	if rec.Code != http.StatusOK || f.which != "board" || f.id != 3 || f.limit != 20 || f.before != 90 ||
		!strings.Contains(rec.Body.String(), `"has_more":true`) || !strings.Contains(rec.Body.String(), `"action":"card_created"`) {
		t.Fatalf("board: %d %s %+v", rec.Code, rec.Body, f)
	}
	rec = do(h, "GET", "/api/cards/8/activity", "")
	if rec.Code != http.StatusOK || f.which != "card" || f.id != 8 || f.limit != 0 || f.before != 0 || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("card: %d %s %+v", rec.Code, rec.Body, f)
	}
	for _, u := range []string{"/api/boards/x/activity", "/api/boards/0/activity"} {
		if rec := do(h, "GET", u, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
			t.Fatalf("%s: %d %s", u, rec.Code, rec.Body)
		}
	}
	for _, u := range []string{"/api/boards/3/activity?limit=0", "/api/boards/3/activity?limit=abc", "/api/cards/3/activity?limit=-1"} {
		if rec := do(h, "GET", u, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_limit" {
			t.Fatalf("%s: %d %s", u, rec.Code, rec.Body)
		}
	}
	for _, u := range []string{"/api/boards/3/activity?before=0", "/api/cards/3/activity?before=x"} {
		if rec := do(h, "GET", u, ""); rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_id" {
			t.Fatalf("%s: %d %s", u, rec.Code, rec.Body)
		}
	}
	f.err = store.ErrNotFound
	if rec := do(h, "GET", "/api/boards/3/activity", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "board_not_found" {
		t.Fatalf("board 404: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/cards/3/activity", ""); rec.Code != http.StatusNotFound || errCode(t, rec) != "card_not_found" {
		t.Fatalf("card 404: %d %s", rec.Code, rec.Body)
	}
}
