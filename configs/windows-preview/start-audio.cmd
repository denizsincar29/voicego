@echo off
setlocal
set "VOICEGO_PREVIEW_ROOT=%~dp0"
"%~dp0voicegod.exe" -config "%~dp0voicego-waveout.toml"
