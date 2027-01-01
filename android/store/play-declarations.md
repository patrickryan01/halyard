# Play Console declaration answers (restricted permissions)

The release gate reads this file. A restricted permission passes when its answer is written under its own heading here and the repository variable
`ANDROID_GATE_DECLARATION_READY` names it. Play shows the Permissions Declaration Form during the release, once the bundle is added
(https://support.google.com/googleplay/android-developer/answer/9214102), so the person uploading the bundle files it then with these answers.

## USE_EXACT_ALARM

Where: Play Console, Halyard, Release, the release carrying the bundle, then the Permissions Declaration Form (also under App content, Permissions Declaration Form, once the bundle is added).

Core functionality: calendar app that shows event notifications. Select the calendar and alarm use case in the list of supported use cases.

Answer: Halyard is a mail app with a calendar. Reminders on calendar events ring at their minute, even when the phone is idle and the app is closed. Reminders are a user facing feature of the calendar, and a late reminder is a missed meeting.

Instructions for app review: open Halyard and tap "Use the calendar and files without mail" on the first screen, no account is needed. Open Calendar, tap the plus button, make an event two minutes from now with a reminder at the event time, save it, and lock the phone. The reminder rings at that minute. Tapping it opens the event.

Video demonstration: a screen recording of that reminder ringing, added as a YouTube link or an mp4 link.

Instructions for restricted content: none, the calendar works with no sign in.
