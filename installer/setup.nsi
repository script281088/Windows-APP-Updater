; Установщик Windows APP Updater. Ставится для текущего пользователя, права администратора не нужны.
Unicode true
!include MUI2.nsh
!include nsDialogs.nsh
!include LogicLib.nsh
!include WinVer.nsh
!include x64.nsh
!include FileFunc.nsh

!define NAME "Windows APP Updater"
!define VERSION "1.1.1"
!define EXE "WindowsAppUpdater.exe"
!define SETTINGS "Software\Windows APP Updater"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall"
!define REGKEY "${UNINST}\Windows APP Updater"
!define WEBVIEW "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${NAME}"
Caption "${NAME}"
OutFile "..\dist\Windows-APP-Updater-${VERSION}-Setup-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\Windows APP Updater"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true
ManifestSupportedOS all
BrandingText " "
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=1049 "ProductName" "${NAME}"
VIAddVersionKey /LANG=1049 "FileDescription" "Установка ${NAME}"
VIAddVersionKey /LANG=1049 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1049 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1049 "LegalCopyright" "script281088, MIT"

!define MUI_ICON "..\build\icon.ico"
!define MUI_UNICON "..\build\icon.ico"
!define MUI_CUSTOMFUNCTION_GUIINIT ApplyTheme
!define MUI_CUSTOMFUNCTION_UNGUIINIT un.ApplyTheme

Var Theme       ; system | light | dark — то же значение читает программа
Var Dark
Var Page
Var WantIcon
Var IconBox
Var RunBox
Var RadioSystem
Var RadioLight
Var RadioDark
Var LabelSystem
Var LabelLight
Var LabelDark
Var HasWebView
Var HasWinget
Var Failed

Page custom StartPage StartLeave
!define MUI_PAGE_HEADER_TEXT "Установка"
!define MUI_PAGE_HEADER_SUBTEXT "Копируем программу и проверяем компоненты."
!define MUI_PAGE_CUSTOMFUNCTION_SHOW ThemeLog
!insertmacro MUI_PAGE_INSTFILES
Page custom FinishPage FinishLeave
!define MUI_PAGE_CUSTOMFUNCTION_SHOW un.ThemeConfirm
!insertmacro MUI_UNPAGE_CONFIRM
!define MUI_PAGE_CUSTOMFUNCTION_SHOW un.ThemeLog
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

; ---------- Темы ----------

; Цвета SetCtlColors задаются только при сборке, поэтому не в переменных
!macro Color hwnd
  ${If} $Dark == 1
    SetCtlColors ${hwnd} 0xF3F3F3 0x272727
  ${Else}
    SetCtlColors ${hwnd} 0x14241D 0xFFFFFF
  ${EndIf}
!macroend

!macro Paint id
  GetDlgItem $0 $HWNDPARENT ${id}
  !insertmacro Color $0
!macroend

!macro Button un id
  !insertmacro Paint ${id}
  Call ${un}ThemeControl
!macroend

!macro Themes un
Function ${un}ReadTheme
  ReadRegStr $Theme HKCU "${SETTINGS}" "Theme"
  ${If} $Theme != "light"
  ${AndIf} $Theme != "dark"
    StrCpy $Theme "system"
  ${EndIf}
FunctionEnd

Function ${un}PickColors
  StrCpy $Dark 0
  ${If} $Theme == "dark"
    StrCpy $Dark 1
  ${ElseIf} $Theme == "system"
    ClearErrors
    ReadRegDWORD $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Themes\Personalize" "AppsUseLightTheme"
    ${IfNot} ${Errors}
    ${AndIf} $0 == 0
      StrCpy $Dark 1
    ${EndIf}
  ${EndIf}
FunctionEnd

; Стандартные кнопки и полосы прокрутки в тёмном виде (Windows 10 1903 и новее)
Function ${un}ThemeControl ; $0 — элемент
  ${If} $Dark == 1
    System::Call 'uxtheme::SetWindowTheme(p r0, w "DarkMode_Explorer", p 0)'
  ${Else}
    System::Call 'uxtheme::SetWindowTheme(p r0, w "Explorer", p 0)'
  ${EndIf}
FunctionEnd

