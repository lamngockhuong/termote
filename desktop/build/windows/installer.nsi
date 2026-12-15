; The Termote desktop app's Windows installer and uninstaller, built by
; scripts/package-desktop-installer.sh from the release's own Windows zip:
;
;   makensis -INPUTCHARSET UTF8 -DVERSION=<v> -DVIVERSION=<X.Y.Z.0> -DARCH=<amd64|arm64>
;            -DSRCDIR=<the zip's folder> -DICON=<icon.ico> -DOUTFILE=<setup.exe> installer.nsi
;
; Per user, no admin: the app goes into the fixed folder
; %LOCALAPPDATA%\Programs\Termote (no directory page, so its files never land
; in a folder that holds other programs' files), which the user can write, so
; the app keeps updating itself. Self-update replaces only termote-desktop.exe:
; a file added beside it in the zip must be added here too, in the install
; and in the uninstall (the script refuses a zip entry this file does not
; delete).
;
; Every copy of the app, installed or portable, shares its data:
; %LOCALAPPDATA%\termote-desktop (settings, the device's sign-in, the locks
; and the update marker) and WebView2's %AppData%\termote-desktop.exe. Setup
; and uninstall refuse while any copy holds its locks; the uninstaller deletes
; that data only when asked, at these two fixed paths. The Termote CLI's
; %LOCALAPPDATA%\termote is never touched.

!ifndef VERSION | VIVERSION | ARCH | SRCDIR | ICON | OUTFILE
  !error "define VERSION, VIVERSION, ARCH, SRCDIR, ICON and OUTFILE"
!endif
!if "${ARCH}" != "amd64"
  !if "${ARCH}" != "arm64"
    !error "ARCH is amd64 or arm64"
  !endif
!endif

Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define APPEXE "termote-desktop.exe"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TermoteDesktop"
!define DATADIR "$LOCALAPPDATA\termote-desktop"
!define WEBVIEWDIR "$APPDATA\termote-desktop.exe"
!define UPDATEPREFIX ".termote-desktop-update-"
!define WRITEPREFIX ".termote-desktop-write-"
; Opening the app at login (desktop/internal/core/autostart_windows.go).
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define APPROVEDKEY "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"
; termote:// links (desktop/internal/core/link_handler_windows.go writes the
; same keys for a zip's copy, from its Settings > Desktop app).
!define LINKKEY "Software\Classes\termote"

Name "Termote"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Termote"
BrandingText "Termote ${VERSION}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VIVERSION}"
VIAddVersionKey /LANG=1033 "ProductName" "Termote"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "Termote desktop app setup"
VIAddVersionKey /LANG=1033 "CompanyName" "Termote"
VIAddVersionKey /LANG=1033 "LegalCopyright" "(c) Termote contributors"

!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include WordFunc.nsh
!include nsDialogs.nsh

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_NODESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APPEXE}"

!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

UninstPage custom un.DataPage un.DataPageLeave
!insertmacro MUI_UNPAGE_INSTFILES

; No language dialog: NSIS picks the one of the Windows UI language,
; English otherwise. The uninstaller uses the installer's (InstallerLanguage).
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Vietnamese"

!if "${ARCH}" == "amd64"
  LangString ArchRefused ${LANG_ENGLISH} "This setup is for 64-bit Windows: x64, or Arm with Windows 11. This computer runs $0 Windows."
  LangString ArchRefused ${LANG_VIETNAMESE} "Trình cài đặt này dành cho Windows 64-bit: x64, hoặc Arm chạy Windows 11. Máy này chạy Windows $0."
!else
  LangString ArchRefused ${LANG_ENGLISH} "This setup is for Windows on Arm. This computer runs $0 Windows: use the amd64 setup."
  LangString ArchRefused ${LANG_VIETNAMESE} "Trình cài đặt này dành cho Windows trên Arm. Máy này chạy Windows $0: hãy dùng bản amd64."
