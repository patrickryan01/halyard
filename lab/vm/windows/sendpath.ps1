# the path has no drive letter: SendKeys drops the colon on some keyboard layouts, and the dialog resolves a rooted path on the current drive
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.SendKeys]::SendWait("\Users\Public\hp\Quote-4417.pdf{ENTER}")
"sent"
