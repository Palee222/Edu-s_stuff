package mask

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	logrus "github.com/sirupsen/logrus"
	"tinygo.org/x/bluetooth"
)

type uploadBuffer struct {
	bitmap         []byte
	colorArray     []byte
	completeBuffer []byte
	totalLen       uint16
	bytesSent      uint16
	packetCount    byte
	slot           byte
	timestamp      uint32
	done           chan error
}

var uploadRunning bool
var currentUpload uploadBuffer

var adapter = bluetooth.DefaultAdapter
var btDevice *bluetooth.Device

// charWriter is the small part of a BLE characteristic that this package writes to.
// *bluetooth.DeviceCharacteristic satisfies it, and so does the virtual mask link
// (see virtual.go), which is how the same code can talk to real or simulated hardware.
type charWriter interface {
	WriteWithoutResponse(p []byte) (n int, err error)
}

var genralBtChar charWriter
var uploadNotificationBtChar *bluetooth.DeviceCharacteristic
var uploadBtChar charWriter
var audioBtChar charWriter

const btMaxPacketSize int = 100 //packets above this size are not accepted by the mask, relevant for text upload
const btPaddedPacketSize byte = 16

const (
	diyImageSlotCount      = 20
	diyPlayPacketSlotCount = 10
	diyPlayAckTimeout      = 10 * time.Second
	diyImageUploadTimeout  = 60 * time.Second
)

var log logrus.Logger
var playAckMu sync.Mutex
var playAckChan chan struct{}

// InitAndConnect searches and connects to a mask over BLE
// BLE must be enabled
// Blocking until a mask is found
// MoreLogging is showing debug output
func InitAndConnect(MoreLogging bool) (retErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			retErr = fmt.Errorf("Bluetooth initialization panic: %v", recovered)
		}
	}()
	log = *logrus.New()
	if MoreLogging {
		log.SetLevel(logrus.InfoLevel)
	} else {
		log.SetLevel(logrus.WarnLevel)
	}

	// Forget any earlier (real or virtual) connection before starting a new one.
	disconnectVirtual()
	genralBtChar, uploadBtChar, audioBtChar = nil, nil, nil

	// Enable BLE interface.
	must("enable BLE stack", adapter.Enable())

	// Start scanning.
	ch := make(chan bluetooth.ScanResult, 1)

	log.Info("scanning...")
	err := adapter.Scan(func(adapter *bluetooth.Adapter, device bluetooth.ScanResult) {
		log.Trace("found device: ", device.Address.String(), device.RSSI, device.LocalName())

		if strings.HasPrefix(device.LocalName(), "MASK") {
			log.Info("found mask: ", device.LocalName())
			adapter.StopScan()
			ch <- device
		}
	})
	must("start scan", err)

	select {
	case result := <-ch:
		btDevice, err = adapter.Connect(result.Address, bluetooth.ConnectionParams{})
		if err != nil {
			log.Error("connection abort: ", err.Error())
			return err
		}

		log.Info("connected to ", result.Address.String())
	case <-time.After(30 * time.Second):
		adapter.StopScan()
		return fmt.Errorf("timed out scanning for MASK device")
	}

	// get services
	log.Info("discovering services/characteristics")

	//mask service
	maskUUID, err := bluetooth.ParseUUID("0000fff0-0000-1000-8000-00805f9b34fb")
	must("ParseUUID", err)

	srvcs, err := btDevice.DiscoverServices([]bluetooth.UUID{maskUUID})
	must("discover services", err)
	if len(srvcs) == 0 {
		return fmt.Errorf("mask service was not found on connected device")
	}
	maskService := srvcs[0]
	log.Info("mask svcs", maskService.String())

	//setup needed chars
	generalUUID, err := bluetooth.ParseUUID("d44bc439-abfd-45a2-b575-925416129600")
	must("ParseUUID", err)
	uploadNotifyUUID, err := bluetooth.ParseUUID("d44bc439-abfd-45a2-b575-925416129601")
	must("ParseUUID", err)
	uploadUUID, err := bluetooth.ParseUUID("d44bc439-abfd-45a2-b575-92541612960a")
	must("ParseUUID", err)
	audioUUID, err := bluetooth.ParseUUID("d44bc439-abfd-45a2-b575-92541612960b")
	must("ParseUUID", err)

	chars, err := maskService.DiscoverCharacteristics(nil)
	if err != nil {
		log.Error("disc chars: ", err)
		return err
	}

	for i := range chars {
		dc := &chars[i]

		log.Info(chars[i].String())
		if dc.UUID().String() == generalUUID.String() {
			genralBtChar = dc

		} else if dc.UUID().String() == uploadNotifyUUID.String() {
			uploadNotificationBtChar = dc

		} else if dc.UUID().String() == uploadUUID.String() {
			uploadBtChar = dc
		} else if dc.UUID().String() == audioUUID.String() {
			audioBtChar = dc
		}
	}

	if genralBtChar == nil || uploadBtChar == nil || uploadNotificationBtChar == nil {
		log.Error("one of the bt chars is nil!")
		return fmt.Errorf("bt char is nil")
	}
	if str, ok := genralBtChar.(fmt.Stringer); ok {
		log.Info("generall ", str.String())
	}

	err = uploadNotificationBtChar.EnableNotifications(maskUploadCallback)
	must("mask notify", err)

	//reset state
	uploadRunning = false
	currentUpload = uploadBuffer{}
	playAckMu.Lock()
	playAckChan = nil
	playAckMu.Unlock()
	return nil
}

