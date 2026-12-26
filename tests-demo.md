## Physical-mask test guide
### In this demo guide you should get the idea of how the mask works

- I could only solve the gif upload for pre uploads to the DIY slots
- I tried using the live upload but that would need firmware access due to bluetooth connection capabilities
- and you would need someone who is smarter than I am
- you can only upload the sequence of gif into that 20 slot, like depending on the size gif if it may take 5 or 10 slots you can only upload a few

### 1. Prepare

1. Charge and turn on the mask. Enable Bluetooth on your computer, keep the mask nearby, and disconnect it from the phone app or any other controller.
2. In a terminal, go to the project directory and run the local checks:

   ```sh
   go test ./...
   go build ./...
   ```

   These don’t need the mask. The existing Go tests passed when I ran `go test ./...`. They cover command helpers and local file removal in `main_test.go`, image conversion in `image_test.go`, GIF frame handling in `animation_test.go`, and protocol packet construction in `protocol_test.go`.

3. Before testing GIFs, decide which DIY slots you’re willing to overwrite. Slots are numbered 1–20; a GIF uses consecutive slots.

### 2. Connect

Run:

```sh
go run .
```

Wait for the program to find a device whose name starts with `MASK` and connect before entering commands.

| ID | Test | Steps | Expected result |
|---|---|---|---|
| BLE-01 | Initial connection | Start the program as above. | The mask is discovered, connected, and the program reaches its command prompt without an error. |
| BLE-02 | Reconnect command | Enter `connect`. | The program scans for and connects to the mask again. |
| BLE-03 | Disconnect | Enter `exit`. | The program disconnects and exits. |

### 3. Test display controls

Enter these commands at the program prompt, observing the mask after each:

| ID | Test | Commands | Expected result |
|---|---|---|---|
| MODE-01 | Steady modes | `mode 1`, then `mode 5` | The display is steady in both modes. |
| MODE-02 | Blink and scroll | `mode 2`, `mode 3`, `mode 4` | The display blinks, then scrolls in opposite directions. |
| MODE-03 | Automatic mode cycle | `allmode` | Modes 1–4 each display for about five seconds. |
| LIGHT-01 | Brightness range | `light 0`, `light 128`, `light 255` | Brightness changes from minimum/off through an intermediate setting to maximum. |
| IMAGE-01 | Built-in image | `image <valid-number>` | A built-in image appears. Use a number supported by your mask; the valid values are device/firmware-specific. |

Replace placeholders such as `<valid-number>` with real values; don’t type the angle brackets.

### 4. Test text

| ID | Test | Commands | Expected result |
|---|---|---|---|
| TEXT-01 | Custom text | `text3 HELLO MASK` | The message is uploaded and appears on the mask. |
| TEXT-02 | Built-in patterns | `text`, then `text2` | Each test pattern is uploaded and displayed. |
| TEXT-03 | Text speed | `text3 SPEED TEST`, `mode 3`, `speed 0`, then `speed 255` | Text scrolls, and the speed settings produce observably different behavior. The exact speed mapping is firmware-defined. |
| TEXT-04 | Text colors | `fg #FF0000`, `bg #000000`, `text3 RED TEXT`, then `color 0` and `color 7` | Color commands are accepted and the resulting text can be observed. Exact color-mode effects are firmware-defined. |

Uploads can show a transfer indicator while data is being sent. That is different from animation playback, which uses images already stored in the mask.

### 5. Test still images

| ID | Test | Command | Expected result |
|---|---|---|---|
| PHOTO-01 | PNG upload | `photo "photosforuse/mask-test-smiley.png"` | The converted image appears in steady mode. |
| PHOTO-02 | JPEG upload | `photo "<path-to-your-jpeg>"` | Your JPEG is converted and displayed. Supply a real `.jpg` or `.jpeg` file; the project has no JPEG fixture. |
| PHOTO-03 | GIF as a still | `photo "photosforuse/mask-test-heart-blink.gif"` | The GIF’s first frame appears as a still image; `photo` does not play GIF animation. |
| PHOTO-04 | Clear displayed image | `clearphoto` | A blank image replaces the current uploaded image. This does not erase DIY slots. |

