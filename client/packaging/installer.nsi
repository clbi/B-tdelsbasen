; Installs the client for the current user, so that no administrator is needed.
; The client then updates itself, so the version is shown there and not in Windows' list of programs.
; makensis /INPUTCHARSET UTF8 [/DWEBVIEW2=path\MicrosoftEdgeWebview2Setup.exe] installer.nsi
Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"

!define APP "Båtdelsbasen"
!define EXE "Batdelsbasen.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Batdelsbasen"
!define WEBVIEW2_CLIENT "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${APP}"
OutFile "..\build\Batdelsbasen-installation.exe"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\Batdelsbasen"
SetCompressor /SOLID lzma

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Swedish"

Section
  ; A running program can't be replaced.
  nsExec::Exec 'taskkill /IM "${EXE}"'
  Pop $0
  ${If} $0 == 0
    Sleep 2000
  ${EndIf}

  SetOutPath "$INSTDIR"
  File "..\build\${EXE}"
  WriteUninstaller "$INSTDIR\Avinstallera.exe"
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
  CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Avinstallera.exe"'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1

!ifdef WEBVIEW2
  ; Windows 11 has WebView2, which draws the window. Some Windows 10 computers don't.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WEBVIEW2_CLIENT}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WEBVIEW2_CLIENT}" "pv"
  ${EndIf}
  ${If} $0 == ""
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW2}"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install'
  ${EndIf}
!endif
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  ; Left by updates.
  Delete "$INSTDIR\${EXE}.old*"
  FindFirst $0 $1 "$INSTDIR\wails-update-*"
  ${While} $1 != ""
    RMDir /r "$INSTDIR\$1"
    FindNext $0 $1
  ${EndWhile}
  FindClose $0
  Delete "$INSTDIR\Avinstallera.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
SectionEnd