// AudioVisualizationAvailable reports whether the connected mask exposes its audio endpoint.
func AudioVisualizationAvailable() bool {
	return audioBtChar != nil
}

// disconnects the bt device
func Shutdown() {
	disconnectVirtual()
	if btDevice != nil {
		btDevice.Disconnect()
		time.Sleep(1 * time.Second)
	}
}

// IsConnected checks if a mask is connected
func IsConnected() bool {
	return btDevice != nil || virtualConnected()
}

// Sets the scroll mode
// 01 = steady
// 02 = blink
// 03 = scroll left
// 04 = scroll right
// 05 = steady
func SetMode(mode byte) error {
	modeStr := []byte("MODE")

	buf := []byte{}
	buf = append(buf, 5) //len
	buf = append(buf, modeStr...)
	buf = append(buf, mode)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets how bright the thing is
func SetLight(brightness byte) error {
	modeStr := []byte("LIGHT")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, brightness)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets a static predefined image
func SetImage(image byte) error {
	modeStr := []byte("IMAG")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, image)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets static predefined animation
func SetAnimation(image byte) error {
	modeStr := []byte("ANIM")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, image)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets DIY iamge
func SetDIYImage(image byte) error {
	modeStr := []byte("PLAY")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, byte(1))
	buf = append(buf, image)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// UploadDIYImage stores one DIY-format RGB image in a numbered slot.
func UploadDIYImage(imageData []byte, slot byte) error {
	if slot == 0 || slot > diyImageSlotCount {
		return fmt.Errorf("DIY slot must be between 1 and %d", diyImageSlotCount)
	}

	done := make(chan error, 1)
	if err := initDIYSlotUpload(imageData, slot, uint32(time.Now().Unix()), done); err != nil {
		return err
	}

	timer := time.NewTimer(diyImageUploadTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("upload DIY slot %d: %w", slot, err)
		}
		return nil
	case <-timer.C:
		return fmt.Errorf("timed out uploading DIY slot %d", slot)
	}
}

// PlayDIYSequence asks the mask to play a sequence of images already stored in DIY slots.
func PlayDIYSequence(slots []byte) error {
	packets, err := buildDIYPlayPackets(slots)
	if err != nil {
		return err
	}

	for i, packet := range packets {
		if err := sendDIYPlayPacket(packet, i == 0); err != nil {
			return fmt.Errorf("start DIY sequence: %w", err)
		}
	}
	return nil
}

func buildDIYPlayPackets(slots []byte) ([][]byte, error) {
	if len(slots) == 0 || len(slots) > diyImageSlotCount {
		return nil, fmt.Errorf("DIY sequence must contain between 1 and %d slots", diyImageSlotCount)
	}
	for _, slot := range slots {
		if slot == 0 || slot > diyImageSlotCount {
			return nil, fmt.Errorf("DIY slot numbers must be between 1 and %d", diyImageSlotCount)
		}
	}

	first := make([]byte, btPaddedPacketSize)
	copy(first[1:5], "PLAY")
	first[5] = byte(len(slots))
	firstPacketSlots := len(slots)
	if firstPacketSlots > diyPlayPacketSlotCount {
		first[0] = 19
		firstPacketSlots = diyPlayPacketSlotCount
	} else {
		first[0] = byte(firstPacketSlots + 5)
	}
	copy(first[6:6+firstPacketSlots], slots[:firstPacketSlots])
	packets := [][]byte{first}

	if len(slots) > diyPlayPacketSlotCount {
		remaining := make([]byte, btPaddedPacketSize)
		remainingSlots := slots[diyPlayPacketSlotCount:]
		remaining[0] = byte(len(remainingSlots))
		copy(remaining[1:], remainingSlots)
		packets = append(packets, remaining)
	}
	return packets, nil
}

