package main

import (
	"math"
	"testing"
)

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
