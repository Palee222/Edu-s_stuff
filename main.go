package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/GoneUp/mask-go/mask"

	"encoding/hex"

	"github.com/icza/gox/imagex/colorx"
	log "github.com/sirupsen/logrus"
)

func init() {
	log.SetLevel(log.DebugLevel)
}

// connectToMask connects to the real mask over Bluetooth, or to the virtual mask
// when -virtual is given. The "connect" command uses the same choice.
var connectToMask = func() error { return mask.InitAndConnect(true) }

// text3 qgQZ´
func main() {
	virtual := flag.Bool("virtual", false, "talk to the virtual mask (go run ./cmd/virtualmask) instead of Bluetooth")
	virtualAddr := flag.String("virtual-addr", "127.0.0.1:8765", "address of the virtual mask, used with -virtual")
	drawMode := flag.Bool("draw", false, "enables drawmode")
	text := flag.String("text", "test", "string to draw")
	removePhoto := flag.String("remove-photo", "", "deletes a local image file without connecting to the mask")
	flag.Parse()

	if *removePhoto != "" {
		if err := removePhotoFile(*removePhoto); err != nil {
			log.Fatalf("Remove photo: %v", err)
		}
		log.Infof("Removed photo file %q", *removePhoto)
		return
	}

	if *drawMode {
		log.Info("drawing ", *text)
		mask.GetTextImage(*text)
		return
	}

	log.SetReportCaller(true)
	if *virtual {
		connectToMask = func() error { return mask.InitAndConnectVirtual(*virtualAddr, true) }
		log.Infof("MaskCmd started. Connecting to VIRTUAL mask at %s...", *virtualAddr)
	} else {
		log.Info("MaskCmd started. Connecting to mask...")
	}
	err := connectToMask()
	if err != nil {
		log.Fatalf("Init failed with error %v", err)
	}

	doDemoControlLoop()
}

