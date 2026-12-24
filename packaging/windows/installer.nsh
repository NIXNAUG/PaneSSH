; What PaneSSH adds to the installer mygo build makes: it installs for the
; computer, as administrator, and says so plainly when Windows does not let
; it write.
RequestExecutionLevel admin
InstallDir "$PROGRAMFILES64\PaneSSH"

!include "FileFunc.nsh"

; An update from the app itself runs the installer with /S /REOPEN: the app
; opens again when it is done. Explorer opens it, as the user: the installer
; itself is an administrator, which the app must not be.
!macro reopen
  ClearErrors
  ${GetParameters} $R0
  ${GetOptions} $R0 "/REOPEN" $R1
  IfErrors +2
    Exec '"$WINDIR\explorer.exe" "$INSTDIR\PaneSSH.exe"'
  ClearErrors
!macroend

!macro customInstall
  !insertmacro reopen
!macroend

!macro customInit
  ClearErrors
  CreateDirectory "$INSTDIR"
  FileOpen $0 "$INSTDIR\write-test.tmp" w
  IfErrors 0 writable
    MessageBox MB_OK|MB_ICONSTOP "没有权限写入 $INSTDIR，无法安装。$\r$\n$\r$\n常见原因是安装包所在的文件夹被某个工具标记成了低信任。请把安装包移到“下载”文件夹再运行，或者用旁边的 install-PaneSSH.cmd 安装。$\r$\n$\r$\nPaneSSH cannot write to this folder. Move the installer to Downloads and run it again, or use install-PaneSSH.cmd." /SD IDOK
    !insertmacro reopen
    SetErrorLevel 2
    Quit
  writable:
  FileClose $0
  Delete "$INSTDIR\write-test.tmp"
!macroend
