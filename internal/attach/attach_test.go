package attach

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBlocked(t *testing.T) {
	blocked := []string{"a.exe", "A.EXE", "run.Bat", "x.cmd", "s.ps1", "i.msi", "w.scr", "f.js", "v.vbs",
		"report.exe.txt", "photo.jpg.exe", "x.js ", "x.exe.", "dir/evil.exe", `dir\evil.exe`, "a.txt:b.exe", ".exe"}
	for _, n := range blocked {
		if !Blocked(n) {
			t.Errorf("%q must be blocked", n)
		}
	}
	allowed := []string{"a.txt", "foto.JPG", "doc.pdf", "archive.zip", "exe", "execute.docx", "notes", "jsfile.txt", "a.json", "a.jsx", "readme.md"}
	for _, n := range allowed {
		if Blocked(n) {
			t.Errorf("%q must be allowed", n)
		}
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"a.txt":                   "a.txt",
		`C:\Users\me\laporan.pdf`: "laporan.pdf",
		"../../etc/passwd":        "passwd",
		"  spasi.txt  ":           "spasi.txt",
		"":                        "file",
		"..":                      "file",
		"ba\x00d\nname.txt":       "badname.txt",
		"dir/":                    "dir",
	}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
	long := CleanName(strings.Repeat("é", 500) + ".txt")
	if n := len([]rune(long)); n != 200 {
		t.Errorf("long name must be cut to 200 characters, got %d", n)
	}
}

func TestCleanURL(t *testing.T) {
	good := []string{"https://example.com/path?q=1#x", "http://localhost:8080/", "HTTPS://Example.com"}
	for _, u := range good {
		got, err := CleanURL(u)
		if err != nil || !strings.HasPrefix(got, "http") {
			t.Errorf("%q should be accepted: %q %v", u, got, err)
		}
	}
	if got, _ := CleanURL("HTTPS://Example.com"); got != "https://Example.com" {
		t.Errorf("scheme must be lower-cased, got %q", got)
	}
	bad := []string{"", "example.com", "javascript:alert(1)", "JaVaScRiPt:alert(1)", "data:text/html,x", "file:///c:/x",
		"ftp://x.com", "https://", "https://user:pw@example.com", "https://a.com/x y", "https://a.com/\x00",
		"//example.com", "https:///path", "https://" + strings.Repeat("a", 2100)}
	for _, u := range bad {
		if _, err := CleanURL(u); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%q must be rejected, got %v", u, err)
		}
	}
}

func TestStorage(t *testing.T) {
	s := NewStorage(filepath.Join(t.TempDir(), "att"))
	stored, size, mime, err := s.Save(strings.NewReader("<html>hello</html>"))
	if err != nil || size != 18 || !strings.HasPrefix(mime, "text/html") || len(stored) != 32 || strings.Contains(stored, ".") {
		t.Fatalf("save: %q %d %q %v", stored, size, mime, err)
	}
	f, err := s.Open(stored)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "<html>hello</html>" {
		t.Fatalf("content: %q", b)
	}

	// empty file is fine; names are unique
	s2, size2, _, err := s.Save(bytes.NewReader(nil))
	if err != nil || size2 != 0 || s2 == stored {
		t.Fatalf("empty save: %v %d", err, size2)
	}

	// exactly the limit passes, one byte more fails and leaves nothing behind
	big := make([]byte, MaxFileSize)
	if _, size, _, err := s.Save(bytes.NewReader(big)); err != nil || size != MaxFileSize {
		t.Fatalf("limit: %v %d", err, size)
	}
	before, _ := os.ReadDir(s.dir)
	if _, _, _, err := s.Save(bytes.NewReader(make([]byte, MaxFileSize+1))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the limit: %v", err)
	}
	after, _ := os.ReadDir(s.dir)
	if len(after) != len(before) {
		t.Fatalf("a refused upload must not leave a file: %d -> %d", len(before), len(after))
	}

	// names that are not ours never touch the disk
	for _, bad := range []string{"../x", "a/b", "", "ZZ", strings.Repeat("a", 31), stored + "0"} {
		if _, err := s.Open(bad); !errors.Is(err, ErrBadName) {
			t.Errorf("Open(%q) must be refused, got %v", bad, err)
		}
		if err := s.Remove(bad); !errors.Is(err, ErrBadName) {
			t.Errorf("Remove(%q) must be refused, got %v", bad, err)
		}
	}

	if err := s.Remove(stored); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(stored); err != nil {
		t.Fatalf("removing twice must be fine: %v", err)
	}
}

