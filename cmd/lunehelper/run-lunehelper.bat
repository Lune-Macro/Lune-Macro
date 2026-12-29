@echo off
rem Keeps Lune Helper running: if it stops, it starts again after 10 seconds.
rem If it stops because of a setup problem (bad token, intents off), it waits for you instead.
cd /d "%~dp0"
:loop
LuneHelper.exe
if %errorlevel%==3 goto setup
echo Lune Helper stopped (exit code %errorlevel%). Restarting in 10 seconds... Close this window to stop it.
timeout /t 10 /nobreak >nul
goto loop
:setup
echo Lune Helper can't start until the problem above is fixed (see lunehelper.log).
pause