!endif
LangString Running ${LANG_ENGLISH} "Termote is running or updating itself, perhaps only as its tray icon with its window closed. Choose Quit Termote in the tray icon's menu, then click Retry."
LangString Running ${LANG_VIETNAMESE} "Termote đang chạy hoặc đang tự cập nhật, có thể chỉ còn biểu tượng ở khay hệ thống dù cửa sổ đã đóng. Hãy chọn Thoát Termote trong menu của biểu tượng đó, rồi bấm Thử lại."
LangString Pending ${LANG_ENGLISH} "An update of Termote did not finish. Open Termote once, then choose Quit Termote in its tray icon's menu, then click Retry."
LangString Pending ${LANG_VIETNAMESE} "Một lần cập nhật Termote chưa hoàn tất. Hãy mở Termote một lần, chọn Thoát Termote trong menu của biểu tượng ở khay hệ thống, rồi bấm Thử lại."
LangString DesktopShortcut ${LANG_ENGLISH} "Desktop shortcut"
LangString DesktopShortcut ${LANG_VIETNAMESE} "Lối tắt trên màn hình nền"
LangString UnTitle ${LANG_ENGLISH} "Uninstall Termote"
LangString UnTitle ${LANG_VIETNAMESE} "Gỡ cài đặt Termote"
LangString UnSubtitle ${LANG_ENGLISH} "Remove Termote from this computer."
LangString UnSubtitle ${LANG_VIETNAMESE} "Gỡ Termote khỏi máy này."
LangString UnInfo ${LANG_ENGLISH} "Termote will be removed from $INSTDIR."
LangString UnInfo ${LANG_VIETNAMESE} "Termote sẽ được gỡ khỏi $INSTDIR."
LangString Purge ${LANG_ENGLISH} "Also delete Termote's settings and sign-ins on this computer (used by every copy of Termote here)"
LangString Purge ${LANG_VIETNAMESE} "Xóa luôn cài đặt và thông tin đăng nhập của Termote trên máy này (dùng chung cho mọi bản Termote ở đây)"

Var Purge
Var PurgeBox
Var HadDesktop

; LockHeld: $R0 a lock file; $R1 1 while a copy of the app holds it open
; (opened with no sharing: the app keeps it open for its whole life), 0 when
; it is free or missing. Any other error counts as held.
!macro LOCKHELD UN
Function ${UN}LockHeld
  StrCpy $R1 0
  System::Call 'kernel32::CreateFileW(w r10, i 0x80000000, i 0, p 0, i 3, i 0x80, p 0) i .r12 ?e'
  Pop $R3
  ${If} $R2 = -1
    ${If} $R3 <> 2
    ${AndIf} $R3 <> 3
      StrCpy $R1 1
    ${EndIf}
  ${Else}
    System::Call 'kernel32::CloseHandle(i r12)'
  ${EndIf}
FunctionEnd
!macroend
!insertmacro LOCKHELD ""
!insertmacro LOCKHELD "un."

; CheckRunning refuses (Retry/Cancel; silent: cancel) while any copy of the
; app runs or updates itself: its running.lock or self-update.lock is held.
; Setup also refuses while an update marker is left, whose next start of the
; app finishes or undoes that update; the uninstaller removes it instead when
; it is this install's (un.OwnMarker).
!macro CHECKRUNNING UN
Function ${UN}CheckRunning
  retry:
  StrCpy $R0 "${DATADIR}\running.lock"
  Call ${UN}LockHeld
  StrCpy $R4 $R1
  StrCpy $R0 "${DATADIR}\self-update.lock"
  Call ${UN}LockHeld
  ${If} $R4 = 1
  ${OrIf} $R1 = 1
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(Running)" /SD IDCANCEL IDRETRY retry
    SetErrorLevel 2
    Quit
  ${EndIf}
  !if "${UN}" == ""
    ${If} ${FileExists} "${DATADIR}\update-pending.json"
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(Pending)" /SD IDCANCEL IDRETRY retry
      SetErrorLevel 2
      Quit
    ${EndIf}
  !endif
FunctionEnd
!macroend
!insertmacro CHECKRUNNING ""
!insertmacro CHECKRUNNING "un."

