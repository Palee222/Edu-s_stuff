// Package virtualmask is a software model of a "Shining Mask" LED mask.
//
// It implements the mask side of the BLE protocol described in ble-protocol.md
// (AES-128-ECB command packets, the DATS/REOK/DATCP upload handshake, PLAY
// sequences, ...) independently of the client code in package mask, so it can
// be used to test that client without any hardware.
package virtualmask

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	DIYSlots  = 20
	DIYWidth  = 46
	DIYHeight = 58
	DIYBytes  = DIYWidth * DIYHeight * 3
	TextRows  = 16

	maxBuiltinImage = 0x69 // above this the real mask shows out-of-bounds data
	maxBuiltinAnim  = 0x45
	aesKeyHex       = "32672f7974ad43451d9c6c894a0e8764"
)

var aesBlock cipher.Block

func init() {
	key, err := hex.DecodeString(aesKeyHex)
	if err != nil {
		panic(err)
	}
	aesBlock, err = aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
}

// Encrypt encrypts data (length must be a multiple of 16) with AES-128-ECB.
func Encrypt(data []byte) []byte {
	out := make([]byte, len(data))
	for i := 0; i+16 <= len(data); i += 16 {
		aesBlock.Encrypt(out[i:i+16], data[i:i+16])
	}
	return out
}

// Decrypt decrypts data (length must be a multiple of 16) with AES-128-ECB.
func Decrypt(data []byte) []byte {
	out := make([]byte, len(data))
	for i := 0; i+16 <= len(data); i += 16 {
		aesBlock.Decrypt(out[i:i+16], data[i:i+16])
	}
	return out
}

// Sink receives everything the device wants to tell the outside world.
// Implementations are called with the device lock held and must not call
// back into the Device.
type Sink interface {
	// Emit publishes a UI event ("state", "text", "slot", "slotclear", "log", "progress").
	Emit(name string, payload interface{})
	// Notify sends an encrypted 16-byte notification to the BLE client.
	Notify(enc []byte)
}

// Event is a named UI event, used by Dump.
type Event struct {
	Name    string
	Payload interface{}
}

type Color struct {
	On bool `json:"on"`
	R  byte `json:"r"`
	G  byte `json:"g"`
	B  byte `json:"b"`
}

// State is the small, frequently sent part of the mask state.
type State struct {
	View       string `json:"view"` // blank | text | diy | builtin-image | builtin-anim
	BuiltinID  int    `json:"builtinId"`
	Brightness int    `json:"brightness"`
	AudioMode  int    `json:"audioMode"`
	AudioBars  []int  `json:"audioBars"`
	Mode       int    `json:"mode"`
	Speed      int    `json:"speed"`
	ColorOn    bool   `json:"colorOn"`
	ColorMode  int    `json:"colorMode"`
	FC         Color  `json:"fc"`
	BC         Color  `json:"bc"`
	Playlist   []int  `json:"playlist"`
	SlotsUsed  []bool `json:"slotsUsed"` // index 0 = DIY slot 1
	TextCols   int    `json:"textCols"`
}

type TextPayload struct {
	Cols   int    `json:"cols"`
	Bitmap []byte `json:"bitmap"` // 2 bytes per column, exactly as sent over BLE
	Colors []byte `json:"colors"` // 3 bytes per column
}

type SlotPayload struct {
	Slot int    `json:"slot"`
	RGB  []byte `json:"rgb,omitempty"` // 46x58 RGB, column-major, as sent over BLE
}

type ProgressPayload struct {
	Active bool   `json:"active"`
	Kind   string `json:"kind"` // "text/bitmap" or "DIY slot N"
	Got    int    `json:"got"`
	Total  int    `json:"total"`
}

type LogEntry struct {
	Time string `json:"time"`
	Kind string `json:"kind"` // cmd | note | pkt | ok | warn | err
	Msg  string `json:"msg"`
	Hex  string `json:"hex,omitempty"`
}

