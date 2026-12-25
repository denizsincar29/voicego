# VoiceGo Windows preview 0.1

Experimental port of Ravino/voicego. This preview is a foreground console
daemon, not a Windows Service. Build from the windows-port branch:
https://github.com/denizsincar29/voicego/tree/windows-port (AGPL-3.0).

## First smoke test (no audio)

Extract the *entire* archive under your own %LOCALAPPDATA% directory (e.g.
%LOCALAPPDATA%\voicego-preview). Do not use a shared/writable-by-other-users
directory. This is a conservative ACL-checked preview.

In one PowerShell or Command Prompt window, change to the extracted folder:

```powershell
.\start-null.cmd
```

Wait for the daemon to start. In a separate terminal in the same folder:

```powershell
.\test.cmd
```

Expected client output: SSIP message ... completed (END).
No sound is expected in null mode. Use Ctrl+C in the daemon console to stop it.

## Audio smoke test (native WinMM)

Stop the null daemon first, then run:

```powershell
.\start-audio.cmd
```

In another terminal:

```powershell
.\test.cmd
```

Expected: a quiet 440 Hz test tone for a short duration followed by END.
This is the stub engine, NOT a TTS voice. The waveOut backend uses the default
Windows audio device. Actual sound output and audio driver compatibility need
testing on a Windows machine; CI may have no audio device.

To send another text, use `voicego-say.exe "anything"`. Optional flags:
`--address 127.0.0.1:6560`, `--engine stub`, `--voice stub-en-us`,
`--timeout 30s`. Flags go before text.

## What is and is not included

- SSIP loopback TCP at 127.0.0.1:6560; other local processes can connect to it.
  Do not bind plaintext SSIP to a public network.
- Real engine subprocess, gRPC with go-plugin AutoMTLS on Windows.
- Windows executable discovery, DACL checks and file locks; kill-on-close
  process jobs assigned immediately after spawn. Atomic assignment before
  process execution and full Windows security regression coverage are future work.
- null playback, experimental waveOut default-device playback; no dynamic
  device selection, resampling, or native pause/resume yet. Single-buffer
  synchronous playback is an initial compatibility path, not a latency target.
- Unix sockets / named pipes, systemd activation, verified runtime.json,
  hot reload, full voicego CLI/plugin management, and native TTS engines are
  not ported. Restart the daemon for configuration changes.
- No NVDA add-on loading; that is a separate future bridge. Do not copy
  arbitrary NVDA add-on scripts into this executable directory.

## Build from source

Go 1.26.12 (see go.mod). Run from the repository root on Windows:

```powershell
.\scripts\windows\build-preview.ps1 -Destination "$env:LOCALAPPDATA\voicego-preview"
```

The smoke harness can then be run with
`scripts/windows/smoke-preview.ps1 -Directory <absolute-package-directory>`.
The bundled source license is LICENSE. No upstream files are modified on
GitHub; all preview changes are in the fork's windows-port branch.