func doDemoControlLoop() {
	var djMode djMediaMode
	var musicCancel context.CancelFunc
	var musicDone chan error
	var musicEffect byte
	var musicSlots []byte

	stopMusic := func() {
		if musicCancel == nil {
			return
		}
		musicCancel()
		if err := <-musicDone; err == nil {
			log.Info("Music visualization stopped")
		}
		musicCancel, musicDone = nil, nil
	}
	startMusic := func(run func(context.Context) error) {
		ctx, cancel := context.WithCancel(context.Background())
		musicCancel = cancel
		musicDone = make(chan error, 1)
		go func(done chan<- error) {
			err := run(ctx)
			if err != nil {
				log.Errorf("Music mode stopped: %v", err)
			}
			done <- err
		}(musicDone)
	}

	//simple cmd struct
	for {
		if musicDone != nil {
			select {
			case err := <-musicDone:
				if err == nil {
					log.Info("Music visualization stopped")
				}
				musicCancel, musicDone = nil, nil
			default:
			}
		}
		log.Info("Input cmd please:")
		reader := bufio.NewReader(os.Stdin)
		cmd, _ := reader.ReadString('\n')
		cmdSplit := strings.Fields(strings.TrimSpace(cmd))
		if len(cmdSplit) == 0 {
			continue
		}

		switch cmdSplit[0] {
		case "connect":
			stopMusic()
			err := connectToMask()
			if err != nil {
				log.Fatalf("Init failed with error %v", err)
			}

		case "allmode":
			for i := 1; i < 5; i++ {
				log.Infof("trying to send mode %d\n", i)
				mask.SetMode(byte(i))
				time.Sleep(5 * time.Second)
			}

		case "mode":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			val, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			must("ParseInt", err)

			mask.SetMode(byte(val))

		case "light":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			val, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			must("ParseInt", err)

			mask.SetLight(byte(val))

		case "image":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument: image <number> or image <path>")
				continue
			}
			// Numeric arguments select an image already stored on the mask;
			// non-numeric arguments are treated as a local image file path.
			val, parseErr := strconv.ParseUint(cmdSplit[1], 10, 8)
			if parseErr == nil && len(cmdSplit) == 2 {
				if err := mask.SetImage(byte(val)); err != nil {
					log.Errorf("Select mask image: %v", err)
				}
				continue
			}
			path, err := commandPath(cmd)
			if err != nil {
				log.Errorf("Upload image: %v", err)
				continue
			}
			if err := mask.SetImageFromFile(path); err != nil {
				log.Errorf("Upload image: %v", err)
			}

		case "diy":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			val, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			must("ParseInt", err)

			mask.SetDIYImage(byte(val))

		case "speed":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			val, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			must("ParseInt", err)

			mask.SetTextSpeed(byte(val))

		case "color":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			val, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			must("ParseInt", err)

			mask.SetTextColorMode(1, byte(val))

		case "fg":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			c, err := colorx.ParseHexColor(cmdSplit[1])
			if err == nil {
				mask.SetTextFrontColor(1, c.R, c.G, c.B)
			} else {
				log.Warn("wrong format, use #FFFFFF")
			}

		case "bg":
			if len(cmdSplit) < 2 {
				log.Warn("command requires an argument")
				continue
			}
			c, err := colorx.ParseHexColor(cmdSplit[1])
			must("ParseHexColor", err)

			if err == nil {
				mask.SetTextBackgroundColor(1, c.R, c.G, c.B)
			} else {
				log.Warn("wrong format, use #FFFFFF")
			}

		case "text":
			//simple red white stripes
			bitmap := []byte{0xFF, 0xFF, 0x00, 0x00, 0xFF, 0xFF, 0x00, 0x00, 0xFF, 0xFF, 0x00, 0x00}
			colorArray := []byte{0xFF, 0x00, 0x00, 0xFF, 0x00, 0x00,
				0x00, 0xFF, 0x00, 0x00, 0xFF, 0x00,
				0xFF, 0x00, 0x00, 0xFF, 0x00, 0x00,
				0x00, 0xFF, 0x00, 0x00, 0xFF, 0x00}

			mask.InitUpload(bitmap, colorArray)
		case "text2":
			//decoded from bt dump, sets test as text
			bitmap, err := hex.DecodeString("020002003ff83ffc020402040000000000f001f8034c0244034401cc00c80000018803cc024402640224033c01180000020002003ff83ffc0204020400000000")
			must("decode", err)
			colorArray, err := hex.DecodeString("fffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffcfffffc")
			must("decode", err)

			mask.InitUpload(bitmap, colorArray)

		case "text3":
			//text3 jonasjemmy hat Köngisrose x1 gesendet
			text := strings.TrimPrefix(cmd, "text3 ")
			text = strings.TrimSpace(text)

			mask.SetText(text)

		case "photo":
			path, err := commandPath(cmd)
			if err != nil {
				log.Errorf("Upload photo: %v", err)
				continue
			}
			if err := mask.SetImageFromFile(path); err != nil {
				log.Errorf("Upload photo: %v", err)
			}

		case "animation":
			path, firstSlot, err := commandPathAndSlot(cmd)
			if err != nil {
				log.Errorf("Play animation: %v (usage: animation <gif-path> <first-slot>)", err)
				continue
			}
			if err := mask.PlayGIFFromFile(path, firstSlot); err != nil {
				log.Errorf("Play animation: %v", err)
			}

		case "preload":
			path, firstSlot, err := commandPathAndSlot(cmd)
			if err != nil {
				log.Errorf("Preload animation: %v (usage: preload <gif-path> <first-slot>)", err)
				continue
			}
			slots, err := mask.PreloadGIFFromFile(path, firstSlot)
			if err != nil {
				log.Errorf("Preload animation: %v", err)
				continue
			}
			slotArgs := make([]string, len(slots))
			for i, slot := range slots {
				slotArgs[i] = strconv.Itoa(int(slot))
			}
			log.Infof("Preloaded GIF into DIY slots %v. Play it with: playseq %s",
				slots, strings.Join(slotArgs, " "))

		case "playseq":
			slots, err := commandDIYSlots(cmd)
			if err != nil {
				log.Errorf("Play DIY sequence: %v (usage: playseq <slot> [slot...])", err)
				continue
			}
			if err := mask.PlayDIYSequence(slots); err != nil {
				log.Errorf("Play DIY sequence: %v", err)
			}

		case "djmode":
			directory, firstSlot, err := commandPathAndSlot(cmd)
			if err != nil {
				log.Errorf("Load DJ media: %v (usage: djmode <directory> <first-slot>)", err)
				continue
			}
			if err := djMode.preload(directory, firstSlot); err != nil {
				log.Errorf("Load DJ media: %v", err)
				continue
			}
			log.Info("DJ media is ready; select an item with: dj <asset-name>")

		case "dj":
			name, err := commandDJMediaName(cmd)
			if err != nil {
				log.Errorf("Select DJ media: %v (usage: dj <asset-name>)", err)
				continue
			}
			if err := djMode.play(name); err != nil {
				log.Errorf("Select DJ media: %v", err)
			}

		case "music":
			if len(cmdSplit) == 2 && cmdSplit[1] == "stop" {
				if musicCancel == nil {
					log.Warn("music visualization is not running")
					continue
				}
				stopMusic()
				continue
			}
			if len(cmdSplit) == 3 && cmdSplit[1] == "effect" {
				if musicCancel != nil {
					log.Warn("stop the active music mode before changing its rhythm effect")
					continue
				}
				effect, err := parseMusicEffect(cmdSplit[2])
				if err != nil {
					log.Warn(err)
					continue
				}
				musicEffect = effect
				log.Infof("Music rhythm effect set to %d", musicEffect)
				continue
			}
			if len(cmdSplit) >= 2 && cmdSplit[1] == "list" {
				if musicCancel != nil {
					log.Warn("stop the active music mode before changing the music list")
					continue
				}
				slots, err := commandMusicSlots(cmdSplit[2:])
				if err != nil {
					log.Errorf("Music list: %v (usage: music list <slot> <slot> [slot...])", err)
					continue
				}
				musicSlots = append(musicSlots[:0], slots...)
				log.Infof("Music list selected: %v", musicSlots)
				continue
			}
			if len(cmdSplit) == 2 && cmdSplit[1] == "rhythm" {
				if musicCancel != nil {
					log.Warn("music mode is already running; use `music stop` first")
					continue
				}
				effect := musicEffect
				startMusic(func(ctx context.Context) error {
					return runMusicVisualizer(ctx, effect)
				})
				continue
			}
			if len(cmdSplit) == 2 && cmdSplit[1] == "microphone" {
				if musicCancel != nil {
					log.Warn("music mode is already running; use `music stop` first")
					continue
				}
				if len(musicSlots) == 0 {
					log.Warn("select a music list first with `music list <slot> <slot> [slot...]`")
					continue
				}
				slots := append([]byte(nil), musicSlots...)
				startMusic(func(ctx context.Context) error {
					return runBeatFrameSwitcher(ctx, slots)
				})
				continue
			}
			if len(cmdSplit) >= 2 && cmdSplit[1] == "beat" {
				if musicCancel != nil {
					log.Warn("music mode is already running; use `music stop` first")
					continue
				}
				slots, err := commandMusicSlots(cmdSplit[2:])
				if err != nil {
					log.Errorf("Beat-driven playback: %v (usage: music beat <slot> <slot> [slot...])", err)
					continue
				}
				startMusic(func(ctx context.Context) error {
					return runBeatFrameSwitcher(ctx, slots)
				})
				continue
			}
			if len(cmdSplit) != 2 {
				log.Warn("command usage: music effect <0-4>, music rhythm, music list <slot> <slot> [slot...], music microphone, music <mode 0-4>, music beat <slot> <slot> [slot...], or music stop")
				continue
			}
			mode, err := strconv.ParseUint(cmdSplit[1], 10, 8)
			if err != nil || mode > 4 {
				log.Warn("music mode must be a number from 0 to 4")
				continue
			}
			if musicCancel != nil {
				log.Warn("music visualization is already running; use `music stop` first")
				continue
			}
			startMusic(func(ctx context.Context) error {
				return runMusicVisualizer(ctx, byte(mode))
			})

		case "clearphoto":
			if err := mask.ClearImage(); err != nil {
				log.Errorf("Clear photo: %v", err)
			}

		case "removephoto":
			path, err := commandPath(cmd)
			if err != nil {
				log.Errorf("Remove photo: %v", err)
				continue
			}
			if err := removePhotoFile(path); err != nil {
				log.Errorf("Remove photo: %v", err)
			} else {
				log.Infof("Removed photo file %q", path)
			}

		case "exit":
			stopMusic()
			mask.Shutdown()
			os.Exit(0)

		default:
			log.Info("Unknown cmd")
		}
	}
}

