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

func TestNotifyIconDataTipTruncation(t *testing.T) {
	prefix := strings.Repeat("x", 125)
	for _, tc := range []struct {
		name, input, want string
		wantNUL           int
	}{
		{"exact limit", prefix + "ab", prefix + "ab", 127},
		{"one over limit", prefix + "abc", prefix + "ab", 127},
		{"long tooltip", strings.Repeat("x", 1024), strings.Repeat("x", 127), 127},
		{"keep complete pair", prefix + "\U0001F408!", prefix + "\U0001F408", 127},
		{"drop split pair", prefix + "a\U0001F408", prefix + "a", 126},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Check the buffer before Shell_NotifyIconW sees it. Pre-fill it
			// so a missing terminator cannot be hidden by zero initialization.
			var nid notifyIconData
			for i := range nid.Tip {
				nid.Tip[i] = '!'
			}
			if err := nid.setTip(tc.input); err != nil {
				t.Fatal(err)
			}
			if got := nid.Tip[tc.wantNUL]; got != 0 {
				t.Fatalf("Tip[%d] = %#x, want NUL", tc.wantNUL, got)
			}
			if got := windows.UTF16ToString(nid.Tip[:]); got != tc.want {
				t.Errorf("tooltip = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNotifyIconDataTip(t *testing.T) {
	var nid notifyIconData
	for _, input := range []string{"longer tooltip", "short", ""} {
		if err := nid.setTip(input); err != nil {
			t.Fatal(err)
		}
		if got := windows.UTF16ToString(nid.Tip[:]); got != input {
			t.Errorf("tooltip = %q, want %q", got, input)
		}
	}
	if err := nid.setTip("a\x00b"); err == nil {
		t.Error("expected an error for an embedded NUL")
	}
}
