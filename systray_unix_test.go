//go:build (linux || freebsd || openbsd || netbsd) && !android

package systray

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5/introspect"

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

func hasMethod(methods []introspect.Method, name string) bool {
	for _, m := range methods {
		if m.Name == name {
			return true
		}
	}
	return false
}

// TestSNIIntrospectionActivate pins that Activate is advertised only while a
// SetOnTapped handler is registered, while other SNI methods and the shared
// generated descriptor stay intact.
func TestSNIIntrospectionActivate(t *testing.T) {
	prevLeft, prevRight := getTappedLeft(), getTappedRight()
	t.Cleanup(func() {
		SetOnTapped(prevLeft)
		SetOnSecondaryTapped(prevRight)
	})

	SetOnTapped(nil)
	SetOnSecondaryTapped(nil)
	iface := sniIntrospection()
	if hasMethod(iface.Methods, "Activate") {
		t.Error("Activate must not be advertised without SetOnTapped")
	}
	if !hasMethod(iface.Methods, "SecondaryActivate") {
		t.Error("SecondaryActivate must remain advertised")
	}
	if !hasMethod(notifier.IntrospectDataStatusNotifierItem.Methods, "Activate") {
		t.Error("shared IntrospectDataStatusNotifierItem must not be mutated")
	}

	SetOnTapped(func() {})
	iface = sniIntrospection()
	if !hasMethod(iface.Methods, "Activate") {
		t.Error("Activate must be advertised after SetOnTapped")
	}
}

// TestSNIIntrospectableWaitsForOnReady verifies that dynamic introspection
// waits for onReady (initialMenuBuilt) so SetOnTapped registered inside
// onReady is never lost to a startup race.
func TestSNIIntrospectableWaitsForOnReady(t *testing.T) {
	prevLeft := getTappedLeft()
	t.Cleanup(func() { SetOnTapped(prevLeft) })

	SetOnTapped(nil)
	initialMenuBuilt.Add(1)
	var doneOnce sync.Once
	release := func() { doneOnce.Do(initialMenuBuilt.Done) }
	t.Cleanup(release)

	done := make(chan string, 1)
	go func() {
		xml, dbusErr := (sniIntrospectable{}).Introspect()
		if dbusErr != nil {
			t.Errorf("Introspect returned unexpected error: %v", dbusErr)
		}
		done <- xml
	}()

	select {
	case <-done:
		t.Fatal("Introspect returned before initialMenuBuilt finished")
	case <-time.After(20 * time.Millisecond):
	}

	SetOnTapped(func() {})
	release()

	select {
	case xml := <-done:
		if !strings.Contains(xml, `name="Activate"`) {
			t.Errorf("Introspect XML missing Activate registered in onReady:\n%s", xml)
		}
	case <-time.After(time.Second):
		t.Fatal("Introspect did not return after initialMenuBuilt finished")
	}
}
