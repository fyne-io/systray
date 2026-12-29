package systray

import (
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNotifyIconDataLayout(t *testing.T) {
	// sizeof(NOTIFYICONDATAW) and offsetof(NOTIFYICONDATAW, szInfoTitle)
	// in shellapi.h, including hBalloonIcon.
	var nid notifyIconData
	size, title := uintptr(956), uintptr(804)
	if unsafe.Sizeof(nid.Wnd) == 8 {
		size, title = 976, 820
	}
	if got := unsafe.Sizeof(nid); got != size {
		t.Errorf("notifyIconData size = %d, want %d", got, size)
	}
	if got := unsafe.Offsetof(nid.InfoTitle); got != title {
		t.Errorf("InfoTitle offset = %d, want %d", got, title)
	}
}

func TestNotifyIconDataTip(t *testing.T) {
	prefix := strings.Repeat("x", 125)
	var nid notifyIconData
	for _, tc := range []struct{ input, want string }{
		{prefix + "ab", prefix + "ab"},
		{prefix + "abc", prefix + "ab"},
		{prefix + "\U0001F408!", prefix + "\U0001F408"},
		{prefix + "a\U0001F408", prefix + "a"},
		{"short", "short"},
		{"", ""},
	} {
		if err := nid.setTip(tc.input); err != nil {
			t.Fatal(err)
		}
		if got := windows.UTF16ToString(nid.Tip[:]); got != tc.want {
			t.Errorf("tooltip for %q = %q, want %q", tc.input, got, tc.want)
		}
	}
	if err := nid.setTip("a\x00b"); err == nil {
		t.Error("expected an error for an embedded NUL")
	}
}
