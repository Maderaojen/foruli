# Installs or updates Foruli (the command lsgr) on Windows:
#
#   irm https://github.com/Maderaojen/foruli/releases/latest/download/install.ps1 | iex
#
# FORULI_BIN_DIR   where to put lsgr.exe, instead of %LOCALAPPDATA%\Programs\foruli
# FORULI_VERSION   a version such as 0.12.0, instead of the latest
# FORULI_BASE_URL  only for tests: replaces https://github.com/Maderaojen/foruli/releases
#
# Works in Windows PowerShell 5.1 and PowerShell 7. Everything is in a function
# that the last line calls: a download that was cut off runs nothing. It stops
# with throw, because exit would close the window it was typed in.

function Install-Foruli {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # drawing progress makes downloads slow in 5.1
  function Stop-Install([string]$Why) { throw "Foruli was not installed: $Why" }

  if ($env:OS -ne 'Windows_NT') {
    Stop-Install 'this script is for Windows. On Linux and macOS run: curl -fsSL https://github.com/Maderaojen/foruli/releases/latest/download/install.sh | sh'
  }
  # A 32-bit PowerShell has the real processor in the second variable.
  $processor = $env:PROCESSOR_ARCHITECTURE
  if ($env:PROCESSOR_ARCHITEW6432) { $processor = $env:PROCESSOR_ARCHITEW6432 }
  switch ($processor) {
    'AMD64' { $processor = 'amd64' }
    'ARM64' { $processor = 'arm64' }
    default { Stop-Install "there is no version for $processor processors, only for amd64 (x64) and arm64." }
  }

  $folder = $env:FORULI_BIN_DIR
  if (-not $folder) { $folder = Join-Path $env:LOCALAPPDATA 'Programs\foruli' }
  # .NET has a current folder of its own, so it needs the full path.
  $folder = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($folder).TrimEnd('\')
  $target = Join-Path $folder 'lsgr.exe'
  $elsewhere = 'Or set $env:FORULI_BIN_DIR to another folder.'

  $done = 'Installed'
  # Get-Item also finds a link that leads nowhere.
  $old = Get-Item -LiteralPath $target -Force -ErrorAction SilentlyContinue
  if ($old) {
    if ($old.LinkType -eq 'SymbolicLink') {
      Stop-Install "$target is a link, so another tool manages it. Update lsgr with that tool, or remove the link and run this again. $elsewhere"
    }
    # Every lsgr has the address of its source code in it.
    $ours = $false
    if (-not $old.PSIsContainer) {
      $text = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($target))
      $ours = $text.Contains('github.com/Maderaojen/foruli')
    }
    if (-not $ours) {
      Stop-Install "$target is there already and is not Foruli. Move it away and run this again. $elsewhere"
    }
    $done = 'Updated'
  }

  $base = 'https://github.com/Maderaojen/foruli/releases'
  if ($env:FORULI_BASE_URL) { $base = $env:FORULI_BASE_URL }
  $from = "$base/latest/download"
  if ($env:FORULI_VERSION) { $from = "$base/download/v" + ($env:FORULI_VERSION -replace '^v', '') }
  $name = "lsgr-windows-$processor.exe"

  # 5.1 may still offer only older versions of TLS, which GitHub refuses.
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  # Beside the target, so that the last step is one rename.
  $temporary = Join-Path $folder ('.foruli-install.' + [Guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Force -Path $temporary | Out-Null
  try {
    Write-Host "Downloading $name"
    foreach ($file in 'SHA256SUMS', $name) {
      try {
        Invoke-WebRequest -UseBasicParsing -Uri "$from/$file" -OutFile (Join-Path $temporary $file)
      } catch {
        Stop-Install "$from/$file could not be downloaded. $($_.Exception.Message)"
      }
    }

    $wanted = $null
    foreach ($line in [IO.File]::ReadAllLines((Join-Path $temporary 'SHA256SUMS'))) {
      $parts = $line.Trim() -split '\s+', 2
      if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -ceq $name) { $wanted = $parts[0]; break }
    }
    if (-not $wanted) { Stop-Install "SHA256SUMS does not list $name, so the download cannot be checked." }
    $new = Join-Path $temporary $name
    $got = (Get-FileHash -LiteralPath $new -Algorithm SHA256).Hash
    if ($got -ne $wanted) {
      Stop-Install 'the checksum of the download is wrong. Nothing was changed; try again later.'
    }

    $version = & $new --version
    if ($LASTEXITCODE -ne 0) { Stop-Install 'the downloaded program does not run on this computer.' }
    try {
      if ($old) {
        [IO.File]::Replace($new, $target, [NullString]::Value)
      } else {
        [IO.File]::Move($new, $target)
      }
    } catch {
      Stop-Install "$target cannot be written. Close every lsgr and run this again. $($_.Exception.Message)"
    }
  } finally {
    Remove-Item -LiteralPath $temporary -Recurse -Force -ErrorAction SilentlyContinue
  }
  Write-Host "$done ${version}: $target"

  # The registry, because [Environment] would replace %NAMES% in PATH by their values.
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
  try {
    $path = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $there = $path -split ';' | Where-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') -eq $folder }
    if (-not $there) {
      $longer = (@($path.TrimEnd(';'), $folder) | Where-Object { $_ }) -join ';'
      $key.SetValue('Path', $longer, [Microsoft.Win32.RegistryValueKind]::ExpandString)
      # Removing a variable that does not exist tells other programs to read PATH again.
      [Environment]::SetEnvironmentVariable('FORULI_PATH_CHANGED', $null, 'User')
      Write-Host "Added $folder to your PATH. Terminals that are open now, apart from this one, have to be opened again."
    }
  } finally {
    $key.Close()
  }
  $here = $env:Path -split ';' | Where-Object { $_.TrimEnd('\') -eq $folder }
  if (-not $here) { $env:Path = $env:Path.TrimEnd(';') + ';' + $folder }

  $first = Get-Command lsgr -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($first -and $first.Source -ne $target) { Write-Host "Your shell finds another lsgr first: $($first.Source)" }

  Write-Host ''
  Write-Host 'Next: run lsgr in a folder with many folders, or lsgr -i to search and group them.'
}

Install-Foruli