Function ${un}ApplyTheme
  Push $0
  Push $1
  Call ${un}PickColors
  ${If} ${AtLeastWin10}
  ${AndIf} ${AtLeastBuild} 18362
    ${If} $Dark == 1
      System::Call 'uxtheme::#135(i 2)'
    ${Else}
      System::Call 'uxtheme::#135(i 3)'
    ${EndIf}
    System::Call 'uxtheme::#136()'
    System::Call 'dwmapi::DwmSetWindowAttribute(p $HWNDPARENT, i 20, *i $Dark, i 4)'
  ${EndIf}
  !insertmacro Color $HWNDPARENT
  ; фон шапки, заголовок, пояснение, значок, линии и подпись внизу
  !insertmacro Paint 1034
  !insertmacro Paint 1037
  !insertmacro Paint 1038
  !insertmacro Paint 1039
  !insertmacro Paint 1018
  !insertmacro Paint 1028
  !insertmacro Paint 1256
  !insertmacro Button "${un}" 1
  !insertmacro Button "${un}" 2
  !insertmacro Button "${un}" 3
  System::Call 'user32::RedrawWindow(p $HWNDPARENT, p 0, p 0, i 0x585)'
  Pop $1
  Pop $0
FunctionEnd

Function ${un}ThemeLog
  FindWindow $Page "#32770" "" $HWNDPARENT
  !insertmacro Color $Page
  GetDlgItem $0 $Page 1006
  !insertmacro Color $0
  GetDlgItem $0 $Page 1027
  !insertmacro Color $0
  Call ${un}ThemeControl
  GetDlgItem $0 $Page 1016
  Call ${un}ThemeControl
  ; список ждёт цвет в порядке BGR
  ${If} $Dark == 1
    StrCpy $1 0x272727
    StrCpy $2 0xF3F3F3
  ${Else}
    StrCpy $1 0xFFFFFF
    StrCpy $2 0x1D2414
  ${EndIf}
  SendMessage $0 0x1001 0 $1 ; LVM_SETBKCOLOR
  SendMessage $0 0x1026 0 $1 ; LVM_SETTEXTBKCOLOR
  SendMessage $0 0x1024 0 $2 ; LVM_SETTEXTCOLOR
FunctionEnd
!macroend
!insertmacro Themes ""
!insertmacro Themes "un."

Function un.ThemeConfirm
  FindWindow $Page "#32770" "" $HWNDPARENT
  !insertmacro Color $Page
  GetDlgItem $0 $Page 1006
  !insertmacro Color $0
  GetDlgItem $0 $Page 1029
  !insertmacro Color $0
  GetDlgItem $0 $Page 1000
  !insertmacro Color $0
  Call un.ThemeControl
FunctionEnd

; Перекрашивает всё, что лежит на текущей странице
Function PaintPage
  Push $0
  !insertmacro Color $Page
  FindWindow $0 "" "" $Page
  ${While} $0 != 0
    !insertmacro Color $0
    Call ThemeControl
    FindWindow $0 "" "" $Page $0
  ${EndWhile}
  System::Call 'user32::RedrawWindow(p $Page, p 0, p 0, i 0x585)'
  Pop $0
FunctionEnd

Function ThemeChanged
  Pop $0
  ${If} $0 == $LabelLight
    ${NSD_SetFocus} $RadioLight
    SendMessage $RadioLight ${BM_CLICK} 0 0
    Return
  ${ElseIf} $0 == $LabelDark
    ${NSD_SetFocus} $RadioDark
    SendMessage $RadioDark ${BM_CLICK} 0 0
    Return
  ${ElseIf} $0 == $LabelSystem
    ${NSD_SetFocus} $RadioSystem
    SendMessage $RadioSystem ${BM_CLICK} 0 0
    Return
  ${EndIf}
  StrCpy $1 "system"
  ${NSD_GetState} $RadioLight $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $1 "light"
  ${EndIf}
  ${NSD_GetState} $RadioDark $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $1 "dark"
  ${EndIf}
  ${If} $1 != $Theme
    StrCpy $Theme $1
    Call ApplyTheme
    Call PaintPage
  ${EndIf}
FunctionEnd

Function ToggleBox ; нажатие на подпись рядом с флажком
  Pop $0
  ${If} $IconBox != 0
    SendMessage $IconBox ${BM_CLICK} 0 0
  ${Else}
    SendMessage $RunBox ${BM_CLICK} 0 0
  ${EndIf}
FunctionEnd

; ---------- Старые версии и запущенная программа ----------

