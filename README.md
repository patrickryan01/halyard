# ⛵ Halyard

### Email that does its fucking job and then gets out of your way.

I wrote a mail client. In Go. In 2026. On purpose. Hold my White Monster.

Here's what happened. I looked at every mail client on the planet. One of them is a web page pretending to be an app, eating 2 GB of RAM to show me forty subject lines. One of them has looked exactly the same since I had hair. One of them wants me to "upgrade to Premium" so it can *snooze an email*. One of them needs a PhD and a weekend to add a second account. Every single one of them treats my inbox like it's their property and I'm a guest who should be grateful.

So I said "absolutely the fuck not" out loud, alone, at 2 AM, to a terminal. And then I built Halyard.

Halyard is as quick and clear as Gmail on the web, and it works with the mail you already have: Google, Microsoft 365, Outlook.com, or the server you run yourself in a closet next to the water heater. All in one window. Your mail lives on **your** machine, not in somebody else's data mill getting "aggregated for insights." Linux and Windows. Phones are next, because I've lost my mind and I'm not looking for it.

> *"A halyard is the rope that raises the sail. You pull it, the sail goes up, the boat goes. That's it. That's the whole job. No onboarding carousel. No 'What's new' modal. No sales call. Rope go up. Boat go. That's what email should be."*

⚠️ **DISCLAIMER**: No mail clients were harmed in the making of this software. (I harmed several. Mentally. With this README.)

---

## 🚀 Type Your Address. That's the Setup.

Type your email address. Halyard figures out the provider, walks you through signing in, and your mail is just *there*. Under a minute. No settings page. No server names. No "please enter your IMAP port." I know your IMAP port. Your IMAP port is 993. It's always 993. Why the fuck would I make you type it.

![Welcome to Halyard: one field for your email address](docs/img/welcome.png)

---

## 📬 Every Account. One Inbox. Zero Bullshit.

Work. Personal. The shared box the whole shop uses that nobody admits to checking. Add as many as you want. Gmail, Microsoft and IMAP side by side like they're friends now, which they are, because I said so.

One combined inbox shows everything that needs you. One click on an account narrows it down to just that one. Every account gets its own color, so you always know where a message came from and which address you're about to answer from. No more replying to your customer from your personal Gmail with the White Monster in the display name. (I have done this. We don't talk about it.)

![Three accounts in one combined inbox, with a quick switch to each account on the left](docs/img/inbox.png)

![The same window narrowed to a single account](docs/img/accounts.png)

---

## 🔄 The Mighty Sync Button

Microsoft took the Send/Receive button away. In the "New Outlook" it's gone. Your options now are View, then Sync, buried in a menu, or F9, which you'd only know about if you read a forum thread at 1 AM like a goddamn detective. For thirty years people hit that button when they were waiting on something important, and Microsoft looked at that and said "what if we hid it." And the "New Outlook" itself is Outlook on the web wearing a trench coat and calling itself an app. I'm not making that up. Their own docs say the experience is provided by Outlook on the web. They took the website, put it in a window, charged you for the window, and then hid the button. Incredible. Fuck that.

**Halyard has The Mighty Sync Button.** It's big. It's right there. It's not in a menu. It's not behind a shortcut. It's not getting renamed in the next update, because I'm the one who writes the updates and I like the button.

And here's the part that should scare you: if a button can be taken away by a Tuesday update, you never owned the button.
You were renting a button. I have seen where that road ends, and it ends with a per-seat invoice for the button.

One press. Every account. All at once. It shows you how far along it is, and when it's done it tells you **exactly** when your mail was last brought up to date.

No spinning wheel of hope. No "is it stuck or is that guy just not emailing me back." You know. You KNOW. Knowing is the whole point. I have trust issues and so should your mail client.

![Sync now counting through three accounts](docs/img/syncing.png)

---

## ⚡ Read Fast. Write Faster. Leave.

