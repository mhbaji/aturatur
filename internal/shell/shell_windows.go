//go:build windows

package shell

import (
	"errors"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// iconResourceID matches the icon id embedded by go-winres (see winres/winres.json).
const iconResourceID = 1

// ErrAlreadyRunning is returned when another AturAtur instance holds the lock.
var ErrAlreadyRunning = errors.New("AturAtur is already running")

// AcquireSingleInstance ensures only one AturAtur uses the database at a time.
// Keep the returned release function until the program exits.
func AcquireSingleInstance() (release func(), err error) {
	name, _ := syscall.UTF16PtrFromString(`Local\AturAturSingleInstance`)
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return nil, ErrAlreadyRunning
		}
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}

// Run opens a window on url and blocks until the user closes it.
// If the WebView2 runtime is missing it shows a message box and returns an error.
func Run(url string) error {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  Title,
			Width:  1280,
			Height: 800,
			IconId: iconResourceID,
			Center: true,
		},
	})
	if w == nil {
		Message(Title, "Microsoft Edge WebView2 Runtime tidak ditemukan.\n"+
			"Pasang dari microsoft.com/edge/webview2, lalu jalankan ulang AturAtur.")
		return errors.New("webview2 runtime not available")
	}
	defer w.Destroy()
	w.SetSize(1280, 800, webview2.HintNone)
	w.Navigate(url)
	w.Run()
	return nil
}

// Message shows a simple native message box.
func Message(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	user32 := syscall.NewLazyDLL("user32.dll")
	user32.NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}
