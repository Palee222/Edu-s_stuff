package mask

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	logrus "github.com/sirupsen/logrus"
)

// The virtual link lets the exact same mask code (encryption, upload state
// machine, PLAY handling, ...) talk to the software mask in package
// virtualmask instead of a Bluetooth radio:
//
//	characteristic write  ->  HTTP POST  /ble/command  and  /ble/upload
//	notification          <-  server-sent events on  /ble/notify
var (
	virtualMu     sync.Mutex
	virtualCancel context.CancelFunc // non-nil while connected to a virtual mask
	virtualGen    int
)

// httpChar is a charWriter that "writes the characteristic" with an HTTP POST.
type httpChar struct {
	client *http.Client
	url    string
}

func (c httpChar) WriteWithoutResponse(p []byte) (int, error) {
	resp, err := c.client.Post(c.url, "application/octet-stream", bytes.NewReader(p))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return 0, fmt.Errorf("virtual mask rejected the write: %s", resp.Status)
	}
	return len(p), nil
}

func virtualConnected() bool {
	virtualMu.Lock()
	defer virtualMu.Unlock()
	return virtualCancel != nil
}

func disconnectVirtual() {
	virtualMu.Lock()
	cancel := virtualCancel
	virtualCancel = nil
	virtualMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// InitAndConnectVirtual connects to a virtual mask (go run ./cmd/virtualmask)
// listening on addr, e.g. "127.0.0.1:8765", instead of scanning for Bluetooth.
// MoreLogging is showing debug output.
func InitAndConnectVirtual(addr string, MoreLogging bool) error {
	log = *logrus.New()
	if MoreLogging {
		log.SetLevel(logrus.InfoLevel)
	} else {
		log.SetLevel(logrus.WarnLevel)
	}

	disconnectVirtual()
	genralBtChar, uploadBtChar, audioBtChar = nil, nil, nil

	base := "http://" + addr
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/ble/notify", nil)
	if err != nil {
		cancel()
		return err
	}
	resp, err := (&http.Client{}).Do(req) // no timeout: this is a long-lived stream
	if err != nil {
		cancel()
		return fmt.Errorf("could not reach the virtual mask at %s (start it with: go run ./cmd/virtualmask): %w", addr, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel()
		return fmt.Errorf("virtual mask at %s refused the connection: %s", addr, resp.Status)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	genralBtChar = httpChar{client: client, url: base + "/ble/command"}
	uploadBtChar = httpChar{client: client, url: base + "/ble/upload"}
	audioBtChar = httpChar{client: client, url: base + "/ble/audio"}

	//reset state (same as the Bluetooth path)
	uploadRunning = false
	currentUpload = uploadBuffer{}
	playAckMu.Lock()
	playAckChan = nil
	playAckMu.Unlock()

	virtualMu.Lock()
	virtualGen++
	gen := virtualGen
	virtualCancel = cancel
	virtualMu.Unlock()

	go readVirtualNotifications(resp.Body, gen)
	log.Info("connected to virtual mask at ", addr)
	return nil
}

// readVirtualNotifications feeds every notification from the virtual mask into
// the same callback the Bluetooth stack would call.
func readVirtualNotifications(body io.ReadCloser, gen int) {
	defer body.Close()
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 4096), 64*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue // SSE comments / keepalives
		}
		raw, err := hex.DecodeString(strings.TrimSpace(strings.TrimPrefix(line, "data: ")))
		if err != nil {
			log.Warnf("ignoring malformed virtual notification: %v", err)
			continue
		}
		maskUploadCallback(raw)
	}

	virtualMu.Lock()
	stillCurrent := gen == virtualGen && virtualCancel != nil
	if stillCurrent {
		virtualCancel = nil
	}
	virtualMu.Unlock()
	if stillCurrent {
		log.Warn("virtual mask connection closed")
		genralBtChar, uploadBtChar, audioBtChar = nil, nil, nil
		if uploadRunning {
			finishUpload(fmt.Errorf("virtual mask disconnected"))
		}
	}
}
