# types nothing: the path goes in through the clipboard and Ctrl+V, because keys sent to a file chooser that has only just opened lose their first letters
Add-Type -AssemblyName System.Windows.Forms
Set-Clipboard -Value 'C:\Users\Public\hp\Quote-4417.pdf'
Start-Sleep 1
[System.Windows.Forms.SendKeys]::SendWait("^v")
Start-Sleep 1
[System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
"sent"
