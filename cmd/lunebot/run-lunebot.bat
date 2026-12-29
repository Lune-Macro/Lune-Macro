@echo off
rem Keeps the Lune server bot running: if it stops, it starts again after 10 seconds.
rem If it stops because of a setup problem (bad token, intents off), it waits for you instead.
cd /d "%~dp0"
:loop
LuneBot.exe
if %errorlevel%==3 goto setup
echo LuneBot stopped (exit code %errorlevel%). Restarting in 10 seconds... Close this window to stop it.
timeout /t 10 /nobreak >nul
goto loop
:setup
echo LuneBot can't start until the problem above is fixed (see lunebot.log).
pause