; RemoveLeftovers deletes what self-update leaves beside the exe, inside
; $INSTDIR only and by exact prefix: the staging folders and the write probes.
!macro REMOVELEFTOVERS UN
Function ${UN}RemoveLeftovers
  Delete "$INSTDIR\${APPEXE}.old"
  Delete "$INSTDIR\${APPEXE}.failed"
  FindFirst $0 $1 "$INSTDIR\${UPDATEPREFIX}*"
  ${DoWhile} $1 != ""
    StrLen $2 "${UPDATEPREFIX}"
    StrCpy $3 $1 $2
    ${If} $3 == "${UPDATEPREFIX}"
      RMDir /r "$INSTDIR\$1"
    ${EndIf}
    FindNext $0 $1
  ${Loop}
  FindClose $0
  FindFirst $0 $1 "$INSTDIR\${WRITEPREFIX}*"
  ${DoWhile} $1 != ""
    StrLen $2 "${WRITEPREFIX}"
    StrCpy $3 $1 $2
    ${If} $3 == "${WRITEPREFIX}"
      Delete "$INSTDIR\$1"
    ${EndIf}
    FindNext $0 $1
  ${Loop}
  FindClose $0
FunctionEnd
!macroend
!insertmacro REMOVELEFTOVERS ""
!insertmacro REMOVELEFTOVERS "un."

Section "-Termote" SecMain
  Call CheckRunning
  SetOutPath "$INSTDIR"
  File "/oname=${APPEXE}" "${SRCDIR}/${APPEXE}"
  File "/oname=LICENSE" "${SRCDIR}/LICENSE"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  Call RemoveLeftovers
  CreateShortcut "$SMPROGRAMS\Termote.lnk" "$INSTDIR\${APPEXE}"

  WriteRegStr HKCU "${UNKEY}" "DisplayName" "Termote"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNKEY}" "Publisher" "Termote"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\${APPEXE},0"
  WriteRegStr HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNKEY}" "InstallerLanguage" $LANGUAGE
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNKEY}" "EstimatedSize" $0
  WriteRegDWORD HKCU "${UNKEY}" "DesktopShortcut" 0
  ; termote:// links open this install: the link is the one argument.
  WriteRegStr HKCU "${LINKKEY}" "" "URL:Termote link"
  WriteRegStr HKCU "${LINKKEY}" "URL Protocol" ""
  WriteRegStr HKCU "${LINKKEY}\DefaultIcon" "" "$INSTDIR\${APPEXE},0"
  WriteRegStr HKCU "${LINKKEY}\shell\open\command" "" '"$INSTDIR\${APPEXE}" "%1"'
SectionEnd

Section /o "$(DesktopShortcut)" SecDesktop
  CreateShortcut "$DESKTOP\Termote.lnk" "$INSTDIR\${APPEXE}"
  WriteRegDWORD HKCU "${UNKEY}" "DesktopShortcut" 1
SectionEnd

; Unticked on an upgrade: the shortcut this installer made goes.
Section "-DesktopOff"
  ${IfNot} ${SectionIsSelected} ${SecDesktop}
  ${AndIf} $HadDesktop = 1
    Delete "$DESKTOP\Termote.lnk"
  ${EndIf}
SectionEnd

Function .onInit
  ; The stub is 32-bit: PROCESSOR_ARCHITEW6432 names the OS under WOW64.
  ReadEnvStr $0 PROCESSOR_ARCHITEW6432
  ${If} $0 == ""
    ReadEnvStr $0 PROCESSOR_ARCHITECTURE
  ${EndIf}
  !if "${ARCH}" == "amd64"
    ${IfNot} $0 == "AMD64"
    ${AndIfNot} $0 == "ARM64"
      MessageBox MB_OK|MB_ICONSTOP "$(ArchRefused)" /SD IDOK
      SetErrorLevel 2
      Quit
    ${EndIf}
  !else
    ${IfNot} $0 == "ARM64"
      MessageBox MB_OK|MB_ICONSTOP "$(ArchRefused)" /SD IDOK
      SetErrorLevel 2
      Quit
    ${EndIf}
  !endif
  Call CheckRunning
  ; An upgrade keeps the Desktop shortcut the user chose; a silent install
  ; adds one only with /DESKTOPSHORTCUT.
  ReadRegDWORD $HadDesktop HKCU "${UNKEY}" "DesktopShortcut"
  ${GetParameters} $1
  ClearErrors
  ${GetOptions} $1 "/DESKTOPSHORTCUT" $2
  ${If} $HadDesktop = 1
  ${OrIfNot} ${Errors}
    SectionSetFlags ${SecDesktop} ${SF_SELECTED}
  ${EndIf}
