package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/GoneUp/mask-go/mask"
	"github.com/gen2brain/malgo"
	log "github.com/sirupsen/logrus"
)

const (
	musicSampleRate = 44100
	musicFrameSize  = 2048
	musicBandCount  = 28
)

func parseMusicEffect(value string) (byte, error) {
	effect, err := strconv.ParseUint(value, 10, 8)
	if err != nil || effect > 4 {
		return 0, fmt.Errorf("music effect must be a number from 0 to 4")
	}
	return byte(effect), nil
}

func runMusicVisualizer(ctx context.Context, mode byte) (retErr error) {
	if !mask.IsConnected() {
		return fmt.Errorf("connect to a mask before starting music visualization")
	}
	if !mask.AudioVisualizationAvailable() {
		return fmt.Errorf("the connected mask does not expose the audio visualization characteristic")
	}

	log.Infof("Music visualization active (mode %d); use `music stop` to stop", mode)
	pending := make([]float32, 0, musicFrameSize*2)
	if err := captureMicrophone(ctx, func(samples []float32) error {
		pending = append(pending, samples...)
		for len(pending) >= musicFrameSize {
			levels := analyzeAudioSamples(pending[:musicFrameSize])
			if err := mask.SendAudioVisualization(mode, levels); err != nil {
				return fmt.Errorf("send audio visualization frame: %w", err)
			}
			pending = pending[musicFrameSize:]
		}
		return nil
	}); err != nil {
		return err
	}

	var silence [musicBandCount]byte
	if err := mask.SendAudioVisualization(mode, silence); err != nil {
		return fmt.Errorf("clear audio visualization frame: %w", err)
	}
	return nil
}

func runBeatFrameSwitcher(ctx context.Context, slots []byte) error {
	if !mask.IsConnected() {
		return fmt.Errorf("connect to a mask before starting beat-driven DIY playback")
	}
	if err := validateBeatSlots(slots); err != nil {
		return err
	}
	if err := mask.SetDIYImage(slots[0]); err != nil {
		return fmt.Errorf("display initial DIY frame %d: %w", slots[0], err)
	}

	log.Infof("Beat-driven DIY playback active for slots %v; use `music stop` to stop", slots)
	detector := beatDetector{}
	pending := make([]float32, 0, musicFrameSize*2)
	current := 0
	return captureMicrophone(ctx, func(samples []float32) error {
		pending = append(pending, samples...)
		for len(pending) >= musicFrameSize {
			if detector.detect(pending[:musicFrameSize]) {
				current = (current + 1) % len(slots)
				if err := mask.SetDIYImage(slots[current]); err != nil {
					return fmt.Errorf("switch to DIY frame %d: %w", slots[current], err)
				}
			}
			pending = pending[musicFrameSize:]
		}
		return nil
	})
}

func validateBeatSlots(slots []byte) error {
	if len(slots) < 2 || len(slots) > djDIYSlotCount {
		return fmt.Errorf("beat playback requires between 2 and %d DIY slots", djDIYSlotCount)
	}
	for _, slot := range slots {
		if slot == 0 || slot > djDIYSlotCount {
			return fmt.Errorf("DIY slots must be between 1 and %d", djDIYSlotCount)
		}
	}
	return nil
}

func commandMusicSlots(args []string) ([]byte, error) {
	slots, err := commandDIYSlots("playseq " + strings.Join(args, " "))
	if err != nil {
		return nil, err
	}
	if err := validateBeatSlots(slots); err != nil {
		return nil, err
	}
	return slots, nil
}

func captureMicrophone(ctx context.Context, onSamples func([]float32) error) (retErr error) {
	audioContext, err := malgo.InitContext(nil, malgo.ContextConfig{}, func(message string) {
		log.Debugf("audio: %s", message)
	})
	if err != nil {
		return fmt.Errorf("initialize microphone capture: %w", err)
	}
	defer func() {
		if err := audioContext.Uninit(); err != nil && retErr == nil {
			retErr = fmt.Errorf("uninitialize audio context: %w", err)
		}
		audioContext.Free()
	}()

	deviceConfig := malgo.DefaultDeviceConfig(malgo.Capture)
	deviceConfig.Capture.Format = malgo.FormatF32
	deviceConfig.Capture.Channels = 1
	deviceConfig.SampleRate = musicSampleRate

	sampleChunks := make(chan []float32, 8)
	device, err := malgo.InitDevice(audioContext.Context, deviceConfig, malgo.DeviceCallbacks{
		Data: func(_, input []byte, frameCount uint32) {
			sampleCount := int(frameCount)
			if len(input) < sampleCount*4 {
				return
			}
			samples := make([]float32, sampleCount)
			for i := range samples {
				samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(input[i*4 : i*4+4]))
			}
			select {
			case sampleChunks <- samples:
			default:
			}
		},
	})
	if err != nil {
		return fmt.Errorf("initialize microphone: %w", err)
	}
	defer device.Uninit()
	if err := device.Start(); err != nil {
		return fmt.Errorf("start microphone: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case samples := <-sampleChunks:
			if err := onSamples(samples); err != nil {
				return err
			}
		}
	}
}

