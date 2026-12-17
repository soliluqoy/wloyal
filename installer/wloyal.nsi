Unicode True
!include "MUI2.nsh"

!define APP_NAME "Loyal 6GB"
!define APP_VERSION "0.1.0"
!define APP_PUBLISHER "wloyal"
!define APP_EXE "wloyal.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Loyal6GB"

Name "${APP_NAME}"
OutFile "..\dist\wloyal-setup-${APP_VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\${APP_NAME}"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
RequestExecutionLevel user

SetCompressor /SOLID lzma
SetCompressorDictSize 32

!define MUI_ABORTWARNING
!define MUI_ICON "..\app\wloyal.ico"
!define MUI_UNICON "..\app\wloyal.ico"

!define MUI_WELCOMEPAGE_TITLE "Welcome to ${APP_NAME}"
!define MUI_WELCOMEPAGE_TEXT "This will install ${APP_NAME} (v${APP_VERSION}) on your computer.$\r$\n$\r$\nNo administrator rights are required. On first launch, the app will download the 6.16 GB model once (or let you select an existing loyal-6gb.gguf file) so everything runs 100% offline.$\r$\n$\r$\nClick Next to continue."

!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Launch ${APP_NAME}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Section "${APP_NAME} (required)" SecCore
  SectionIn RO

  ; Stop running instance cleanly if upgrading
  nsExec::Exec 'taskkill /F /IM ${APP_EXE}'
  Sleep 300

  SetOutPath "$INSTDIR"
  File "..\bin\wloyal.exe"
  File "..\bin\llama-server.exe"

  SetOutPath "$INSTDIR\runtime"
  File "..\runtime\SHA256SUMS"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\Uninstall ${APP_NAME}.lnk" "$INSTDIR\uninstall.exe" "" "$INSTDIR\uninstall.exe" 0

  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "https://github.com/soliluqoy/wloyal"
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" 26500
SectionEnd

Section "Desktop Shortcut" SecDesktop
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCore} "Installs the ${APP_NAME} desktop app and patched llama-server engine (~26 MB)."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "Adds a ${APP_NAME} shortcut to your Desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  nsExec::Exec 'taskkill /F /IM ${APP_EXE}'
  Sleep 300

  Delete "$INSTDIR\wloyal.exe"
  Delete "$INSTDIR\llama-server.exe"
  Delete "$INSTDIR\runtime\SHA256SUMS"
  RMDir "$INSTDIR\runtime"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}\Uninstall ${APP_NAME}.lnk"
  RMDir "$SMPROGRAMS\${APP_NAME}"
  Delete "$DESKTOP\${APP_NAME}.lnk"

  DeleteRegKey HKCU "${UNINST_KEY}"

  IfSilent done_data
  IfFileExists "$LOCALAPPDATA\wloyal\*.*" 0 done_data
    MessageBox MB_YESNO|MB_ICONQUESTION "Also delete saved settings and the downloaded 6.16 GB model in:$\r$\n$LOCALAPPDATA\wloyal?$\r$\n$\r$\nChoose No if you plan to reinstall or upgrade later." /SD IDNO IDNO done_data
    RMDir /r "$LOCALAPPDATA\wloyal"
  done_data:
SectionEnd
