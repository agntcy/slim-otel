# Copyright AGNTCY Contributors (https://github.com/agntcy)
# SPDX-License-Identifier: Apache-2.0
#
# Install slim-otelcol - the SLIM OpenTelemetry Collector distribution - on
# Windows (amd64 and arm64; on Windows 11 on ARM the native arm64 build is used,
# falling back to the x64 build, which runs under emulation, for releases that
# do not publish an arm64 zip).
# Intended as a simple alternative until the WinGet package is available.
#
# Usage (Windows PowerShell 5.1 or PowerShell 7+):
#   irm https://raw.githubusercontent.com/agntcy/slim-otel/main/install.ps1 | iex
#
# To pass options, set environment variables first, in the same session:
#   $env:SLIM_OTEL_VERSION = '0.4.0'
#   irm https://raw.githubusercontent.com/agntcy/slim-otel/main/install.ps1 | iex
#
# Environment overrides:
#   SLIM_OTEL_VERSION                      Install a specific version such as 0.4.0
#                                          or v0.4.0.
#   SLIM_OTEL_INSTALL_DIR                  Directory to place slim-otelcol.exe
#                                          (default: %LOCALAPPDATA%\Programs\slim-otelcol).
#   SLIM_OTEL_NO_MODIFY_PATH               Set to 1 to leave the user PATH untouched.
#   SLIM_OTEL_RELEASES_FEED_URL            Override the releases Atom feed URL used to
#                                          resolve the latest version (tried first).
#   SLIM_OTEL_RELEASES_API_URL             Override the GitHub releases API URL used as a
#                                          fallback to resolve the latest version.
#   SLIM_OTEL_RELEASE_DOWNLOAD_BASE_URL    Override the release asset download base URL.
#   GITHUB_TOKEN                           Optional token used for the releases API call
#                                          to avoid anonymous rate limits.

