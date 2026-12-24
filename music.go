package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/GoneUp/mask-go/mask"
	"github.com/gen2brain/malgo"
	log "github.com/sirupsen/logrus"
)

const (
	musicSampleRate = 44100
	musicFrameSize  = 2048
	musicBandCount  = 28
)

func runMusicVisualizer(ctx context.Context, mode byte) (retErr error) {
	if !mask.IsConnected() {
		return fmt.Errorf("connect to a mask before starting music visualization")
	}
	if !mask.AudioVisualizationAvailable() {
		return fmt.Errorf("the connected mask does not expose the audio visualization characteristic")
	}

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

	log.Infof("Music visualization active (mode %d); use `music stop` to stop", mode)
	pending := make([]float32, 0, musicFrameSize*2)
	for {
		select {
		case <-ctx.Done():
			return nil
		case samples := <-sampleChunks:
			pending = append(pending, samples...)
			for len(pending) >= musicFrameSize {
				levels := analyzeAudioSamples(pending[:musicFrameSize])
				if err := mask.SendAudioVisualization(mode, levels); err != nil {
					return fmt.Errorf("send audio visualization frame: %w", err)
				}
				pending = pending[musicFrameSize:]
			}
		}
	}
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