type upload struct {
	image     bool
	slot      int
	id        [2]byte
	toggle    byte
	total     int
	bitmapLen int
	buf       []byte
	next      byte
	packets   int
}

type playCont struct {
	want  int
	slots []byte
}

// Device is the virtual mask.
type Device struct {
	mu   sync.Mutex
	sink Sink

	view        string
	builtinID   byte
	brightness  byte
	mode        byte
	speed       byte
	colorOn     bool
	colorMode   byte
	fc, bc      Color
	playlist    []byte
	audioMode   byte
	audioBars   [28]byte
	audioFrames uint32
	slots       [DIYSlots + 1][]byte
	textBitmap  []byte
	textColors  []byte

	up   *upload
	cont *playCont
}

func NewDevice(sink Sink) *Device {
	d := &Device{sink: sink}
	d.resetLocked(true)
	return d
}

func (d *Device) resetLocked(clearSlots bool) {
	d.view = "blank"
	d.builtinID = 0
	d.brightness = 100
	d.mode = 1
	d.speed = 0
	d.colorOn = false
	d.colorMode = 0
	d.fc, d.bc = Color{}, Color{}
	d.playlist = nil
	d.audioMode, d.audioBars, d.audioFrames = 0, [28]byte{}, 0
	d.up, d.cont = nil, nil
	if clearSlots {
		d.slots = [DIYSlots + 1][]byte{}
		d.textBitmap, d.textColors = nil, nil
	}
}

// Reset erases everything and returns the mask to its power-on look.
func (d *Device) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resetLocked(true)
	for n := 1; n <= DIYSlots; n++ {
		d.sink.Emit("slotclear", SlotPayload{Slot: n})
	}
	d.sink.Emit("text", d.textLocked())
	d.sink.Emit("progress", ProgressPayload{})
	d.emitState()
	d.log("note", "", "virtual mask reset (all slots and text erased)")
}

// ---------------------------------------------------------------- snapshots

func (d *Device) stateLocked() State {
	pl := make([]int, len(d.playlist))
	for i, s := range d.playlist {
		pl[i] = int(s)
	}
	used := make([]bool, DIYSlots)
	for i := 1; i <= DIYSlots; i++ {
		used[i-1] = d.slots[i] != nil
	}
	return State{
		View: d.view, BuiltinID: int(d.builtinID), Brightness: int(d.brightness),
		AudioMode: int(d.audioMode), AudioBars: byteBars(d.audioBars),
		Mode: int(d.mode), Speed: int(d.speed), ColorOn: d.colorOn, ColorMode: int(d.colorMode),
		FC: d.fc, BC: d.bc, Playlist: pl, SlotsUsed: used, TextCols: len(d.textBitmap) / 2,
	}
}

func byteBars(values [28]byte) []int {
	bars := make([]int, len(values))
	for i, value := range values {
		bars[i] = int(value)
	}
	return bars
}

func (d *Device) textLocked() TextPayload {
	return TextPayload{
		Cols:   len(d.textBitmap) / 2,
		Bitmap: append([]byte(nil), d.textBitmap...),
		Colors: append([]byte(nil), d.textColors...),
	}
}

func (d *Device) emitState() { d.sink.Emit("state", d.stateLocked()) }

// State returns the current state.
func (d *Device) State() State {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stateLocked()
}

// Text returns the uploaded text/photo bitmap (2 bytes per column) and colors (3 bytes per column).
func (d *Device) Text() (bitmap, colors []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]byte(nil), d.textBitmap...), append([]byte(nil), d.textColors...)
}

// Slot returns a copy of a DIY slot's RGB data, or nil when it is empty.
func (d *Device) Slot(n int) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if n < 1 || n > DIYSlots || d.slots[n] == nil {
		return nil
	}
	return append([]byte(nil), d.slots[n]...)
}