Conversations stay together like a family that actually likes each other. Search takes real operators (`from:` `to:` `subject:` `filename:` `label:` `is:` `has:` `before:` `after:` `larger:` `smaller:` and more), and you can save the searches you run every damn day. Snooze what can wait. Unsubscribe from a mailing list in one click. Answer a calendar invitation without leaving the message. An invite shows the time, the guests, and a **Join the meeting** button, with the Teams, Zoom, Meet and Webex links dug out of the Outlook wrapper so the button opens the actual meeting instead of a redirect to a redirect to a login page to hell.

![A conversation open, with reply, forward, print and view source one click away](docs/img/reading.png)

Writing is just as quick. Rich text. Drag or paste attachments. Drafts kept on the server so your laptop dying doesn't eat your masterpiece. **Undo send**, for when you hit send and immediately realize you said what you actually think. Schedule for later, so you can write at 3 AM like me and send at 9 AM like a person with a life. Templates. Signatures per identity. Spell check. OpenPGP or S/MIME when the message has to stay private, and I mean *private*, not "private-ish, pending our updated privacy policy."

![The composer, with formatting, templates and attachments](docs/img/compose.png)

---

## 📄 Documents, Sheets and Slides. In the Mail Client. Yes. Really.

I got tired of opening five apps to deal with one attachment, so I put the editors in.

- **Documents, Sheets and Slides** open Word, Excel and PowerPoint files, OpenDocument, CSV, Markdown and plain text, straight from your disk. Double-click, it opens in its own tab, you change it, Ctrl+S saves it right where it was. **No connection. No account. No "sign in to edit."** Fuck "sign in to edit."
- Sheets works out every formula on your own machine, so a workbook opens and recalculates with the network cable yanked out and thrown across the room.
- Export to PDF, Word, Excel, PowerPoint, OpenDocument, CSV and more from the File menu.
- They're the same editors Hearth gives your team, so a file feels the same everywhere you open it.
- Nothing about this needs a login screen, which means nothing about this can tell you your "session expired" while you're
  typing paragraph three of the thing you were about to lose. In this house, paragraph three survives.

---

## 🖊️ The PDF Tool (Adobe, Sit Down)

Somebody emails you a PDF. You have to sign it. In the year of our lord 2026, here is what that normally takes:

1. Download it. It lands in Downloads, next to 400 other files called `document(37).pdf`.
2. Open it in Acrobat Reader, which immediately asks if you'd like to try Acrobat Pro. You would not.
3. Try to sign it. The button you need is a paid feature. Of course it is. It's a *signature*. You've been doing it with a pen for free since you were six.
4. Give up, print it, sign it with a pen, scan it on the office copier that hasn't worked right since 2019, email it back as a sideways 40 MB scan named `SCAN_0001.pdf`.
5. Die a little.
6. For the overachievers: they reply "great, can you also initial pages 3, 7 and 11?" Pages 3, 7 and 11 are the ones you
   just scanned. The copier is making a noise now. It is not a noise a copier should make. Check the copier. Check it for fire.

Or there's the e-signature service, which bills you per *envelope*, like it's the Pony Express. And Adobe made cancelling its subscription so miserable that the US government sued them over it. I'm not making that up. That's a real lawsuit. About cancelling a PDF app. Fuck all of that.

**Halyard opens the PDF right in the window, and you just... do the thing.** No other app. No download. No upsell. No envelope.

- **Click the attachment, it opens full size.** Right there, in the message. Or open any PDF on your computer in its own tab with Ctrl+2, and your mail stays exactly where you left it.
- **Mark it the fuck up.** Highlight, underline, strike through, draw, add notes, add shapes. Tell that contract exactly how you feel about clause 14.
- **Fill in the form.** The real form fields, not a text box floating vaguely near the line hoping for the best.
- **Sign it three ways.** Draw your name, type it in a handwriting style, or drop in an image of your signature. Put it where it goes. Done.
- **Redact it for real.** The text is removed from the file, not just covered with a black box. You know those court filings where somebody drew a black rectangle over the secret part and the whole internet copied the text right out from underneath it? Not here. Gone means gone.
- **Reply with the signed copy.** Sign it, send it back, never touch your Downloads folder. Your Downloads folder has suffered enough.
- **Scan paper on your phone.** Point the camera at a page and Halyard finds the edges, straightens it, cleans up the light, and turns it into a clean PDF. Not a crooked photo of a desk with a coffee ring. A document.
- **Pictures in, PDF out.** Turn a stack of images into one PDF, because somebody always sends the receipts as twelve separate photos.
- **Save it anywhere, or Save to Hearth.** Put your changes on the same file your team sees, or attach a PDF straight from Hearth when you write. No sync folder. No second copy. No "which version is final_FINAL_v3."
- **Export anything to PDF.** Documents, Sheets and Slides all export to PDF from the File menu.

