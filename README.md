# WM Screen Timer

WM Screen Timer is a stage timer for Windows by Webcast Master. The operator controls the timer from a browser, while the speaker sees large digits and a progress bar on a separate monitor, phone, or tablet. All connected displays show the same timer.

## Quick start

1. Put `WM-Screen-Timer.exe` in a writable folder and launch it. The built executable runs without a Go installation. If you only have the source code, see [Build from source](#build-from-source).
2. Double-click **WM Screen Timer** in the Windows notification area to open the control panel in your browser. If the icon is hidden, expand the notification area.
3. Open **Speaker display** from the control panel or the tray menu. Move the browser window to the speaker's monitor and click **Full screen**.
4. Select a quick preset or set the duration under **Settings**. Open **Controls** and click **Start**.

To make the control panel full screen, click the square corner icon in its header. Click the same button or press Esc to exit. To close the app, choose **Quit** from the tray menu. Tray labels follow the Windows display language, so they may appear in a different language from your browser.

## Timer controls

| Control | What it does |
| --- | --- |
| **Start** | Starts or resumes the timer. After an automatic stop, it starts a fresh run. |
| **Pause** | Pauses the timer and keeps the current reading visible. |
| **Reset** | Restores the original duration. Pause a running timer first. A countdown can be reset as soon as it reaches zero, including while it is counting overtime. |
| **±1 min / ±10 sec** | Moves the end of the current run. Reset restores the original duration. |
| **Quick presets** | Loads a timer mode and duration. Pause the timer before switching presets, then click **Start** to begin. |

The speaker display shows the host computer's clock with seconds before the timer starts and after a reset. A paused or stopped timer keeps its reading visible. If the connection drops, the display replaces the old reading with a connection message.

## Settings

- **Mode and duration.** Countdown runs to zero. Count up runs from zero to the specified duration. Enter a duration as `MM:SS` or `HH:MM:SS`. Pause the timer before changing its mode or base duration.
- **Warning.** Choose the normal color, warning color, and how many seconds before the end the color changes. A threshold of `0` changes the color when time runs out.
- **When time is up.** Choose whether the timer stops or counts overtime. In overtime, the speaker display shows a `+` sign and the digits pulse gently.
- **Sound.** Enable the end-of-timer sound in Settings, then click **Enable sound** on each speaker display that should play it. This plays a test tone. The browser may require another click after a reload.
- **Presets.** Give each preset a name, mode, and duration. Presets appear under **Quick presets** on the Controls tab.

Changes are saved automatically. Press Enter or leave a text or number field to apply its value.

### Interface language

Use the language selector at the top of **Settings** or next to the full-screen button on the speaker display. Your choice applies to both pages in the same browser at the same address. **Automatic** uses the first supported browser language and falls back to English.

The web interface supports Russian, English, Simplified Chinese, Spanish, Hindi, Arabic, French, Portuguese, Bengali, Indonesian, German, and Japanese.

## Connect a phone or tablet

1. Connect the device to a network that can reach the computer running WM Screen Timer.
2. On the computer, open **Network** and select the network interface for that subnet.
3. Choose **Control panel** to operate the timer, or **Speaker display** for a view-only screen on stage.
4. Scan the QR code with the device or open the matching protected link.

The links contain access tokens. Share the control-panel link only with people who should operate the timer. The app uses unencrypted HTTP, so use it on a trusted local network.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| The panel works on the computer but not on a phone | Check the selected interface, Wi-Fi client isolation, and the Windows Firewall rule for the app on the private network. |
| An old QR code no longer works | Open **Network** and scan a fresh code. The IP address or port may have changed. |
| There is no sound | Check that the sound setting is enabled and click **Enable sound** on the speaker display. |
| The application closes immediately | Check that the executable's folder is writable and look for errors in the adjacent `app.log`. |

The local control panel normally opens at `http://127.0.0.1:8090/` and the speaker display at `http://127.0.0.1:8090/screen`. If port `8090` is busy, the app tries `8091` and `8092`. The tray and QR codes use the actual port. Launching the app again under the same Windows account opens the already running timer.

Before a live event, run a short countdown and check the speaker display, warning color, sound, and operator device.

### Move or reset local settings

The executable's folder contains `settings.json` for timer settings and presets, and `network.json` for the selected interface and access token. Copy both files alongside the new executable when moving the app. Old links also require the same IP address and port. Share the executable by itself when distributing it.

To rotate the access token, quit the app, rename `network.json`, and relaunch. The app will generate a new token. Old QR codes, links, and sessions will stop working, and you will need to select the network interface again.

## Build from source

Build for Windows x64 with Go 1.22 or later. The web interface is embedded in the executable. The notification area icon uses Windows PowerShell.

```powershell
go test ./...
go vet ./...
go build -ldflags "-H=windowsgui" -o ./dist/WM-Screen-Timer.exe .
.\dist\WM-Screen-Timer.exe
```

To listen on the local computer only:

```powershell
.\dist\WM-Screen-Timer.exe -listen 127.0.0.1:8090
```

Use `-no-tray` to run without a tray icon. An explicit `-listen` address disables automatic port selection.

Windows icon and version resources are in `timer_windows_amd64.syso`. To regenerate them from the `branding` folder, run:

```powershell
.\make-icon.ps1
windres -F pe-x86-64 -i windows.rc -o ../timer_windows_amd64.syso -O coff
```
