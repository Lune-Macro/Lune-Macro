@echo off
rem Puts the Lune phone relay online with your own free Cloudflare account.
cd /d "%~dp0"
where node >nul 2>nul || (echo Node.js isn't installed. Get it from https://nodejs.org, then run this again. & pause & exit /b 1)
echo Your browser opens so you can log in to Cloudflare and allow access.
echo If it asks for a workers.dev name, type any name you like and press Enter.
echo.
call npx --yes wrangler@4 deploy
echo.
echo If that worked, there's an address above that ends in workers.dev. Copy it.
pause
