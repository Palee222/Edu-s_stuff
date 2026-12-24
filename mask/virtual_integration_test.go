package mask

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GoneUp/mask-go/virtualmask"
)

// startVirtualMask runs the software mask in-process and connects this package's
// real client code to it, exactly as `go run . -virtual` does.
func startVirtualMask(t *testing.T) *virtualmask.Server {
	t.Helper()
	srv := virtualmask.New(virtualmask.Options{})
	ts := httptest.NewServer(srv.Handler())
	if err := InitAndConnectVirtual(strings.TrimPrefix(ts.URL, "http://"), false); err != nil {
		ts.Close()
		srv.Close()
		t.Fatalf("connect to virtual mask: %v", err)
	}
	t.Cleanup(func() {
		Shutdown()
		srv.Close()
		ts.Close()
	})
	return srv
}

func TestVirtualMaskSimpleCommands(t *testing.T) {
	dev := startVirtualMask(t).Device()
	if !IsConnected() {
		t.Fatal("expected to be connected")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(SetLight(42))
	must(SetMode(3))
	must(SetTextSpeed(9))
	must(SetTextFrontColor(1, 10, 20, 30))
	must(SetTextBackgroundColor(1, 1, 2, 3))
	must(SetTextColorMode(1, 2))
	must(SetImage(7))

	st := dev.State()
	if st.Brightness != 42 || st.Mode != 3 || st.Speed != 9 || !st.ColorOn || st.ColorMode != 2 {
		t.Errorf("unexpected state: %+v", st)
	}
	if st.FC != (virtualmask.Color{On: true, R: 10, G: 20, B: 30}) || st.BC != (virtualmask.Color{On: true, R: 1, G: 2, B: 3}) {
		t.Errorf("colors not applied: fc=%+v bc=%+v", st.FC, st.BC)
	}
	if st.View != "builtin-image" || st.BuiltinID != 7 {
		t.Errorf("SetImage(7) should show built-in image 7: %+v", st)
	}
}

func TestVirtualMaskAudioVisualization(t *testing.T) {
	dev := startVirtualMask(t).Device()
	if !AudioVisualizationAvailable() {
		t.Fatal("virtual mask should expose the audio visualization endpoint")
	}

	var levels [28]byte
	levels[0], levels[27] = 3, 14
	if err := SendAudioVisualization(4, levels); err != nil {
		t.Fatalf("SendAudioVisualization: %v", err)
	}

	state := dev.State()
	if state.AudioMode != 4 || state.AudioBars[0] != 3 || state.AudioBars[27] != 14 {
		t.Errorf("audio visualization frame was not applied: mode=%d bars=%v", state.AudioMode, state.AudioBars)
	}
}

func TestVirtualMaskTextAndPhotoUpload(t *testing.T) {
	dev := startVirtualMask(t).Device()

	if err := SetText("Hi"); err != nil {
		t.Fatal(err)
	}
	wantPixels := GetTextImage("Hi")
	wantBitmap, err := EncodeBitmapForMask(wantPixels)
	if err != nil {
		t.Fatal(err)
	}
	bitmap, colors := dev.Text()
	if !bytes.Equal(bitmap, wantBitmap) {
		t.Error("the bitmap on the virtual mask differs from the rendered text")
	}
	if !bytes.Equal(colors, EncodeColorArrayForMask(len(wantPixels))) {
		t.Error("text color array differs")
	}
	if st := dev.State(); st.View != "text" || st.Mode != 1 {
		t.Errorf("SetText should leave the mask showing text in steady mode: %+v", st)
	}

	if err := SetImageFromFile("../photosforuse/mask-test-smiley.png"); err != nil {
		t.Fatal(err)
	}
	if st := dev.State(); st.TextCols != 16 {
		t.Errorf("a 16x16 photo should be 16 columns wide, got %d", st.TextCols)
	}

	// ClearImage is fire-and-forget (it does not wait for the upload), so poll.
	if err := ClearImage(); err != nil {
		t.Fatalf("ClearImage: %v", err)
	}
	waitFor(t, "ClearImage to leave one blank column", func() bool { return dev.State().TextCols == 1 })
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestVirtualMaskGIFPreloadAndPlay(t *testing.T) {
	dev := startVirtualMask(t).Device()

	f, err := os.Open("../photosforuse/mask-test-heart-blink.gif")
	if err != nil {
		t.Fatal(err)
	}
	anim, err := gif.DecodeAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	frames, err := encodeGIFFrames(anim)
	if err != nil {
		t.Fatal(err)
	}

	slots, err := PreloadGIFFromFile("../photosforuse/mask-test-heart-blink.gif", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != len(frames) || slots[0] != 3 {
		t.Fatalf("unexpected slots %v", slots)
	}
	for i, s := range slots {
		if !bytes.Equal(dev.Slot(int(s)), frames[i].diyData) {
			t.Errorf("slot %d on the mask differs from the encoded GIF frame %d", s, i+1)
		}
	}
	if st := dev.State(); st.View == "diy" {
		t.Error("preload must not start playback")
	}

	if err := PlayDIYSequence(slots); err != nil {
		t.Fatal(err)
	}
	st := dev.State()
	if st.View != "diy" || len(st.Playlist) != len(slots) {
		t.Fatalf("playback not started: %+v", st)
	}
}

// 12 slots need the two-packet PLAY form, the trickiest part of the protocol.
func TestVirtualMaskPlaysMoreThanTenSlots(t *testing.T) {
	dev := startVirtualMask(t).Device()
	img := image.NewRGBA(image.Rect(0, 0, 46, 58))
	var want []byte
	for slot := byte(1); slot <= 12; slot++ {
		for y := 0; y < 58; y++ {
			for x := 0; x < 46; x++ {
				img.Set(x, y, color.RGBA{R: slot * 20, G: byte(x * 5), B: byte(y * 4), A: 255})
			}
		}
		data, err := EncodeDIYImageForMask(img)
		if err != nil {
			t.Fatal(err)
		}
		if err := UploadDIYImage(data, slot); err != nil {
			t.Fatalf("upload slot %d: %v", slot, err)
		}
		want = append(want, slot)
	}
	if err := PlayDIYSequence(want); err != nil {
		t.Fatal(err)
	}
	got := dev.State().Playlist
	if len(got) != 12 || got[0] != 1 || got[9] != 10 || got[10] != 11 || got[11] != 12 {
		t.Fatalf("playlist %v, want 1..12", got)
	}
}

func TestVirtualMaskLinkDownIsReported(t *testing.T) {
	srv := virtualmask.New(virtualmask.Options{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	defer srv.Close()
	addr := strings.TrimPrefix(ts.URL, "http://")
	if err := InitAndConnectVirtual(addr, false); err != nil {
		t.Fatal(err)
	}
	defer Shutdown()

	resp, err := http.Post(ts.URL+"/api/settings", "application/json", strings.NewReader(`{"linkUp":false}`))
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("could not take the link down: %v %v", err, resp)
	}
	resp.Body.Close()

	deadline := time.Now().Add(3 * time.Second)
	for IsConnected() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if IsConnected() {
		t.Fatal("client should notice that the link went down")
	}
	if err := SetLight(10); err == nil {
		t.Error("writing while disconnected must return an error")
	}
	if err := SetText("x"); err == nil {
		t.Error("SetText while disconnected must return an error")
	}
}

func TestVirtualConnectFailsClearlyWhenNothingListens(t *testing.T) {
	err := InitAndConnectVirtual("127.0.0.1:1", false)
	if err == nil || !strings.Contains(err.Error(), "go run ./cmd/virtualmask") {
		t.Fatalf("expected a helpful error, got %v", err)
	}
}
