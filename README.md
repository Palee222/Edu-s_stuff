Next semester project plan -> a recipe app from the own products of Mercadona, I have a seen a lot of videos but here is no one single place for stuff made out of Hacendado stuff
  - only recipes made out of Hacendado products
  - Based on what you have it can give recommendations
    - based on what you want and it can give what else do you need to buy
    - or event if you dont know what you want, you just type or scan in your Hacendado stuff at home and gives recommendations based on that
  - Plus, maybe if the food works out, I can extend these out for the rest of the categories
    - like makeup tutorials for mercada products
   
  - They dont have this currently but they have a youtube chanel
    - They put their recepts here but it wuld be great if there could be something written and integrated to their website
    - I don't think many people know of this channel
    - and as far as I know spanish people everyone like their own or at least their family's recipe
    - So it would be nice that you also could add your own recipes from Hacendado stuff
   

**Todo:**  
1. even connect it to other software, like touchdesigner
  - microphone rythm option (according to user manual)
    - it can recognize other external sounds to control the lighting effect of the mask
   
  - gesture settings (info from user manual)
    - switch animations through gesture sensing
    - set switch of the gesture to change the face, content to be played, way of loop playback
2. use with more complex photos or gifs

# mask-go

Features:
- Connection with mask over BLE (using tinygo.org/x/bluetooth)
- Controlling the mask remotely (Brightness, Static image, Anmination, Text speed, Text color)
- Uploading/showing text on the mask

![](image.png)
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
| `text3 <message>` | Displays your message, e.g. `text3 Hello mask`. |
| `photo <path>` | Uploads an image file, e.g. `photo photosforuse/image.png`. Quote paths containing spaces. |
| `animation <path>` | Plays an animated GIF from a file, e.g. `animation photosforuse/mask-test-moving-bars.gif`. |
| `clearphoto` | Uploads a blank image to clear the currently uploaded image on the mask. |
| `removephoto <path>` | Deletes the specified local image file after checking that it is a supported image. |
| `exit` | Disconnects and quits. |
| `animation <path>` | It composes GIF frames, converts them to the mask’s format, sends them sequentially, and follows the GIF’s timing and loop settings. Playback blocks until the GIF finishes; press Ctrl+C to stop one that loops forever. |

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

## Animated GIF criteria

Use:

```text
animation photosforuse/mask-test-moving-bars.gif
```

For GIF animation:

- Each frame is composited and converted using the same 16-pixel-high and 4998-column limit.
- Each frame is sent as a separate mask image.
- Frame timing comes from GIF delay values.
- Missing or zero-delay frames use a **100 ms** default.
- GIF loop settings are respected.
- GIFs without a loop limit play indefinitely until interrupted.
- The display blocks until playback finishes.

This behavior is implemented in `mask/animation.go`.


**If you need to install go:**

    https://go.dev/dl/

### Animation sizing and text upload

GIF playback caps `moving-bars` animations at 64 columns and `moving-signal` at 128 columns when the filename includes those identifiers; other animations default to 128 columns. The frame height is proportionally scaled and the mask display remains 16 pixels high after image encoding.

Text rendering uses the bundled Noto Sans font (embedded at build time), avoiding runtime font-discovery failures and diagnostic PNG files being written into the working directory. Text uploads report errors and time out if the mask does not confirm completion.

For a smoother starting point, use a 64–128-column GIF with roughly 250–350 ms per frame.

| GIF | Current size | App limit | Result |
|---|---:|---:|---|
| `mask-test-heart-blink.gif` | 16 × 16 | 128 columns | Within limit |
| `mask-test-moving-bars.gif` | 64 × 16 | 64 columns for `moving-bars` | At limit |
| `mask-test-moving-bars-valid.gif` | 64 × 16 | 64 columns for `moving-bars` | At limit |
| `mask-test-moving-signal.gif` | 128 × 16 | 128 columns | At limit |

- compressed file size isn’t the main Bluetooth constraint. 
- The app decodes the GIF and uploads each frame as mask data. 
- The current frame widths correspond to about **80 bytes** for the heart, **320 bytes** for either bars GIF, and **640 bytes** for the signal GIF.

- The arrow is **not part of these GIFs**, and resizing won’t reliably remove it. 
- The `animation uploader` sends every frame to the mask over Bluetooth, waiting for acknowledgements. 
- The arrow is likely the mask’s own transfer indicator, which can reappear while frames are being uploaded. 
- The repository has no command to hide that indicator. For a performance where the arrow must not appear, use an animation already stored on the mask, if available; otherwise, hiding it would require a mask feature or firmware/protocol change.

The connection used in the app:
It uses **Bluetooth** (Bluetooth Low Energy). Shining Mask is the companion app for LED display masks. It's an app to control an LED display mask. The app's instructions have you turn on Bluetooth and connect to the mask. Pictures you take or import are uploaded to the mask from your phone.

The animations and images are small, low-resolution frames made for the mask's LED matrix, so a short-range Bluetooth link can transfer them quickly. That's why it feels smooth.

Security is weak, though. The app encrypts the connection with AES-128, but it uses a fixed key that's publicly available on GitHub, so anyone's app could control any mask within Bluetooth range.
