; Halyard installer for Windows (NSIS). Build: makensis -DVERSION=<version> -DBINDIR=... halyard.nsi
Unicode true
!ifndef VERSION
  !error "pass -DVERSION=<release version>"
!endif
!ifndef BINDIR
  !define BINDIR "."
!endif
!define APP "Halyard"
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
!define MUI_FINISHPAGE_RUN "$INSTDIR\halyard.exe"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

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

!macro AssocFile EXT
  WriteRegStr HKLM "Software\${APP}\Capabilities\FileAssociations" ".${EXT}" "Halyard.File"
  WriteRegStr HKLM "Software\Classes\.${EXT}\OpenWithProgids" "Halyard.File" ""
!macroend
!macro UnassocFile EXT
  DeleteRegValue HKLM "Software\Classes\.${EXT}\OpenWithProgids" "Halyard.File"
!macroend

Section "Halyard"
  SetRegView 64
  SetShellVarContext all
  SetOutPath "$INSTDIR"
  Call EnsureWebView2
  File "${BINDIR}\halyard.exe"
  File "${BINDIR}\halyardd.exe"
  File "${BINDIR}\halyardctl.exe"
  File "halyard.ico"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateDirectory "$SMPROGRAMS\${APP}"
  CreateShortCut "$SMPROGRAMS\${APP}\${APP}.lnk" "$INSTDIR\halyard.exe" "" "$INSTDIR\halyard.ico"
  CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\halyard.exe" "" "$INSTDIR\halyard.ico"
  ; handle mailto: links, and show up under Default apps
  WriteRegStr HKLM "Software\${APP}" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\${APP}\Capabilities" "ApplicationName" "${APP}"
  WriteRegStr HKLM "Software\${APP}\Capabilities" "ApplicationDescription" "Mail client for Google, Microsoft 365 and self-hosted mail"
  WriteRegStr HKLM "Software\${APP}\Capabilities\URLAssociations" "mailto" "Halyard.Url.mailto"
  WriteRegStr HKLM "Software\RegisteredApplications" "${APP}" "Software\${APP}\Capabilities"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto" "" "URL:mailto"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto" "URL Protocol" ""
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto\DefaultIcon" "" "$INSTDIR\halyard.ico"
  WriteRegStr HKLM "Software\Classes\Halyard.Url.mailto\shell\open\command" "" '"$INSTDIR\halyard.exe" "%1"'
  ; open documents, spreadsheets and presentations from Explorer: Halyard is offered under Open with, and under Default apps
  WriteRegStr HKLM "Software\Classes\Halyard.File" "" "Document"
  WriteRegStr HKLM "Software\Classes\Halyard.File\DefaultIcon" "" "$INSTDIR\halyard.ico"
  WriteRegStr HKLM "Software\Classes\Halyard.File\shell\open\command" "" '"$INSTDIR\halyard.exe" "%1"'
  !insertmacro AssocFile "docx"
  !insertmacro AssocFile "odt"
  !insertmacro AssocFile "rtf"
  !insertmacro AssocFile "md"
  !insertmacro AssocFile "xlsx"
  !insertmacro AssocFile "xls"
  !insertmacro AssocFile "ods"
  !insertmacro AssocFile "csv"
  !insertmacro AssocFile "tsv"
  !insertmacro AssocFile "pptx"
  !insertmacro AssocFile "odp"
  ; Add or remove programs
  WriteRegStr HKLM "${REG}" "DisplayName" "${APP}"
  WriteRegStr HKLM "${REG}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${REG}" "Publisher" "Fireball Industries"
  WriteRegStr HKLM "${REG}" "DisplayIcon" "$INSTDIR\halyard.ico"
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
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP}"
  Delete "$DESKTOP\${APP}.lnk"
  DeleteRegKey HKLM "Software\Classes\Halyard.Url.mailto"
  DeleteRegKey HKLM "Software\Classes\Halyard.File"
  !insertmacro UnassocFile "docx"
  !insertmacro UnassocFile "odt"
  !insertmacro UnassocFile "rtf"
  !insertmacro UnassocFile "md"
  !insertmacro UnassocFile "xlsx"
  !insertmacro UnassocFile "xls"
  !insertmacro UnassocFile "ods"
  !insertmacro UnassocFile "csv"
  !insertmacro UnassocFile "tsv"
  !insertmacro UnassocFile "pptx"
  !insertmacro UnassocFile "odp"
  DeleteRegValue HKLM "Software\RegisteredApplications" "${APP}"
  DeleteRegKey HKLM "Software\${APP}"
  DeleteRegKey HKLM "${REG}"
  ; the person's mail and settings in their profile are left alone
SectionEnd
