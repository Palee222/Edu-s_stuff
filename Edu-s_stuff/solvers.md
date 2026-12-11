A smooth custom animation requires discovering the mask’s native animation protocol. The current GIF uploader is only a **frame-by-frame workaround**, not a native animation player.

## Step 1: Measure the current implementation

Use this GIF:

```text
animation photosforuse/mask-test-moving-bars.gif
```

Record:

- Frame count
- Frame delay
- Download-arrow duration
- Whether the whole animation pauses during upload
- Whether some frames remain displayed while others are downloading
- Bluetooth RSSI/distance
- Whether macOS or your Go Bluetooth library is the bottleneck

Also run `go run .` with debug logging so upload acknowledgements are visible.

## Step 2: Create a custom animation with mask-friendly constraints

Start with 64–128 columns and 16 rows. Make every frame:

- High contrast
- One or two colors
- 64–128 columns wide
- 16 pixels high
- 250–350 ms per frame
- A minimum of 8–16 frames
- A short loop length

A possible test animation:

```text
photosforuse/custom-logo.gif
```

Avoid photographs and gradients. The mask converts them to `on/off pixels and one averaged color per column`, so they provide poor preview fidelity.

## Step 3: Remove GIF-specific behavior from the experiment

The current code has special filenames:

- `moving-bars` uses 64 columns and 286 ms delays
- `moving-signal` uses 128 columns and 333 ms delays
- Other GIFs use 128 columns and their declared GIF delays

For a test, remove or bypass these filename-dependent overrides in `mask/animation.go`. Your custom animation should use only a normal GIF delay.

A useful test matrix:

| Animation | Width | Frame delay | Expected frames |
|---|---|---|---|
| Logo reveal | 64 | 100 ms | 10 |
| Logo reveal | 64 | 300 ms | 10 |
| Moving pattern | 128 | 100 ms | 16 |
| Moving pattern | 128 | 300 ms | 16 |

This separates protocol speed from frame-encoding speed.

## Step 4: Capture the app’s native static-image transfer

Use an Android phone for the easiest BLE capture:

1. Enable Developer Options.
2. Enable **Bluetooth HCI Snoop Log**.
3. Restart Bluetooth.
4. Use the app to upload one simple 16×16 image.
5. Export the HCI snoop log.
6. Open it in Wireshark.
7. Identify packets to the mask’s `0x9600` characteristic or other characteristics used in `mask/mask.go`.

Repeat with:

- A 16×16 image
- A 64×16 image
- A blank image
- A saved app animation
- A custom animation uploaded through the app

Label every capture with the exact operation performed.

## Step 5: Capture a native app animation

Create or select the simplest app-native animation. In the app:

1. Upload it once.
2. Observe whether the mask keeps it after disconnection.
3. Capture the Bluetooth transfer.
4. Play it, stop it, and repeat it.
5. Capture when switching between images or animations.

The capture should reveal whether the app:

- Uploads every frame once, then instructs the mask to play them
- Stores multiple frames in an internal buffer
- Streams frames repeatedly
- Uses a dedicated animation command
- Uses DIY/image slots
- Uses a loop count or playback duration field

## Step 6: Compare the app packet sequence with this project

The project currently uses:

- `DATS` to begin an image upload
- `DATCPOK` to confirm completion
- `REOK` acknowledgements between packet groups
- `DATSOK` when the mask accepts the upload

Compare this sequence with the app capture.

Look for additional commands such as:

- Animation start
- Animation stop
- Frame count
- Frame delay
- Loop count
- Memory slot
- “Current frame” index
- Frame checksum or total length
- Persistent/storage command

The code in `mask/mask.go` is a good starting point because it already documents the static-upload handshake.

## Step 7: Determine whether native animation data can be reconstructed

If the app uses frame-by-frame image uploads followed by a playback command, implement that command.

If it stores only complete frames, then no native animation protocol has been found; the app is probably using the same general strategy as this project.

If frame data is encrypted, use the project’s AES implementation to decrypt the HCI capture locally. You should only do this with your own device and software.

## Step 8: Implement a native protocol only after the capture is conclusive

Add separate protocol structures for:

```text
Start animation
Add frame
Set frame delay
Set loop count
Commit animation
Start playback
Stop playback
Delete animation
```

Do not add any of these to the code as guesses. One incorrect packet could overwrite the wrong mask memory buffer or make the device appear disconnected.

The implementation should:

- Pre-encode every frame before Bluetooth begins
- Upload the animation package once
- Wait for final confirmation
- Start playback with one command
- Keep the host process idle during playback
- Confirm loop and frame-count limits
- Restore the previous display if playback fails

## Step 9: Add automated protocol tests

Before sending packets to the mask, test:

- Frame count
- Frame dimensions
- GIF disposal behavior
- GIF loop count
- Delay conversion
- Packet sizes
- Packet ordering
- Timeout handling
- Reconnection recovery
- Cancellation with Ctrl+C
- Decryption of captured packets if applicable

The existing tests in `mask/animation_test.go` are appropriate to extend.

## Step 10: Use this fallback if native storage cannot be reversed

Keep a low-resolution GIF executor, but improve it:

- Upload and cache frames only once
- Precompute encoded frame payloads
- Use a new BLE packet or smaller frame payload if the protocol permits
- Reduce frame width from 128 to 64 where possible
- Prefer 16×16 or 32×16 test frames
- Use 300 ms frame delay initially
- Keep the `image/mode` state stable
- Never upload while a previous acknowledgement is unresolved
- Retry once, not indefinitely

This may reduce flicker but cannot normally remove the mask’s own download indicator.

## The key result to achieve

A successful solution should have the mask receive **one animation package**, store or schedule its frames internally, and receive **one playback command**.

That is the only path likely to produce app-like smooth playback without the download arrow appearing between every frame.

If capture shows that the app only downloads each frame and waits for acknowledgements too, then the app has no fundamentally smoother protocol available; it may simply be faster because it uploads in a more optimized device-specific sequence or because it has already cached those frames in mask memory.