!macro CloseApp un
Function ${un}CloseApp
  StrCpy $1 0
  loop:
    FindWindow $0 "WindowsAppUpdaterWindow"
    ${If} $0 == 0
      Return
    ${EndIf}
    ${If} $1 == 0
      SendMessage $0 ${WM_CLOSE} 0 0 /TIMEOUT=1000
    ${EndIf}
    IntOp $1 $1 + 1
    Sleep 250
    ${If} $1 < 20
      Goto loop
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Закройте ${NAME}, чтобы продолжить." /SD IDCANCEL IDRETRY again
    Abort
  again:
    StrCpy $1 0
    Goto loop
FunctionEnd
!macroend
!insertmacro CloseApp ""
!insertmacro CloseApp "un."

; Версия 1.0 называлась «Обнова». Переносим список «Не обновлять» и удаляем её.
Function ReplaceObnova
  ReadRegStr $0 HKCU "${UNINST}\Obnova" "InstallLocation"
  ${If} $0 == ""
  ${OrIfNot} ${FileExists} "$0\Uninstall.exe"
    Return
  ${EndIf}
  DetailPrint "Заменяем прежнюю версию «Обнова»"
  ${IfNot} ${FileExists} "$LOCALAPPDATA\Windows APP Updater\settings.json"
    CreateDirectory "$LOCALAPPDATA\Windows APP Updater"
    CopyFiles /SILENT "$LOCALAPPDATA\Obnova\settings.json" "$LOCALAPPDATA\Windows APP Updater\settings.json"
  ${EndIf}
  ExecWait '"$0\Uninstall.exe" /S _?=$0'
  ReadRegStr $1 HKCU "${UNINST}\Obnova" "InstallLocation"
  ${If} $1 == ""
    Delete "$0\Uninstall.exe"
    RMDir "$0"
  ${EndIf}
FunctionEnd

Function Detect
  StrCpy $HasWebView 0
  StrCpy $HasWinget 0
  SetRegView 32
  ReadRegStr $0 HKLM "SOFTWARE\${WEBVIEW}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WEBVIEW}" "pv"
  ${EndIf}
  SetRegView lastused
  ${If} $0 != ""
  ${AndIf} $0 != "0.0.0.0"
    StrCpy $HasWebView 1
  ${EndIf}
  ${If} ${FileExists} "$LOCALAPPDATA\Microsoft\WindowsApps\winget.exe"
    StrCpy $HasWinget 1
  ${EndIf}
FunctionEnd

Function .onInit
  StrCpy $WantIcon ${BST_CHECKED}
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "Нужна 64-разрядная Windows 10 или 11." /SD IDOK
    Abort
  ${EndIf}
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP "Нужна Windows 10 или 11." /SD IDOK
    Abort
  ${EndIf}
  Call ReadTheme
  Call Detect
FunctionEnd

Function un.onInit
  Call un.ReadTheme
FunctionEnd

; ---------- Страницы ----------

Function StartPage
  !insertmacro MUI_HEADER_TEXT "${NAME}" "Обновляет приложения Windows через winget."
  nsDialogs::Create 1018
  Pop $Page
  ${NSD_CreateLabel} 0 0 100% 18u "Программа покажет, для каких приложений вышли новые версии, и установит их одной кнопкой."
  Pop $0

  ${NSD_CreateLabel} 0 25u 100% 10u "Тема"
  Pop $0
  ; Текст отдельно от кружка: иначе Windows не даёт перекрасить его в тёмной теме.
  ${NSD_CreateFirstRadioButton} 0 38u 10u 10u "Как в системе"
  Pop $RadioSystem
  ${NSD_CreateLabel} 12u 38u 62u 10u "Как в системе"
  Pop $LabelSystem
  ${NSD_CreateAdditionalRadioButton} 80u 38u 10u 10u "Светлая"
  Pop $RadioLight
  ${NSD_CreateLabel} 92u 38u 42u 10u "Светлая"
  Pop $LabelLight
  ${NSD_CreateAdditionalRadioButton} 140u 38u 10u 10u "Тёмная"
  Pop $RadioDark
  ${NSD_CreateLabel} 152u 38u 42u 10u "Тёмная"
  Pop $LabelDark
  ${Select} $Theme
    ${Case} "light"
      ${NSD_Check} $RadioLight
    ${Case} "dark"
      ${NSD_Check} $RadioDark
    ${Default}
      ${NSD_Check} $RadioSystem
  ${EndSelect}
  ${NSD_OnClick} $RadioSystem ThemeChanged
  ${NSD_OnClick} $RadioLight ThemeChanged
  ${NSD_OnClick} $RadioDark ThemeChanged
  ${NSD_OnClick} $LabelSystem ThemeChanged
  ${NSD_OnClick} $LabelLight ThemeChanged
  ${NSD_OnClick} $LabelDark ThemeChanged

  ${NSD_CreateLabel} 0 58u 100% 10u "Необходимые компоненты Microsoft"
  Pop $0
  StrCpy $1 "будет скачан, до 320 МБ"
  ${If} $HasWinget == 1
    StrCpy $1 "уже установлен"
  ${EndIf}
  ${NSD_CreateLabel} 0 71u 50u 10u "winget"
  Pop $0
  ${NSD_CreateLabel} 52u 71u 200u 10u "$1"
  Pop $0
  StrCpy $1 "будет скачан"
  ${If} $HasWebView == 1
    StrCpy $1 "уже установлен"
  ${EndIf}
  ${NSD_CreateLabel} 0 83u 50u 10u "WebView2"
  Pop $0
  ${NSD_CreateLabel} 52u 83u 200u 10u "$1"
  Pop $0

  ${NSD_CreateCheckbox} 0 106u 10u 10u "Создать значок на рабочем столе"
  Pop $IconBox
  ${NSD_SetState} $IconBox $WantIcon
  ${NSD_CreateLabel} 12u 106u 200u 10u "Создать значок на рабочем столе"
  Pop $0
  ${NSD_OnClick} $0 ToggleBox

  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:Установить"
  Call PaintPage
  nsDialogs::Show
