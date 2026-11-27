@echo off
setlocal
chcp 65001 >nul
set "NXT_ADB=adb.exe"
if exist "%~dp0platform-tools\adb.exe" set "NXT_ADB=%~dp0platform-tools\adb.exe"
if exist "%~dp0adb.exe" set "NXT_ADB=%~dp0adb.exe"
if not exist "%NXT_ADB%" (
 where adb.exe >nul 2>&1
 if errorlevel 1 goto missing_adb
)
echo NXT Retro File - Truyen USB voi Windows
echo Tren Brick: Truyen file - X - A Bat truyen USB.
echo Chi cam mot thiet bi ADB. Dung cap USB co truyen du lieu.
"%NXT_ADB%" get-state >nul 2>&1
if errorlevel 1 goto missing_device
"%NXT_ADB%" forward --no-rebind tcp:18080 tcp:8080
if errorlevel 1 goto forward_error
start "" "http://127.0.0.1:18080"
echo Nhap PIN dang hien tren Brick vao trang web.
echo Khi xong, bam phim bat ky de go ket noi cua script nay.
pause >nul
"%NXT_ADB%" forward --remove tcp:18080
exit /b 0
:missing_adb
echo Chua thay adb.exe. Tai Android SDK Platform Tools cho Windows tu:
echo https://developer.android.com/tools/releases/platform-tools
echo Giai nen thu muc platform-tools vao cung cho voi script nay, roi chay lai.
pause
exit /b 1
:missing_device
echo PC chua nhan mot thiet bi ADB. Kiem tra cap du lieu, cong USB, ADB cua ROM va driver Windows.
"%NXT_ADB%" devices -l
pause
exit /b 1
:forward_error
echo Khong tao duoc ket noi. Kiem tra thiet bi va cong 18080 tren PC.
echo Neu script USB cu con mo, dong script do truoc khi chay lai.
pause
exit /b 1
