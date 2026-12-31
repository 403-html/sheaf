; The installer for Windows, for one user and without administrator rights. tools/package windows makes it.
; It never touches mail and settings (%AppData%\sheaf) or passwords.
Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma
!include MUI2.nsh
!include x64.nsh
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sheaf"
!define WEBVIEW "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "Sheaf"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\Sheaf"
InstallDirRegKey HKCU "Software\Sheaf" "Folder"
BrandingText "Sheaf ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=1033 ProductName "Sheaf"
VIAddVersionKey /LANG=1033 FileDescription "Sheaf setup"
VIAddVersionKey /LANG=1033 FileVersion "${VERSION}"
VIAddVersionKey /LANG=1033 LegalCopyright ""

!define MUI_ICON "desktop\icon.ico"
!define MUI_UNICON "desktop\icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "desktop\setup.bmp"
!define MUI_FINISHPAGE_RUN "$INSTDIR\Sheaf.exe"
!define MUI_UNCONFIRMPAGE_TEXT_TOP "$(KEEPS)"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Polish"

LangString RUNS ${LANG_ENGLISH} "Sheaf is open. Close it, then choose Retry."
LangString RUNS ${LANG_POLISH} "Sheaf jest otwarty. Zamknij go i wybierz Ponów próbę."
LangString KEEPS ${LANG_ENGLISH} "This removes the program. Your settings, rules and passwords stay on this computer."
LangString KEEPS ${LANG_POLISH} "To usuwa program. Twoje ustawienia, reguły i hasła zostają na tym komputerze."
LangString NEEDS ${LANG_ENGLISH} "Sheaf needs Microsoft WebView2, and this computer does not have it. Open the download page of Microsoft?"
LangString NEEDS ${LANG_POLISH} "Sheaf potrzebuje Microsoft WebView2, a ten komputer go nie ma. Otworzyć stronę pobierania Microsoftu?"
LangString KIND ${LANG_ENGLISH} "Sheaf settings and rules"
LangString KIND ${LANG_POLISH} "Ustawienia i reguły Sheaf"

; Windows does not let anyone write to the file of a program that runs.
; It can also hold the file for a moment longer, so this tries for 5 seconds before it asks.
!macro WaitForClose
  StrCpy $1 0
  ${Do}
    ${IfNot} ${FileExists} "$INSTDIR\Sheaf.exe"
      ${Break}
    ${EndIf}
    ClearErrors
    FileOpen $0 "$INSTDIR\Sheaf.exe" a
    ${IfNot} ${Errors}
      FileClose $0
      ${Break}
    ${EndIf}
    ${If} $1 < 10
      IntOp $1 $1 + 1
      Sleep 500
      ${Continue}
    ${EndIf}
    ${If} ${Cmd} `MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(RUNS)" /SD IDCANCEL IDCANCEL`
      SetErrorLevel 2
      Quit
    ${EndIf}
  ${Loop}
!macroend

; The setup has the program for two types of processor and installs one.
Function .onInit
  SectionGetSize 0 $0
  IntOp $0 $0 / 2
  SectionSetSize 0 $0
FunctionEnd

Section
  !insertmacro WaitForClose
  SetOutPath "$INSTDIR"
  ${If} ${IsNativeARM64}
    File "/oname=Sheaf.exe" "build\sheaf-windows-arm64.exe"
  ${Else}
    File "/oname=Sheaf.exe" "build\sheaf-windows-amd64.exe"
  ${EndIf}
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Sheaf.lnk" "$INSTDIR\Sheaf.exe"

  WriteRegStr HKCU "Software\Sheaf" "Folder" "$INSTDIR"
  WriteRegStr HKCU "Software\Classes\.sheaf" "" "Sheaf.file"
  WriteRegStr HKCU "Software\Classes\Sheaf.file" "" "$(KIND)"
  WriteRegStr HKCU "Software\Classes\Sheaf.file\DefaultIcon" "" "$INSTDIR\Sheaf.exe,0"
  WriteRegStr HKCU "Software\Classes\Sheaf.file\shell\open\command" "" '"$INSTDIR\Sheaf.exe" "%1"'
  System::Call "shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)"

  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "Sheaf"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\Sheaf.exe"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "403-html"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
  SectionGetSize 0 $0
  WriteRegDWORD HKCU "${UNINSTALL}" "EstimatedSize" $0

  ReadRegStr $0 HKLM "SOFTWARE\${WEBVIEW}" "pv"
  ReadRegStr $1 HKCU "Software\${WEBVIEW}" "pv"
  ${If} "$0$1" == ""
    ${If} ${Cmd} `MessageBox MB_YESNO|MB_ICONINFORMATION "$(NEEDS)" /SD IDNO IDYES`
      ExecShell "open" "https://developer.microsoft.com/microsoft-edge/webview2/"
    ${EndIf}
  ${EndIf}
SectionEnd

Section Uninstall
  !insertmacro WaitForClose
  Delete "$INSTDIR\Sheaf.exe"
  Delete "$INSTDIR\Sheaf.exe.old.*" ; from an update
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Sheaf.lnk"
  ; Only the cache of the window.
  RMDir /r "$LOCALAPPDATA\sheaf\window"
  RMDir "$LOCALAPPDATA\sheaf"
  ; The entry that "Start with the computer" makes.
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "io.github._403_html.Sheaf"
  DeleteRegKey HKCU "Software\Classes\Sheaf.file"
  DeleteRegKey HKCU "Software\Classes\.sheaf"
  DeleteRegKey HKCU "Software\Sheaf"
  DeleteRegKey HKCU "${UNINSTALL}"
  System::Call "shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)"
SectionEnd
