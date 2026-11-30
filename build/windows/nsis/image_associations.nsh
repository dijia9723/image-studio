!include "nsDialogs.nsh"

!define IMAGE_PROG_ID "ImageStudio.Image"
!define IMAGE_CAPABILITIES "Software\Image Studio\Capabilities"
!define IMAGE_APP_KEY "Software\Classes\Applications\${PRODUCT_EXECUTABLE}"
!define FOLDER_VERB_KEY "Software\Classes\Directory\shell\ImageStudio"
!define IMAGE_COMMAND '$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\"'
!define IMAGE_APP_ICON '$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\",0'
!define ALL_IMAGE_FORMATS 31

Var SelectedImageFormats
Var ImagePng
Var ImageJpg
Var ImageJpeg
Var ImageWebp
Var ImageGif

!macro EachImageFormat ACTION
    !insertmacro ${ACTION} ".png"  "PNG（.png）"   ImagePng  1 0u   29u
    !insertmacro ${ACTION} ".jpg"  "JPEG（.jpg）"  ImageJpg  2 150u 29u
    !insertmacro ${ACTION} ".jpeg" "JPEG（.jpeg）" ImageJpeg 4 0u   47u
    !insertmacro ${ACTION} ".webp" "WebP（.webp）" ImageWebp 8 150u 47u
    !insertmacro ${ACTION} ".gif"  "GIF（.gif）"   ImageGif 16 0u   65u
!macroend

!macro ShowImageFormat EXT LABEL CONTROL MASK X Y
    ${NSD_CreateCheckbox} ${X} ${Y} 144u 13u "${LABEL}"
    Pop $${CONTROL}
    IntOp $0 $SelectedImageFormats & ${MASK}
    ${If} $0 != 0
        ${NSD_Check} $${CONTROL}
    ${EndIf}
    ${NSD_OnClick} $${CONTROL} SaveImageFormats
!macroend

!macro ReadImageFormat EXT LABEL CONTROL MASK X Y
    ${NSD_GetState} $${CONTROL} $0
    ${If} $0 == ${BST_CHECKED}
        IntOp $SelectedImageFormats $SelectedImageFormats | ${MASK}
    ${EndIf}
!macroend

Function ImageFormatsPage
    !insertmacro MUI_HEADER_TEXT "选择图片格式" "选择要添加到 Windows「打开方式」的图片后缀。"
    nsDialogs::Create 1018
    Pop $0
    ${If} $0 == error
        Abort
    ${EndIf}

    ${NSD_CreateLabel} 0 0 100% 22u "勾选的格式可以用 Image Studio 打开。你可以取消不需要的格式。"
    Pop $0
    !insertmacro EachImageFormat ShowImageFormat
    ${NSD_CreateLabel} 0 91u 100% 30u "如需设为默认打开方式，可在安装完成页打开 Windows 设置并确认。"
    Pop $0

    nsDialogs::Show
FunctionEnd

Function SaveImageFormats
    Pop $0
    StrCpy $SelectedImageFormats 0
    !insertmacro EachImageFormat ReadImageFormat
FunctionEnd

Function ShowDefaultAppsOption
    ${If} $SelectedImageFormats == 0
        ShowWindow $mui.FinishPage.Run ${SW_HIDE}
    ${EndIf}
FunctionEnd

Function OpenDefaultAppsSettings
    ${If} $SelectedImageFormats == 0
        Return
    ${EndIf}
    ClearErrors
    !if "${WAILS_INSTALL_SCOPE}" == "user"
        ExecShell "open" "ms-settings:defaultapps?registeredAppUser=ImageStudio"
    !else
        ExecShell "open" "ms-settings:defaultapps?registeredAppMachine=ImageStudio"
    !endif
    ${If} ${Errors}
        ExecShell "open" "ms-settings:defaultapps"
    ${EndIf}
FunctionEnd

!macro RemoveImageFormat EXT LABEL CONTROL MASK X Y
    DeleteRegValue SHCTX "Software\Classes\${EXT}\OpenWithProgids" "${IMAGE_PROG_ID}"
!macroend

