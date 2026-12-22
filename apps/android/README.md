# HHF Portfolio for Android

The Android app is the tracker's own web client in a web view, in front of one
of two servers:

| Mode | What runs where | Where the record is |
|---|---|---|
| **On this phone** (the default) | The app carries the real `hhf` binary and runs it as a child process, bound to `127.0.0.1`. | In the app's private storage on the phone. |
| **Connect to a server** | An `hhf serve` you run on another machine. The phone opens it, as a browser would. | On that server. Nothing is kept on the phone. |

Either way the page is the same web client the server always serves, so the
app has nothing of the tracker in it to fall behind. It adds only what a web
view lacks: a file picker for imports, Downloads for exports and backups, a
PDF viewer for the investor guide, and the phone's browser for links that lead
away.

It needs Android 10 or later. The APK with the tracker inside is for 64-bit
ARM phones, which is nearly every phone sold since 2017: Android will not
install an APK whose only native code is for another processor. For anything
else, build the thin client (`-PhhfServer=false`), which has no native code,
installs anywhere, and offers *Connect to a server* alone.

## Building

You need a JDK (17 or later), the Android SDK (platform 35 and build-tools
34.0.0, which this version of the Android Gradle plugin uses), and Go (the
version `go.mod` names) on your `PATH`. Tell Gradle where the SDK is with
`ANDROID_HOME`, or a `local.properties` here containing
`sdk.dir=/path/to/android-sdk`; that file is not committed.

All commands run in `apps/android`.

```bash
./gradlew :core:test                        # everything the app decides, on the JVM
./gradlew :app:lintDebug                    # lint; any finding fails the build
./gradlew :app:assembleDebug                # app/build/outputs/apk/debug/app-debug.apk
./gradlew :app:assembleRelease              # app/build/outputs/apk/release/app-release-unsigned.apk
node --test app/src/test/js/hhf-bridge.test.mjs   # the page's side of the bridge (needs Node)
```

The Gradle build cross-compiles the server itself, from this repository, before
anything else (`buildHhfServer-arm64-v8a`):

```bash
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X main.version=<versionName>" \
  -o apps/android/app/src/main/jniLibs/arm64-v8a/libhhf.so ./cmd/hhf
```

It is named `lib*.so`, and packaged so that Android extracts it to a file when
the app is installed (`useLegacyPackaging`), because the native library
directory is the one place Android lets an app keep a file it may execute.
`jniLibs/` is ignored by git.

| Switch | What it does |
|---|---|
| `-PhhfServer=false` | A thin-client APK: no Go needed, no server inside, "Connect to a server" only. Also skips the contract test in `:core`. |
| `-PhhfServerAbis=arm64-v8a,x86_64` | Also builds a server for the x86_64 emulator. Go has no cgo-free `android/amd64` port, so that one is a static `linux/amd64` binary. Default: `arm64-v8a`. |
| `-PhhfGo=/path/to/go` | The `go` command, if it is not on `PATH`. |
| `-PhhfVersionName=1.2.3` | The version, of the APK and of the server in it. Default `0.1.0`, from `version.gradle.kts`. |
| `-PhhfVersionCode=N` | Android's version code. Left out, it is worked out from the name (`1.2.3` → `1002003`). |
| `-PcoreOnly` | Leaves `:app` out, for running `:core:test` on a machine with no Android SDK. |

### Signing a release

`assembleRelease` produces an **unsigned** APK unless it is handed a keystore,
through the environment or Gradle properties. No keystore is created or kept
in the repository.

| Environment | Gradle property | |
|---|---|---|
| `ANDROID_KEYSTORE` | `-PhhfKeystore` | Path to the keystore. Signing is on when this is set. |
| `ANDROID_KEYSTORE_PASSWORD` | `-PhhfKeystorePassword` | |
| `ANDROID_KEY_ALIAS` | `-PhhfKeyAlias` | `hhf` if not given. |
| `ANDROID_KEY_PASSWORD` | `-PhhfKeyPassword` | The keystore's password if not given. |

An unsigned APK does not install; sign it with `apksigner` from the SDK's
build-tools. Use the same key for every release, or a new version will not
install over the last. Debug builds are signed with the machine's debug key.

## How the two modes work

**On this phone.** `ServerService`, a foreground service, starts
`libhhf.so serve --host 127.0.0.1 --port <port> --data <files>/hhf.json` and
keeps it running for as long as the app is open; it stops when you leave the
app with Back or swipe it away. The environment carries what the server
cannot find out on Android:

- `HHF_PASSWORD` — a secret of 32 random bytes the app makes on first run and
  keeps in its private files. Nobody types it. It is there because every app
  on the phone can reach `127.0.0.1`.
- `HHF_DNS` — the DNS servers of the network the phone is on. Go cannot find
  them on Android. The server reads this once, at its start, so when the phone
  moves to a network with other servers the app restarts it (a second or so).
- `HOME`, `TMPDIR` — the app's own directories.
- `SSL_CERT_DIR` — where Android keeps its trusted certificate authorities,
  for fetching prices over https.

The server's first line of output says where it is listening, and the app
opens exactly that origin once `/api/health` answers. The port is 8127
whenever it is free, else the next free one up to 8136, else whatever the
system gives: a stable port keeps the web view's saved state (local storage,
the service worker), which belongs to an origin, port included.

Because the app chose the password, it also makes the session cookie the
server's own sign-in would set — `hhf_session`, HMAC-SHA256 of
`hhf-session-v1` keyed by the password — and puts it in the web view before
the first page loads. No sign-in screen is shown.

