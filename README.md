**What you can do now**
- from terminal run the commands below
- upload gifs and photos from you files through termina
  - for gifs you have to pre upload it to 20 slots
  - live upload would need to be solved in the masks firmware
- text output also
- music reactability

- What can’t currently be tested on the mask
  - go run . -draw -text "TEST" renders text locally but does not connect to or display on the mask. 
  - AES helpers and some drawing logic also have no dedicated automated tests. TouchDesigner/external live control, gesture control, and live GIF-frame streaming are not implemented, so there are no physical-mask test cases for those features yet.


User manual for the app:
- https://manuals.plus/m/13187a437a6b36ff2323073bfb60be0d47040885a6fa76b567a4482a42f3cf41
# mask-go

Features:
- Connection with mask over BLE (using tinygo.org/x/bluetooth)
- Controlling the mask remotely (Brightness, Static image, Anmination, Text speed, Text color)
- Uploading/showing text on the mask

## Usage
To start up and make it connect to mask

    go run .

| Command | What it does |
|---|---|
| `connect` | Connects to the mask again. |
| `allmode` | Cycles through modes 1–4, pausing 5 seconds in each. |
| `mode <number>` | Sets the display mode; see the mode list below. |
| `light <number>` | Sets brightness; accepts a byte value (0–255). |
| `image <number>` | Selects a built-in still image. |
| `diy <number>` | Selects a DIY image slot. |
| `speed <number>` | Sets text speed; accepts 0–255. |
| `color <number>` | Sets the text color mode; documented modes are 0–7. |
| `fg <#RRGGBB>` | Sets the text foreground color, e.g. `fg #FF0000`. |
| `bg <#RRGGBB>` | Sets the text background color, e.g. `bg #000000`. |
| `text` | Uploads a hard-coded test pattern. |
| `text2` | Uploads another hard-coded test image. |
| `text3 <message>` | Displays your message, e.g. `text3 Hello mask`. | Still shows a download arrow when I try to get through the text. Decrease safety maybe.
| `photo <path>` | Uploads an image file, e.g. `photo photosforuse/image.png`. Quote paths containing spaces. |
| `clearphoto` | Uploads a blank image to clear the currently uploaded image on the mask. |
| `removephoto <path>` | Deletes the specified local image file after checking that it is a supported image. |
| `exit` | Disconnects and quits. |
| `preload <path> <first-slot>` | Uploads GIF frames into consecutive DIY slots without playing them; reports the slots used. |
| `playseq <slot> [slot...]` | Plays one or more images already stored in DIY slots, in the order given. |
| `animation <path> <first-slot>` | Preloads GIF frames into consecutive DIY slots, then plays them. Choose a free slot range; those slots are overwritten. |
| `djmode <directory> <first-slot>` | Preloads PNG, JPEG, and GIF files from a directory into consecutive DIY slots for performance-time selection. |
| `dj <asset-name>` | Shows a preloaded DJ item by its filename without the extension; quote names containing spaces. |
| `music <mode>` | Uses the default microphone to drive the mask's built-in audio visualizer (modes 0–4). |
| `music beat <slot> <slot> [slot...]` | Starts on the first preloaded DIY slot, then advances to the next slot on each detected bass beat. |
| `music effect <mode>` | Selects the visualizer effect (0–4) used by `music rhythm`. |
| `music rhythm` | Uses the selected effect to visualize live audio captured by the computer's default microphone. |
| `music list <slot> <slot> [slot...]` | Selects at least two preloaded DIY slots for microphone-rhythm playback. |
| `music microphone` | Advances through the selected music list on detected bass beats from the computer's default microphone. |
| `music stop` | Stops microphone capture and audio-reactive playback. |

### Music-reactive visualization

Connect to a mask that supports audio visualization, then enter `music <mode>` to
capture microphone audio and send live frequency-level frames to the mask. Choose
mode 0–4 to select the mask's built-in visualization style; the available styles
are described in [ble-protocol.md](./ble-protocol.md). The operating system may ask
for microphone permission. Run `music stop` to release the microphone and stop
sending frames. This uses the mask's audio BLE characteristic and does not change
the current image, text, or DJ media commands.

For the manual-style rhythm controls, use `music effect <mode>` to select a
visualizer effect, then `music rhythm` to start live microphone visualization
with that effect. To prepare a list of at least two preloaded DIY slots, enter
`music list <slot> <slot> [slot...]`; start microphone-driven beat switching through
that list with `music microphone`. For example:

```text
music effect 2
music list 1 2 3 4
music microphone
```