### 6. Test GIF slots and playback

First choose a GIF and count its frames so you know how many consecutive free slots it needs. Its last slot must be 20 or lower.

| ID | Test | Steps | Expected result |
|---|---|---|---|
| GIF-01 | Preload only | `preload "photosforuse/mask-test-heart-blink.gif" <first-free-slot>` | The terminal reports the slots used after upload acknowledgements. The frames are stored, but playback does not start. |
| DIY-01 | Show one stored frame | `diy <one-of-the-reported-slots>` | The mask shows the image in that slot. |
| GIF-02 | Play stored sequence | `playseq <slot-1> <slot-2> ...` using the slots reported above, in order | The mask plays those stored images in order. |
| GIF-03 | Preload and play | `animation "photosforuse/mask-test-heart-blink.gif" <another-free-first-slot>` | The frames upload and the mask is asked to play them. This overwrites the selected slot range. |

The playlist command does not preserve GIF frame delays or loop settings; the mask firmware controls playback cadence and looping. Only use slots you’re prepared to overwrite, and only play slots that contain images.

### 7. Test local file deletion safely

`removephoto` deletes a **local file**, not an image stored on the mask. Make a disposable copy first, then test:

```text
removephoto "<path-to-the-disposable-copy>"
```

Verify the copy is gone and the original remains. The standalone option `go run . -remove-photo "<path-to-the-disposable-copy>"` is also local-only and does not connect to the mask.

### 8. Test music reactability on the virtual mask

Terminal 1 starts the virtual mask UI:

```sh
go run ./cmd/virtualmask
```

Terminal 2 connects the normal program to the virtual mask:

```sh
go run . -virtual
```

Enter `music 0` through `music 4` while playing speech or a tone near the computer microphone.
The browser should show changing frequency bands for each mode and report the active mode in
**Mask state**. Enter `music stop` and confirm the bands disappear.

Automated Go coverage checks silence, a 440 Hz tone, AES packet encoding, virtual-device state,
and the virtual HTTP client. Visual sensitivity and mode appearance still need comparison with
the physical mask.

### What can’t currently be tested on the mask

`go run . -draw -text "TEST"` renders text locally but does not connect to or display on the mask. AES helpers and some drawing logic also have no dedicated automated tests. TouchDesigner/external live control, gesture control, and live GIF-frame streaming are not implemented. Microphone capture and audio-frame encoding are available with `music <mode>`, but have not been tested with a physical mask.

for photo_01 I get the smiley only to the corner of the mask. I would like it on the middle. Also, an X and an ok handsign flashes up in 10 second intervals. Then the mask glitches and puts on different pre uploaded photos.

## music test
Beat-driven DIY frame test checklist
1. Prepare the mask
 Connect the mask and confirm it is powered on.
 Prepare a folder containing two or three distinct still images so frame changes are easy to see.
 Start the program with go run . and wait for it to connect.
 Load the images into DIY slots, for example:
djmode "/path/to/test-images" 1
With exactly two still images, they should be assigned to slots 1 and 2.
 Verify each image displays using diy 1 and diy 2.
2. Check beat switching
 Enter music beat 1 2 (or include more loaded slots).
 Confirm slot 1 appears immediately.
 Play music with a clear bass beat near the computer’s default microphone. Confirm the display advances to slot 2, then cycles back to slot 1 on a later beat.
 Pause the music. The display should stop advancing; silence should not cause repeated changes.
 Try a treble-heavy sound with little bass. It should generally trigger less reliably than clear bass hits.
 Enter music stop. Confirm switching stops, then try music beat 1 2 again to verify capture can restart.
3. Check the built-in visualizer separately
 Try music 0, then music stop; repeat for modes 1 through 4.
 On a physical mask, mode 4 should render horizontal bars. The built-in visualizer is separate from uploaded DIY images and does not play photos or GIFs