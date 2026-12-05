# Rendered by snapshot_installer.py. This is not the formal bundle installer.
[CmdletBinding()]
param(
  [string]$Dir = (Join-Path $env:LOCALAPPDATA "moi\qa-client"),
  [switch]$NoModifyPath
)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$identity = @IDENTITY@
$clientApiUrl = @ASTRA_URL@
$componentJson = @'
@COMPONENT_JSON@
'@
$components = ConvertFrom-Json $componentJson

function Assert-PlainDirectory([string]$Path) {
  if (Test-Path $Path) {
    $item = Get-Item -Force $Path
    if (-not $item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
      throw "QA directory must not be a link or file: $Path"
    }
  }
}

if (-not [IO.Path]::IsPathRooted($Dir)) { throw "QA directory must be absolute" }
$prefix = [IO.Path]::GetFullPath($Dir)
$homePath = [IO.Path]::GetFullPath($env:USERPROFILE)
if ($prefix -ieq $homePath -or $prefix -ieq [IO.Path]::GetPathRoot($prefix)) {
  throw "Choose a dedicated QA directory"
}
$marker = Join-Path $prefix ".qa-snapshot-root"
if (Test-Path $prefix) {
  Assert-PlainDirectory $prefix
  if (-not (Test-Path $marker) -or (Get-Content -Raw $marker).Trim() -ne "moi-client-snapshot-v1") {
    throw "Existing directory is not a QA snapshot installation"
  }
} else {
  New-Item -ItemType Directory -Path $prefix -Force | Out-Null
  Set-Content -Path $marker -Value "moi-client-snapshot-v1" -NoNewline -Encoding ascii
}
$snapshots = Join-Path $prefix "snapshots"
$bin = Join-Path $prefix "bin"
foreach ($directory in @($snapshots, $bin)) {
  Assert-PlainDirectory $directory
  New-Item -ItemType Directory -Path $directory -Force | Out-Null
}
$destination = Join-Path $snapshots $identity
if (Test-Path $destination) { throw "Snapshot is already installed; use its existing commands or a new -Dir" }
$lock = Join-Path $prefix ".install-lock"
New-Item -ItemType Directory -Path $lock | Out-Null
$stage = $null
$client = $null
try {
  $stage = Join-Path $snapshots (".install-" + [Guid]::NewGuid().ToString("N"))
  foreach ($directory in @($stage, "$stage\bin", "$stage\launchers", "$stage\state", "$stage\moi-home")) {
    New-Item -ItemType Directory -Path $directory | Out-Null
  }
  Add-Type -AssemblyName System.Net.Http
  $handler = New-Object System.Net.Http.HttpClientHandler
  $handler.AllowAutoRedirect = $false
  $client = New-Object System.Net.Http.HttpClient($handler)
  $client.Timeout = [TimeSpan]::FromSeconds(300)

  foreach ($component in $components) {
    $archive = Join-Path $stage "component.tar.gz"
    $response = $null
    $input = $null
    $output = $null
    try {
      $response = $client.GetAsync([string]$component.url, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead).Result
      if ([int]$response.StatusCode -ne 200) { throw "Snapshot download requires direct 200; redirects refused" }
      $input = $response.Content.ReadAsStreamAsync().Result
      $output = [IO.File]::Create($archive)
      $input.CopyTo($output)
    } finally {
      if ($output) { $output.Dispose() }
      if ($input) { $input.Dispose() }
      if ($response) { $response.Dispose() }
    }
    if ((Get-Item $archive).Length -ne [long]$component.size) { throw "Snapshot download size mismatch" }
    $actual = (Get-FileHash -Algorithm SHA256 $archive).Hash.ToLowerInvariant()
    if ($actual -ne [string]$component.sha256) { throw "Snapshot checksum mismatch" }
    $actualMembers = @(& tar -tzf $archive)
    if ($LASTEXITCODE -ne 0) { throw "Cannot inspect snapshot archive" }
    $expectedMembers = @($component.members | Sort-Object)
    $actualMembers = @($actualMembers | Sort-Object)
    if (($actualMembers -join "`n") -ne ($expectedMembers -join "`n")) { throw "Unexpected snapshot archive members" }
    $unpack = Join-Path $stage ("unpack-" + [string]$component.name)
    New-Item -ItemType Directory -Path $unpack | Out-Null
    $memberArgs = @($component.members)
    & tar -xzf $archive -C $unpack $memberArgs
    if ($LASTEXITCODE -ne 0) { throw "Cannot extract snapshot archive" }
    $executable = [string]$component.executable
    Move-Item (Join-Path $unpack $executable) (Join-Path "$stage\bin" $executable)
    if ([string]$component.name -ne "moi-cli") {
      Move-Item (Join-Path $unpack "LICENSE") (Join-Path $stage ([string]$component.name + "-LICENSE"))
    }
    Remove-Item $archive -Force
    Remove-Item $unpack -Recurse -Force
  }

  $env:HOME = Join-Path $stage "moi-home"
  $env:MOI_CLI_CONFIG_FILE = Join-Path $stage "moi-home\.moi-cli.json"
  $env:ASTRA_LOCAL_STATE_ROOT = Join-Path $stage "state"
  $env:MOI_AUTH_DIR = Join-Path $stage "auth"
  & "$stage\bin\moi-cli.exe" skill export --dir "$stage\state\skills\moi-cli"
  if ($LASTEXITCODE -ne 0 -or -not (Test-Path "$stage\state\skills\moi-cli\SKILL.md")) {
    throw "Snapshot Skill export failed"
  }

  function Write-Launcher([string]$Name) {
    $lines = @(
      '@echo off',
      'setlocal',
      "set `"ASTRA_API_URL=$clientApiUrl`"",
      'set "ASTRA_SERVER_URL=%ASTRA_API_URL%"',
      "set `"MOI_CLI_CONFIG_FILE=$destination\moi-home\.moi-cli.json`"",
      "set `"ASTRA_LOCAL_STATE_ROOT=$destination\state`"",
      "set `"MOI_AUTH_DIR=$destination\auth`"",
      "set `"ASTRA_CLI_CREDENTIALS_DIR=$destination\legacy-auth`"",
      "set `"MOI_ASTRA_BINARY=$destination\bin\astra.exe`"",
      "set `"PATH=$destination\launchers;$destination\bin;%PATH%`"",
      'set "ASTRA_ACCESS_TOKEN="'
    )
    if ($Name -eq "moi-cli") { $lines += "set `"HOME=$destination\moi-home`"" }
    if ($Name -eq "astra") {
      $lines += "`"$destination\bin\astra.exe`" --api-url `"%ASTRA_API_URL%`" %*"
    } else {
      $lines += "`"$destination\bin\$Name.exe`" %*"
    }
    $lines += 'exit /b %ERRORLEVEL%'
    $body = ($lines -join "`r`n") + "`r`n"
    foreach ($alias in @("$Name-qa.cmd", "$Name.cmd")) {
      [IO.File]::WriteAllText((Join-Path "$stage\launchers" $alias), $body, [Text.Encoding]::ASCII)
    }
  }
  foreach ($name in @("astra", "astra-edge", "moi-cli")) { Write-Launcher $name }
  Set-Content -Path (Join-Path $stage "snapshot-id") -Value $identity -NoNewline -Encoding ascii
  Move-Item $stage $destination
  $stage = $null

  function Write-CommandShim([string]$Path, [string]$Target) {
    $body = "@echo off`r`n`"$Target`" %*`r`nexit /b %ERRORLEVEL%`r`n"
    if (Test-Path $Path) {
      $item = Get-Item -Force $Path
      if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0 -or [IO.File]::ReadAllText($Path) -ne $body) {
        throw "Existing QA command belongs to another installation: $Path"
      }
    } else {
      [IO.File]::WriteAllText($Path, $body, [Text.Encoding]::ASCII)
    }
  }
  foreach ($name in @("astra", "astra-edge", "moi-cli")) {
    Write-CommandShim (Join-Path $bin "$name-qa.cmd") (Join-Path $prefix "active\launchers\$name-qa.cmd")
  }
  if (-not $NoModifyPath) {
    $commandDir = Join-Path $env:USERPROFILE ".local\bin"
    Assert-PlainDirectory $commandDir
    New-Item -ItemType Directory -Path $commandDir -Force | Out-Null
    foreach ($name in @("astra", "astra-edge", "moi-cli")) {
      Write-CommandShim (Join-Path $commandDir "$name-qa.cmd") (Join-Path $bin "$name-qa.cmd")
    }
  }

  $active = Join-Path $prefix "active"
  $activeItem = Get-Item -Force $active -ErrorAction SilentlyContinue
  if ($activeItem) {
    $target = $activeItem.Target
    if ($target -is [array]) { $target = $target[0] }
    $snapshotPrefix = [IO.Path]::GetFullPath($snapshots) + [IO.Path]::DirectorySeparatorChar
    if (-not $activeItem.PSIsContainer -or ($activeItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0 -or
        -not $target -or -not [IO.Path]::GetFullPath([string]$target).StartsWith($snapshotPrefix, [StringComparison]::OrdinalIgnoreCase)) {
      throw "QA active pointer is not managed here"
    }
    & cmd /c rmdir "$active"
    if ($LASTEXITCODE -ne 0) { throw "Cannot replace QA active pointer" }
  }
  New-Item -ItemType Junction -Path $active -Target $destination | Out-Null
  Write-Host "Installed QA snapshot $identity. Run: $bin\astra-qa.cmd login"
  if (-not $NoModifyPath) {
    Write-Host "If astra-qa is not on PATH, run: `$env:PATH = '$commandDir;' + `$env:PATH"
  }
  Write-Host "Snapshots have separate login/session/Skill state. Install the next snapshot explicitly; astra update does not manage snapshots."
} finally {
  if ($client) { $client.Dispose() }
  if ($stage -and (Test-Path $stage)) { Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue }
  if (Test-Path $lock) { Remove-Item $lock -Force -ErrorAction SilentlyContinue }
}