// DumpWith returns events that bring a new UI subscriber up to date. register
// is called while the device lock is held, so no event can be missed between
// the snapshot and the registration.
func (d *Device) DumpWith(register func()) []Event {
	d.mu.Lock()
	defer d.mu.Unlock()
	evs := []Event{{"state", d.stateLocked()}}
	if len(d.textBitmap) > 0 {
		evs = append(evs, Event{"text", d.textLocked()})
	}
	for n := 1; n <= DIYSlots; n++ {
		if d.slots[n] != nil {
			evs = append(evs, Event{"slot", SlotPayload{Slot: n, RGB: append([]byte(nil), d.slots[n]...)}})
		}
	}
	if register != nil {
		register()
	}
	return evs
}

// ---------------------------------------------------------------- logging

func (d *Device) log(kind, hexs, format string, args ...interface{}) {
	d.sink.Emit("log", LogEntry{
		Time: time.Now().Format("15:04:05.000"),
		Kind: kind,
		Msg:  fmt.Sprintf(format, args...),
		Hex:  hexs,
	})
}

// ---------------------------------------------------------------- responses

// respond sends a 16-byte encrypted notification. lenByte is the declared
// command length (the real mask's own values are not always the string length),
// body is the ASCII name plus arguments, last is the final byte ("always +1").
func (d *Device) respond(lenByte byte, body []byte, last byte) {
	buf := d.send(lenByte, body, last)
	// log just the command name (the leading capital letters), not its argument bytes
	n := 0
	for n < len(body) && body[n] >= 'A' && body[n] <= 'Z' {
		n++
	}
	d.log("note", hex.EncodeToString(buf), "← %s", body[:n])
}

// send is respond without the log line (used for the per-packet REOK acks, which
// would otherwise drown the log; upload progress is logged on its own line).
func (d *Device) send(lenByte byte, body []byte, last byte) []byte {
	buf := make([]byte, 16)
	buf[0] = lenByte
	copy(buf[1:15], body)
	buf[15] = last
	d.sink.Notify(Encrypt(buf))
	return buf
}

func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "\\x%02x", r)
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- command characteristic (…9600)

// WriteCommand handles a write to the (encrypted) command characteristic.
func (d *Device) WriteCommand(data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(data) == 0 || len(data)%16 != 0 {
		d.log("warn", hex.EncodeToString(data),
			"command write of %d bytes ignored: commands must be 16-byte AES blocks", len(data))
		return
	}
	plain := Decrypt(data)
	for off := 0; off < len(plain); off += 16 {
		d.handleBlock(plain[off : off+16])
	}
}

// WriteAudio handles one encrypted audio-visualizer frame from the BLE client.
func (d *Device) WriteAudio(data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(data) != 16 {
		d.log("warn", hex.EncodeToString(data), "audio frame must be one 16-byte AES block")
		return
	}
	frame := Decrypt(data)
	if frame[0] != 15 || frame[1] > 4 {
		d.log("warn", hex.EncodeToString(data), "invalid audio frame header (length %d, mode %d)", frame[0], frame[1])
		return
	}
	d.audioMode = frame[1]
	for i := range d.audioBars {
		value := frame[2+i/2]
		if i%2 == 0 {
			d.audioBars[i] = value >> 4
		} else {
			d.audioBars[i] = value & 0x0f
		}
	}
	d.audioFrames++
	if d.audioFrames == 1 || d.audioFrames%10 == 0 {
		d.emitState()
	}
}

