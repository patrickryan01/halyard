# Halyard for Android: permissions, privacy and Data safety answers

Read from the app's code (`android/app/src/main/java/ai/embernet/halyard/`) and manifest. Halyard has no Halyard server: the app talks only to the mail providers and the Hearth address the person enters. Every connection uses TLS where the provider offers it.

## Permissions and why

| Permission | Why |
|---|---|
| INTERNET, ACCESS_NETWORK_STATE | Reach the person's own mail servers, and Hearth when the person connects it. |
| POST_NOTIFICATIONS | The new mail notification and the calendar reminder. The person can turn either off in Settings or with the phone's own notification settings. |
| USE_EXACT_ALARM | Calendar event reminders arrive at their minute, including while the phone is idle. Halyard is a mail app with a calendar, and the reminders on the calendar's events are a user-facing core feature. No other alarm is set. |
| FOREGROUND_SERVICE, FOREGROUND_SERVICE_SPECIAL_USE | A quiet "Mail is connected" notice while the person has accounts, so new mail arrives while the app is closed. Declared subtype: keeps mail accounts connected so new mail arrives while the app is closed. |
| RECEIVE_BOOT_COMPLETED | Connects the accounts again after the phone restarts or the app updates. |
| REQUEST_IGNORE_BATTERY_OPTIMIZATIONS | Offered once in Settings, never forced: a mail app that Android puts to sleep misses new mail. Declared use: core function of an email client is receiving mail while closed. |
| CAMERA | The document scanner, only when the person opens Scan and allows it. Pictures stay on the phone until the person attaches or saves the PDF. |

No location, contacts, SMS, call log, microphone, or storage permission. Files come in and go out through Android's own document picker.

## Data safety form

Data is encrypted in transit: yes. Users can request deletion: yes, signing out of an account in Settings deletes its mail from the phone; uninstalling removes everything. Data sold: no. Used for ads: no. Shared with third parties: no. Collected by the developer: none. The app does not send any data to Fireball Industries.

Handled on the device and sent only to the servers the person chooses (mail providers, and Hearth when connected). Because it goes only to the person's own providers and not to the developer, no category is declared as collected; if a store form insists, answer as below.

| Category | What | Where it goes |
|---|---|---|
| Personal info: Email address, Name | the person's own address and display name | their own mail provider |
| Messages: Emails | message text, attachments, drafts | their own mail provider |
| Files and docs | PDFs the person opens, signs, or scans, and the files kept in Halyard's own Files folder | stays on the phone unless the person attaches, shares, or saves to Hearth |
| Calendar events | the person's own events and their reminders | stay on the phone, and go to the person's Hearth calendar only when the person connects Hearth |
| Photos | camera pictures for scanning | stays on the phone, deleted with the scan |
| Contacts | none read from the phone | n/a |

## App access for review

Review access is a test mailbox, arranged with patrick@fireballz.ai.

## Content rating

Communication: email between people. No violence, sexual content, profanity, drugs, or gambling. Audience 13 and over (email accounts).
