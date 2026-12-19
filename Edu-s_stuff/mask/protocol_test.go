package mask

import (
	"bytes"
	"testing"
)

func TestBuildUploadInitPacket(t *testing.T) {
	tests := []struct {
		name      string
		slot      byte
		wantExtra []byte
	}{
		{name: "ordinary upload", wantExtra: []byte{0, 0x56, 0}},
		{name: "DIY slot upload", slot: 7, wantExtra: []byte{0, 7, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildUploadInitPacket(0x1234, 0x0056, tt.slot)
			want := []byte{9, 'D', 'A', 'T', 'S', 0x12, 0x34}
			want = append(want, tt.wantExtra...)
			if !bytes.Equal(got[:len(want)], want) {
				t.Fatalf("upload init prefix = %v, want %v", got[:len(want)], want)
			}
			if len(got) != int(btPaddedPacketSize) {
				t.Fatalf("upload init packet length = %d, want %d", len(got), btPaddedPacketSize)
			}
		})
	}
}

func TestBuildUploadFinishPacket(t *testing.T) {
	timestamp := uint32(0x12345678)
	got := buildUploadFinishPacket(4, timestamp)
	want := []byte{9, 'D', 'A', 'T', 'C', 'P', 0x12, 0x34, 0x56, 0x78}
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatalf("DIY upload finish prefix = %v, want %v", got[:len(want)], want)
	}

	ordinary := buildUploadFinishPacket(0, timestamp)
	if !bytes.Equal(ordinary[:6], []byte{5, 'D', 'A', 'T', 'C', 'P'}) {
		t.Fatalf("ordinary upload finish prefix = %v, want DATCP", ordinary[:6])
	}
}

func TestBuildDIYPlayPackets(t *testing.T) {
	slots := make([]byte, 11)
	for i := range slots {
		slots[i] = byte(i + 1)
	}

	packets, err := buildDIYPlayPackets(slots)
	if err != nil {
		t.Fatalf("buildDIYPlayPackets() error = %v", err)
	}
	if len(packets) != 2 {
		t.Fatalf("packet count = %d, want 2", len(packets))
	}
	if packets[0][0] != 19 || string(packets[0][1:5]) != "PLAY" || packets[0][5] != 11 {
		t.Fatalf("first packet header = %v, want 19, PLAY, count 11", packets[0][:6])
	}
	if !bytes.Equal(packets[0][6:16], slots[:10]) {
		t.Fatalf("first packet slots = %v, want %v", packets[0][6:16], slots[:10])
	}
	if packets[1][0] != 1 || packets[1][1] != slots[10] {
		t.Fatalf("continuation packet = %v, want length 1 and slot %d", packets[1][:2], slots[10])
	}
}

func TestBuildDIYPlayPacketsBoundaries(t *testing.T) {
	tests := []struct {
		name        string
		slotCount   int
		packetCount int
		firstLength byte
	}{
		{name: "one slot", slotCount: 1, packetCount: 1, firstLength: 6},
		{name: "ten slots", slotCount: 10, packetCount: 1, firstLength: 15},
		{name: "twenty slots", slotCount: 20, packetCount: 2, firstLength: 19},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slots := make([]byte, tt.slotCount)
			for i := range slots {
				slots[i] = byte(i + 1)
			}
			packets, err := buildDIYPlayPackets(slots)
			if err != nil {
				t.Fatalf("buildDIYPlayPackets() error = %v", err)
			}
			if len(packets) != tt.packetCount {
				t.Fatalf("packet count = %d, want %d", len(packets), tt.packetCount)
			}
			if packets[0][0] != tt.firstLength {
				t.Fatalf("first packet length field = %d, want %d", packets[0][0], tt.firstLength)
			}
			if tt.slotCount == 20 && (packets[1][0] != 10 || !bytes.Equal(packets[1][1:11], slots[10:])) {
				t.Fatalf("20-slot continuation = %v, want length 10 and slots 11-20", packets[1][:11])
			}
		})
	}
}

func TestBuildDIYPlayPacketsRejectsInvalidSlots(t *testing.T) {
	for _, slots := range [][]byte{nil, {0}, {21}} {
		if _, err := buildDIYPlayPackets(slots); err == nil {
			t.Errorf("buildDIYPlayPackets(%v) error = nil, want an error", slots)
		}
	}
}

func TestConsecutiveDIYSlots(t *testing.T) {
	got, err := consecutiveDIYSlots(6, 15)
	if err != nil {
		t.Fatalf("consecutiveDIYSlots() error = %v", err)
	}
	if got[0] != 6 || got[len(got)-1] != 20 {
		t.Fatalf("slot range = %d..%d, want 6..20", got[0], got[len(got)-1])
	}

	if _, err := consecutiveDIYSlots(6, 16); err == nil {
		t.Fatal("consecutiveDIYSlots() error = nil for an overflowing slot range")
	}
}
