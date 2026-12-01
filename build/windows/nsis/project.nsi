Unicode true

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows you to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
## 
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the wails_tools.nsh file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "my-project" # Default "image-studio"
## !define INFO_COMPANYNAME    "My Company" # Default "My Company"
## !define INFO_PRODUCTNAME    "My Product Name" # Default "My Product"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "0.1.0"
## !define INFO_COPYRIGHT      "(c) Now, My Company" # Default "© 2026, My Company"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
## !define WAILS_INSTALL_SCOPE     "user"             # Default "machine" - set to "user" for per-user install ($LOCALAPPDATA) without UAC prompt
####
## Include the wails tools
####
!include "wails_tools.nsh"
!include "StrFunc.nsh"
!include "WinMessages.nsh"

${StrStr}
${UnStrStr}

!define PRODUCT_CLI_EXECUTABLE "${INFO_PROJECTNAME}-cli.exe"

; PATH 写入位置随安装范围变化，避免普通用户安装时请求管理员权限。
!if "${WAILS_INSTALL_SCOPE}" == "user"
    !define PATH_REG_ROOT HKCU
    !define PATH_REG_KEY "Environment"
!else
    !define PATH_REG_ROOT HKLM
    !define PATH_REG_KEY "SYSTEM\CurrentControlSet\Control\Session Manager\Environment"
!endif

Var OldInstallDir
Var PathEntry
Var PathValue
Var PathRest
Var PathSeg
Var PathResult
Var PathSep
Var PathLen
Var PathSepLen
Var PathFound

!define WAILS_WIN10_REQUIRED "需要 Windows 10 或更高版本才能安装。"
!define WAILS_ARCHITECTURE_NOT_SUPPORTED "此安装包不支持当前系统架构。支持的架构为 ${ARCH}。"
!define WAILS_INSTALL_WEBVIEW_DETAILPRINT "正在安装 WebView2 运行时"

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} 安装向导"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI2.nsh"

!define MUI_ICON "..\image-studio.ico"
!define MUI_UNICON "..\image-studio.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
# !insertmacro MUI_PAGE_LICENSE "resources\eula.txt" # Adds a EULA page to the installer
!define MUI_PAGE_HEADER_TEXT "选择安装目录"
!define MUI_PAGE_HEADER_SUBTEXT "选择安装 Image Studio 的文件夹。"
!define MUI_DIRECTORYPAGE_TEXT_TOP "你可以使用下面的路径，也可以单击「浏览」选择其他文件夹。"
!define MUI_DIRECTORYPAGE_TEXT_DESTINATION "安装目录"
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
Page custom ImageFormatsPage
!insertmacro MUI_PAGE_INSTFILES # Installing page.

!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION OpenDefaultAppsSettings
!define MUI_FINISHPAGE_RUN_TEXT "设置为默认打开方式（打开 Windows 设置）"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!define MUI_PAGE_CUSTOMFUNCTION_SHOW ShowDefaultAppsOption
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "SimpChinese"
!include "image_associations.nsh"

## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
!if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
!else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif
ShowInstDetails show # This will always show the installation details.

Function .onInit
   !insertmacro wails.checkArchitecture
   !insertmacro wails.setShellContext
   SetRegView 64

   ; 首次安装全选。覆盖安装时保留上次的勾选，包括全部取消的情况。
   ClearErrors
   ReadRegDWORD $SelectedImageFormats SHCTX "${UNINST_KEY}" "ImageFileTypes"
   ${If} ${Errors}
       StrCpy $SelectedImageFormats ${ALL_IMAGE_FORMATS}
   ${EndIf}

   ; 覆盖升级：记录旧安装目录，用于迁移 PATH 条目；仅在未用 /D 指定目录时沿用旧目录。
   ReadRegStr $OldInstallDir SHCTX "${UNINST_KEY}" "InstallLocation"
   !if "${WAILS_INSTALL_SCOPE}" == "user"
       StrCpy $1 "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
   !else
       StrCpy $1 "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
   !endif
   ${If} $INSTDIR == $1
       ${If} $OldInstallDir != ""
           StrCpy $INSTDIR $OldInstallDir
       ${EndIf}
   ${EndIf}
FunctionEnd

