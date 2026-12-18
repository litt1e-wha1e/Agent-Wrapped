Unicode True
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define APP "Agent Wrapped"
!define ID "AgentWrapped"
!define VER "1.3.0"
!define ARP "Software\Microsoft\Windows\CurrentVersion\Uninstall\AgentWrapped"
Name "${APP}"
OutFile "..\dist\Agent-Wrapped-Setup-${VER}-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "1.3.0.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "FileDescription" "${APP} Setup"
VIAddVersionKey "FileVersion" "${VER}"
VIAddVersionKey "LegalCopyright" "2026 Agent Wrapped contributors"
VIAddVersionKey "ProductVersion" "${VER}"
!define MUI_ICON "app.ico"
!define MUI_UNICON "app.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\AgentWrapped.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!define MUI_WELCOMEPAGE_TITLE "安装 Agent Wrapped"
!define MUI_WELCOMEPAGE_TEXT "把本机的 AI 对话变成一份个人回顾。$\r$\n$\r$\n应用只读取本机 Codex 与 Antigravity 历史，统计结果保存在当前用户目录。$\r$\n$\r$\n运行需要 Microsoft Edge WebView2。升级前请先从系统托盘退出旧版。"
!define MUI_UNCONFIRMPAGE_TEXT_TOP "卸载应用与快捷方式，保留本机统计和偏好。若要移除统计，请先在设置中清空缓存。原始对话文件始终保留。"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
Var isolated
Function .onInit
  SetShellVarContext current
  SetRegView 64
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "此版本需要 64 位 Windows。" /SD IDOK
    Abort
  ${EndIf}
  StrCpy $isolated "0"
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/ISOLATED" $1
  ${IfNot} ${Errors}
    StrCpy $isolated "1"
  ${EndIf}
  ${If} $isolated == "0"
    ReadRegStr $1 HKCU "${ARP}" "InstallLocation"
    ${If} $1 != ""
      StrCpy $INSTDIR $1
    ${EndIf}
  ${EndIf}
FunctionEnd

Section "Agent Wrapped 桌面应用" Core
  SectionIn RO
  SetOutPath "$INSTDIR"
  ; Existing unrelated files are never treated as a previous installation.
  ReadINIStr $2 "$INSTDIR\AgentWrapped.install.ini" "Install" "Product"
  ${If} $2 != "${ID}"
    IfFileExists "$INSTDIR\AgentWrapped.exe" inuse 0
    IfFileExists "$INSTDIR\Uninstall.exe" inuse 0
    IfFileExists "$INSTDIR\Agent-Wrapped-LICENSE.txt" inuse 0
    IfFileExists "$INSTDIR\Agent-Wrapped-NOTICES.txt" inuse 0
    IfFileExists "$INSTDIR\AgentWrapped.install.ini" inuse free
    inuse:
    MessageBox MB_ICONSTOP|MB_OK "此位置已有同名文件，请为应用选择单独的目录。" /SD IDOK
    Abort
    free:
  ${EndIf}
  SetOverwrite on
  File "..\dist\AgentWrapped.exe"
  File "/oname=Agent-Wrapped-LICENSE.txt" "..\LICENSE"
  File "/oname=Agent-Wrapped-NOTICES.txt" "..\THIRD_PARTY_NOTICES.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteINIStr "$INSTDIR\AgentWrapped.install.ini" "Install" "Product" "${ID}"
  ${If} $isolated == "1"
    WriteINIStr "$INSTDIR\AgentWrapped.install.ini" "Install" "Isolated" "1"
  ${Else}
    WriteINIStr "$INSTDIR\AgentWrapped.install.ini" "Install" "Isolated" "0"
    CreateShortcut "$SMPROGRAMS\Agent Wrapped.lnk" "$INSTDIR\AgentWrapped.exe"
    WriteRegStr HKCU "${ARP}" "DisplayName" "${APP}"
    WriteRegStr HKCU "${ARP}" "DisplayIcon" "$INSTDIR\AgentWrapped.exe"
    WriteRegStr HKCU "${ARP}" "DisplayVersion" "${VER}"
    WriteRegStr HKCU "${ARP}" "Publisher" "Agent Wrapped contributors"
    WriteRegStr HKCU "${ARP}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${ARP}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
    WriteRegStr HKCU "${ARP}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
    WriteRegDWORD HKCU "${ARP}" "NoModify" 1
    WriteRegDWORD HKCU "${ARP}" "NoRepair" 1
    ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
    WriteRegDWORD HKCU "${ARP}" "EstimatedSize" $0
  ${EndIf}
SectionEnd

Section /o "添加桌面快捷方式" Shortcut
  ${If} $isolated != "1"
    CreateShortcut "$DESKTOP\Agent Wrapped.lnk" "$INSTDIR\AgentWrapped.exe"
    WriteINIStr "$INSTDIR\AgentWrapped.install.ini" "Install" "DesktopShortcut" "1"
  ${EndIf}
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${Core} "安装桌面应用、开源许可和卸载程序，并在开始菜单中创建快捷方式。"
  !insertmacro MUI_DESCRIPTION_TEXT ${Shortcut} "仅为当前用户添加桌面快捷方式。"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  SetShellVarContext current
  SetRegView 64
  ReadINIStr $isolated "$INSTDIR\AgentWrapped.install.ini" "Install" "Isolated"
  ReadINIStr $2 "$INSTDIR\AgentWrapped.install.ini" "Install" "Product"
  ${If} $2 != "${ID}"
  ${OrIf} $isolated == ""
    MessageBox MB_ICONSTOP|MB_OK "此目录没有 Agent Wrapped 安装记录。" /SD IDOK
    Abort
  ${EndIf}
  ClearErrors
  Delete "$INSTDIR\AgentWrapped.exe"
  ${If} ${Errors}
    MessageBox MB_ICONSTOP|MB_OK "请从系统托盘退出 Agent Wrapped 后重试。" /SD IDOK
    Abort
  ${EndIf}
  ${If} $isolated == "0"
    ReadRegStr $1 HKCU "${ARP}" "InstallLocation"
    ${If} $1 == $INSTDIR
      Delete "$SMPROGRAMS\Agent Wrapped.lnk"
      ReadINIStr $2 "$INSTDIR\AgentWrapped.install.ini" "Install" "DesktopShortcut"
      ${If} $2 == "1"
        Delete "$DESKTOP\Agent Wrapped.lnk"
      ${EndIf}
      DeleteRegKey HKCU "${ARP}"
    ${EndIf}
  ${EndIf}
  Delete "$INSTDIR\Agent-Wrapped-LICENSE.txt"
  Delete "$INSTDIR\Agent-Wrapped-NOTICES.txt"
  Delete "$INSTDIR\AgentWrapped.install.ini"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
