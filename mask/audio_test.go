package mask

import (
	"bytes"
	"testing"
)

type audioTestWriter struct {
	data []byte
}

func (w *audioTestWriter) WriteWithoutResponse(data []byte) (int, error) {
	w.data = append(w.data[:0], data...)
	return len(data), nil
}

func TestBuildAudioVisualizationPacket(t *testing.T) {
	var levels [28]byte
	for i := range levels {
		levels[i] = byte(i % 16)
	}

	got, err := buildAudioVisualizationPacket(3, levels)
	if err != nil {
		t.Fatalf("buildAudioVisualizationPacket() error = %v", err)
	}
	want := []byte{15, 3, 0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89, 0xab}
	if !bytes.Equal(got, want) {
		t.Fatalf("packet = %x, want %x", got, want)
	}
}

func TestSendAudioVisualizationEncryptsFrame(t *testing.T) {
	writer := &audioTestWriter{}
	previous := audioBtChar
	audioBtChar = writer
	defer func() { audioBtChar = previous }()

	var levels [28]byte
	levels[0], levels[27] = 4, 12
	if err := SendAudioVisualization(1, levels); err != nil {
		t.Fatalf("SendAudioVisualization() error = %v", err)
	}
	packet, err := buildAudioVisualizationPacket(1, levels)
	if err != nil {
		t.Fatalf("buildAudioVisualizationPacket() error = %v", err)
	}
	if want := EncryptAes128(packet); !bytes.Equal(writer.data, want) {
		t.Fatalf("written audio frame = %x, want encrypted %x", writer.data, want)
	}
}

func TestBuildAudioVisualizationPacketRejectsInvalidInput(t *testing.T) {
	if _, err := buildAudioVisualizationPacket(5, [28]byte{}); err == nil {
		t.Fatal("invalid mode accepted")
	}
	levels := [28]byte{}
	levels[27] = 16
	if _, err := buildAudioVisualizationPacket(0, levels); err == nil {
		t.Fatal("out-of-range audio level accepted")
	}
}
