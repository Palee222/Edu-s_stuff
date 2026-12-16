For DJESTHESIA, I’d have the live controller send low-latency selection/trigger commands for preloaded sequences rather than send GIF frames in real time. There’s a limit of 20 DIY slots, and the mask controls playback timing; the playlist command doesn’t preserve GIF frame delays or loop settings. Those limitations are described in README.md.

Your project already has the core playback path: PlayGIFFromFile uploads GIF frames to DIY slots, and PlayDIYSequence tells the mask to play slots that are already stored.

For now how to put gifs:

1. Reserve slot ranges for your clips. There are only 20 slots total, and uploads overwrite the chosen slots.
2. Load each GIF before the set. The current animation "<gif>" <first-slot> command uploads the frames and immediately plays them. To make setup upload-only, split that function into a preload step that returns the slot list, then call PlayDIYSequence only when you want to test or trigger it.
3. Map live cues to slot lists. For example, an "intro" cue might call mask.PlayDIYSequence([]byte{1, 2, 3, 4}). The existing diy <number> command selects a single slot; it doesn’t trigger a multi-frame sequence.
4. Connect DJESTHESIA to a cue receiver in the Go app—using whatever control interface DJESTHESIA supports—and have each incoming cue call PlayDIYSequence. The project doesn’t currently include that external-control receiver.

That sends playlist commands instead of GIF frames during the set. The sequence can use up to 20 slots; the mask controls playback timing, so this won’t preserve GIF frame delays or loop settings. Those are device-side limitations, as noted in README.md.

**Last resort:**
- To remove the arrow even during uploads, you’d need mask firmware support or a documented command that suppresses it. If the official app behaves differently, compare its behavior on your own mask and check whether it uses a different transfer or playback method. If the firmware offers no such option, a different BLE library or language won’t solve it; a programmable mask with a documented streaming interface may be the better hardware choice.