Function NotifyEnvironmentChange
    System::Call 'user32::SendMessageTimeoutW(i ${HWND_BROADCAST}, i ${WM_SETTINGCHANGE}, i 0, w "Environment", i 2, i 5000, p 0)'
FunctionEnd

Function un.NotifyEnvironmentChange
    System::Call 'user32::SendMessageTimeoutW(i ${HWND_BROADCAST}, i ${WM_SETTINGCHANGE}, i 0, w "Environment", i 2, i 5000, p 0)'
FunctionEnd

; 将 $PathEntry 追加到 PATH；已存在时保持不变。
Function AddPathEntry
    ReadRegStr $PathValue ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path"
    StrCmp $PathValue "" add_path_empty

    StrCpy $PathRest $PathValue
    StrCpy $PathFound 0
add_path_scan:
    StrCmp $PathRest "" add_path_scan_done
    ${StrStr} $PathSep $PathRest ";"
    StrCmp $PathSep "" add_path_last
    StrLen $PathLen $PathRest
    StrLen $PathSepLen $PathSep
    IntOp $PathLen $PathLen - $PathSepLen
    StrCpy $PathSeg $PathRest $PathLen
    IntOp $PathLen $PathLen + 1
    StrCpy $PathRest $PathRest "" $PathLen
    Goto add_path_check
add_path_last:
    StrCpy $PathSeg $PathRest
    StrCpy $PathRest ""
add_path_check:
    StrCmp $PathSeg "$PathEntry" 0 add_path_scan
    StrCpy $PathFound 1

add_path_scan_done:
    StrCmp $PathFound 1 0 add_path_append
    Return

add_path_append:
    StrCpy $PathValue "$PathValue;$PathEntry"
add_path_write:
    WriteRegExpandStr ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path" "$PathValue"
    Call NotifyEnvironmentChange
    Return

add_path_empty:
    StrCpy $PathValue "$PathEntry"
    Goto add_path_write
FunctionEnd

; 升级更换安装目录时，从 PATH 中移除旧目录。
Function RemovePathEntry
    ReadRegStr $PathValue ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path"
    StrCmp $PathValue "" remove_inst_path_done

    StrCpy $PathRest $PathValue
    StrCpy $PathResult ""
remove_inst_path_scan:
    StrCmp $PathRest "" remove_inst_path_write
    ${StrStr} $PathSep $PathRest ";"
    StrCmp $PathSep "" remove_inst_path_last
    StrLen $PathLen $PathRest
    StrLen $PathSepLen $PathSep
    IntOp $PathLen $PathLen - $PathSepLen
    StrCpy $PathSeg $PathRest $PathLen
    IntOp $PathLen $PathLen + 1
    StrCpy $PathRest $PathRest "" $PathLen
    Goto remove_inst_path_check
remove_inst_path_last:
    StrCpy $PathSeg $PathRest
    StrCpy $PathRest ""
remove_inst_path_check:
    StrCmp $PathSeg "" remove_inst_path_scan
    StrCmp $PathSeg "$PathEntry" 0 remove_inst_path_keep
    Goto remove_inst_path_scan

remove_inst_path_keep:
    StrCmp $PathResult "" 0 remove_inst_path_append
    StrCpy $PathResult "$PathSeg"
    Goto remove_inst_path_scan
remove_inst_path_append:
    StrCpy $PathResult "$PathResult;$PathSeg"
    Goto remove_inst_path_scan

remove_inst_path_write:
    StrCmp $PathResult "$PathValue" remove_inst_path_done
    WriteRegExpandStr ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path" "$PathResult"
    Call NotifyEnvironmentChange
remove_inst_path_done:
    Return
FunctionEnd

; 从 PATH 中移除所有与 $PathEntry 完全相同的分段。
Function un.RemovePathEntry
    ReadRegStr $PathValue ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path"
    StrCmp $PathValue "" remove_path_done

    StrCpy $PathRest $PathValue
    StrCpy $PathResult ""
remove_path_scan:
    StrCmp $PathRest "" remove_path_write
    ${UnStrStr} $PathSep $PathRest ";"
    StrCmp $PathSep "" remove_path_last
    StrLen $PathLen $PathRest
    StrLen $PathSepLen $PathSep
    IntOp $PathLen $PathLen - $PathSepLen
    StrCpy $PathSeg $PathRest $PathLen
    IntOp $PathLen $PathLen + 1
    StrCpy $PathRest $PathRest "" $PathLen
    Goto remove_path_check