Your signature. Your files. Your machine. Zero subscriptions. That's how signing a piece of paper should have worked the entire time, and the only reason it didn't is that somebody figured out they can charge you rent on a pen.

I keep a pen on my desk. It cost forty cents. It works in a power outage, it has never once asked me to verify my identity
with a selfie, and it has never emailed me that my signature is "expiring soon." Halyard is for the times the pen can't be
there. It's the pen's understudy, and unlike the pen, it can redact.

---

## 🧰 Everything It Does (It's a Lot. I Have ADHD. I Kept Going.)

* **Accounts:** Gmail and Google Workspace (Gmail API, or IMAP with an app password), Microsoft 365 and Outlook.com (Graph, one click sign in), IMAP and SMTP, POP3, and JMAP. Several at once, one combined inbox.
* **Reading:** conversations, full text search, saved searches, snooze, labels and folders, calendar invitations you can answer, one-click unsubscribe, read receipts, print, view source, save as .eml or mbox.
* **Writing:** rich text, attachments by drop and paste, drafts kept on the server, undo send, schedule for later, templates, several identities and signatures, spell check, sign and encrypt with OpenPGP or S/MIME.
* **Organizing:** filters that run on new mail, server side Sieve filters (ManageSieve), vacation replies kept on the server, folders you can rename and delete, mark all read, empty trash. Inbox zero is a choice. Make it.
* **Contacts and calendar:** an address book and calendars from any CardDAV and CalDAV server.
* **Moving in:** import mbox files and Thunderbird profiles, so your old mail comes with you. All of it. Even the embarrassing ones from 2011.
* **Office:** Documents, Sheets and Slides on your own files, offline.
* **PDF:** open, mark up, fill in, sign three ways, truly redact, reply signed, scan with the camera, images to PDF, Save to Hearth.
* **Everywhere:** a command palette and keyboard shortcuts you can change, light and dark themes, an icon in the notification area, desktop notifications, an offline cache that replays your changes when the network comes back, English and thirteen other languages.
* **Automation:** the `halyard` command line (send, search, list, read and the rest) and a built in MCP server that reads and writes every account. See `docs/MCP.md`. Script your inbox. Become ungovernable.

---

## 🔐 Whose Mail Is It? Yours. The Answer Is Always Yours.

Halyard doesn't phone home. No telemetry. No "anonymous usage statistics." No account with us. No license server. It talks to your mail servers, the public provider directory that finds your server settings when you type your address, and the release page when it checks for an update. That's the whole list. I can't see your mail. I don't **want** to see your mail. I get enough of my own, and half of it is vendors asking if I "had a chance to look at their last email." I did. I didn't respond. That was the response.

The window runs your mail through the Go core *inside the same process*, so there isn't even a network port sitting open on your machine for something to poke at. Your mail stays put. That's the deal. Forever.

A mail client that needs the cloud to read your mail is a valet who wants the keys to your house "for efficiency." No.
Absolutely not, Gary. Park the car and give me the ticket.

---

## 📥 Install

