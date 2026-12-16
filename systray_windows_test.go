//go:build windows

package systray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"io/ioutil"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const iconFilePath = "example/icon/iconwin.ico"

func TestBaseWindowsTray(t *testing.T) {
	systrayReady = func() {}
	systrayExit = func() {}
	systrayExitCalled = false

	runtime.LockOSThread()

	if err := wt.initInstance(); err != nil {
		t.Fatalf("initInstance failed: %s", err)
	}

	if err := wt.createMenu(); err != nil {
		t.Fatalf("createMenu failed: %s", err)
	}

	defer func() {
		pDestroyWindow.Call(uintptr(wt.window))
		wt.wcex.unregister()
	}()

	if err := wt.setIcon(iconFilePath); err != nil {
		t.Errorf("SetIcon failed: %s", err)
	}

	if err := wt.setTooltip("Cyrillic tooltip тест:)"); err != nil {
		t.Errorf("SetIcon failed: %s", err)
	}

	var id atomic.Uint32
	err := wt.addOrUpdateMenuItem(id.Add(1), 0, "Simple enabled", "", false, false)
	if err != nil {
		t.Errorf("mergeMenuItem failed: %s", err)
	}
	err = wt.addOrUpdateMenuItem(id.Add(1), 0, "Simple disabled", "", true, false)
	if err != nil {
		t.Errorf("mergeMenuItem failed: %s", err)
	}
	err = wt.addSeparatorMenuItem(id.Add(1), 0)
	if err != nil {
		t.Errorf("addSeparatorMenuItem failed: %s", err)
	}
	err = wt.addOrUpdateMenuItem(id.Add(1), 0, "Simple checked enabled", "", false, true)
	if err != nil {
		t.Errorf("mergeMenuItem failed: %s", err)
	}
	err = wt.addOrUpdateMenuItem(id.Add(1), 0, "Simple checked disabled", "", true, true)
	if err != nil {
		t.Errorf("mergeMenuItem failed: %s", err)
	}

	err = wt.hideMenuItem(1, 0)
	if err != nil {
		t.Errorf("hideMenuItem failed: %s", err)
	}

	err = wt.hideMenuItem(100, 0)
	if err == nil {
		t.Error("hideMenuItem failed: must return error on invalid item id")
	}

	err = wt.addOrUpdateMenuItem(2, 0, "Simple disabled update", "", true, false)
	if err != nil {
		t.Errorf("mergeMenuItem failed: %s", err)
	}

	time.AfterFunc(1*time.Second, quit)

	m := struct {
		WindowHandle windows.Handle
		Message      uint32
		Wparam       uintptr
		Lparam       uintptr
		Time         uint32
		Pt           point
	}{}
	for {
		ret, _, err := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		res := int32(ret)
		if res == -1 {
			t.Errorf("win32 GetMessage failed: %v", err)
			return
		} else if res == 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func TestWindowsRun(t *testing.T) {
	onReady := func() {
		b, err := ioutil.ReadFile(iconFilePath)
		if err != nil {
			t.Fatalf("Can't load icon file: %v", err)
		}
		SetIcon(b)
		SetTitle("Test title с кириллицей")

		bSomeBtn := AddMenuItem("Йа кнопко", "")
		bSomeBtn.Check()
		AddSeparator()
		bQuit := AddMenuItem("Quit", "Quit the whole app")
		go func() {
			<-bQuit.ClickedCh
			t.Log("Quit reqested")
			Quit()
		}()
		time.AfterFunc(1*time.Second, Quit)
	}

	onExit := func() {
		t.Log("Exit success")
	}

	Run(onReady, onExit)
}

func pngBytes(t *testing.T, size int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPackPNGsToICO(t *testing.T) {
	p16 := pngBytes(t, 16)
	p256 := pngBytes(t, 256)
	p300 := pngBytes(t, 300) // exceeds ICO 256x256 limit, should be skipped
	truncated := p16[:len(p16)/2]
	if _, err := png.DecodeConfig(bytes.NewReader(truncated)); err != nil {
		t.Fatalf("truncated sample should have a valid PNG header: %v", err)
	}

	ico, err := packPNGsToICO([][]byte{nil, []byte("invalid"), truncated, p16, p256, p300})
	if err != nil {
		t.Fatalf("packPNGsToICO failed: %v", err)
	}
	if len(ico) < 6 || !bytes.Equal(ico[:4], []byte{0, 0, 1, 0}) {
		head := ico
		if len(head) > 6 {
			head = head[:6]
		}
		t.Fatalf("output does not have ICO header: %x", head)
	}
	if count := binary.LittleEndian.Uint16(ico[4:6]); count != 2 {
		t.Fatalf("ICO entry count = %d, want 2", count)
	}

	want := []struct {
		w, h byte
		data []byte
	}{
		{16, 16, p16},
		{0, 0, p256}, // 256 is encoded as 0 in ICONDIRENTRY
	}
	for i, w := range want {
		base := 6 + i*16
		if ico[base] != w.w || ico[base+1] != w.h {
			t.Errorf("entry %d dims = (%d,%d), want (%d,%d)", i, ico[base], ico[base+1], w.w, w.h)
		}
		if planes := binary.LittleEndian.Uint16(ico[base+4 : base+6]); planes != 1 {
			t.Errorf("entry %d planes = %d, want 1", i, planes)
		}
		if bpp := binary.LittleEndian.Uint16(ico[base+6 : base+8]); bpp != 32 {
			t.Errorf("entry %d bpp = %d, want 32", i, bpp)
		}
		size := binary.LittleEndian.Uint32(ico[base+8 : base+12])
		offset := binary.LittleEndian.Uint32(ico[base+12 : base+16])
		if int(size) != len(w.data) {
			t.Errorf("entry %d size = %d, want %d", i, size, len(w.data))
		}
		if !bytes.Equal(ico[offset:offset+size], w.data) {
			t.Errorf("entry %d payload does not match input PNG", i)
		}
	}

	if _, err := packPNGsToICO([][]byte{nil, []byte("invalid"), truncated, p300}); err == nil {
		t.Fatal("expected error when no valid PNGs are provided")
	}
}