func sendDIYPlayPacket(packet []byte, waitForAck bool) error {
	var ack chan struct{}
	if waitForAck {
		ack = make(chan struct{}, 1)
		playAckMu.Lock()
		if playAckChan != nil {
			playAckMu.Unlock()
			return fmt.Errorf("another DIY playback command is awaiting acknowledgement")
		}
		playAckChan = ack
		playAckMu.Unlock()
		defer func() {
			playAckMu.Lock()
			if playAckChan == ack {
				playAckChan = nil
			}
			playAckMu.Unlock()
		}()
	}

	if err := SendDataToBtChar(genralBtChar, EncryptAes128(packet)); err != nil {
		return err
	}
	if !waitForAck {
		return nil
	}

	timer := time.NewTimer(diyPlayAckTimeout)
	defer timer.Stop()
	select {
	case <-ack:
		return nil
	case <-timer.C:
		return fmt.Errorf("timed out waiting for PLAYOK")
	}
}

func signalDIYPlayAck() {
	playAckMu.Lock()
	ack := playAckChan
	playAckMu.Unlock()
	if ack == nil {
		return
	}
	select {
	case ack <- struct{}{}:
	default:
	}
}

// Sets speed, range 0-255
func SetTextSpeed(speed byte) error {
	modeStr := []byte("SPEED")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, speed)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// For text mode: sets special backgrounds
// mode:
// 00-03= text gradients ()
// 04-07= background image (4 = x mask, 5 = christmas, 6 = love, 7 = scream)
func SetTextColorMode(enable byte, mode byte) error {
	modeStr := []byte("M")

	buf := []byte{}
	buf = append(buf, 3) //len
	buf = append(buf, modeStr...)
	buf = append(buf, enable)
	buf = append(buf, mode)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets a foreground text color in RGB
func SetTextFrontColor(enable byte, r byte, g byte, b byte) error {
	modeStr := []byte("FC")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, enable)
	buf = append(buf, r)
	buf = append(buf, g)
	buf = append(buf, b)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// Sets a background text color in RGB
func SetTextBackgroundColor(enable byte, r byte, g byte, b byte) error {
	modeStr := []byte("BG")

	buf := []byte{}
	buf = append(buf, 6) //len
	buf = append(buf, modeStr...)
	buf = append(buf, enable)
	buf = append(buf, r)
	buf = append(buf, g)
	buf = append(buf, b)

	buf = padByteArray(buf, btPaddedPacketSize)
	log.Debug("out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

// UPLOAD
/*
	UPLOAD PROCESS:
	DATS > Mask
	Mask > DATSOKP
	per packet
		Upload ...
		Mask > REOK
		DATCP > Mask
	Mask > DATCPOK
*/

// Comfort function that generates an image/bitmap from an string and starts the upload to the mask
// Text Color=White
func SetText(text string) (retErr error) {
	if !IsConnected() {
		return fmt.Errorf("not connected")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			retErr = fmt.Errorf("render text %q: %v", text, recovered)
		}
	}()
	pixelMap := GetTextImage(text)
	if len(pixelMap) == 0 {
		return fmt.Errorf("render text %q produced an empty bitmap", text)
	}
	bitmap, err := EncodeBitmapForMask(pixelMap)
	if err != nil {
		return fmt.Errorf("encode text: %w", err)
	}

	colorArray := EncodeColorArrayForMask(len(pixelMap))
	log.Infof("For text %s: bitmap len %d, color array len %d", text, len(bitmap), len(colorArray))

	done := make(chan error, 1)
	if err := initUpload(bitmap, colorArray, done); err != nil {
		return fmt.Errorf("start text upload: %w", err)
	}
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("text upload: %w", err)
		}
	case <-time.After(30 * time.Second):
		return fmt.Errorf("timed out waiting for text upload confirmation")
	}
	return SetMode(1)
}

