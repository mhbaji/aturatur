// Package attach holds the rules for card attachments (files and links) and the
// on-disk store for uploaded files. It depends on the standard library only.
package attach

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxFileSize is the largest accepted upload: 20 MB.
const MaxFileSize = 20 << 20

const (
	maxNameRunes = 200
	maxURLLen    = 2000
)

var (
	ErrTooLarge   = errors.New("file too large")
	ErrInvalidURL = errors.New("invalid url")
	ErrBadName    = errors.New("invalid stored name")
	// ErrInvalidTarget: not an http(s) address and not an absolute Windows path.
	ErrInvalidTarget = errors.New("invalid link target")
	// ErrBlockedTarget: a path whose file type could start a program.
	ErrBlockedTarget = errors.New("blocked link target")
)

// blockedExt lists extensions that are never accepted as attachments.
var blockedExt = map[string]bool{
	"exe": true, "bat": true, "cmd": true, "ps1": true,
	"msi": true, "scr": true, "js": true, "vbs": true,
}

// blockedOpenExt: extensions the app refuses to open from an item link. It is the
// attachment list plus other types that Windows runs or that change the system.
var blockedOpenExt = map[string]bool{
	"com": true, "pif": true, "hta": true, "lnk": true, "reg": true, "jar": true,
	"vbe": true, "jse": true, "wsf": true, "wsh": true, "msc": true, "cpl": true,
	"dll": true, "msp": true, "msix": true, "appx": true, "gadget": true, "scf": true,
	"url": true, "inf": true, "ps1xml": true, "psm1": true, "psd1": true, "application": true,
}