!macro RegisterImageFormat EXT LABEL CONTROL MASK X Y
    IntOp $0 $SelectedImageFormats & ${MASK}
    ${If} $0 != 0
        WriteRegStr SHCTX "Software\Classes\${EXT}\OpenWithProgids" "${IMAGE_PROG_ID}" ""
        WriteRegStr SHCTX "${IMAGE_APP_KEY}\SupportedTypes" "${EXT}" ""
        WriteRegStr SHCTX "${IMAGE_CAPABILITIES}\FileAssociations" "${EXT}" "${IMAGE_PROG_ID}"
    ${Else}
        !insertmacro RemoveImageFormat "${EXT}" "${LABEL}" ${CONTROL} ${MASK} ${X} ${Y}
    ${EndIf}
!macroend

Function RegisterImageAssociations
    WriteRegDWORD SHCTX "${UNINST_KEY}" "ImageFileTypes" $SelectedImageFormats
    WriteRegStr SHCTX "${FOLDER_VERB_KEY}" "" "用 Image Studio 打开"
    WriteRegStr SHCTX "${FOLDER_VERB_KEY}" "Icon" "${IMAGE_APP_ICON}"
    WriteRegStr SHCTX "${FOLDER_VERB_KEY}\command" "" "${IMAGE_COMMAND}"

    ; 重新写入本应用支持的类型，并清理旧版 SupportedTypes 下按后缀创建的子键。
    DeleteRegKey SHCTX "${IMAGE_APP_KEY}\SupportedTypes"
    DeleteRegKey SHCTX "${IMAGE_CAPABILITIES}\FileAssociations"
    ${If} $SelectedImageFormats != 0
        WriteRegStr SHCTX "Software\Classes\${IMAGE_PROG_ID}" "" "Image Studio 图片"
        WriteRegStr SHCTX "Software\Classes\${IMAGE_PROG_ID}\DefaultIcon" "" "${IMAGE_APP_ICON}"
        WriteRegStr SHCTX "Software\Classes\${IMAGE_PROG_ID}\shell\open\command" "" "${IMAGE_COMMAND}"
        WriteRegStr SHCTX "${IMAGE_APP_KEY}" "FriendlyAppName" "${INFO_PRODUCTNAME}"
        WriteRegStr SHCTX "${IMAGE_APP_KEY}\shell\open\command" "" "${IMAGE_COMMAND}"
        WriteRegStr SHCTX "${IMAGE_CAPABILITIES}" "ApplicationName" "${INFO_PRODUCTNAME}"
        WriteRegStr SHCTX "${IMAGE_CAPABILITIES}" "ApplicationDescription" "图片生成与编辑工作台"
        WriteRegStr SHCTX "${IMAGE_CAPABILITIES}" "ApplicationIcon" "${IMAGE_APP_ICON}"
        WriteRegStr SHCTX "Software\RegisteredApplications" "ImageStudio" "${IMAGE_CAPABILITIES}"
    ${Else}
        DeleteRegValue SHCTX "Software\RegisteredApplications" "ImageStudio"
        DeleteRegKey SHCTX "${IMAGE_CAPABILITIES}"
        DeleteRegKey SHCTX "${IMAGE_APP_KEY}"
        DeleteRegKey SHCTX "Software\Classes\${IMAGE_PROG_ID}"
    ${EndIf}
    !insertmacro EachImageFormat RegisterImageFormat
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
FunctionEnd

Function un.RemoveImageAssociations
    ; 安装到其他位置的新版本拥有这些公共注册项时，保留新版本的设置。
    ReadRegStr $0 SHCTX "${FOLDER_VERB_KEY}\command" ""
    ${If} $0 == "${IMAGE_COMMAND}"
        DeleteRegKey SHCTX "${FOLDER_VERB_KEY}"
    ${EndIf}
    ReadRegStr $0 SHCTX "Software\Classes\${IMAGE_PROG_ID}\shell\open\command" ""
    ${If} $0 == "${IMAGE_COMMAND}"
        !insertmacro EachImageFormat RemoveImageFormat
        DeleteRegValue SHCTX "Software\RegisteredApplications" "ImageStudio"
        DeleteRegKey SHCTX "${IMAGE_CAPABILITIES}"
        DeleteRegKey SHCTX "${IMAGE_APP_KEY}"
        DeleteRegKey SHCTX "Software\Classes\${IMAGE_PROG_ID}"
    ${EndIf}
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
FunctionEnd