func TestSweep(t *testing.T) {
	dir := t.TempDir()
	s := NewStorage(dir)
	mk := func(name string, age time.Duration) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-age)
		os.Chtimes(p, old, old)
	}
	kept := strings.Repeat("a", 32)
	orphanOld := strings.Repeat("b", 32)
	orphanNew := strings.Repeat("c", 32)
	mk(kept, time.Hour)
	mk(orphanOld, time.Hour)
	mk(orphanNew, time.Second)
	mk("notes.txt", time.Hour) // not ours: never deleted

	n, err := s.Sweep(map[string]bool{kept: true}, time.Minute, time.Now())
	if err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	for name, want := range map[string]bool{kept: true, orphanOld: false, orphanNew: true, "notes.txt": true} {
		_, err := os.Stat(filepath.Join(dir, name))
		if (err == nil) != want {
			t.Errorf("%s exists=%v want %v", name, err == nil, want)
		}
	}
	if n, err := NewStorage(filepath.Join(dir, "missing")).Sweep(nil, 0, time.Now()); err != nil || n != 0 {
		t.Fatalf("missing dir: %d %v", n, err)
	}
}

func TestCleanTarget(t *testing.T) {
	good := []struct{ in, kind, target, title string }{
		{"HTTPS://Example.com/x?y=1", "url", "https://Example.com/x?y=1", "Example.com"},
		{"  http://example.com  ", "url", "http://example.com", "example.com"},
		{`C:\Dokumen\Laporan Akhir.xlsx`, "path", `C:\Dokumen\Laporan Akhir.xlsx`, "Laporan Akhir.xlsx"},
		{`"C:\Dokumen\Laporan Akhir.xlsx"`, "path", `C:\Dokumen\Laporan Akhir.xlsx`, "Laporan Akhir.xlsx"},
		{`d:/Proyek/gambar/a.png`, "path", `d:\Proyek\gambar\a.png`, "a.png"},
		{`C:\Proyek\Folder\`, "path", `C:\Proyek\Folder`, "Folder"},
		{`C:\`, "path", `C:\`, "C:"},
		{`\\server\share\dok\a.docx`, "path", `\\server\share\dok\a.docx`, "a.docx"},
		{"file:///C:/Dokumen/a%20b.pdf", "path", `C:\Dokumen\a b.pdf`, "a b.pdf"},
		{"file://server/share/a.pdf", "path", `\\server\share\a.pdf`, "a.pdf"},
	}
	for _, c := range good {
		kind, target, title, err := CleanTarget(c.in)
		if err != nil || kind != c.kind || target != c.target || title != c.title {
			t.Errorf("%q -> %q %q %q %v; want %q %q %q", c.in, kind, target, title, err, c.kind, c.target, c.title)
		}
	}
	for _, in := range []string{
		"", "   ", `""`, "report.docx", `Dokumen\a.docx`, `.\a.docx`, `..\a.docx`, `/etc/passwd`, `\a.docx`, `C:a.docx`,
		"ftp://example.com/a", "javascript:alert(1)", "mailto:a@b.c", "data:text/html,x", "http://", "http://u:p@example.com",
		"https://exa mple.com", `C:\a\..\b.docx`, `C:\a` + "\x00" + `b.docx`, `C:\a` + "\n" + `b.docx`, "file:relative.txt", "file:///etc/passwd",
		"https://" + strings.Repeat("a", 2100),
	} {
		if _, _, _, err := CleanTarget(in); !errors.Is(err, ErrInvalidTarget) {
			t.Errorf("%q: want ErrInvalidTarget, got %v", in, err)
		}
	}
	for _, in := range []string{
		`C:\x\setup.exe`, `C:\x\RUN.BAT`, `C:\x\a.cmd`, `C:\x\a.ps1`, `C:\x\a.msi`, `C:\x\a.scr`, `C:\x\a.js`, `C:\x\a.vbs`,
		`C:\x\a.lnk`, `C:\x\a.hta`, `C:\x\a.reg`, `C:\x\a.jar`, `C:\x\a.com`, `C:\x\a.dll`, `C:\x\a.url`, `C:\x\a.cpl`,
		`C:\x\foto.jpg.exe`, `C:\x\a.exe.txt`, `C:\x\a.exe `, `C:\x\a.exe.`, `C:\x\a.txt:evil.exe`, `\\srv\share\a.bat`, "file:///C:/x/a.exe",
	} {
		if _, _, _, err := CleanTarget(in); !errors.Is(err, ErrBlockedTarget) {
			t.Errorf("%q: want ErrBlockedTarget, got %v", in, err)
		}
	}
	// ordinary documents and a dot inside a folder name are fine
	for _, in := range []string{`C:\x\a.docx`, `C:\x\a.pdf`, `C:\x\a.xlsx`, `C:\x\a.png`, `C:\x\a.mp4`, `C:\v1.exe\readme.txt`, `C:\x\a.txt`} {
		if _, _, _, err := CleanTarget(in); err != nil {
			t.Errorf("%q: %v", in, err)
		}
	}
}
