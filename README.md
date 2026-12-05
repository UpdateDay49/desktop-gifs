# YouTube Desktop GIF

Send a GIF comment from YouTube desktop using the real YouTube app in an
Android emulator. Sign in to the same YouTube account in the emulator first.
The picker shown on desktop is mirrored from Android, so no Tenor API key or
manual ADB setup is needed.

## Quick start

1. Install Go and Android Studio, then create and start an Android emulator.
   Install YouTube in it and sign in to the account you use on desktop.
2. From this folder, start the bridge:

   ```sh
   go run ./cmd/bridge
   ```

   No config file or API key is needed. The bridge finds Android Studio's ADB
   automatically and uses the only connected emulator. Keep this terminal open.
   Visit [http://127.0.0.1:8765/](http://127.0.0.1:8765/) to confirm it is running.
3. In Chrome, open `chrome://extensions`, turn on **Developer mode**, choose
   **Load unpacked**, and select the `extension/` folder inside the project.
   Select the folder that directly contains `manifest.json`, `background.js`,
   and `content.js`—not the project root and not an individual file. If Chrome
   says the manifest is missing, check that you selected this inner folder.
   After loading, click the extension's **Reload** button and refresh the
   YouTube video tab when you update the extension.
4. Open a YouTube video or Short, click **GIF**, search, select a GIF in the
   mirrored screen, and click **Post GIF**.

### Reconnect Waydroid

Start Waydroid, then run these commands on the Linux host:

```sh
adb connect "$(waydroid status | awk '/^IP address:/ {print $3}'):5555"
adb devices
adb reverse tcp:8765 tcp:8765
```

Confirm `adb devices` shows Waydroid as `device`. If it shows `unauthorized`,
approve the Android debugging prompt, then run the commands again. Keep the
bridge running; the `adb reverse` command lets Waydroid's browser open
`http://127.0.0.1:8765/`.

If ADB sees more than one device, disconnect the extra device or create
`config.json` from [config.example.json](./config.example.json) and set
`adb_serial`. If you already have Android platform-tools installed somewhere
unusual, set `adb_path` in that same optional config.

## Notes

- The emulator must stay running and signed in; the bridge does not install
  YouTube, sign in, or switch accounts.
- YouTube may not offer GIF comments to every account, and its Android UI can
  change. A missing GIF button or failed submission is reported by the
  extension.
- The picker mirrors the Android screen. Choose **More GIFs** to scroll and
  **Refresh screen** to update it.
- The bridge listens only on `127.0.0.1`. Its default mode accepts requests
  only from this extension. You may set an API key in optional `config.json`
  for command-line clients.
- Desktop comments may need a page refresh to appear.