`music stop` stops either live visualization or beat switching. The `music
<mode>` and `music beat <slot> <slot> ...` forms remain available as shortcuts.

The built-in 28-band music visualizer is distinct from uploaded content; it
cannot play uploaded photos or GIFs. To switch preloaded DIY frames on detected
bass onsets instead, use `music beat` with at least two valid DIY slots, for
example `music beat 1 2 3 4`. The first slot is displayed immediately, and
subsequent detected beats advance through the list and loop back to its start.
These slots must already be uploaded (for example, using `preload` or `djmode`).
Beat detection runs on the computer's default microphone and switches the mask
to one DIY slot at a time; it does not send GIF frames in real time. Use
`music stop` to stop either microphone-driven mode.

Modes for music:
| Mode | Behavior |
|---|---|
| `0` | Vertical bars: Red in the middle, fading through green and blue to purple at the sides |
| `1` | Vertical bars: Similar color fade, arranged from the middle toward the top and bottom; all bands are used. |
| `2` | Vertical bars: Turquoise in the middle, fading through blue, magenta, and red to yellow at the sides. |
| `3` | Vertical bars: Mode 2’s colors reversed, arranged toward the top and bottom. |
| `4` | Horizontal bars: Light purple in the middle, fading through blues and turquoise to green at the top and bottom. Values above 0xC display as off. |

### Display modes

Enter `mode <number>` at the program prompt:

| Mode | Behavior |
|---|---|
| `1` | Steady display (no scrolling). |
| `2` | Blinks. |
| `3` | Scrolls left. |
| `4` | Scrolls right. |
| `5` | Steady display (same behavior as mode 1). |

The `photo` command reads PNG, JPEG, or GIF files, scales them to 16 pixels high while preserving their aspect ratio, and uploads them over Bluetooth. The mask uses a one-bit on/off value per pixel and one RGB color per vertical column, so the uploaded result is a simplified image rather than a full-color photo. `removephoto` deletes a local source image; `clearphoto` sends a blank image to the mask. The current protocol does not expose a way to delete image data stored in the mask itself.

## Compatible picture formats

The implementation supports **PNG, JPEG/JPG, and GIF** files:

- PNG
- JPEG/JPG
- GIF, but the `photo` command displays only the **first frame**
- BMP, TIFF, SVG, WebP, and similar formats are **not supported** by the current implementation, despite some outdated text in `README.md`.

The format is detected from the file contents rather than only the filename. This is defined by the decoders imported in `mask/image.go`.

## Exact dimensions and scaling

The mask output is always:

- **16 pixels high**
- **Up to 4998 columns wide**
- **One bit per pixel**
- **One RGB color per column**

The source image is resized to exactly 16 pixels high while preserving aspect ratio:

```text
output columns = round(source width × 16 ÷ source height)
```

Additional constraints:

- The result is at least **1 column** wide.
- The result cannot exceed **4998 columns**.
- Images taller than 4998 times their width will be rejected after scaling.
- Both dimensions must be greater than zero.

For example:

| Source size | Output size |
|---|---|
| 1000 × 1000 | 16 × 16 |
| 64 × 16 | 64 × 16 |
| 1920 × 1080 | 28 × 16 |
| 4998 × 16 | 4998 × 16 |
| 5000 × 16 | Rejected |

This behavior is implemented in `mask/image.go`.

## Pixel conversion criteria

The software does not upload true grayscale or full-resolution color:

1. The image is resized using Catmull-Rom resampling.
2. Each pixel is converted to a luminance value:

```text
luminance = (299 × red + 587 × green + 114 × blue) ÷ 1000
```

3. Pixels with luminance **64 or lower** are turned off.
4. Pixels with luminance **65 or higher** are turned on.
5. Pixels are never represented as gray levels.
6. For each column, the displayed RGB color is the average of the red, green, and blue values of its lit pixels.
7. A column with no lit pixels becomes pure black: `RGB(0, 0, 0)`.

For that reason, pictures with strong contrast and simple, bright subjects work much better than detailed photographs or low-contrast images.

## Animated GIFs

Run:

```text
preload "photosforuse/your-animation.gif" <first-slot>
```

The preload command composites each frame, center-crops it to the DIY image aspect ratio, and encodes a 46 × 58 RGB pixel grid for each slot. This slot-specific format differs from the packed bitmap used by the regular `photo` upload. It uploads the frames but does not start playback. DIY slots are numbered 1–20; the GIF must fit from the selected starting slot to slot 20. Existing images in those slots will be overwritten, so choose a range you are willing to replace.