remove_path_last:
    StrCpy $PathSeg $PathRest
    StrCpy $PathRest ""
remove_path_check:
    StrCmp $PathSeg "" remove_path_scan
    StrCmp $PathSeg "$PathEntry" 0 remove_path_keep
    Goto remove_path_scan

remove_path_keep:
    StrCmp $PathResult "" 0 remove_path_append
    StrCpy $PathResult "$PathSeg"
    Goto remove_path_scan
remove_path_append:
    StrCpy $PathResult "$PathResult;$PathSeg"
    Goto remove_path_scan

remove_path_write:
    StrCmp $PathResult "$PathValue" remove_path_done
    WriteRegExpandStr ${PATH_REG_ROOT} "${PATH_REG_KEY}" "Path" "$PathResult"
    Call un.NotifyEnvironmentChange
remove_path_done:
    Return
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    
    !insertmacro wails.files

    ; Agent CLI 随应用安装，并默认把安装目录加入 PATH。
    File "/oname=${PRODUCT_CLI_EXECUTABLE}" "..\..\..\bin\image-studio-cli.exe"

    StrCmp $OldInstallDir "" cli_path_update
    StrCmp $OldInstallDir "$INSTDIR" cli_path_update
    StrCpy $PathEntry "$OldInstallDir"
    Call RemovePathEntry
cli_path_update:
    StrCpy $PathEntry "$INSTDIR"
    Call AddPathEntry

    ; 安装配置模板与项目说明。升级时更新模板，但不覆盖用户已有的 config.yaml。
    SetOutPath "$INSTDIR\server\config"
    File "/oname=config.example.yaml" "..\..\..\server\config\config.example.yaml"
    SetOverwrite off
    File "/oname=config.yaml" "..\..\..\server\config\config.example.yaml"
    SetOverwrite on

    SetOutPath "$INSTDIR"
    File "/oname=README.md" "..\..\..\README.md"

    ; 确保数据目录存在；升级安装不会清空旧图片与数据库。
    CreateDirectory "$INSTDIR\server\data\images"

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    Call RegisterImageAssociations
    !insertmacro wails.associateCustomProtocols
    
    !insertmacro wails.writeUninstaller

    ; 记录安装目录，供下次覆盖升级使用。
    !if "${WAILS_INSTALL_SCOPE}" == "user"
        WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    !else
        WriteRegStr HKLM "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    !endif
SectionEnd

Section "uninstall" 
    !insertmacro wails.setShellContext
    SetRegView 64

    ; 清理由当前安装写入的登录启动项，避免删除其他目录中的同名应用设置。
    ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "ImageStudio"
    StrCmp $0 '$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" --start-in-tray' removeAutostart
    StrCmp $0 "$INSTDIR\${PRODUCT_EXECUTABLE} --start-in-tray" removeAutostart autostartDone
    removeAutostart:
        DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "ImageStudio"
    autostartDone:

    ; 从 PATH 移除安装目录，避免卸载后残留无效命令。
    StrCpy $PathEntry "$INSTDIR"
    Call un.RemovePathEntry

    ; 默认保留配置和图片数据；仅在用户明确确认时删除。静默卸载自动保留。
    IfFileExists "$INSTDIR\server\data\*.*" 0 dataKept
        MessageBox MB_YESNO|MB_ICONQUESTION "是否同时删除本地配置和图片数据？$\r$\n选择“否”将保留，重新安装后可以继续使用。" /SD IDNO IDYES deleteData
        Goto dataKept
    deleteData:
        RMDir /r "$INSTDIR\server\data"
        Delete "$INSTDIR\server\config\config.yaml"
    dataKept:

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    ; 只删除程序文件，保留用户配置与数据目录。
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    Delete "$INSTDIR\${PRODUCT_CLI_EXECUTABLE}"
    Delete "$INSTDIR\README.md"
    Delete "$INSTDIR\server\config\config.example.yaml"

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    Call un.RemoveImageAssociations
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller

    ; 仅当目录为空时移除；config.yaml 或 data 存在时会自动保留。
    RMDir "$INSTDIR\server\config"
    RMDir "$INSTDIR\server"
    RMDir "$INSTDIR"
SectionEnd