type beatDetector struct {
	initialized  bool
	baseline     float64
	lowpass      float64
	elapsed      time.Duration
	lastBeat     time.Duration
	aboveTrigger bool
}

func (d *beatDetector) detect(samples []float32) bool {
	if len(samples) == 0 {
		return false
	}

	const lowpassAlpha = 0.979
	sumSquares := 0.0
	for _, sample := range samples {
		d.lowpass = lowpassAlpha*d.lowpass + (1-lowpassAlpha)*float64(sample)
		sumSquares += d.lowpass * d.lowpass
	}
	energy := math.Sqrt(sumSquares / float64(len(samples)))
	d.elapsed += time.Duration(float64(time.Second) * float64(len(samples)) / musicSampleRate)
	if !d.initialized {
		d.initialized = true
		d.baseline = energy
		d.lastBeat = d.elapsed - 200*time.Millisecond
		return false
	}

	const (
		minimumEnergy = 0.01
		triggerRatio  = 1.5
		refractory    = 200 * time.Millisecond
	)
	threshold := math.Max(minimumEnergy, d.baseline*triggerRatio)
	triggered := energy > threshold
	beat := triggered && !d.aboveTrigger && d.elapsed-d.lastBeat >= refractory
	if beat {
		d.lastBeat = d.elapsed
	}
	d.aboveTrigger = triggered
	if !triggered {
		d.baseline += 0.02 * (energy - d.baseline)
	}
	return beat
}

func analyzeAudioSamples(samples []float32) [musicBandCount]byte {
	var levels [musicBandCount]byte
	if len(samples) != musicFrameSize {
		return levels
	}

	var spectrum [musicFrameSize]complex128
	for i, sample := range samples {
		window := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(musicFrameSize-1))
		spectrum[i] = complex(float64(sample)*window, 0)
	}
	fft(&spectrum)

	const minFrequency = 60.0
	const maxFrequency = 11000.0
	for band := range levels {
		lowFrequency := minFrequency * math.Pow(maxFrequency/minFrequency, float64(band)/musicBandCount)
		highFrequency := minFrequency * math.Pow(maxFrequency/minFrequency, float64(band+1)/musicBandCount)
		firstBin := maxInt(1, int(math.Floor(lowFrequency*musicFrameSize/musicSampleRate)))
		lastBin := minInt(musicFrameSize/2, int(math.Ceil(highFrequency*musicFrameSize/musicSampleRate)))
		if lastBin < firstBin {
			lastBin = firstBin
		}

		peak := 0.0
		for bin := firstBin; bin <= lastBin; bin++ {
			magnitude := cmplxMagnitude(spectrum[bin]) / (musicFrameSize / 2)
			peak = math.Max(peak, magnitude)
		}
		if peak == 0 {
			continue
		}
		db := 20 * math.Log10(peak)
		level := int(math.Round((db + 60) / 4))
		levels[band] = byte(maxInt(0, minInt(15, level)))
	}
	return levels
}

func fft(values *[musicFrameSize]complex128) {
	n := len(values)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			values[i], values[j] = values[j], values[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		angle := -2 * math.Pi / float64(size)
		step := complex(math.Cos(angle), math.Sin(angle))
		for start := 0; start < n; start += size {
			weight := complex(1.0, 0)
			half := size / 2
			for offset := 0; offset < half; offset++ {
				even := values[start+offset]
				odd := values[start+offset+half] * weight
				values[start+offset] = even + odd
				values[start+offset+half] = even - odd
				weight *= step
			}
		}
	}
}

func cmplxMagnitude(value complex128) float64 {
	return math.Hypot(real(value), imag(value))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
