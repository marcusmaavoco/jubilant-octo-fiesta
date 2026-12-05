<p align="center">
  <img src="assets/icon.png" width="128" height="128" alt="">
</p>

<h1 align="center">jubilant-octo-fiesta</h1>

<p align="center">
  A portable, single-file launcher for <a href="https://bolt.adamcake.com">Bolt</a> and <a href="https://runelite.net">RuneLite</a> on Windows.<br>
  One <code>.exe</code>, no installer. Nothing is written outside its own folder.
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download the latest release</b></a>
</p>

---

## What it does

Put `jubilant-octo-fiesta.exe` in a folder of its own and run it. It:

1. **Checks its folder.** It won't run from inside a zip, directly in Desktop or Downloads, or anywhere that needs administrator rights, so your files don't end up scattered.
2. **Sets up Java.** A trimmed Java 17 runtime ([Eclipse Temurin](https://adoptium.net)) is built into the `.exe`. If Java 17 or newer is already installed, it asks once which one to use.
3. **Downloads Bolt and RuneLite.** On first run it fetches the official Bolt Windows build and the RuneLite launcher. After that it starts straight away.
4. **Starts Bolt.** On first run, Bolt is set to close after launching the game and to use the downloaded RuneLite. Settings you change later are kept.
5. **Waits in the tray.** Once the game is running, the launcher's window hides next to the clock. Click the icon to open it again.

Everything — Bolt's settings and login, RuneLite's profiles and plugins, the game cache — is kept in a hidden `.appdata` folder next to the `.exe`. Copy the folder to a USB stick or another PC and it carries on where you left off.

## Using it

| | |
|---|---|
| **Start** | Double-click `jubilant-octo-fiesta.exe`. |
| **Hide** | Minimize the window: it goes to the tray, not the taskbar. |
| **Open again** | Click the octopus icon in the tray. On Windows 11 it may be under the **^** arrow at first. |
| **Quit** | Close the window, or right-click the tray icon → **Quit**. This also closes Bolt, RuneLite and the game, so it asks first. |
| **Close automatically** | When you close the game and Bolt, the launcher closes too. |

### Choosing Java again

The Java choice is asked only once. To be asked again, delete `.appdata\jubilant-octo-fiesta.json`.

### Moving or removing it

To move it, move the whole folder, `.exe` and hidden `.appdata` together. To remove it, delete the folder. Nothing is left in the registry, AppData or your user folder.

> `.appdata` is hidden. To see it in File Explorer, turn on **View → Show → Hidden items**.

## Requirements

- Windows 10 or 11, 64-bit
- An internet connection on first run, to download Bolt (about 150 MB) and the RuneLite launcher, which then fetches the RuneLite client as usual

## FAQ

**Windows SmartScreen says it "protected your PC".**
The `.exe` isn't code-signed, so Windows warns about it. Click **More info → Run anyway**. Each release comes with a `.sha256` file so you can check the download is intact:

```powershell
Get-FileHash .\jubilant-octo-fiesta.exe -Algorithm SHA256
```

**Is Bolt or RuneLite modified?**
No. The official builds are downloaded as they are. The launcher only writes Bolt's default settings file on first run, and points Windows' per-user folders at `.appdata` when it starts Bolt.

**Does it update Bolt and RuneLite?**
RuneLite updates itself as usual. Bolt is downloaded once; to get a newer Bolt, delete `.appdata\bolt` and start the launcher.

**Where are logs and screenshots?**
Inside `.appdata`, where Bolt and RuneLite would normally use `%APPDATA%`, `%LOCALAPPDATA%` and your user folder: for example `.appdata\.runelite` for RuneLite.

## Building

The launcher is written in Go and cross-compiled on Linux. `make-jre.sh` downloads Temurin 17 for Windows and Linux, checks them against Adoptium's SHA-256 sums, and builds the trimmed runtime with `jlink`.

```bash
scripts/make-jre.sh                 # builds jre/ (first time, or after changing the Java version)
VERSION=v1.2.3 scripts/build.sh     # tests, then builds dist/jubilant-octo-fiesta.exe
```

Requires Go (see `launcher/go.mod`), `curl`, `zip` and `unzip`. The icon is generated from `assets/icon.svg`.

Every push to `main` is built by GitHub Actions. Pushing a tag like `v1.2.3` also publishes a release with the `.exe` and its checksum.

| Path | |
|---|---|
| `launcher/` | The launcher: window and tray (`gui_windows.go`, `tray_windows.go`), setup and downloads (`setup.go`), folder checks (`preflight.go`), session tracking (`session_windows.go`) |
| `scripts/` | `make-jre.sh` builds the Java runtime, `build.sh` builds the `.exe` |
| `assets/` | The icon |

## Credits

- [Bolt](https://github.com/Adamcake/Bolt) by Adamcake: the third-party launcher this starts
- [RuneLite](https://github.com/runelite/runelite): the client Bolt launches
- [Eclipse Temurin](https://adoptium.net): the bundled Java runtime (GPLv2 with Classpath Exception; its notices are in `.appdata\jre\legal`)
- [go-winres](https://github.com/tc-hib/go-winres): builds the icon and version info into the `.exe`

## License

[MIT](LICENSE). The bundled Java runtime keeps its own licence (see Credits).

This is an unofficial project, not affiliated with Jagex, Bolt or RuneLite. RuneScape and Old School RuneScape are trademarks of Jagex Ltd.