After preloading, use the slots reported by the command to play the sequence, for example:

```text
playseq 1 2 3 4
```

The existing `animation <path> <first-slot>` command still performs both steps: it uploads the GIF and immediately asks the mask to play those slots.

The initial storage step transfers each frame and waits for the mask's upload acknowledgements; the download arrow may appear while this is happening. Once the frames are stored, the mask plays them from its own memory. The Go program does not upload frames or wait for per-frame acknowledgements during playback, which is intended to avoid the transfer arrow while the animation is running.

The native playlist command does not carry GIF frame delays or loop settings. Playback cadence and looping are controlled by the mask firmware, so verify those details on the device. Playback setup returns to the terminal after the mask confirms the playlist command.

This behavior is implemented in `mask/animation.go` and `mask/mask.go`.

### DJ media mode

Put the still images and GIFs for a set in one directory, then run `djmode` with the directory and first DIY slot, for example:

```text
djmode "photosforuse/dj set" 1
```

Files are loaded in filename order. A still image uses one DIY slot; each GIF frame uses one slot. The 20 DIY slots are shared with other preloaded images and animations, so the complete set must fit from the selected starting slot to slot 20. Slots used by this command are overwritten. The command checks the full slot requirement before uploading.

After loading, select any item by its filename without the extension:

```text
dj smile
dj "opening visuals"
```

GIFs play using the mask's built-in sequence playback. To switch visuals during a performance, enter another `dj <asset-name>` command. This is manual selection, not automatic microphone/music-reactive control; playback timing and looping remain firmware-controlled.

The DJ mode commands are implemented in `dj_mode.go` and `mask/dj_media.go`.

**If you need to install go:**

    https://go.dev/dl/

### Text upload

- Text rendering uses the bundled Noto Sans font, avoiding runtime font-discovery failures and diagnostic PNG files being written into the working directory.
- Text uploads report errors and time out if the mask does not confirm completion.

### The connection used in the app:
- It uses **Bluetooth** (Bluetooth Low Energy). Shining Mask is the companion app for LED display masks. It's an app to control an LED display mask. The app's instructions have you turn on Bluetooth and connect to the mask. Pictures you take or import are uploaded to the mask from your phone.

### how to use it
For DJESTHESIA, I’d have the live controller send low-latency selection/trigger commands for preloaded sequences rather than send GIF frames in real time. There’s a limit of 20 DIY slots, and the mask controls playback timing; the playlist command doesn’t preserve GIF frame delays or loop settings. Those limitations are described in README.md.

For now how to put gifs:

1. Reserve slot ranges for your clips. There are only 20 slots total, and uploads overwrite the chosen slots.
2. Load each GIF before the set. The current animation "<gif>" <first-slot> command uploads the frames and immediately plays them. To make setup upload-only, split that function into a preload step that returns the slot list, then call PlayDIYSequence only when you want to test or trigger it.
3. Map live cues to slot lists. For example, an "intro" cue might call mask.PlayDIYSequence([]byte{1, 2, 3, 4}). The existing diy <number> command selects a single slot; it doesn’t trigger a multi-frame sequence.
4. Connect DJESTHESIA to a cue receiver in the Go app—using whatever control interface DJESTHESIA supports—and have each incoming cue call PlayDIYSequence. The project doesn’t currently include that external-control receiver.

That sends playlist commands instead of GIF frames during the set. The sequence can use up to 20 slots; the mask controls playback timing, so this won’t preserve GIF frame delays or loop settings. Those are device-side limitations, as noted in README.md.

## Some other implementations of the mask if you are interested, please review it and let me know what do you need. Without answering ask Valentina, tell me what YOU want.
- https://github.com/BishopFox/shining-mask
- https://github.com/shawnrancatore/shining-mask (WII controller control)
- https://github.com/GoneUp/mask-go (original repo for this one)
- https://github.com/BrickCraftDream/Shining-Mask-stuff.git (technical limitations)


## music reaction thing documentation
- Run djmode "<directory>" <first-slot> to preload PNG/JPEG stills and GIFs into DIY slots, then use dj <asset-name> to switch visuals during the set. 
- It checks slot capacity before uploading and reports each asset’s slots.

## run virtual mask
    go run ./cmd/virtualmask     # opens the mask display in your browser
    go run . -virtual            # your normal program, talking to the virtual mask

Then run `music <0-4>` and play a tone or music near the computer microphone. The browser should
show 28 live frequency bands; use `music stop` to stop capture. Visual patterns and sensitivity are
still assumptions that need comparison with the physical mask. Automated coverage is available with
`go test ./...`.
