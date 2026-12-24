@echo off
setlocal
echo === Alfred StackChan Backup ^& Flash (Windows) ===
set BIN=%~dp0firmware\bin\alfred-stackchan-cores3-merged.bin
set BACKUP=%~dp0factory-backup-16mb.bin

if not exist "%BIN%" (
  echo ERROR: Compiled firmware not found at %BIN%
  pause
  exit /b 1
)

set /p PORT="Enter StackChan COM port (e.g. COM4, or press Enter for auto-detect): "
if "%PORT%"=="" (set PORT_ARG=) else (set PORT_ARG=--port %PORT%)

if not exist "%BACKUP%" (
  echo Step 0: Backing up factory 16MB flash to %BACKUP% ...
  python -m esptool --chip esp32s3 %PORT_ARG% --baud 460800 read_flash 0x0 0x1000000 "%BACKUP%"
  if errorlevel 1 (
    echo Backup failed. Make sure esptool is installed: pip install esptool
    pause
    exit /b 1
  )
)

echo Step 1: Flashing Alfred StackChan firmware...
python -m esptool --chip esp32s3 %PORT_ARG% --baud 460800 write_flash --flash_mode dio --flash_freq 80m --flash_size 16MB 0x0 "%BIN%"
if errorlevel 1 (
  echo Flash failed!
  pause
  exit /b 1
)

echo.
echo Done! Reset your StackChan and configure Wi-Fi + OTA URL:
echo   http://YOUR_PI_5_IP:12800/xiaozhi/ota/
pause
