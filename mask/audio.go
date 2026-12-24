package mask

import "fmt"

const audioVisualizationModeCount = 5

// SendAudioVisualization sends 28 amplitude levels to the mask's audio visualizer.
func SendAudioVisualization(mode byte, levels [28]byte) error {
	packet, err := buildAudioVisualizationPacket(mode, levels)
	if err != nil {
		return err
	}
	if audioBtChar == nil {
		return fmt.Errorf("audio visualization characteristic is unavailable")
	}
	return SendDataToBtChar(audioBtChar, EncryptAes128(packet))
}

func buildAudioVisualizationPacket(mode byte, levels [28]byte) ([]byte, error) {
	if mode >= audioVisualizationModeCount {
		return nil, fmt.Errorf("audio visualization mode must be between 0 and %d", audioVisualizationModeCount-1)
	}

	packet := make([]byte, 16)
	packet[0] = 15
	packet[1] = mode
	for i, level := range levels {
		if level > 15 {
			return nil, fmt.Errorf("audio level %d must be between 0 and 15", level)
		}
		index := 2 + i/2
		if i%2 == 0 {
			packet[index] = level << 4
		} else {
			packet[index] |= level
		}
	}
	return packet, nil
}