* **Linux, one line.** It's Linux, so you do this from the command line, and it takes ten seconds. If you're scared of a terminal, I respect you, but you're in the wrong README:

  ```sh
  curl -fsSL https://github.com/patrickryan01/halyard/releases/latest/download/install.sh | sh
  ```

  The script works out whether you're on Arch, an rpm system (Fedora, openSUSE, EmberRTOS Desktop) or Debian and Ubuntu, pulls the right package from the same release, checks it against the release's `SHA256SUMS`, and installs it with your own package manager. If the checksum is off, it installs **nothing**, because I'd rather fail loud than install a stranger's binary on your box. Add `--dry-run` to see what it would do first. Every release carries its own copy of the script, so `.../releases/download/v<version>/install.sh` installs exactly that version.
* **Windows:** run `halyard-<version>-setup.exe` from the release page. The installer is signed. Every binary in it is signed. The build refuses to ship anything unsigned. Yes, I'm like this about everything.
* **By hand:** the release page also has `halyard-<version>-1-x86_64.pkg.tar.zst` (`pacman -U`), `halyard-<version>-0.x86_64.rpm` and `halyard_<version>_amd64.deb` if you'd rather drive the package manager yourself, you beautiful control freak.

Open it from your application menu, or start it with `halyard`. On Linux, run the one-liner again for the next release. On Windows, Halyard tells you when a newer release is out and checks the installer before you run it.

---

## 🛠️ Build and Test (Because I Don't Ship What I Haven't Broken First)

    go build ./... && go test ./...
    lab/stalwart.sh up          # a local mail server for the live tests; needs Podman
    MAIL_LAB_HOST=127.0.0.1 go test ./internal/e2e -run 'Lab|TestFeat'
    node ui/test/smoke.mjs <demo build of halyardd>    # go build -tags demo ./cmd/halyardd
    node ui/test/multi_sync.mjs <halyardd>             # three accounts at once and Sync now, against the lab

`tools/completeness.sh` runs all of it and checks it against the maintainer's feature list, and it doesn't print COMPLETE until every line passes. I didn't write a mail client to have it lie to me.

---

## 🗺️ Layout

`cmd/halyard` the window and the command line, `cmd/halyardd` the headless daemon, `cmd/halyardctl` the command line alone, `internal/` the core (`plugin` and `providers` for each kind of account, `store`, `engine`, `api`, `mcpserver`, `secure`, `sieve`, `dav`, `ical`, `rules`, `oauth`, `discover`), `ui/web` the front end and its translations, `pdftools` the PDF tool, `packaging` the three builds, `lab` the local mail server, `design` the art.

---

## 🪟 How the Window Is Built

The window is Wails v2: one library gives a window, a single instance lock and the platform webview (WebKitGTK on Linux, WebView2 on Windows). The front end reaches the Go core through the asset handler inside the same process, so no network port needs protecting. The same front end runs in a plain browser against `cmd/halyardd`, which is how it gets tested. No Electron. No bundled Chromium. No 400 MB of node_modules riding along to show you a subject line. Real systems need real binaries.

---

## 🏷️ Release

Builds: `packaging/build.sh <version> arch|rpm|windows <dir>`. See `RELEASE_CHECKLIST.md`. Every box on it gets checked, every time, because "it worked on my machine" is how you end up with a 3 AM incident and a White Monster shortage.

---

## ⚖️ License

See `LICENSE`.

---

**TL;DR**: Every mail client on Earth pissed me off, so I wrote one. In Go. It handles every account you have in one window, keeps your mail on your machine, opens your Word and Excel files without asking you to sign into anything, signs your PDFs, and never, ever phones home. Type your address, and you're done. Rope go up. Boat go.

*Last updated: 3 AM, obviously. With a White Monster, an inbox at zero, and a deep, abiding contempt for "Upgrade to Premium."*

*P.S. If you build a mail client and you read this whole thing: it's not personal. It's just that mine's better, and it still has a sync button. Come fight me. Bring a White Monster. I'll be the one in the hoodie, smashing The Mighty Sync Button for fun, because I can.*

*P.P.S. Yes, the PDF tool is free. No, I will not be selling you the "Pro" one, because there isn't a Pro one, because I
refuse to write a feature called "Pro" about signing a piece of paper. Adobe, I'll be in the lobby. I brought a chair.*