func commandPath(cmd string) (string, error) {
	_, path, found := strings.Cut(strings.TrimSpace(cmd), " ")
	path = strings.TrimSpace(path)
	if !found || path == "" {
		return "", fmt.Errorf("provide an image file path")
	}
	if strings.HasPrefix(path, `"`) {
		unquoted, err := strconv.Unquote(path)
		if err != nil {
			return "", fmt.Errorf("invalid quoted path: %w", err)
		}
		path = unquoted
	}
	return path, nil
}

func commandPathAndSlot(cmd string) (string, byte, error) {
	trimmed := strings.TrimSpace(cmd)
	slotSeparator := strings.LastIndexAny(trimmed, " \t")
	if slotSeparator < 0 {
		return "", 0, fmt.Errorf("provide a GIF path and starting DIY slot")
	}

	slotText := trimmed[slotSeparator+1:]
	slot, err := strconv.ParseUint(slotText, 10, 8)
	if err != nil {
		return "", 0, fmt.Errorf("invalid starting DIY slot %q: %w", slotText, err)
	}

	path, err := commandPath(strings.TrimSpace(trimmed[:slotSeparator]))
	if err != nil {
		return "", 0, err
	}
	return path, byte(slot), nil
}

func commandDIYSlots(cmd string) ([]byte, error) {
	fields := strings.Fields(strings.TrimSpace(cmd))
	if len(fields) < 2 {
		return nil, fmt.Errorf("provide one or more DIY slots")
	}

	slots := make([]byte, 0, len(fields)-1)
	for _, field := range fields[1:] {
		slot, err := strconv.ParseUint(field, 10, 8)
		if err != nil {
			return nil, fmt.Errorf("invalid DIY slot %q: %w", field, err)
		}
		slots = append(slots, byte(slot))
	}
	return slots, nil
}

func removePhotoFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	_, _, decodeErr := image.DecodeConfig(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return fmt.Errorf("%q is not a supported image: %w", path, decodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %q: %w", path, closeErr)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete %q: %w", path, err)
	}
	return nil
}

func must(action string, err error) {
	if err != nil {
		panic("failed to " + action + ": " + err.Error())
	}
}
