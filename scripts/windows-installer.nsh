; Up to 0.1.27 the app's identifier was dev.egoist.cloudmusic, which names
; its entry in Settings > Apps. An app installed by those versions is updated
; in its folder, and its old entry goes, so that it isn't listed twice.
!include "LogicLib.nsh"
!define LEGACY_UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\dev.egoist.cloudmusic"

!macro customInit
  Push $0
  Push $1
  ReadRegStr $0 HKCU "${LEGACY_UNINSTALL_KEY}" "InstallLocation"
  ; Another folder than the default was chosen with /D, or is the one of an
  ; app installed under the new identifier.
  StrCpy $1 "$LOCALAPPDATA\Programs\MyGo 云音乐"
  ${If} $0 != ""
  ${AndIf} $INSTDIR == $1
    StrCpy $INSTDIR $0
  ${EndIf}
  Pop $1
  Pop $0
!macroend

!macro customInstall
  DeleteRegKey HKCU "${LEGACY_UNINSTALL_KEY}"
!macroend