FunctionEnd

Function StartLeave
  ${NSD_GetState} $IconBox $WantIcon
FunctionEnd

Function FinishPage
  !insertmacro MUI_HEADER_TEXT "Готово" "${NAME} ${VERSION} установлен."
  nsDialogs::Create 1018
  Pop $Page
  StrCpy $IconBox 0
  ${NSD_CreateLabel} 0 0 100% 20u "Программа есть в меню «Пуск». При запуске она сама проверит обновления."
  Pop $0
  ${NSD_CreateCheckbox} 0 32u 10u 10u "Открыть ${NAME}"
  Pop $RunBox
  ${NSD_Check} $RunBox
  ${NSD_CreateLabel} 12u 32u 200u 10u "Открыть ${NAME}"
  Pop $0
  ${NSD_OnClick} $0 ToggleBox
  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:Готово"
  GetDlgItem $0 $HWNDPARENT 2
  ShowWindow $0 ${SW_HIDE}
  GetDlgItem $0 $HWNDPARENT 3
  ShowWindow $0 ${SW_HIDE}
  Call PaintPage
  nsDialogs::Show
FunctionEnd

Function FinishLeave
  ${NSD_GetState} $RunBox $0
  ${If} $0 == ${BST_CHECKED}
    Exec '"$INSTDIR\${EXE}"'
  ${EndIf}
FunctionEnd

; ---------- Установка ----------

Section
  Call CloseApp
  Call ReplaceObnova
  SetOutPath "$INSTDIR"
  File "..\dist\${EXE}"
  File "..\LICENSE"
  File "..\THIRD_PARTY_NOTICES.md"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "${SETTINGS}" "Theme" $Theme

  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${EXE}"
  ${If} $WantIcon == ${BST_CHECKED}
    CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\${EXE}"
  ${EndIf}

  ; Windows запоминает старый значок ярлыка: просим его перечитать
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

  WriteRegStr HKCU "${REGKEY}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REGKEY}" "Publisher" "script281088"
  WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${REGKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
  SetDetailsPrint none
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${REGKEY}" "EstimatedSize" $0
  SetDetailsPrint both

  DetailPrint "Проверяем компоненты. Если их нет, скачивание займёт несколько минут."
  nsExec::ExecToLog '"$INSTDIR\${EXE}" --components'
  Pop $Failed
  ${If} $Failed != 0
    MessageBox MB_ICONEXCLAMATION "Программа установлена, но не все компоненты удалось скачать.$\n$\nПроверьте интернет. При запуске она предложит установить недостающее." /SD IDOK
  ${EndIf}
SectionEnd

Section "Uninstall"
  Call un.CloseApp
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$DESKTOP\${NAME}.lnk"
  RMDir /r "$LOCALAPPDATA\Windows APP Updater"
  DeleteRegKey HKCU "${REGKEY}"
  DeleteRegKey HKCU "${SETTINGS}"
SectionEnd