// InitUpload starts the bitmap upload process
func InitUpload(bitmap []byte, colorArray []byte) error {
	return initUpload(bitmap, colorArray, nil)
}

func initUpload(bitmap []byte, colorArray []byte, done chan error) error {
	return initUploadTarget(bitmap, colorArray, done, 0, 0)
}

func initDIYSlotUpload(imageData []byte, slot byte, timestamp uint32, done chan error) error {
	if slot == 0 || slot > diyImageSlotCount {
		return fmt.Errorf("DIY slot must be between 1 and %d", diyImageSlotCount)
	}
	return initUploadTarget(imageData, nil, done, slot, timestamp)
}

func initUploadTarget(bitmap []byte, colorArray []byte, done chan error, slot byte, timestamp uint32) error {
	if !IsConnected() {
		return fmt.Errorf("not connected")
	}
	if uploadRunning {
		log.Warn("Mask upload is already running!")
		return fmt.Errorf("mask upload already running")
	}
	if len(bitmap)+len(colorArray) > int(^uint16(0)) {
		return fmt.Errorf("image payload exceeds the mask's upload length limit")
	}

	//prep struct
	currentUpload = uploadBuffer{}
	currentUpload.bitmap = bitmap
	currentUpload.colorArray = colorArray
	currentUpload.done = done
	currentUpload.slot = slot
	currentUpload.timestamp = timestamp
	currentUpload.totalLen = uint16(len(currentUpload.bitmap) + len(currentUpload.colorArray))
	currentUpload.bytesSent = 0
	currentUpload.completeBuffer = make([]byte, 0)
	currentUpload.completeBuffer = append(currentUpload.completeBuffer, currentUpload.bitmap...)
	currentUpload.completeBuffer = append(currentUpload.completeBuffer, currentUpload.colorArray...)
	log.Debug("bitmap: ", currentUpload.bitmap)
	log.Debug("colorArray: ", currentUpload.colorArray)
	//log.Debug("completeBuffer: ", currentUpload.completeBuffer)

	buf := buildUploadInitPacket(currentUpload.totalLen, uint16(len(currentUpload.bitmap)), slot)
	log.Debugf("Upload Init upload totlen %d, bit len %d out: %v", currentUpload.totalLen, len(currentUpload.bitmap), buf)

	uploadRunning = true
	err := SendDataToBtChar(genralBtChar, EncryptAes128(buf))
	if err != nil {
		finishUpload(err)
	}
	return err
}

func buildUploadInitPacket(totalLen uint16, bitmapLen uint16, slot byte) []byte {
	buf := []byte{9, 'D', 'A', 'T', 'S'}
	lengths := make([]byte, 2)
	binary.BigEndian.PutUint16(lengths, totalLen)
	buf = append(buf, lengths...)

	if slot == 0 {
		binary.BigEndian.PutUint16(lengths, bitmapLen)
		buf = append(buf, lengths...)
		buf = append(buf, byte(0))
	} else {
		buf = append(buf, byte(0), slot, byte(1))
	}
	return padByteArray(buf, btPaddedPacketSize)
}

func maskUploadCallback(encBuffer []byte) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Errorf("recovered from malformed mask notification: %v", recovered)
			finishUpload(fmt.Errorf("malformed Bluetooth notification: %v", recovered))
		}
	}()
	if len(encBuffer) == 0 || len(encBuffer)%16 != 0 {
		log.Warnf("ignoring malformed notification length %d", len(encBuffer))
		return
	}
	buf := DecryptAes128Ecb(encBuffer)
	if len(buf) == 0 || int(buf[0]) > len(buf)-1 {
		log.Warn("ignoring malformed notification payload")
		return
	}
	strLen := buf[0]
	resp := string(buf[1 : int(strLen)+1])

	log.Debugf("Callback data: %v, hex: %s, parsed resp %s", buf, hex.EncodeToString(buf), resp)

	if resp == "DATSOK" {
		//ok, we can start to send
		if err := maskUploadPart(); err != nil {
			finishUpload(err)
		}
	} else if resp == "REOK" {
		if currentUpload.bytesSent < currentUpload.totalLen {
			if err := maskUploadPart(); err != nil {
				finishUpload(err)
			}
		} else {
			if err := maskFinishUpload(); err != nil {
				finishUpload(err)
			}
		}
	} else if resp == "DATCPOK" {
		//yay we are done
		finishUpload(nil)
	} else if resp == "PLAYOK" {
		signalDIYPlayAck()
	} else if strings.HasPrefix(resp, "ERROR") {
		finishUpload(fmt.Errorf("mask rejected upload: %s", resp))
	} else {
		log.Warnf("unknown notify response: %s", resp)
	}

}

