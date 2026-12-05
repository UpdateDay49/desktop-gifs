# YouTube Desktop GIF

A Chrome MV3 extension and local Go bridge for selecting a GIF in YouTube's
native Android Tenor picker from the desktop video page. The bridge mirrors the
Android screen in the extension popup and sends screen taps/search/scroll input
over ADB. It serializes requests, wakes an emulator through configured
commands, and optionally stops an emulator it started after an idle period.











## Recommended emulator setup

- **Linux:** Waydroid is the native option. Its documentation supports ADB over
  `adb connect <device-ip>:5555`.
- **Windows:** BlueStacks is a Windows desktop option with ADB support. The
  ADB endpoint and executable paths vary by installation, so configure them.
- **Cross-platform alternative:** Android Studio's AVD emulator runs on both
  Windows and Linux and uses the same ADB interface. It is a useful baseline
  when you need one emulator type on both systems.

The mirror uses YouTube's own Tenor picker, so it needs no Tenor API key and
does not scrape Tenor's website. The official Tenor API requires a key and
stopped accepting new API clients in January 2026. The bridge is emulator-neutral
after ADB is connected. Waydroid has default start/stop commands; BlueStacks
uses configured command argument arrays. Do not assume Play Integrity or
YouTube GIF-comment availability: emulator images, Google Play certification,
account rollout, and YouTube UI changes can affect the flow.

## Run the bridge

Install Go and Android platform-tools (`adb`), then:

1. Copy `config.example.json` to `config.json`.
2. Replace `api_key` with a unique random value of at least 24 characters.
3. Configure the emulator and ADB settings below.
4. Run `go run ./cmd/bridge -config config.json`.

The server binds to loopback only (`127.0.0.1:8765`). The API key is required
for posting requests. The example configuration is intentionally ignored by
Git after it is copied to `config.json`.

### Waydroid on Linux

Read the Android IP address from **Settings → About**, then set:

```json
{
  "adapter": "waydroid",
  "adb_path": "adb",
  "adb_connect": "DEVICE_IP:5555",
  "adb_serial": "DEVICE_IP:5555"
}
```

Replace `DEVICE_IP` with the address shown inside Waydroid. If ADB already
lists the device, `adb_connect` may be left blank. On first connection, open
Waydroid and approve the Android debugging authorization prompt; `adb devices`
must show the serial as `device`, not `unauthorized` or `offline`. The default
wake and idle stop commands use the `waydroid` CLI.

### BlueStacks on Windows

Enable ADB in BlueStacks settings. Set `adb_path` to its ADB executable (or
`adb` if Android platform-tools is on `PATH`), set `adb_serial` to the device
shown by `adb devices`, and set `adb_connect` if the device requires an ADB
TCP endpoint. Set its detached `launch_command` and the vendor-supported quit command in
`stop_commands`, for example:

```json
{
  "adapter": "bluestacks",
  "adb_path": "C:\\path\\to\\adb.exe",
  "adb_serial": "127.0.0.1:5555",
  "launch_command": ["C:\\path\\to\\BlueStacksPlayer.exe", "--your-instance"],
  "stop_commands": [["C:\\path\\to\\BlueStacksPlayer.exe", "--your-quit-arguments"]]
}
```

Use the executable and arguments supported by your installed BlueStacks
version. Commands are executed directly (not through a shell). `stop_commands`
only run after the bridge launched the emulator; an emulator that was already
running is left alone.

## Install the Chrome extension

1. Open `chrome://extensions` and enable **Developer mode**.
2. Choose **Load unpacked** and select this project's `extension` directory.
3. Open the extension's **Details → Extension options**.
4. Set the bridge URL and the same API key as `config.json`.
5. Open a YouTube video and click **GIF**.

The popup shows the actual Android YouTube picker. Use **Search Tenor**, click a
GIF in the mirrored screen, and then choose **Post GIF** with optional comment
text. **More GIFs** scrolls the Android picker; **Refresh screen** fetches a new
frame. The UI session expires after ten minutes.

The bridge returns explicit errors if the emulator, ADB, app UI, or submission
step fails. It does not switch accounts automatically; when the active account
has no GIF button, the extension reports `no_gif_access`.

## Current constraints

- YouTube's Android UI is not a stable automation API. Button labels and GIF
  picker accessibility nodes can vary by app version, language, and account.
- The extension mirrors the full Android screen rather than rendering a
  separate desktop grid; the emulator must have the YouTube app installed and
  signed in for posting.
- Text entry currently accepts printable ASCII only; ADB's virtual-keyboard
  input cannot reliably synthesize arbitrary Unicode.
- The bridge detects a selected GIF when the Android **Post** action becomes
  enabled, and detects submission by observing it disappear. The extension
  does not currently refresh desktop comments automatically; refresh the
  YouTube page to see the new comment. Validate against your installed
  YouTube version before relying on it.
- The implementation does not guarantee Play Integrity, Google account
  certification, or access to GIF comments.
