; Halyard installer for Windows (NSIS). Build: makensis -DVERSION=<version> -DBINDIR=... halyard.nsi
Unicode true
!ifndef VERSION
  !error "pass -DVERSION=<release version>"
!endif
!ifndef BINDIR
  !define BINDIR "."
!endif
!define APP "Halyard"
!define APPID "io.github.patrickryan01.halyard"
!define REG "Software\Microsoft\Windows\CurrentVersion\Uninstall\Halyard"

Name "${APP} ${VERSION}"
OutFile "halyard-${VERSION}-setup.exe"
InstallDir "$PROGRAMFILES64\${APP}"
InstallDirRegKey HKLM "Software\${APP}" "InstallDir"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
BrandingText "${APP} ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "CompanyName" "Fireball Industries"
VIAddVersionKey "FileDescription" "${APP} mail client installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright Fireball Industries"
Icon "halyard.ico"
UninstallIcon "halyard.ico"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!define MUI_ICON "halyard.ico"
!define MUI_UNICON "halyard.ico"
; The finish page starts Halyard through LaunchHalyard, never directly: the installer is elevated, and a program started from it would
; run elevated too and leave a profile folder the person's normal start is then refused.
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchHalyard
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; Explorer starts the program with the person's own, unelevated token (the elevated installer hands the start to the running shell).
Function LaunchHalyard
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\halyard.exe"'
FunctionEnd

; The window needs the Microsoft Edge WebView2 runtime. Windows 11 and current Windows 10 have it;
; if it is missing, fetch Microsoft's bootstrapper and run it.
Function EnsureWebView2
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${EndIf}
  ${If} $0 == ""
    DetailPrint "Installing the Microsoft WebView2 runtime"
    NSISdl::download "https://go.microsoft.com/fwlink/p/?LinkId=2124703" "$TEMP\MicrosoftEdgeWebview2Setup.exe"
    Pop $1
    ${If} $1 != "success"
      MessageBox MB_ICONSTOP "Halyard needs the Microsoft WebView2 runtime and it could not be downloaded ($1). Install it from microsoft.com/edge/webview2 and run this installer again."
      Abort
    ${EndIf}
    ExecWait '"$TEMP\MicrosoftEdgeWebview2Setup.exe" /silent /install'
    Delete "$TEMP\MicrosoftEdgeWebview2Setup.exe"
  ${EndIf}
FunctionEnd

; Each file ending points at a ProgID of its own kind, so Default apps names the type and Open with shows Halyard for every file Halyard opens.
; Windows 10 and 11 never let an installer or a program take a default: the person confirms it on Settings > Apps > Default apps.
!macro AssocFile EXT PROG
  WriteRegStr HKLM "Software\${APP}\Capabilities\FileAssociations" ".${EXT}" "${PROG}"
  WriteRegStr HKLM "Software\Classes\.${EXT}\OpenWithProgids" "${PROG}" ""
!macroend
!macro UnassocFile EXT PROG
  DeleteRegValue HKLM "Software\Classes\.${EXT}\OpenWithProgids" "${PROG}"
  DeleteRegValue HKLM "Software\Classes\.${EXT}\OpenWithProgids" "Halyard.File"
!macroend
!macro ProgID PROG NAME
  WriteRegStr HKLM "Software\Classes\${PROG}" "" "${NAME}"
  WriteRegStr HKLM "Software\Classes\${PROG}\DefaultIcon" "" "$INSTDIR\halyard.exe,0"
  WriteRegStr HKLM "Software\Classes\${PROG}\shell\open\command" "" '"$INSTDIR\halyard.exe" "%1"'
!macroend

; A running program keeps its file open, but Windows lets that file be renamed. The old file steps aside and the new one goes in, so an update can
; install while Halyard is open, and the next launch is the new version.
!macro StepAside FILE
  IfFileExists "$INSTDIR\${FILE}" 0 +3
    Delete "$INSTDIR\${FILE}.old"
    Rename "$INSTDIR\${FILE}" "$INSTDIR\${FILE}.old"
!macroend