func finishUpload(err error) {
	uploadRunning = false
	// Clear done *before* signalling: once the waiting caller wakes up it may start the
	// next upload immediately, and must not have its new done channel wiped afterwards.
	done := currentUpload.done
	currentUpload.done = nil
	if done != nil {
		done <- err
	}
}

func maskUploadPart() error {
	if currentUpload.bytesSent == currentUpload.totalLen {
		return nil
	}

	var maxSize uint16 = uint16(btMaxPacketSize) - 2
	var data []byte

	var bytesToSend byte
	if currentUpload.bytesSent+maxSize < currentUpload.totalLen {
		bytesToSend = byte(maxSize)
	} else {
		bytesToSend = byte(currentUpload.totalLen - currentUpload.bytesSent)
	}
	data = make([]byte, bytesToSend)
	copy(data, currentUpload.completeBuffer[currentUpload.bytesSent:currentUpload.bytesSent+uint16(bytesToSend)])

	buf := []byte{}
	buf = append(buf, bytesToSend+1) //len
	buf = append(buf, currentUpload.packetCount)
	buf = append(buf, data...)

	//buf = padByteArray(buf, 100)

	log.Debugf("upload data pkt %d: len %d, data %s", currentUpload.packetCount, bytesToSend, hex.EncodeToString(buf))
	if err := SendDataToBtChar(uploadBtChar, buf); err != nil {
		return err
	}

	currentUpload.bytesSent += uint16(bytesToSend)
	currentUpload.packetCount += 1
	return nil
}

func maskFinishUpload() error {
	buf := buildUploadFinishPacket(currentUpload.slot, currentUpload.timestamp)
	log.Debug("finish upload out: ", buf)

	return SendDataToBtChar(genralBtChar, EncryptAes128(buf))
}

func buildUploadFinishPacket(slot byte, timestamp uint32) []byte {
	if slot == 0 {
		return padByteArray([]byte{5, 'D', 'A', 'T', 'C', 'P'}, btPaddedPacketSize)
	}

	buf := []byte{9, 'D', 'A', 'T', 'C', 'P'}
	timestampBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(timestampBytes, timestamp)
	buf = append(buf, timestampBytes...)
	return padByteArray(buf, btPaddedPacketSize)
}

// always returns a byte array with specified len
func padByteArray(array []byte, len byte) []byte {
	//filling with zeros are a bad pratice, but then again the mask is using aes-ecb lol
	out := make([]byte, len)
	copy(out, array)
	return out
}

// SendRawData sends a byte buffer to  genralBtChar (UUID 0x9600)
func SendRawData(sendbuf []byte) error {
	return SendDataToBtChar(genralBtChar, sendbuf)
}

// SendRawData sends a byte buffer to the specifed char, breaking it up if the buffer is to big
func SendDataToBtChar(device charWriter, sendbuf []byte) error {
	if device == nil {
		log.Error("bt char is not connected or usable")
		return fmt.Errorf("bt char is not connected or usable")
	}

	log.Debugf("sendStuff (len %d): %v\n", len(sendbuf), sendbuf)
	// Send the sendbuf after breaking it up in pieces.
	for len(sendbuf) != 0 {
		// Chop off up to 20 bytes from the sendbuf.
		partlen := btMaxPacketSize
		if len(sendbuf) < btMaxPacketSize {
			partlen = len(sendbuf)
		}
		part := sendbuf[:partlen]
		sendbuf = sendbuf[partlen:]
		// This performs a "write command" aka "write without response".
		_, err := device.WriteWithoutResponse(part)
		if err != nil {
			log.Error("could not send: ", err)
			return err
		}
	}

	return nil
}

func must(action string, err error) {
	if err != nil {
		panic("failed to " + action + ": " + err.Error())
	}
}
