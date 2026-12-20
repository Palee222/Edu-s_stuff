package virtualmask

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// testSink records notifications and log lines.
type testSink struct {
	mu    sync.Mutex
	notes [][]byte // decrypted 16-byte notifications
	logs  []LogEntry
}

func (s *testSink) Emit(name string, payload interface{}) {
	if e, ok := payload.(LogEntry); ok && name == "log" {
		s.mu.Lock()
		s.logs = append(s.logs, e)
		s.mu.Unlock()
	}
}
func (s *testSink) Notify(enc []byte) {
	s.mu.Lock()
	s.notes = append(s.notes, Decrypt(enc))
	s.mu.Unlock()
}
func (s *testSink) lastNote(t *testing.T) []byte {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.notes) == 0 {
		t.Fatal("no notification was sent")
	}
	return s.notes[len(s.notes)-1]
}
func (s *testSink) hasLog(kind, contains string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.logs {
		if l.Kind == kind && strings.Contains(l.Msg, contains) {
			return true
		}
	}
	return false
}
func (s *testSink) noteCount() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.notes) }

func hexb(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pkt builds an encrypted command block the way the app does: <len><ASCII+args>, zero padded.
func pkt(length byte, body ...byte) []byte {
	b := make([]byte, 16)
	b[0] = length
	copy(b[1:], body)
	return Encrypt(b)
}

func newTestDevice() (*Device, *testSink) {
	s := &testSink{}
	return NewDevice(s), s
}

// Ciphertexts below were captured from a real mask / the official app (format.txt).
func TestRealCapturedCommands(t *testing.T) {
	d, _ := newTestDevice()
	cases := []struct {
		name, ct string
		check    func(State) bool
	}{
		{"scroll left", "ccd4c4b5f2f41f617d56ee942ee4189a", func(s State) bool { return s.Mode == 3 }},
		{"scroll right", "c349d8f0c3f0cb7235085767aaccf578", func(s State) bool { return s.Mode == 4 }},
		{"blink", "9a71b04fbd0aa02d594d6369ea996578", func(s State) bool { return s.Mode == 2 }},
		{"steady", "063bd99a997d030604917ce5285f7aba", func(s State) bool { return s.Mode == 1 }},
		{"speed 0x32", "7b77ad0896fe9c3b9a849feab57687ad", func(s State) bool { return s.Speed == 0x32 }},
	}
	for _, c := range cases {
		d.WriteCommand(hexb(t, c.ct))
		if !c.check(d.State()) {
			t.Errorf("%s: unexpected state %+v", c.name, d.State())
		}
	}
}

func uploadPackets(data []byte) [][]byte {
	var out [][]byte
	for i, n := 0, 0; i < len(data); n++ {
		end := i + 98
		if end > len(data) {
			end = len(data)
		}
		p := append([]byte{byte(end - i + 1), byte(n)}, data[i:end]...)
		out = append(out, p)
		i = end
	}
	return out
}

// Replays the real "text test" capture: DATS 00a0 0040, two data packets, DATCP.
func TestRealCapturedTextUpload(t *testing.T) {
	d, s := newTestDevice()
	bitmap := hexb(t, "020002003ff83ffc020402040000000000f001f8034c0244034401cc00c80000018803cc024402640224033c01180000020002003ff83ffc0204020400000000")
	colors := bytes.Repeat([]byte{0xff, 0xff, 0xfc}, 32)
	if len(bitmap) != 64 || len(colors) != 96 {
		t.Fatal("test data sizes wrong")
	}

	d.WriteCommand(hexb(t, "b149d13ff4d5d98f38460383d265379c")) // captured DATS
	n := s.lastNote(t)
	if string(n[1:7]) != "DATSOK" || n[7] != 0x00 || n[8] != 0x40 || n[9] != 0 || n[15] != 1 {
		t.Fatalf("bad DATSOK: %x", n)
	}
	for i, p := range uploadPackets(append(append([]byte{}, bitmap...), colors...)) {
		d.WriteUpload(p)
		r := s.lastNote(t)
		if r[0] != 4 || string(r[1:5]) != "REOK" || r[15] != byte(i)+2 {
			t.Fatalf("bad REOK for packet %d: %x", i, r)
		}
	}
	d.WriteCommand(hexb(t, "e799ad01aa48ae0aee0b7203e8ede520")) // captured DATCP
	n = s.lastNote(t)
	if n[0] != 7 || string(n[1:8]) != "DATCPOK" {
		t.Fatalf("bad DATCPOK: %x", n)
	}
	st := d.State()
	if st.View != "text" || st.TextCols != 32 {
		t.Fatalf("expected 32 columns on display, got %+v", st)
	}
	gotBitmap, gotColors := d.Text()
	if !bytes.Equal(gotBitmap, bitmap) || !bytes.Equal(gotColors, colors) {
		t.Fatal("stored bitmap/colors differ from what was uploaded")
	}
}

func diyImage(seed byte) []byte {
	img := make([]byte, DIYBytes)
	for i := range img {
		img[i] = byte(i) + seed
	}
	return img
}

func uploadDIY(t *testing.T, d *Device, s *testSink, slot byte, img []byte) {
	t.Helper()
	d.WriteCommand(pkt(9, 'D', 'A', 'T', 'S', byte(len(img)>>8), byte(len(img)), 0, slot, 1))
	if n := s.lastNote(t); string(n[1:7]) != "DATSOK" {
		t.Fatalf("no DATSOK for slot %d: %x", slot, n)
	}
	for _, p := range uploadPackets(img) {
		d.WriteUpload(p)
	}
	d.WriteCommand(pkt(9, 'D', 'A', 'T', 'C', 'P', 0x65, 0x4a, 0x00, 0x00))
	if n := s.lastNote(t); string(n[1:8]) != "DATCPOK" || n[8] != 0x65 || n[9] != 0x4a {
		t.Fatalf("bad DATCPOK: %x", n)
	}
}

func TestDIYSlotUploadAndPlay(t *testing.T) {
	d, s := newTestDevice()
	for slot := byte(1); slot <= 12; slot++ {
		uploadDIY(t, d, s, slot, diyImage(slot))
	}
	if !bytes.Equal(d.Slot(3), diyImage(3)) {
		t.Fatal("slot 3 content differs")
	}

	// single image: "PLAY 1 <slot>"
	d.WriteCommand(pkt(6, 'P', 'L', 'A', 'Y', 1, 5))
	if n := s.lastNote(t); string(n[1:7]) != "PLAYOK" {
		t.Fatalf("no PLAYOK: %x", n)
	}
	if st := d.State(); st.View != "diy" || len(st.Playlist) != 1 || st.Playlist[0] != 5 {
		t.Fatalf("bad playlist: %+v", st)
	}

	// 12 slots: first packet has 10, PLAYOK, then a continuation packet with 2
	first := make([]byte, 16)
	first[0] = 19
	copy(first[1:], "PLAY")
	first[5] = 12
	for i := 0; i < 10; i++ {
		first[6+i] = byte(i + 1)
	}
	d.WriteCommand(Encrypt(first))
	if n := s.lastNote(t); string(n[1:7]) != "PLAYOK" {
		t.Fatalf("no PLAYOK for long PLAY: %x", n)
	}
	before := s.noteCount()
	d.WriteCommand(pkt(2, 11, 12))
	if s.noteCount() != before {
		t.Error("the continuation packet should not be acknowledged")
	}
	if got := d.State().Playlist; len(got) != 12 || got[10] != 11 || got[11] != 12 {
		t.Fatalf("long playlist wrong: %v", got)
	}

	// empty slot is skipped with a warning
	d.WriteCommand(pkt(6, 'P', 'L', 'A', 'Y', 2, 7, 19))
	if got := d.State().Playlist; len(got) != 1 || got[0] != 7 {
		t.Fatalf("expected only slot 7 to play, got %v", got)
	}
	if !s.hasLog("warn", "slot 19 is empty") {
		t.Error("expected a warning about empty slot 19")
	}

	// DELE clears a slot
	d.WriteCommand(pkt(0x0f, 'D', 'E', 'L', 'E', 1, 7))
	if d.Slot(7) != nil {
		t.Error("slot 7 should be deleted")
	}
}

func TestErrorPathsSurfaceProblems(t *testing.T) {
	d, s := newTestDevice()

	// invalid DIY slot: no DATSOK, an error is logged
	before := s.noteCount()
	d.WriteCommand(pkt(9, 'D', 'A', 'T', 'S', 0x1f, 0x44, 0, 21, 1))
	if s.noteCount() != before || !s.hasLog("err", "does not exist") {
		t.Error("slot 21 must be rejected without DATSOK")
	}

	// short DIY upload is not stored
	d.WriteCommand(pkt(9, 'D', 'A', 'T', 'S', 0, 100, 0, 2, 1))
	for _, p := range uploadPackets(make([]byte, 100)) {
		d.WriteUpload(p)
	}
	d.WriteCommand(pkt(5, 'D', 'A', 'T', 'C', 'P'))
	if d.Slot(2) != nil || !s.hasLog("err", "NOT stored") {
		t.Error("an image of the wrong size must not be stored")
	}

	// packet without DATS
	d.WriteUpload([]byte{3, 0, 1, 2})
	if !s.hasLog("warn", "no upload in progress") {
		t.Error("expected warning for stray upload packet")
	}

	// out-of-order counter
	d.WriteCommand(pkt(9, 'D', 'A', 'T', 'S', 0, 4, 0, 4, 0))
	d.WriteUpload([]byte{3, 5, 1, 2})
	if !s.hasLog("warn", "counter 5, expected 0") {
		t.Error("expected counter warning")
	}

	// garbage (e.g. encrypted with another key / plain text) and bad lengths
	d.WriteCommand([]byte("this is not valid"))
	d.WriteCommand(bytes.Repeat([]byte{0x41}, 16))
	if !s.hasLog("warn", "16-byte AES blocks") {
		t.Error("expected block-length warning")
	}
}

func TestTextColorCommandsAndBackgroundAlias(t *testing.T) {
	d, _ := newTestDevice()
	d.WriteCommand(pkt(6, 'F', 'C', 1, 0xff, 0x80, 0x01))
	d.WriteCommand(pkt(6, 'B', 'G', 1, 1, 2, 3)) // what the Go client sends
	st := d.State()
	if st.FC != (Color{true, 0xff, 0x80, 1}) || st.BC != (Color{true, 1, 2, 3}) {
		t.Fatalf("colors wrong: %+v", st)
	}
	d.WriteCommand(pkt(6, 'B', 'C', 1, 9, 8, 7)) // what ble-protocol.md calls it
	if d.State().BC != (Color{true, 9, 8, 7}) {
		t.Fatal("BC alias not handled")
	}
	d.WriteCommand(pkt(3, 'M', 1, 6))
	if st := d.State(); !st.ColorOn || st.ColorMode != 6 {
		t.Fatalf("M command wrong: %+v", st)
	}
	d.WriteCommand(pkt(6, 'L', 'I', 'G', 'H', 'T', 77))
	if d.State().Brightness != 77 {
		t.Fatal("LIGHT")
	}
}

func TestHostAndOriginGuard(t *testing.T) {
	srv := New(Options{})
	defer srv.Close()
	h := srv.Handler()

	do := func(method, host, origin string) int {
		req := httptest.NewRequest(method, "/api/reset", nil)
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := do(http.MethodPost, "127.0.0.1:8765", ""); c != http.StatusNoContent {
		t.Errorf("same-machine client should be allowed, got %d", c)
	}
	if c := do(http.MethodPost, "localhost:8765", "http://localhost:8765"); c != http.StatusNoContent {
		t.Errorf("own page should be allowed, got %d", c)
	}
	if c := do(http.MethodPost, "evil.example:8765", ""); c != http.StatusForbidden {
		t.Errorf("DNS-rebinding style Host must be refused, got %d", c)
	}
	if c := do(http.MethodPost, "127.0.0.1:8765", "https://evil.example"); c != http.StatusForbidden {
		t.Errorf("cross-origin POST must be refused, got %d", c)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8765"
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("index should be served with a strict CSP, got %d %q", rec.Code, rec.Header().Get("Content-Security-Policy"))
	}
}
