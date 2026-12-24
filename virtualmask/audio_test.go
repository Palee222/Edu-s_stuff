package virtualmask

import "testing"

func TestWriteAudioUpdatesVisualizationState(t *testing.T) {
	server := New(Options{})
	defer server.Close()
	device := server.Device()

	frame := make([]byte, 16)
	frame[0], frame[1] = 15, 2
	frame[2], frame[15] = 0x1f, 0x8e
	device.WriteAudio(Encrypt(frame))

	state := device.State()
	if state.AudioMode != 2 {
		t.Fatalf("audio mode = %d, want 2", state.AudioMode)
	}
	if len(state.AudioBars) != 28 || state.AudioBars[0] != 1 || state.AudioBars[1] != 15 || state.AudioBars[27] != 14 {
		t.Fatalf("audio bars = %v, want 28 levels with first 1, second 15, final 14", state.AudioBars)
	}
}