func (d *Device) handleBlock(b []byte) {
	hexs := hex.EncodeToString(b)

	if d.cont != nil { // second packet of a PLAY with more than 10 slots
		d.handlePlayContinuation(b, hexs)
		return
	}

	n := int(b[0])
	if n == 0 || n > 19 {
		d.log("err", hexs, "undecodable command block (length byte %d): wrong AES key, or not a command", n)
		return
	}
	rest := b[1:]
	has := func(s string) bool { return bytes.HasPrefix(rest, []byte(s)) }

	switch {
	case has("LIGHT"):
		d.brightness = b[6]
		extra := ""
		if b[6] > 128 {
			extra = "  (above 128 the real mask flickers)"
			d.log("warn", hexs, "LIGHT %d%s", b[6], extra)
		} else {
			d.log("cmd", hexs, "→ LIGHT %d", b[6])
		}
		d.emitState()

	case has("IMAG"):
		d.builtinID, d.view = b[5], "builtin-image"
		if b[5] > maxBuiltinImage {
			d.log("warn", hexs, "IMAG 0x%02x is above 0x%02x: the real mask shows out-of-bounds data", b[5], maxBuiltinImage)
		} else {
			d.log("cmd", hexs, "→ IMAG %d (built-in image; shown here as a placeholder pattern)", b[5])
		}
		d.emitState()

	case has("ANIM"):
		d.builtinID, d.view = b[5], "builtin-anim"
		if b[5] > maxBuiltinAnim {
			d.log("warn", hexs, "ANIM 0x%02x is above 0x%02x: the real mask shows random pixels", b[5], maxBuiltinAnim)
		} else {
			d.log("cmd", hexs, "→ ANIM %d (built-in animation; shown here as a placeholder pattern)", b[5])
		}
		d.emitState()

	case has("MODE"):
		d.mode = b[5]
		names := map[byte]string{1: "steady", 2: "blink", 3: "scroll right→left", 4: "scroll left→right", 5: "steady"}
		if name, ok := names[b[5]]; ok {
			d.log("cmd", hexs, "→ MODE %d (%s)", b[5], name)
		} else {
			d.log("warn", hexs, "MODE %d is not a defined text mode (1–5); the real mask falls back to off", b[5])
		}
		d.emitState()

	case has("SPEED"):
		d.speed = b[6]
		d.log("cmd", hexs, "→ SPEED %d", b[6])
		d.emitState()

	case has("PLAY"):
		d.handlePlay(b, hexs)

	case has("DELE"):
		count := int(b[5])
		if count > 10 {
			count = 10
		}
		var gone []int
		for _, id := range b[6 : 6+count] {
			if id >= 1 && id <= DIYSlots {
				if d.slots[id] != nil {
					d.sink.Emit("slotclear", SlotPayload{Slot: int(id)})
				}
				d.slots[id] = nil
				gone = append(gone, int(id))
			}
		}
		d.log("cmd", hexs, "→ DELE %v", gone)
		d.playlist = filterPlaylist(d.playlist, &d.slots)
		d.respond(6, append([]byte("DELEOK"), b[6:6+count]...), 0x01)
		d.respond(6, []byte("DELEOK"), 0x01) // the real mask sends two
		d.emitState()

	case has("CHEC"):
		count := 0
		for i := 1; i <= DIYSlots; i++ {
			if d.slots[i] != nil {
				count++
			}
		}
		d.log("cmd", hexs, "→ CHEC")
		d.respond(4, append([]byte("CHEC"), byte(count)), 0x01)

	case has("DATS"):
		d.handleDATS(b, hexs)

	case has("DATCP"):
		d.finishUpload(b, hexs)

	case has("FC"):
		d.fc = Color{On: b[3] != 0, R: b[4], G: b[5], B: b[6]}
		d.log("cmd", hexs, "→ FC (text color) enabled=%v #%02x%02x%02x", d.fc.On, d.fc.R, d.fc.G, d.fc.B)
		d.emitState()

	case has("BG"), has("BC"):
		// ble-protocol.md calls this command BC; the Go client sends BG. Accept both.
		d.bc = Color{On: b[3] != 0, R: b[4], G: b[5], B: b[6]}
		d.log("cmd", hexs, "→ %s (background color) enabled=%v #%02x%02x%02x", rest[:2], d.bc.On, d.bc.R, d.bc.G, d.bc.B)
		d.emitState()

	case rest[0] == 'M':
		d.colorOn = b[2] != 0
		if b[3] <= 7 {
			d.colorMode = b[3]
			d.log("cmd", hexs, "→ M enabled=%v color/effect mode %d", d.colorOn, b[3])
		} else {
			d.log("warn", hexs, "M mode %d is above 7: the real mask keeps the previous effect", b[3])
		}
		d.emitState()

	default:
		name := rest
		if len(name) > 8 {
			name = name[:8]
		}
		d.log("err", hexs, "unknown command %q", printable(string(name)))
	}
}

