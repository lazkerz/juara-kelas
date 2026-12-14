@echo off
rem Pembungkus Windows: .\scripts\start.cmd [on|off|status|forward]. Pakai bash milik Git (bukan bash WSL).
for /f "delims=" %%g in ('where git') do (
  if exist "%%~dpgbash.exe" (set "GB=%%~dpgbash.exe") else set "GB=%%~dpg..\bin\bash.exe"
  goto run
)
:run
"%GB%" "%~dp0start.sh" %*
