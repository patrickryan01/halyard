$ProgressPreference = "SilentlyContinue"  # the progress bar makes Invoke-WebRequest crawl
Invoke-WebRequest -UseBasicParsing 'http://10.0.2.2:8800/files/Quote-4417.pdf' -OutFile C:\Users\Public\hp\Quote-4417.pdf
"pdf " + (Get-Item C:\Users\Public\hp\Quote-4417.pdf).Length
