Unicode True
!include "MUI2.nsh"

!define APP_NAME "Solusi"
!define APP_VERSION "0.2.0"
!define APP_PUBLISHER "Solusi"
!define APP_EXE "solusi.exe"
!define HARNESS_EXE "solusi-harness.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Solusi"

Name "${APP_NAME}"
OutFile "..\dist\solusi-setup-${APP_VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\${APP_NAME}"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
RequestExecutionLevel user

SetCompressor /SOLID lzma
SetCompressorDictSize 32

!define MUI_ABORTWARNING
!define MUI_ICON "..\app\wloyal.ico"
!define MUI_UNICON "..\app\wloyal.ico"

!define MUI_WELCOMEPAGE_TITLE "Welcome to ${APP_NAME}"
!define MUI_WELCOMEPAGE_TEXT "This will install ${APP_NAME} (v${APP_VERSION}) — your private standalone desktop AI workspace for documents, research, spreadsheets, and MCP tools.$\r$\n$\r$\nNo administrator rights, Python, or Node.js are required. On first launch, choose your local Apache 2.0 model — Loyal 6GB (6.16 GB) or compact Nanbeige4.3-3B (2.79–3.72 GB) — or reuse an existing .gguf file.$\r$\n$\r$\nClick Next to continue."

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
  nsExec::Exec 'taskkill /F /IM ${HARNESS_EXE}'
  Sleep 300

  SetOutPath "$INSTDIR"
  File "..\bin\${APP_EXE}"
  File "..\bin\${HARNESS_EXE}"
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
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" 58000
SectionEnd

Section "Desktop Shortcut" SecDesktop
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCore} "Installs the ${APP_NAME} desktop app, AI harness engine (with embedded UI, document suite & MCP host), and patched llama-server engine."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "Adds a ${APP_NAME} shortcut to your Desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  nsExec::Exec 'taskkill /F /IM ${APP_EXE}'
  nsExec::Exec 'taskkill /F /IM ${HARNESS_EXE}'
  Sleep 300

  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\${HARNESS_EXE}"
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
  IfFileExists "$LOCALAPPDATA\Solusi\*.*" 0 done_data
    MessageBox MB_YESNO|MB_ICONQUESTION "Also delete saved workspaces, settings, and downloaded local models in:$\r$\n$LOCALAPPDATA\Solusi?$\r$\n$\r$\nChoose No if you plan to reinstall or upgrade later." /SD IDNO IDNO done_data
    RMDir /r "$LOCALAPPDATA\Solusi"
  done_data:
SectionEnd
