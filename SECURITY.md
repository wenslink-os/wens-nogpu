# Security policy

- `wens-nogpu profile` is read-only: one PowerShell inventory script (CIM/WMI,
  display-adapter registry class key, storage cmdlets). No admin rights, no
  network, no writes.
- `wens-nogpu cpurender install` downloads only the URLs pinned in
  `internal/runtimes/catalog.go` and rejects any file whose SHA-256 differs.
- `wens-nogpu cpurender launch` writes DLLs only into the chosen game folder,
  backs up any file it replaces, and records everything in
  `.wens-nogpu-manifest.json` for exact undo. It never touches system folders,
  the registry or drivers, and refuses games that ship anti-cheat software.
- `wens-nogpu storage compact` calls Windows' own `compact.exe` and refuses
  drive roots, `%SystemRoot%` and `%ProgramData%`.
- `wens-nogpu igpu power` changes only the active Windows power plan through
  `powercfg` and stores the previous plan for `--restore`.
- `wens-nogpu igpu prefer` writes one value per executable under
  `HKCU\Software\Microsoft\DirectX\UserGpuPreferences` (the same setting
  Windows Settings writes), keeping any other settings in that value.
- `wens-nogpu remote net serve` listens on TCP 47900 only while it runs and
  only answers ping and zero-filled throughput requests; it reads nothing from
  the PC. Windows Firewall asks before allowing it.
- `wens-nogpu bench capture` starts only the PresentMon executable the user names.
- No telemetry is collected or sent.

Report vulnerabilities privately through GitHub Security Advisories on this
repository rather than in public issues.