func filterPlaylist(pl []byte, slots *[DIYSlots + 1][]byte) []byte {
	var out []byte
	for _, s := range pl {
		if slots[s] != nil {
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------- PLAY

func (d *Device) handlePlay(b []byte, hexs string) {
	count := int(b[5])
	if count == 0 {
		d.log("warn", hexs, "PLAY with a count of 0 ignored")
		return
	}
	first := count
	if first > 10 {
		first = 10
	}
	slots := append([]byte(nil), b[6:6+first]...)
	// The real mask acknowledges the first packet; the Go client waits for this
	// before it sends the continuation packet.
	d.respond(6, []byte("PLAYOK"), 0x01)
	if count > 10 {
		d.cont = &playCont{want: count - 10, slots: slots}
		d.log("cmd", hexs, "→ PLAY %d slots (first 10 received, waiting for continuation packet)", count)
		return
	}
	d.log("cmd", hexs, "→ PLAY %d slot(s)", count)
	d.applyPlaylist(slots)
}

func (d *Device) handlePlayContinuation(b []byte, hexs string) {
	c := d.cont
	d.cont = nil
	if int(b[0]) != c.want {
		d.log("warn", hexs, "PLAY continuation declares %d slots, expected %d", b[0], c.want)
	}
	want := c.want
	if want > 15 {
		want = 15
	}
	slots := append(c.slots, b[1:1+want]...)
	d.log("cmd", hexs, "→ PLAY continuation (+%d slots, %d total)", want, len(slots))
	d.applyPlaylist(slots)
}

func (d *Device) applyPlaylist(slots []byte) {
	var valid []byte
	for _, s := range slots {
		switch {
		case s < 1 || s > DIYSlots:
			d.log("warn", "", "PLAY: slot %d does not exist (valid: 1–%d); skipped", s, DIYSlots)
		case d.slots[s] == nil:
			d.log("warn", "", "PLAY: DIY slot %d is empty on the mask; skipped", s)
		default:
			valid = append(valid, s)
		}
	}
	d.playlist = valid
	d.view = "diy"
	d.emitState()
}

// ---------------------------------------------------------------- uploads

func (d *Device) handleDATS(b []byte, hexs string) {
	if d.up != nil {
		d.log("warn", hexs, "new DATS while an upload was still in progress; previous upload discarded")
		d.up = nil
	}
	total := int(binary.BigEndian.Uint16(b[5:7]))
	u := &upload{total: total, toggle: b[9]}
	copy(u.id[:], b[7:9])

	switch b[9] {
	case 0: // bitmap (text / photo)
		u.bitmapLen = int(binary.BigEndian.Uint16(b[7:9]))
		if u.bitmapLen%2 != 0 || u.bitmapLen > total || total == 0 {
			d.log("err", hexs, "DATS rejected: bitmap length %d is invalid for total %d (no DATSOK sent)", u.bitmapLen, total)
			return
		}
		cols := u.bitmapLen / 2
		d.log("cmd", hexs, "→ DATS bitmap: %d columns, %d bytes total (%d bytes of color data)", cols, total, total-u.bitmapLen)
		if cols > 512 {
			d.log("warn", "", "bitmap is %d columns wide; ble-protocol.md reports that the real mask can lock up above ~512–1024", cols)
		}
		if total-u.bitmapLen != 3*cols {
			d.log("warn", "", "color array is %d bytes for %d columns (expected %d); columns without color data show white", total-u.bitmapLen, cols, 3*cols)
		}
	case 1: // DIY image
		u.image = true
		u.slot = int(b[8])
		if b[7] != 0 || u.slot < 1 || u.slot > DIYSlots {
			d.log("err", hexs, "DATS rejected: DIY slot %d..%d does not exist (valid: 1–%d, no DATSOK sent)", b[7], b[8], DIYSlots)
			return
		}
		d.log("cmd", hexs, "→ DATS image for DIY slot %d, %d bytes", u.slot, total)
		if total != DIYBytes {
			d.log("warn", "", "DIY images are %dx%d RGB = %d bytes; this upload announces %d", DIYWidth, DIYHeight, DIYBytes, total)
		}
	default:
		d.log("err", hexs, "DATS rejected: toggle byte %d is neither 0 (bitmap) nor 1 (image); no DATSOK sent", b[9])
		return
	}
	d.up = u
	d.progress()
	d.respond(6, append([]byte("DATSOK"), b[7], b[8], b[9]), 0x01)
}

func (d *Device) progress() {
	if d.up == nil {
		d.sink.Emit("progress", ProgressPayload{})
		return
	}
	kind := "text/bitmap"
	if d.up.image {
		kind = fmt.Sprintf("DIY slot %d", d.up.slot)
	}
	d.sink.Emit("progress", ProgressPayload{Active: true, Kind: kind, Got: len(d.up.buf), Total: d.up.total})
}

// WriteUpload handles a write to the (unencrypted) image-upload characteristic (…960A).
func (d *Device) WriteUpload(p []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	hexs := hex.EncodeToString(p)
	if d.up == nil {
		d.log("warn", hexs, "upload packet received with no upload in progress (missing DATS/DATSOK?); ignored")
		return
	}
	if len(p) < 2 || int(p[0]) < 1 || int(p[0]) > len(p)-1 {
		d.log("err", hexs, "malformed upload packet (%d bytes, length byte %d); ignored", len(p), firstByte(p))
		return
	}
	u := d.up
	counter, data := p[1], p[2:1+int(p[0])]
	if counter != u.next {
		d.log("warn", hexs, "upload packet counter %d, expected %d", counter, u.next)
	}
	if len(data) > 98 {
		d.log("warn", hexs, "upload packet carries %d data bytes; the mask accepts at most 98", len(data))
	}
	u.buf = append(u.buf, data...)
	u.next = counter + 1
	u.packets++
	d.log("pkt", hexs, "upload packet %d (%d B) – %d/%d bytes", u.packets, len(data), len(u.buf), u.total)
	d.progress()
	d.send(4, append([]byte("REOKOK"), u.id[0], u.id[1], u.toggle), counter+2)
}

func firstByte(p []byte) int {
	if len(p) == 0 {
		return -1
	}
	return int(p[0])
}

func (d *Device) finishUpload(b []byte, hexs string) {
	u := d.up
	if u == nil {
		d.log("warn", hexs, "DATCP with no upload in progress; ignored")
		return
	}
	d.up = nil
	d.sink.Emit("progress", ProgressPayload{})
	got := len(u.buf)

	switch {
	case u.image && got != DIYBytes:
		d.log("err", hexs, "DATCP: DIY slot %d received %d bytes, expected %d; slot NOT stored", u.slot, got, DIYBytes)
	case u.image:
		d.slots[u.slot] = u.buf
		d.sink.Emit("slot", SlotPayload{Slot: u.slot, RGB: append([]byte(nil), u.buf...)})
		d.log("ok", hexs, "→ DATCP: DIY slot %d stored (%d bytes)", u.slot, got)
		d.emitState()
	case got != u.total:
		d.log("err", hexs, "DATCP: bitmap upload incomplete (%d of %d bytes); NOT displayed", got, u.total)
	default:
		d.textBitmap = append([]byte(nil), u.buf[:u.bitmapLen]...)
		d.textColors = append([]byte(nil), u.buf[u.bitmapLen:]...)
		d.view = "text"
		d.sink.Emit("text", d.textLocked())
		d.log("ok", hexs, "→ DATCP: bitmap stored, %d columns now on display", u.bitmapLen/2)
		d.emitState()
	}
	// ts: the two most significant timestamp bytes are echoed back
	d.respond(7, append([]byte("DATCPOK"), b[6], b[7]), 0x01)
}
