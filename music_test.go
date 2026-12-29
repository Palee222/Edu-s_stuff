package main

import (
	"math"
	"testing"
)

func TestBeatDetectorTriggersOnRisingBassEnergy(t *testing.T) {
	detector := beatDetector{}
	sampleOffset := 0
	makeTone := func(amplitude float32) []float32 {
		samples := make([]float32, musicFrameSize)
		for i := range samples {
			sample := sampleOffset + i
			samples[i] = amplitude * float32(math.Sin(2*math.Pi*80*float64(sample)/musicSampleRate))
		}
		sampleOffset += len(samples)
		return samples
	}

	for i := 0; i < 6; i++ {
		if detector.detect(makeTone(0.02)) {
			t.Fatal("steady quiet tone triggered a beat")
		}
	}
	if !detector.detect(makeTone(0.5)) {
		t.Fatal("bass energy increase did not trigger a beat")
	}
	if detector.detect(makeTone(0.5)) {
		t.Fatal("sustained bass energy triggered repeated beats")
	}

	for i := 0; i < 6; i++ {
		if detector.detect(makeTone(0.02)) {
			t.Fatal("quiet interval triggered a beat")
		}
	}
	if !detector.detect(makeTone(0.5)) {
		t.Fatal("second bass onset did not trigger a beat")
	}
}

func TestValidateBeatSlots(t *testing.T) {
	for _, slots := range [][]byte{nil, {1}, {0, 2}, {1, 21}} {
		if err := validateBeatSlots(slots); err == nil {
			t.Errorf("validateBeatSlots(%v) error = nil, want an error", slots)
		}
	}
	if err := validateBeatSlots([]byte{1, 2, 20}); err != nil {
		t.Fatalf("validateBeatSlots() error = %v, want nil", err)
	}
}

func TestCommandMusicSlots(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []byte
	}{
		{name: "valid slots", args: []string{"1", "2", "20"}, want: []byte{1, 2, 20}},
		{name: "too few slots", args: []string{"1"}},
		{name: "invalid slot", args: []string{"1", "21"}},
		{name: "invalid number", args: []string{"1", "two"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := commandMusicSlots(tt.args)
			if tt.want == nil {
				if err == nil {
					t.Fatalf("commandMusicSlots(%v) error = nil, want an error", tt.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("commandMusicSlots(%v) error = %v, want nil", tt.args, err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("commandMusicSlots(%v) = %v, want %v", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("commandMusicSlots(%v) = %v, want %v", tt.args, got, tt.want)
				}
			}
		})
	}
}

func TestParseMusicEffect(t *testing.T) {
	for _, value := range []string{"0", "4"} {
		if _, err := parseMusicEffect(value); err != nil {
			t.Errorf("parseMusicEffect(%q) error = %v, want nil", value, err)
		}
	}
	for _, value := range []string{"-1", "5", "invalid"} {
		if _, err := parseMusicEffect(value); err == nil {
			t.Errorf("parseMusicEffect(%q) error = nil, want an error", value)
		}
	}
}

func TestAnalyzeAudioSamples(t *testing.T) {
	silence := make([]float32, musicFrameSize)
	for i, level := range analyzeAudioSamples(silence) {
		if level != 0 {
			t.Fatalf("silence band %d = %d, want 0", i, level)
		}
	}

	tone := make([]float32, musicFrameSize)
	for i := range tone {
		tone[i] = 0.5 * float32(math.Sin(2*math.Pi*440*float64(i)/musicSampleRate))
	}
	levels := analyzeAudioSamples(tone)
	highest := byte(0)
	for _, level := range levels {
		if level > highest {
			highest = level
		}
	}
	if highest == 0 || highest > 15 {
		t.Fatalf("peak audio level = %d, want a value in 1..15", highest)
	}
}
