//go:build (linux || freebsd || openbsd || netbsd) && !android

package systray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"fyne.io/systray/internal/generated/notifier"
)

func TestPropSpecCoversIntrospection(t *testing.T) {
	served := instance.createPropSpec()["org.kde.StatusNotifierItem"]
	for _, p := range notifier.IntrospectDataStatusNotifierItem.Properties {
		if _, ok := served[p.Name]; !ok {
			t.Errorf("property %q is advertised via introspection but not served", p.Name)
		}
	}
}

// A hidden tray is Passive, which StatusNotifierItem hosts do not show; a
// visible one is Active. The state set before the tray is exported is the
// one it is exported with.
func TestStatusFollowsVisibility(t *testing.T) {
	defer Show()

	status := func() string {
		return instance.createPropSpec()["org.kde.StatusNotifierItem"]["Status"].Value.(string)
	}
	if got := status(); got != "Active" {
		t.Fatalf("a new tray has Status %q, want Active", got)
	}
	Hide()
	if got := status(); got != "Passive" {
		t.Fatalf("after Hide Status is %q, want Passive", got)
	}
	Show()
	if got := status(); got != "Active" {
		t.Fatalf("after Show Status is %q, want Active", got)
	}
}

// TestArgbForImage pins the IconPixmap byte layout: ARGB32, network byte
// order, straight (non-premultiplied) alpha at full 8-bit range. The
// half-transparent white pixel is the case the old conversion corrupted:
// Color.RGBA() returns premultiplied 16-bit channels, so byte() both scaled
// the colour down and kept only its low bits, turning white into an invalid
// grey.
func TestArgbForImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x80})
	img.Set(1, 0, color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff})

	want := []byte{
		0x80, 0xff, 0xff, 0xff, // A R G B: straight alpha keeps the white
		0xff, 0x12, 0x34, 0x56,
	}
	if got := argbForImage(img); !bytes.Equal(got, want) {
		t.Errorf("argbForImage = % X, want % X", got, want)
	}
}

// pngBytes returns the PNG encoding of a size x size image.
func pngBytes(t *testing.T, size int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestIconPixmapPrecedence pins the IconPixmap property source: the
// multi-size list from SetIcons when set, the single image from SetIcon
// otherwise, and an empty array when neither is set — the empty array is what
// lets a host fall back to IconName. A later SetIcon clears the list, so the
// last setter wins.
func TestIconPixmapPrecedence(t *testing.T) {
	defer func() {
		instance.lock.Lock()
		instance.iconData = nil
		instance.iconPixmaps = nil
		instance.lock.Unlock()
	}()

	pixmaps := func() []PX {
		return instance.createPropSpec()["org.kde.StatusNotifierItem"]["IconPixmap"].Value.([]PX)
	}

	if got := pixmaps(); len(got) != 0 {
		t.Fatalf("a fresh tray serves %d pixmaps, want 0 (the empty array allows the IconName fallback)", len(got))
	}

	small, large := pngBytes(t, 1), pngBytes(t, 2)
	SetIcon(small)
	if got := pixmaps(); len(got) != 1 {
		t.Fatalf("after SetIcon, %d pixmaps served, want 1", len(got))
	}

	// Empty and all-invalid lists must leave the current icon unchanged.
	SetIcons()
	SetIcons(nil)
	SetIcons(nil, []byte("not-a-png"))
	if got := pixmaps(); len(got) != 1 || got[0].W != 1 || got[0].H != 1 {
		t.Fatalf("empty/invalid SetIcons must preserve the current icon, got %+v", got)
	}

	SetIcons(small, large)
	got := pixmaps()
	if len(got) != 2 {
		t.Fatalf("after SetIcons, %d pixmaps served, want 2", len(got))
	}
	if got[0].W != 1 || got[0].H != 1 || got[1].W != 2 || got[1].H != 2 {
		t.Errorf("pixmap dims = (%d,%d) and (%d,%d), want (1,1) and (2,2) — entries must be converted, not stored raw",
			got[0].W, got[0].H, got[1].W, got[1].H)
	}

	SetIcon(large)
	if got := pixmaps(); len(got) != 1 || got[0].W != 2 || got[0].H != 2 {
		t.Fatalf("a later SetIcon must clear the pixmap list (last setter wins), got %+v", got)
	}

	list := [][]byte{nil, []byte("not-a-png"), small, large}
	SetIcons(list...)
	list[2] = nil // mutating caller's slice must not affect stored state
	got = pixmaps()
	if len(got) != 2 {
		t.Fatalf("invalid entries must be skipped, got %d pixmaps, want 2", len(got))
	}
	if got[0].W != 1 || got[0].H != 1 || got[1].W != 2 || got[1].H != 2 {
		t.Errorf("pixmap dims = (%d,%d) and (%d,%d), want (1,1) and (2,2)",
			got[0].W, got[0].H, got[1].W, got[1].H)
	}
}