Section "Halyard"
  SetRegView 64
  SetShellVarContext all
  SetOutPath "$INSTDIR"
  Call EnsureWebView2
  !insertmacro StepAside "halyard.exe"
  !insertmacro StepAside "halyardd.exe"
  !insertmacro StepAside "halyardctl.exe"
  File "${BINDIR}\halyard.exe"
  File "${BINDIR}\halyardd.exe"
  File "${BINDIR}\halyardctl.exe"
  File "halyard.ico"
  File "set-appid.ps1"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateDirectory "$SMPROGRAMS\${APP}"
  CreateShortCut "$SMPROGRAMS\${APP}\${APP}.lnk" "$INSTDIR\halyard.exe" "" "$INSTDIR\halyard.exe" 0
  CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\halyard.exe" "" "$INSTDIR\halyard.exe" 0
  ; the shortcuts carry the same application id the running program sets on itself, so the taskbar groups the window under them and shows
  ; their icon (Halyard's own) instead of a generic one
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\set-appid.ps1" -Path "$SMPROGRAMS\${APP}\${APP}.lnk" -AppId "${APPID}"'
  Pop $0
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\set-appid.ps1" -Path "$DESKTOP\${APP}.lnk" -AppId "${APPID}"'
  Pop $0
  ; handle mailto: links, and show up under Default apps
  WriteRegStr HKLM "Software\${APP}" "InstallDir" "$INSTDIR"
  ; Default programs registration (Microsoft Learn, Default Programs): ApplicationName must equal the name under RegisteredApplications
  WriteRegStr HKLM "Software\${APP}\Capabilities" "ApplicationName" "${APP}"
  WriteRegStr HKLM "Software\${APP}\Capabilities" "ApplicationIcon" "$INSTDIR\halyard.exe,0"
  ; Applications\halyard.exe (Microsoft Learn, Application Registration): FriendlyAppName is the name Windows shows for the program in
  ; Open with and Default apps, DefaultIcon its icon, SupportedTypes lists it under Open with; App Paths maps the name to the file
  WriteRegStr HKLM "Software\Classes\Applications\halyard.exe" "FriendlyAppName" "${APP}"
  WriteRegStr HKLM "Software\Classes\Applications\halyard.exe\DefaultIcon" "" "$INSTDIR\halyard.exe,0"
  WriteRegStr HKLM "Software\Classes\Applications\halyard.exe\shell\open\command" "" '"$INSTDIR\halyard.exe" "%1"'
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\halyard.exe" "" "$INSTDIR\halyard.exe"
  WriteRegStr HKLM "Software\${APP}\Capabilities" "ApplicationDescription" "Mail client for Google, Microsoft 365 and self-hosted mail"
  WriteRegStr HKLM "Software\${APP}\Capabilities\URLAssociations" "mailto" "Halyard.Url.mailto"
  WriteRegStr HKLM "Software\RegisteredApplications" "${APP}" "Software\${APP}\Capabilities"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto" "" "URL:mailto"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto" "URL Protocol" ""
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto\DefaultIcon" "" "$INSTDIR\halyard.exe,0"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto\shell\open\command" "" '"$INSTDIR\halyard.exe" "%1"'
  ; open documents, spreadsheets, presentations and PDFs from Explorer: Halyard is offered under Open with, and on Default apps
  !insertmacro ProgID "Halyard.Document" "Halyard Document"
  !insertmacro AssocFile "docx" "Halyard.Document"
  !insertmacro AssocFile "odt" "Halyard.Document"
  !insertmacro AssocFile "rtf" "Halyard.Document"
  !insertmacro AssocFile "txt" "Halyard.Document"
  !insertmacro AssocFile "md" "Halyard.Document"
  !insertmacro ProgID "Halyard.Spreadsheet" "Halyard Spreadsheet"
  !insertmacro AssocFile "xlsx" "Halyard.Spreadsheet"
  !insertmacro AssocFile "xls" "Halyard.Spreadsheet"
  !insertmacro AssocFile "xlsm" "Halyard.Spreadsheet"
  !insertmacro AssocFile "ods" "Halyard.Spreadsheet"
  !insertmacro AssocFile "csv" "Halyard.Spreadsheet"
  !insertmacro AssocFile "tsv" "Halyard.Spreadsheet"
  !insertmacro ProgID "Halyard.Presentation" "Halyard Presentation"
  !insertmacro AssocFile "pptx" "Halyard.Presentation"
  !insertmacro AssocFile "odp" "Halyard.Presentation"
  !insertmacro ProgID "Halyard.PDF" "Halyard PDF"
  !insertmacro AssocFile "pdf" "Halyard.PDF"
  ; tell Explorer the associations changed (SHCNE_ASSOCCHANGED)
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
  ; an upgrade replaces the program's icon, and Explorer keeps drawing the old picture from its icon cache until it is told otherwise
  nsExec::Exec '"$WINDIR\System32\ie4uinit.exe" -show'
  Pop $0
  ; Versions before 1.0.15 let the window keep its profile in %APPDATA%\halyard.exe\EBWebView. A copy of that folder left owned by another
  ; account makes every normal start fail with "We couldn't create the data directory". Setup runs as an administrator (or as SYSTEM for a
  ; background update), so it takes the old folder of every profile back and resets its permissions to the profile's own, which lets
  ; the person's own Halyard read it. The program then carries the window's settings and offline store into %LOCALAPPDATA%\Halyard\WebView2
  ; and removes the old folder; setup does not copy or delete it, so nothing it makes is owned by the wrong account.
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "Get-ChildItem -LiteralPath (Join-Path $$env:SystemDrive \"Users\") -Directory -ErrorAction SilentlyContinue | ForEach-Object { $$d = Join-Path $$_.FullName \"AppData\Roaming\halyard.exe\"; if (Test-Path -LiteralPath $$d) { takeown /F $$d /R /D Y | Out-Null; icacls $$d /reset /T /C | Out-Null } }"'
  Pop $0
  ; background updates: the system runs "halyardctl self-update" every six hours and a few minutes after start. It downloads the newest signed
  ; release, checks it against the release hash and Fireball's code signing certificate, and installs it quietly.
  ExecWait 'schtasks /Create /F /TN "Halyard Update" /RU SYSTEM /RL HIGHEST /SC HOURLY /MO 6 /ST 00:07 /TR "\"$INSTDIR\halyardctl.exe\" self-update"'
  ExecWait 'schtasks /Create /F /TN "Halyard Update at start" /RU SYSTEM /RL HIGHEST /SC ONSTART /DELAY 0005:00 /TR "\"$INSTDIR\halyardctl.exe\" self-update"'
  ; Add or remove programs
  WriteRegStr HKLM "${REG}" "DisplayName" "${APP}"
  WriteRegStr HKLM "${REG}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${REG}" "Publisher" "Fireball Industries"
  WriteRegStr HKLM "${REG}" "DisplayIcon" "$INSTDIR\halyard.exe,0"
  WriteRegStr HKLM "${REG}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKLM "${REG}" "NoModify" 1
  WriteRegDWORD HKLM "${REG}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetRegView 64
  SetShellVarContext all
  Delete "$INSTDIR\halyard.exe"
  Delete "$INSTDIR\halyardd.exe"
  Delete "$INSTDIR\halyardctl.exe"
  Delete "$INSTDIR\halyard.ico"
  Delete "$INSTDIR\set-appid.ps1"
  Delete "$INSTDIR\halyard.exe.old"
  Delete "$INSTDIR\halyardd.exe.old"
  Delete "$INSTDIR\halyardctl.exe.old"
  Delete "$INSTDIR\uninstall.exe"
  ExecWait 'schtasks /Delete /F /TN "Halyard Update"'
  ExecWait 'schtasks /Delete /F /TN "Halyard Update at start"'
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP}"
  Delete "$DESKTOP\${APP}.lnk"
  DeleteRegKey HKLM "Software\Classes\Halyard.Url.mailto"
  DeleteRegKey HKLM "Software\Classes\Applications\halyard.exe"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\halyard.exe"
  DeleteRegKey HKLM "Software\Classes\Halyard.File"
  DeleteRegKey HKLM "Software\Classes\Halyard.Document"
  !insertmacro UnassocFile "docx" "Halyard.Document"
  !insertmacro UnassocFile "odt" "Halyard.Document"
  !insertmacro UnassocFile "rtf" "Halyard.Document"
  !insertmacro UnassocFile "txt" "Halyard.Document"
  !insertmacro UnassocFile "md" "Halyard.Document"
  DeleteRegKey HKLM "Software\Classes\Halyard.Spreadsheet"
  !insertmacro UnassocFile "xlsx" "Halyard.Spreadsheet"
  !insertmacro UnassocFile "xls" "Halyard.Spreadsheet"
  !insertmacro UnassocFile "xlsm" "Halyard.Spreadsheet"
  !insertmacro UnassocFile "ods" "Halyard.Spreadsheet"
  !insertmacro UnassocFile "csv" "Halyard.Spreadsheet"
  !insertmacro UnassocFile "tsv" "Halyard.Spreadsheet"
  DeleteRegKey HKLM "Software\Classes\Halyard.Presentation"
  !insertmacro UnassocFile "pptx" "Halyard.Presentation"
  !insertmacro UnassocFile "odp" "Halyard.Presentation"
  DeleteRegKey HKLM "Software\Classes\Halyard.PDF"
  !insertmacro UnassocFile "pdf" "Halyard.PDF"
  DeleteRegValue HKLM "Software\RegisteredApplications" "${APP}"
  DeleteRegKey HKLM "Software\${APP}"
  DeleteRegKey HKLM "${REG}"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
  ; the person's mail and settings in their profile are left alone
SectionEnd