**Connect to a server.** In the app's settings, pick *Connect to a server* and
type its address. `192.168.1.20` or `nas` means `http://…:8127` on your own
network; `hhf.example.com` means `https://`. The address is saved only once
`/api/health` there answers as an HHF server. The server asks for its password
in its own sign-in page; the app keeps out of it.

Plain `http://` is accepted only for an address on your own network — loopback,
the private and link-local ranges, `100.64.0.0/10`, a single-label name, or one
ending in `.local`, `.lan`, `.home.arpa` or `.internal` — where the password
crosses that network in the clear, as it does from a browser. Anywhere else the
app insists on `https://`, with a certificate the phone already trusts; one it
does not trust is refused, not clicked through.

**Settings** are behind *App and server settings* on the tracker's own Settings page (which calls
`HHFAndroid.openSettings()`), behind the button on the screen shown when a
server cannot be reached, and behind a long press on the app's icon, which
works whatever the page shows.

## Where your record lives, and backing it up

On this phone, the record is one file in the app's private storage, which no
other app can read:

```
/data/user/0/com.hhf.portfolio/files/hhf.json        the record
/data/user/0/com.hhf.portfolio/files/hhf.json.bak    the version before the last change
/data/user/0/com.hhf.portfolio/files/session-secret  the server's password
/data/user/0/com.hhf.portfolio/files/logs/server.log what the server has printed
```

**Uninstalling the app, or clearing its storage, deletes the record.** Android's
own backup is switched off for the app (`allowBackup="false"`), so the record
is not copied to a cloud account or to a new phone behind your back either.

To keep a copy, use **Settings › Backup** inside the tracker. The web client
hands the backup to the app (`HHFAndroid.saveFile`), which writes it to
`Downloads/HHF Portfolio/hhf-backup-<date>.json` and shows a notification with
an **Open** button. From there it can go to a computer or a cloud drive like
any other download. **Restore** in the same place takes that file back, on this
phone, a new phone, or a server. CSV exports of transactions, prices and
observations are saved the same way.

Connected to a server, the record and its backups are that server's.

## What the page can ask of the app

A script the app adds to the page before any of the page's own
(`app/src/main/assets/hhf-bridge.js`) defines `HHFAndroid`, on the tracker's
own origin and nowhere else:

| Call | The app |
|---|---|
| `HHFAndroid.saveFile(filename, mimeType, base64)` | writes the file to `Downloads/HHF Portfolio` and says so |
| `HHFAndroid.openFile(filename, mimeType, base64)` | writes it to its cache and opens it in another app (the guide, in a PDF viewer); with no app for the type, saves it to Downloads instead |
| `HHFAndroid.appVersion()` | returns the app's version |
| `HHFAndroid.openSettings()` | opens the app's settings |

`saveFile` and `openFile` return nothing; the app tells the person what
happened. A file name is cleaned of folders and odd characters, and a file
larger than 48 MiB of base64 is refused.

Anything the page offers as an ordinary download instead — a same-origin link
answered with `Content-Disposition: attachment`, or `/guide.pdf`, which a web
view cannot show — is fetched by the app with the session cookie and saved to
Downloads as well. Links to other sites open in the phone's browser.

## Code layout

```
apps/android/
├── version.gradle.kts   the app's version, and the server's with it
├── core/                plain Kotlin, no Android, tested on the JVM:
│                        Origin, Hosts, ServerAddress (what may be opened),
│                        Health, Session (+ SessionSecret), ListeningLine,
│                        PortPolicy, DnsServers, ServerLaunch,
│                        ServerSupervisor (+ RestartPolicy, StaleServers),
│                        NavigationPolicy, Bridge, FileNames, AcceptTypes,
│                        AppConfig
└── app/                 the Android shell around it:
                         MainActivity (the web view), SettingsActivity,
                         ServerService + LocalServer + DnsWatcher,
                         PageBridge + assets/hhf-bridge.js,
                         Downloads, FileOpener, ConfigStore, Screen, HhfApp
```

Anything the app decides lives in `:core` and is tested there; `:app` is the
platform glue. `ServerContractTest` in `:core` is the one test that crosses
into Go: the Gradle build compiles `hhf` for the build machine, and the test
starts it exactly as the app does on a phone — the same command line and
environment, the same supervisor — and checks the first line of output, the
health answer, that the derived cookie opens the API and nothing else does,
that requests naming another host are refused, and that a stop frees the port.

## What has been verified, and what has not

Verified, on a Linux build machine:

- `:core:test` passes, including the contract test against the real server
  built from this repository.
- `:app:lintDebug` passes with warnings treated as errors.
- `:app:assembleDebug` and `:app:assembleRelease` build, and the APK contains
  `lib/arm64-v8a/libhhf.so`; `-PhhfServer=false` builds an APK without it.
- The page's side of the bridge (`hhf-bridge.js`) passes its Node test.

**Not verified: anything on a device.** The app has not been run on a phone or
an emulator. In particular, nobody has yet seen: the arm64 `android` server
start and answer inside the app's sandbox; the web view accept the session
cookie and skip the sign-in; a file land in Downloads or the guide open in a
PDF viewer; the file picker offer CSV files; a restart on a change of network;
the look of the icon, the bars and the settings screen. Every piece that can
run off a phone is tested off a phone, but a first run on a real device should
be treated as the first test of the whole.