FunctionEnd

Function un.onInit
  ReadRegDWORD $0 HKCU "${UNKEY}" "InstallerLanguage"
  ${If} $0 <> 0
    StrCpy $LANGUAGE $0
  ${EndIf}
  Call un.CheckRunning
  ; Silent: the data stays unless /PURGE.
  StrCpy $Purge ${BST_UNCHECKED}
  ${un.GetParameters} $1
  ClearErrors
  ${un.GetOptions} $1 "/PURGE" $2
  ${IfNot} ${Errors}
    StrCpy $Purge ${BST_CHECKED}
  ${EndIf}
FunctionEnd

; un.OwnMarker: $R5 1 when the update marker names this install's exe as the
; copy it updates ("cur", JSON-escaped, case-insensitive), else 0. Another
; copy's marker (a portable one's) is how that copy recovers: it stays.
Function un.OwnMarker
  StrCpy $R5 0
  ClearErrors
  FileOpen $0 "${DATADIR}\update-pending.json" r
  ${IfNot} ${Errors}
    FileRead $0 $1
    FileClose $0
    ${un.WordReplace} "$INSTDIR\${APPEXE}" "\" "\\" "+" $2
    ClearErrors
    ${un.WordFind} $1 '"cur":"$2"' "E+1{" $3
    ${IfNot} ${Errors}
      StrCpy $R5 1
    ${EndIf}
  ${EndIf}
FunctionEnd

Function un.DataPage
  !insertmacro MUI_HEADER_TEXT "$(UnTitle)" "$(UnSubtitle)"
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateLabel} 0 0 100% 24u "$(UnInfo)"
  Pop $0
  ${NSD_CreateCheckbox} 0 36u 100% 30u "$(Purge)"
  Pop $PurgeBox
  ${NSD_SetState} $PurgeBox $Purge
  nsDialogs::Show
FunctionEnd

Function un.DataPageLeave
  ${NSD_GetState} $PurgeBox $Purge
FunctionEnd

Section "Uninstall"
  Call un.CheckRunning
  ReadRegDWORD $HadDesktop HKCU "${UNKEY}" "DesktopShortcut"
  Delete "$INSTDIR\${APPEXE}"
  Call un.RemoveLeftovers
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\uninstall.exe"
  Delete "$SMPROGRAMS\Termote.lnk"
  ${If} $HadDesktop = 1
    Delete "$DESKTOP\Termote.lnk"
  ${EndIf}
  DeleteRegKey HKCU "${UNKEY}"
  ; Opening at login, only when it runs this install's exe (the app writes
  ; exactly this command); another copy's (a zip's) stays.
  ReadRegStr $0 HKCU "${RUNKEY}" "Termote"
  ${If} $0 == '"$INSTDIR\${APPEXE}" --autostart'
    DeleteRegValue HKCU "${RUNKEY}" "Termote"
    DeleteRegValue HKCU "${APPROVEDKEY}" "Termote"
  ${EndIf}
  ; termote:// links, only when they open this install's exe; another copy's
  ; (a zip's, registered from its Settings) stays.
  ReadRegStr $0 HKCU "${LINKKEY}\shell\open\command" ""
  ${If} $0 == '"$INSTDIR\${APPEXE}" "%1"'
    DeleteRegKey HKCU "${LINKKEY}"
  ${EndIf}
  RMDir "$INSTDIR"
  ; This install's update marker and results name files that are gone now.
  Call un.OwnMarker
  ${If} $R5 = 1
    Delete "${DATADIR}\update-pending.json"
    Delete "${DATADIR}\update-*.result"
  ${EndIf}
  ${If} $Purge = ${BST_CHECKED}
    RMDir /r "${DATADIR}"
    RMDir /r "${WEBVIEWDIR}"
  ${EndIf}
SectionEnd
