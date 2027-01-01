# Release checklist: Halyard

Halyard is one desktop application, built three ways (Arch, EmberRTOS Desktop which is openSUSE Tumbleweed based, and Windows), released once and whole. No feature ships behind a flag, and nothing is left for a later release.

## 1. Before the tag

1. `main` is the commit you mean to release and the tree is clean.
2. The version is the same in `release-notes/<version>.md`, the package files (`packaging/arch/PKGBUILD` takes `HALYARD_VERSION`, `packaging/rpm/halyard.spec` takes `hver`, `packaging/windows/halyard.nsi` takes `-DVERSION`), and the build command. `internal/brand.Version` is set by `-ldflags`, never edited.
3. The release notes are written for customers. What the proof below did not cover is recorded with the release evidence in the maintainer's own records, never in the public notes.
4. Finished features ship on: read `internal/app/app.go` and the settings defaults in `internal/api/api.go` for any switch that is off.
5. The sign-in client registrations (`HALYARD_GOOGLE_CLIENT_ID`, `HALYARD_GOOGLE_CLIENT_SECRET`, `HALYARD_MS_CLIENT_ID`) are set for the build when they exist. Without a Google client the add account screen walks through an app password, which works with nothing registered.
6. The maintainer's feature list is complete: every row has a passing check.

## 2. Gates on the code

1. `go vet ./... && go test ./...` pass.
2. The lab: `lab/stalwart.sh up`, then `MAIL_LAB_HOST=127.0.0.1 go test ./internal/e2e -run 'TestFeat|TestIMAPLab|TestJMAPLab|TestMCPIMAPLab|TestMCPJMAPLab' -p 1` pass.
3. Live providers pass with a real mailbox each, when the credentials are at hand: `TestGoogleLive`, `TestMCPGoogleLive` and `TestGmailOverIMAPLive` with `HALYARD_LIVE_GOOGLE_TOKEN` and `HALYARD_LIVE_GOOGLE_USER`, and `TestMCPMicrosoftLive` with `HALYARD_LIVE_MS_TOKEN` and `HALYARD_LIVE_MS_USER`. A run that cannot do this says so under `## Not proven`.
4. The browser tests pass: `node ui/test/smoke.mjs <demo build of halyardd>` (`go build -tags demo ./cmd/halyardd`), `node ui/test/features.mjs <halyardd>`, `node ui/test/live_add.mjs <halyardd>` and `node tools/i18n-check.mjs <demo build>`.
5. `COMPLETENESS_DOC=<list> tools/completeness.sh <outdir>` runs all of the above and the list check, and prints COMPLETE.

## 3. Build the four packages (`packaging/build.sh <version> arch|rpm|deb|windows <dir>`, one at a time)

| Target | Build | Gate |
|---|---|---|
| Arch | `makepkg` in an `archlinux` container from the `git archive` tarball | `halyard-<v>-1-x86_64.pkg.tar.zst` exists; `pacman -Qip` shows version and deps; the file list has `usr/bin/halyard`, `usr/bin/halyardd`, `usr/bin/halyardctl`, the desktop file and icons |
| EmberRTOS Desktop (openSUSE Tumbleweed) | `rpmbuild` in a `tumbleweed` container | `halyard-<v>-0.x86_64.rpm` exists; `rpm -qpl` lists the same files; `rpm -qpR` shows the library deps |
| Debian and Ubuntu | `packaging/deb/build-deb.sh` in a `golang` bookworm container with the GTK and WebKit headers | `halyard_<v>_amd64.deb` exists; `dpkg-deb -I` shows version and `Depends`; `dpkg-deb -c` lists the three binaries, the desktop file and icons |
| Windows | `GOOS=windows` Go build, `makensis`, then `packaging/windows/sign.sh` on `halyard.exe`, `halyardd.exe`, `halyardctl.exe` and the installer with the release signing certificate (`SIGN_CERT_PFX_BASE64`, `SIGN_CERT_PASSWORD`) | `halyard-<v>-setup.exe` exists; `packaging/windows/verify-signed.sh` prints `signature ok` for every file against `packaging/windows/trust/halyard-code-signing.pem`; the build and the tag workflow both refuse to produce an unsigned release (`HALYARD_REQUIRE_SIGNING=1`) |

## 3b. The Linux installer (`packaging/install.sh`, attached to every release with its version written in, next to `SHA256SUMS`)