function Install-SlimOtelcol {
    [CmdletBinding()]
    param()

    $ErrorActionPreference = 'Stop'
    # Invoke-WebRequest is very slow on Windows PowerShell 5.1 with the progress bar on.
    $ProgressPreference = 'SilentlyContinue'

    $repoOwner = 'agntcy'
    $repoName = 'slim-otel'
    $binaryName = 'slim-otelcol.exe'
    $releasePrefix = 'v'

    $defaultFeedUrl = "https://github.com/$repoOwner/$repoName/releases.atom"
    $defaultApiUrl = "https://api.github.com/repos/$repoOwner/$repoName/releases?per_page=100"
    $defaultDownloadBaseUrl = "https://github.com/$repoOwner/$repoName/releases/download"

    function Write-Step([string]$Message) {
        Write-Host "==> $Message"
    }

    function Get-EnvValue([string]$Name) {
        $value = [Environment]::GetEnvironmentVariable($Name)
        if ([string]::IsNullOrWhiteSpace($value)) { return $null }
        return $value.Trim()
    }

    function Get-OsArchitecture {
        try {
            return [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        } catch {
            # Older .NET Framework without RuntimeInformation.
            if ($env:PROCESSOR_ARCHITEW6432) { return $env:PROCESSOR_ARCHITEW6432 }
            return $env:PROCESSOR_ARCHITECTURE
        }
    }

    function Resolve-ReleaseTag {
        $requested = Get-EnvValue 'SLIM_OTEL_VERSION'
        if ($requested) {
            $version = $requested -replace '^[vV]', ''
            if (-not $version) { throw 'SLIM_OTEL_VERSION must not be empty' }
            return "$releasePrefix$version"
        }

        $feedUrl = Get-EnvValue 'SLIM_OTEL_RELEASES_FEED_URL'
        if (-not $feedUrl) { $feedUrl = $defaultFeedUrl }
        $apiUrl = Get-EnvValue 'SLIM_OTEL_RELEASES_API_URL'
        if (-not $apiUrl) { $apiUrl = $defaultApiUrl }

        # Prefer the public Atom feed: it is not subject to the anonymous GitHub API
        # rate limit. It only lists the most recent releases, so fall back to the
        # REST API when none of them belongs to this component.
        try {
            $feed = (Invoke-WebRequest -UseBasicParsing -Uri $feedUrl).Content
            $match = [regex]::Match($feed, "/releases/tag/($releasePrefix\d+\.\d+\.\d+)""")
            if ($match.Success) { return $match.Groups[1].Value }
        } catch {
            Write-Verbose "releases feed lookup failed: $($_.Exception.Message)"
        }

        $headers = @{ 'User-Agent' = 'slim-otelcol-install' }
        if (Get-EnvValue 'GITHUB_TOKEN') {
            $headers['Authorization'] = "Bearer $(Get-EnvValue 'GITHUB_TOKEN')"
        }
        try {
            $releases = Invoke-RestMethod -UseBasicParsing -Uri $apiUrl -Headers $headers
        } catch {
            throw "failed to resolve the latest release from $feedUrl or $apiUrl (set SLIM_OTEL_VERSION to skip this lookup): $($_.Exception.Message)"
        }
        foreach ($release in @($releases)) {
            if ($release.tag_name -match "^$releasePrefix\d+\.\d+\.\d+$") {
                return $release.tag_name
            }
        }
        throw "no $releasePrefix* release found at $apiUrl (set SLIM_OTEL_VERSION to override)"
    }

    function Resolve-InstallDir {
        $dir = Get-EnvValue 'SLIM_OTEL_INSTALL_DIR'
        if ($dir) { return $dir }
        if (-not $env:LOCALAPPDATA) { throw 'LOCALAPPDATA is not set; set SLIM_OTEL_INSTALL_DIR' }
        return (Join-Path $env:LOCALAPPDATA 'Programs\slim-otelcol')
    }

    function Test-PathEntry([string]$PathValue, [string]$Dir) {
        $wanted = $Dir.TrimEnd('\')
        foreach ($entry in ($PathValue -split ';')) {
            if ($entry.Trim().TrimEnd('\') -ieq $wanted) { return $true }
        }
        return $false
    }

    # Windows PowerShell 5.1 may not negotiate TLS 1.2 by default.
    try {
        [Net.ServicePointManager]::SecurityProtocol =
            [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch {
        Write-Verbose 'could not enable TLS 1.2 explicitly'
    }

    if ($PSVersionTable.PSEdition -eq 'Core' -and -not $IsWindows) {
        throw 'this installer supports Windows only; on Linux and macOS use install.sh'
    }

    # Ask the OS rather than the process: an x64 PowerShell running under
    # emulation on Windows ARM64 reports AMD64 in PROCESSOR_ARCHITECTURE.
    $arch = Get-OsArchitecture
    # Targets to try, in order. Only a missing asset (HTTP 404) moves on to the
    # next one; other download failures and checksum mismatches always abort.
    switch -Regex ($arch) {
        '^(X64|AMD64)$' { $targets = @('windows-amd64') }
        '^(Arm64|ARM64)$' { $targets = @('windows-arm64', 'windows-amd64') }
        default { throw "unsupported Windows architecture '$arch'; supported architectures are x64 (AMD64) and ARM64" }
    }

    $releaseTag = Resolve-ReleaseTag
    $version = $releaseTag.Substring($releasePrefix.Length)
    $installDir = Resolve-InstallDir
    $baseUrl = Get-EnvValue 'SLIM_OTEL_RELEASE_DOWNLOAD_BASE_URL'
    if (-not $baseUrl) { $baseUrl = $defaultDownloadBaseUrl }
    $releaseDirUrl = "$($baseUrl.TrimEnd('/'))/$releaseTag"

    $checksumName = 'sha256sums.txt'

    $workDir = Join-Path ([System.IO.Path]::GetTempPath()) ("slim-otelcol-" + [System.Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $workDir | Out-Null
    try {
        $checksumPath = Join-Path $workDir $checksumName

        # Try the native build first. Releases before windows/arm64 support only
        # carry the amd64 zip, so a missing arm64 zip falls back to it.
        $assetName = $null
        $zipPath = $null
        $downloadError = $null
        for ($i = 0; $i -lt $targets.Count; $i++) {
            $assetName = "slim-otelcol-$($targets[$i]).zip"
            $zipPath = Join-Path $workDir $assetName
            try {
                Write-Step "downloading $assetName ($releaseTag)"
                Invoke-WebRequest -UseBasicParsing -Uri "$releaseDirUrl/$assetName" -OutFile $zipPath
                $downloadError = $null
                break
            } catch {
                $downloadError = "could not download $assetName from ${releaseDirUrl}: $($_.Exception.Message)"
                $status = $null
                if ($_.Exception.Response -and $_.Exception.Response.StatusCode) {
                    $status = [int]$_.Exception.Response.StatusCode
                }
                # Only a missing asset (404) means "no such build in this release";
                # any other failure (network, 5xx) must not silently pick another build.
                if ($status -ne 404) { break }
                if ($i -lt $targets.Count - 1) {
                    Write-Host "note: release $releaseTag has no native $($targets[$i]) build; installing the $($targets[$i + 1]) build instead, which runs under emulation"
                }
            }
        }
        if ($downloadError) { throw $downloadError }

        Write-Step "downloading $checksumName"
        Invoke-WebRequest -UseBasicParsing -Uri "$releaseDirUrl/$checksumName" -OutFile $checksumPath

        $expected = $null
        foreach ($line in (Get-Content -LiteralPath $checksumPath)) {
            if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(\S+)\s*$' -and $Matches[2] -eq $assetName) {
                $expected = $Matches[1].ToLowerInvariant()
                break
            }
        }
        if (-not $expected) { throw "$checksumName did not contain a SHA-256 value for $assetName" }

        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $zipPath).Hash.ToLowerInvariant()
        if ($expected -ne $actual) { throw 'downloaded archive checksum mismatch' }
        Write-Step "verified $assetName"

        $extractDir = Join-Path $workDir 'extracted'
        Expand-Archive -LiteralPath $zipPath -DestinationPath $extractDir -Force
        $extractedBinary = Join-Path $extractDir $binaryName
        if (-not (Test-Path -LiteralPath $extractedBinary)) {
            throw "$binaryName not found at the root of $assetName"
        }

        New-Item -ItemType Directory -Path $installDir -Force | Out-Null
        $destination = Join-Path $installDir $binaryName
        $staged = Join-Path $installDir ".$binaryName.tmp.$([System.Guid]::NewGuid().ToString('N'))"
        try {
            Copy-Item -LiteralPath $extractedBinary -Destination $staged -Force
            Move-Item -LiteralPath $staged -Destination $destination -Force
        } catch {
            if (Test-Path -LiteralPath $staged) { Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue }
            throw "could not install to $destination (is slim-otelcol running? stop it and retry): $($_.Exception.Message)"
        }
        Write-Step "installed slim-otelcol $version to $destination"
    } finally {
        Remove-Item -LiteralPath $workDir -Recurse -Force -ErrorAction SilentlyContinue
    }

    if ((Get-EnvValue 'SLIM_OTEL_NO_MODIFY_PATH') -eq '1') {
        Write-Host "note: $installDir was not added to PATH (SLIM_OTEL_NO_MODIFY_PATH=1)"
        return
    }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not (Test-PathEntry $userPath $installDir)) {
        $newPath = if ([string]::IsNullOrEmpty($userPath)) { $installDir } else { "$($userPath.TrimEnd(';'));$installDir" }
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        Write-Step "added $installDir to your user PATH (open a new terminal to pick it up)"
    }
    if (-not (Test-PathEntry $env:Path $installDir)) {
        $env:Path = "$env:Path;$installDir"
    }
    Write-Host 'run: slim-otelcol components'
}

Install-SlimOtelcol