// BlockedToOpen reports whether a path must not be launched: a blocked
// attachment type, or one of blockedOpenExt, at any dot-separated position.
func BlockedToOpen(name string) bool {
	if Blocked(name) {
		return true
	}
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	name = strings.NewReplacer(":", ".", `\`, "/").Replace(name)
	parts := strings.Split(strings.ToLower(path.Base(name)), ".")
	for _, p := range parts[1:] {
		if blockedOpenExt[strings.TrimSpace(p)] {
			return true
		}
	}
	return false
}

var (
	driveRe = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	uncRe   = regexp.MustCompile(`^\\\\[^\\/]+[\\/][^\\/]+`)
)

// CleanTarget classifies and normalises what the user pasted into an item link.
//
//	http(s)://...        -> "url"  (same rules as CleanURL)
//	file:///C:/a/b.xlsx  -> "path" C:\a\b.xlsx
//	C:\a\b.xlsx, "C:\a b" (quotes from "Copy as path" are removed), \\server\share\x -> "path"
//
// It also returns a display title (host or last path segment). Relative paths,
// other schemes, ".." segments, control characters and launchable file types
// are refused.
func CleanTarget(raw string) (kind, target, title string, err error) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		raw = strings.TrimSpace(raw[1 : len(raw)-1])
	}
	if raw == "" || len(raw) > maxURLLen {
		return "", "", "", ErrInvalidTarget
	}
	if strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", "", "", ErrInvalidTarget
	}
	low := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://"):
		u, err := CleanURL(raw)
		if err != nil {
			return "", "", "", ErrInvalidTarget
		}
		pu, _ := url.Parse(u)
		return "url", u, pu.Host, nil
	case strings.HasPrefix(low, "file:"):
		u, err := url.Parse(raw)
		if err != nil || strings.ToLower(u.Scheme) != "file" {
			return "", "", "", ErrInvalidTarget
		}
		p := u.Path
		switch {
		case u.Host != "" && u.Host != "localhost":
			raw = `\\` + u.Host + strings.ReplaceAll(p, "/", `\`) // file://server/share/x -> \\server\share\x
		case len(p) >= 3 && p[0] == '/' && p[2] == ':':
			raw = p[1:]
		default:
			raw = p
		}
	}
	if !driveRe.MatchString(raw) && !uncRe.MatchString(raw) {
		return "", "", "", ErrInvalidTarget
	}
	raw = strings.ReplaceAll(raw, "/", `\`)
	segs := strings.Split(raw, `\`)
	for _, seg := range segs {
		if seg == ".." {
			return "", "", "", ErrInvalidTarget
		}
	}
	raw = strings.TrimRight(raw, `\`)
	if driveRe.MatchString(raw+`\`) && len(raw) == 2 {
		raw += `\` // "C:" alone means the drive root
	}
	if BlockedToOpen(raw) {
		return "", "", "", ErrBlockedTarget
	}
	title = raw
	if i := strings.LastIndex(raw, `\`); i >= 0 && i < len(raw)-1 {
		title = raw[i+1:]
	}
	return "path", raw, CleanName(title), nil
}

// CleanName returns a safe display name: no directories, no control characters,
// at most 200 characters, never empty.
func CleanName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" {
		return "file"
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		r := []rune(name)
		name = string(r[:maxNameRunes])
	}
	return name
}

// Blocked reports whether the file name has a blocked extension anywhere after
// its first character, so "run.EXE", "a.exe.txt" and "x.js " are all refused.
// A colon counts as a separator (Windows alternate data streams).
func Blocked(name string) bool {
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	name = strings.NewReplacer(":", ".", `\`, "/").Replace(name)
	parts := strings.Split(strings.ToLower(path.Base(name)), ".")
	for _, p := range parts[1:] {
		if blockedExt[strings.TrimSpace(p)] {
			return true
		}
	}
	return false
}

// CleanURL accepts only plain http/https links with a host and no credentials,
// and returns the normalised address.
func CleanURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return "", ErrInvalidURL
	}
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrInvalidURL
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", ErrInvalidURL
	}
	u.Scheme = scheme
	return u.String(), nil
}

// ---------- file storage ----------

var storedName = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Storage keeps uploaded files in one directory under random names with no
// extension, so a stored file can never be run by double-clicking it.
type Storage struct{ dir string }

func NewStorage(dir string) *Storage { return &Storage{dir: dir} }

// Save copies r into a new file. It fails with ErrTooLarge (and leaves nothing
// behind) when r holds more than MaxFileSize bytes. mime is sniffed from the content.
func (s *Storage) Save(r io.Reader) (stored string, size int64, mime string, err error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", 0, "", err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", 0, "", err
	}
	stored = hex.EncodeToString(raw[:])
	full := filepath.Join(s.dir, stored)
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, "", err
	}
	fail := func(e error) (string, int64, string, error) {
		f.Close()
		os.Remove(full)
		return "", 0, "", e
	}

	head := make([]byte, 512)
	n, rerr := io.ReadFull(r, head)
	if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
		return fail(rerr)
	}
	head = head[:n]
	mime = http.DetectContentType(head)
	if _, err := f.Write(head); err != nil {
		return fail(err)
	}
	rest, err := io.Copy(f, io.LimitReader(r, MaxFileSize+1-int64(n)))
	if err != nil {
		return fail(err)
	}
	size = int64(n) + rest
	if size > MaxFileSize {
		return fail(ErrTooLarge)
	}
	if err := f.Close(); err != nil {
		os.Remove(full)
		return "", 0, "", err
	}
	return stored, size, mime, nil
}

func (s *Storage) path(stored string) (string, error) {
	if !storedName.MatchString(stored) {
		return "", ErrBadName
	}
	return filepath.Join(s.dir, stored), nil
}

// Open returns the stored file for reading.
func (s *Storage) Open(stored string) (*os.File, error) {
	p, err := s.path(stored)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// Remove deletes a stored file; a file that is already gone is not an error.
func (s *Storage) Remove(stored string) error {
	p, err := s.path(stored)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Sweep deletes stored files that no database row refers to (left behind by
// deleted cards, lists or boards). Files younger than minAge are kept so an
// upload that is still being saved is never removed. Other files in the folder
// are left alone.
func (s *Storage) Sweep(keep map[string]bool, minAge time.Duration, now time.Time) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !storedName.MatchString(e.Name()) || keep[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < minAge {
			continue
		}
		if os.Remove(filepath.Join(s.dir, e.Name())) == nil {
			removed++
		}
	}
	return removed, nil
}