1. `SHA256SUMS` lists the Arch, rpm and deb packages and each checksum matches the file.
2. In a clean container for each family (Arch, Tumbleweed or Fedora, Debian stable, Ubuntu), served the release's files, `curl ... | sh` installs the package, `halyard --version` runs, and a changed byte in the package makes it refuse and install nothing.
3. The README install section names the same one line.

## 4. Proof in a VM (one VM at a time)

Install the package in a fresh VM for each platform and prove, with a screenshot of each:

1. Arch: install the `.pkg.tar.zst`, `xdg-mime query default` reads `halyard.desktop` for every type in `internal/defaultapp` after Settings > Default app > Make Halyard the default now, launch `halyard` from the app menu, the first run screen appears, an IMAP account is added against the lab and mail loads.
2. EmberRTOS Desktop (Tumbleweed): the same with the `.rpm`.
3. Debian stable (13, trixie), a clean VM with a desktop session and no Halyard in it: a changed byte in the package is refused by the one line installer and nothing installs; the one line installs the release and `halyard --version` reads it; removing it and installing by hand with `apt-get install ./halyard_<v>_amd64.deb` works; the app opens to the first run screen, adds an IMAP account against the lab and mail loads; an upgrade over the previous release keeps the account, the settings and the Hearth connection (a fresh `halyardd` on the same data folder still reads the account, the settings and a connected Hearth); Settings > Default app > Make Halyard the default now makes `xdg-mime query default` read `halyard.desktop` for every type in `internal/defaultapp`, and `xdg-settings set default-url-scheme-handler mailto halyard.desktop` makes mailto read it with another mail client installed; `apt-get remove halyard` removes the program, the desktop file, the icons, the update timer and `/usr/share/halyard`, and leaves the person's mail and settings alone.
4. Windows 11: run the installer, the app starts from the Start menu, the first run screen appears, an IMAP account is added and mail loads; `mailto:` is registered under Default apps; Settings > Apps > Default apps lists Halyard with every file type in `internal/defaultapp` (`Settings > Default app > Make Halyard the default now` opens that page on Halyard); double clicking a `.pdf` after choosing Halyard opens the PDF tool; uninstall removes the program and leaves the person's mail alone.

## 5. Record what was not proven

Anything above that did not run, such as a sign in that waits on a client registration or a screenshot nobody reviewed, goes in the evidence kept with the release, not in the public notes.

## 6. Publish

Only the maintainer pushes the version tag. The tag workflow builds the packages and refuses an unsigned Windows installer. After it finishes, install each package once from the release page and read the logs.

## 7. The phone and tablet app (Android, `android/`)

Halyard for Android (`ai.embernet.halyard`) is the same Go core as the desktop app, compiled into the app with gomobile under Kotlin and Compose screens. It carries mail, a PDF viewer and signer, and a document scanner. It never carries the Documents, Sheets or Slides editors; those are desktop only. It ships on Google Play, the Samsung Galaxy Store and the Amazon Appstore from one signed bundle. The iPhone and iPad app is written from the same core and built on the Mac mini once the Apple Developer enrollment clears.

1. `main` is the commit you mean to release, the desktop release it rides on (if any) is tagged and green, and `android` is green on it: it runs the Go tests for `mobile` and `internal/pdfsign`, builds the core with gomobile, then runs the unit tests, lint and the debug build.
2. Parity: every mail feature the desktop's `COMPLETENESS.md` lists that the phone can do has its phone side in this release, or the line names the bead that carries it.
3. `versionCode` is above the last bundle any store holds. Play and Amazon refuse a code that is not above the last one.
4. Run the `android-release` workflow by hand on `main` with the `version_code` and `version_name`. It builds the core with the version, builds `bundleRelease` and `assembleRelease` with R8, signs the bundle with the upload key in the Actions secrets (`ANDROID_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD`, the PKCS12 key in the codex `secrets/halyard-android/`), and reads the fingerprint back. The fingerprint is the one in that folder's README.
5. Proof on an emulator at phone, 7 inch and 10 inch tablet sizes against the mail lab (`lab/stalwart.sh`): add an account by app password, read, search, reply, forward, send with an attachment, open a PDF attachment, sign it and reply with it, scan two pages into a PDF, connect Hearth Files and open a PDF from it. Screens go in the maintainer's evidence folder.
6. Stores: the listing and Data safety answers are in `android/store/`. Only the lead posts READY TO TAG, with the commit, the run link, the bundle's sha256 and the fingerprint line. Uploading to a store is done by the maintainer from the prompts in the maintainer's records.
