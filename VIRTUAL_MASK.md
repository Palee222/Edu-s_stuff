# Virtual mask

A software mask you can test against when the real one isn't with you. 
The normal code runs unchanged (`SetText`, `photo`, `preload`, `djmode`, `dj`, …): 
- AES encryption, the DATS/REOK/DATCP
- upload handshake and PLAY sequences all go through the real client code, only the Bluetooth radio is replaced by a local connection.

## Run it

Terminal 1 (opens the display in your browser):

    go run ./cmd/virtualmask

Terminal 2 (your normal program, pointed at the virtual mask):

    go run . -virtual

Then use the usual commands: `text3 Hello`, `photo photosforuse/mask-test-smiley.png`,
`preload photosforuse/mask-test-heart-blink.gif 1`, `playseq 1 2`, `djmode "<dir>" 1`, `dj <name>` …

Useful flags: `-latency 0` (instant acks; default 15 ms per reply is closer to BLE),
`-addr 127.0.0.1:9000` + `go run . -virtual -virtual-addr 127.0.0.1:9000`, `-open=false`.

Automated tests, no hardware needed: `go test ./...` (includes end-to-end tests of your client code
against the virtual mask, and replays of real packets captured from your mask in `format.txt`).

## What the display shows

* Mask state, the 20 DIY slots (thumbnails, playlist and current frame highlighted).
* **Traffic**: every command decrypted and explained, upload progress, and warnings when your code
  does something the real mask would reject or mishandle (bad slot, wrong image size, out-of-order
  packet, empty slot in PLAY, brightness > 128, …). Tick "raw hex" to see the decrypted bytes.
* **Music reactability**: `music <0-4>` sends 28 frequency-band levels to the virtual device. The
  browser renders each frame over the mask face and reports the active mode and band count in
  “Mask state”.
* **Simulation**: take the BLE link down, add latency, drop acknowledgements (randomly or "drop the
  next one") to test your timeouts and error handling.

## Exact vs. assumed

Exact (from `ble-protocol.md` / `format.txt`): key, framing, every command, upload handshake,
bitmap and DIY formats. Assumed (tune in `virtualmask/web/app.js`, top of file): scroll speed,
DIY frame interval, brightness curve, how FC/BG/M interact, where the 16-row text band sits on the
46×58 face, and the look of built-in images/animations/M backgrounds (placeholder patterns).
Check these once against the real mask.

## Security notes

The simulator listens on `127.0.0.1` only, refuses requests whose `Host` isn't localhost
(DNS rebinding) or whose `Origin` is another site (a web page you visit can't poke it), caps body
sizes, and serves the page with a strict Content-Security-Policy. It has no authentication, so don't
use `-allow-lan` on an untrusted network.

## Files

`virtualmask/` (device model, HTTP server, `web/` UI) · `cmd/virtualmask/` (launcher) ·
`mask/virtual.go` (client transport) · small edits in `mask/mask.go` and `main.go` (`-virtual` flag).
