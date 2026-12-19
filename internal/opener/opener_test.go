package opener

import (
	"errors"
	"testing"

	"aturatur/internal/attach"
)

// OpenPath must refuse before it launches anything.
func TestOpenPathRefusals(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want error
	}{
		{`C:\x\setup.exe`, attach.ErrBlockedTarget},
		{`C:\x\a.exe.txt`, attach.ErrBlockedTarget},
		{`\\server\share\run.bat`, attach.ErrBlockedTarget},
		{"https://example.com", attach.ErrInvalidTarget}, // a web address is not a path
		{`relative\a.docx`, attach.ErrInvalidTarget},
		{"", attach.ErrInvalidTarget},
		{`Z:\folder-yang-tidak-ada-12345\a.docx`, ErrPathMissing},
	} {
		if err := OpenPath(tc.in); !errors.Is(err, tc.want) {
			t.Errorf("OpenPath(%q) = %v, want %v", tc.in, err, tc.want)
		}
	}
}
