#!/usr/bin/env python3
"""Render the native Windows bootstrap; installation/update stays owned by moi-cli."""
import argparse
import json
from pathlib import Path
import re
from urllib.parse import urlparse

from channel_installer import require_client_url


def powershell_quote(value):
    return "'" + value.replace("'", "''") + "'"


def loopback_http(value, allow_path):
    parsed = urlparse(value)
    try:
        port = parsed.port
    except ValueError:
        return False
    return (parsed.scheme == "http" and parsed.hostname == "127.0.0.1" and port is not None
            and not parsed.username and not parsed.password and not parsed.query and not parsed.fragment
            and (allow_path or parsed.path in ("", "/")))


def render_windows(manifest, channel, allow_loopback=False):
    parsed = urlparse(channel)
    if not (allow_loopback and loopback_http(channel, True)):
        if (parsed.scheme != "https" or not parsed.hostname or parsed.username or parsed.password
                or parsed.query or parsed.fragment):
            raise ValueError("trusted HTTPS channel required")
    client_url = manifest.get("client_config", {}).get("astra_url")
    if not (allow_loopback and loopback_http(client_url, False)):
        client_url = require_client_url(client_url)
    compatibility = manifest.get("compatibility_reference")
    if not isinstance(compatibility, str) or not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._:/@+-]{0,159}", compatibility):
        raise ValueError("invalid compatibility reference")
    entry = manifest["platforms"].get("windows-amd64")
    if entry is None:
        raise ValueError("Windows release required")
    item = entry["components"]["moi-cli"]
    url = urlparse(item["url"])
    if (url.scheme, url.netloc) != (parsed.scheme, parsed.netloc) or url.query or url.fragment or url.username or url.password:
        raise ValueError("cross-origin bootstrap")
    if not re.fullmatch(r"[0-9a-f]{64}", item["sha256"]):
        raise ValueError("invalid checksum")
    if type(item.get("size")) is not int or not 0 < item["size"] <= 512 * 1024 * 1024:
        raise ValueError("invalid bootstrap size")
    template = r"""[CmdletBinding()]
param(
  [string]$Dir = (Join-Path $env:LOCALAPPDATA "moi\client"),
  [string]$SkillDir = (Join-Path $env:USERPROFILE ".astra\skills"),
  [switch]$NoModifyPath,
  [switch]$AllowLoopbackHttp
)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$binaryUrl = @BINARY_URL@
$expected = @EXPECTED@
$expectedSize = @EXPECTED_SIZE@
$clientApiUrl = @CLIENT_URL@
$stage = Join-Path ([IO.Path]::GetTempPath()) ("moi-bootstrap-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $stage | Out-Null
try {
  Add-Type -AssemblyName System.Net.Http
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $handler = New-Object System.Net.Http.HttpClientHandler
  $handler.AllowAutoRedirect = $false
  $client = New-Object System.Net.Http.HttpClient($handler)
  $client.Timeout = [TimeSpan]::FromSeconds(300)
  $archive = Join-Path $stage "component.tar.gz"
  $response = $null
  $input = $null
  $output = $null
  try {
    $response = $client.GetAsync($binaryUrl, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead).Result
    if ([int]$response.StatusCode -ne 200) { throw "direct download required; redirects refused" }
    if ($response.Content.Headers.ContentLength -ne $expectedSize) { throw "download size mismatch" }
    $input = $response.Content.ReadAsStreamAsync().Result
    $output = [IO.File]::Create($archive)
    $buffer = New-Object byte[] 65536
    $total = [long]0
    while ($true) {
      $read = $input.Read($buffer, 0, $buffer.Length)
      if ($read -le 0) { break }
      $total += $read
      if ($total -gt $expectedSize) { throw "download size mismatch" }
      $output.Write($buffer, 0, $read)
    }
    $output.Flush($true)
  } finally {
    if ($output -ne $null) { $output.Dispose() }
    if ($input -ne $null) { $input.Dispose() }
    if ($response -ne $null) { $response.Dispose() }
    $client.Dispose()
    $handler.Dispose()
  }
  if ((Get-Item $archive).Length -ne $expectedSize) { throw "download size mismatch" }
  $sha256 = [System.Security.Cryptography.SHA256]::Create()
  $hashStream = $null
  try {
    $hashStream = [IO.File]::OpenRead($archive)
    $actualHash = ([BitConverter]::ToString($sha256.ComputeHash($hashStream))).Replace("-", "").ToLowerInvariant()
  } finally {
    if ($hashStream -ne $null) { $hashStream.Dispose() }
    $sha256.Dispose()
  }
  if ($actualHash -ne $expected) { throw "checksum mismatch" }
  if (Get-Command tar -ErrorAction SilentlyContinue) { } else { throw "tar is required" }
  $entries = @(& tar -tzf $archive)
  if ($LASTEXITCODE -ne 0 -or $entries.Count -ne 1 -or $entries[0] -ne "moi-cli.exe") { throw "unexpected archive members" }
  & tar -xzf $archive -C $stage moi-cli.exe
  if ($LASTEXITCODE -ne 0) { throw "archive extraction failed" }
  $updater = Join-Path $stage "moi-cli.exe"
  $protocol = & $updater --moi-update-protocol
  if ($LASTEXITCODE -ne 0 -or $protocol.Trim() -ne "moi-client-update-v1") { throw "unsupported updater" }
  # Invoke moi-cli update install through the managed updater.
  $updateArgs = @(
    "update", "install",
    "--dir", $Dir,
    "--skill-dir", $SkillDir,
    "--channel", @CHANNEL@,
    "--compatibility", @COMPATIBILITY@,
    "--astra-url", $clientApiUrl
  )
  if ($AllowLoopbackHttp) { $updateArgs += "--allow-loopback-http" }
  & $updater @updateArgs
  if ($LASTEXITCODE -ne 0) { throw "moi-cli update install failed" }
  if (-not $NoModifyPath) {
    $current = [IO.Path]::GetFullPath((Join-Path $Dir "current")).TrimEnd('\')
    $userEnvironment = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment", $true)
    if ($userEnvironment -eq $null) { throw "user environment registry key unavailable" }
    $pathChanged = $false
    try {
      $rawPath = $userEnvironment.GetValue("Path", $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
      $pathKind = [Microsoft.Win32.RegistryValueKind]::ExpandString
      if ($rawPath -ne $null) { $pathKind = $userEnvironment.GetValueKind("Path") }
      if ($pathKind -ne [Microsoft.Win32.RegistryValueKind]::String -and
          $pathKind -ne [Microsoft.Win32.RegistryValueKind]::ExpandString) {
        throw "unsupported user PATH registry type"
      }
      $pathText = if ($rawPath -eq $null) { "" } else { [string]$rawPath }
      $parts = @($pathText -split ";" | Where-Object { $_ })
      $present = $false
      foreach ($part in $parts) {
        if ([Environment]::ExpandEnvironmentVariables($part).TrimEnd('\') -ieq $current) {
          $present = $true
          break
        }
      }
      if (-not $present) {
        $userEnvironment.SetValue("Path", (($parts + $current) -join ";"), $pathKind)
        $pathChanged = $true
      }
    } finally {
      $userEnvironment.Dispose()
    }
    if ($pathChanged) {
      if (-not ("AstraInstallerEnvironmentBroadcast" -as [type])) {
        Add-Type -TypeDefinition 'using System;
using System.Runtime.InteropServices;
public static class AstraInstallerEnvironmentBroadcast {
  [DllImport("user32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
  public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint msg, UIntPtr wParam, string lParam, uint flags, uint timeout, out UIntPtr result);
}'
      }
      $broadcastResult = [UIntPtr]::Zero
      [void][AstraInstallerEnvironmentBroadcast]::SendMessageTimeout([IntPtr]0xffff, 0x1a, [UIntPtr]::Zero, "Environment", 2, 5000, [ref]$broadcastResult)
    }
  }
  Write-Host "Astra CLI installed. Open a new terminal and run astra.exe --version."
} finally {
  Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
}
"""
    return (template.replace("@BINARY_URL@", powershell_quote(item["url"]))
            .replace("@EXPECTED@", powershell_quote(item["sha256"]))
            .replace("@EXPECTED_SIZE@", str(item["size"]))
            .replace("@CLIENT_URL@", powershell_quote(client_url))
            .replace("@CHANNEL@", powershell_quote(channel))
            .replace("@COMPATIBILITY@", powershell_quote(compatibility))).encode()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--channel", required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    with args.output.open("xb") as output:
        output.write(render_windows(json.loads(args.manifest.read_bytes()), args.channel))
