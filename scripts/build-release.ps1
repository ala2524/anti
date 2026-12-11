[CmdletBinding()]
param(
    [string]$Version = "v1.0.3",
    [string]$OutDir = "dist",
    [switch]$SkipZip
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
if ([System.IO.Path]::IsPathRooted($OutDir)) {
    $ResolvedOutDir = $OutDir
} else {
    $ResolvedOutDir = [System.IO.Path]::GetFullPath((Join-Path (Get-Location).Path $OutDir))
}

$PrevCgo = $env:CGO_ENABLED
$PrevGoos = $env:GOOS
$PrevGoarch = $env:GOARCH

Push-Location $RepoRoot
try {
    $Commit = "none"
    $gitOutput = & git rev-parse --short HEAD 2>$null
    if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($gitOutput)) {
        $Commit = ($gitOutput | Select-Object -First 1).Trim()
    }

    $Date = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

    $BundleName = "anti-{0}-windows-amd64" -f $Version
    $BundleDir = Join-Path $ResolvedOutDir $BundleName
    $DataDir = Join-Path $BundleDir "data"
    $AntiExePath = Join-Path $BundleDir "anti.exe"
    $GuiExePath = Join-Path $BundleDir "anti-gui.exe"
    $PortableMarkerPath = Join-Path $BundleDir "anti.portable"
    $ConfigPath = Join-Path $BundleDir "anti-config.json"
    $ReadmePath = Join-Path $BundleDir "README.txt"
    $ZipPath = Join-Path $ResolvedOutDir ("{0}.zip" -f $BundleName)

    if (-not (Test-Path -LiteralPath $ResolvedOutDir)) {
        New-Item -ItemType Directory -Force -Path $ResolvedOutDir | Out-Null
    }
    if (-not (Test-Path -LiteralPath $BundleDir)) {
        New-Item -ItemType Directory -Force -Path $BundleDir | Out-Null
    }
    if (-not (Test-Path -LiteralPath $DataDir)) {
        New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
    }

    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"

    Write-Host ("Building anti.exe ({0}, commit {1}, {2})..." -f $Version, $Commit, $Date)
    $AntiLdFlags = "-s -w -X github.com/ala2524/anti/internal/version.Version=$Version -X github.com/ala2524/anti/internal/version.Commit=$Commit -X github.com/ala2524/anti/internal/version.BuildDate=$Date"
    & go build -trimpath -ldflags $AntiLdFlags -o $AntiExePath .
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to build anti.exe (exit code $LASTEXITCODE)."
    }

    $DesktopDir = Join-Path $RepoRoot "desktop"
    $DesktopNodeModules = Join-Path $DesktopDir "node_modules"
    $DesktopDist = Join-Path $DesktopDir "dist"
    $EmbeddedUiDir = Join-Path $RepoRoot "cmd\anti-gui\ui"
    if ((Test-Path -LiteralPath $DesktopNodeModules) -and (Get-Command npm -ErrorAction SilentlyContinue)) {
        Write-Host "Building modern React UI in desktop/..."
        Push-Location $DesktopDir
        try {
            & npm run build
            if ($LASTEXITCODE -ne 0) {
                throw "Failed to build desktop frontend (exit code $LASTEXITCODE)."
            }
        } finally {
            Pop-Location
        }
        if (Test-Path -LiteralPath $DesktopDist) {
            if (Test-Path -LiteralPath $EmbeddedUiDir) {
                Remove-Item -Path (Join-Path $EmbeddedUiDir "*") -Recurse -Force
            } else {
                New-Item -ItemType Directory -Force -Path $EmbeddedUiDir | Out-Null
            }
            Copy-Item -Path (Join-Path $DesktopDist "*") -Destination $EmbeddedUiDir -Recurse -Force
        }
    }

    Write-Host ("Building anti-gui.exe ({0}, commit {1}, {2})..." -f $Version, $Commit, $Date)
    $GuiLdFlags = "-H=windowsgui -s -w -X main.Version=$Version -X main.Commit=$Commit -X main.BuildDate=$Date"
    & go build -trimpath -ldflags $GuiLdFlags -o $GuiExePath ./cmd/anti-gui
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to build anti-gui.exe (exit code $LASTEXITCODE)."
    }

    $Utf8NoBom = New-Object System.Text.UTF8Encoding($false)

    [System.IO.File]::WriteAllText($PortableMarkerPath, "", $Utf8NoBom)

    $ConfigJson = @'
{
  "portable": true,
  "data_dir": "data"
}
'@
    [System.IO.File]::WriteAllText($ConfigPath, ($ConfigJson -replace "`r?`n", "`r`n") + "`r`n", $Utf8NoBom)

    $ReadmeTemplate = @'
anti Portable Bundle (__VERSION__)
================================

[TR] Tasinabilir (Portable) Kullanim Kilavuzu
--------------------------------------------
Bu klasor tum hesap verilerinizi sistem kullanici klasoru yerine dogrudan bu klasor icindeki `data/` dizininde saklar.

Dosyalar:
- anti-gui.exe    : Masaustu kontrol paneli (tum `anti --help` komutlarini dinamik butonlar ve formlar olarak sunar).
- anti.exe        : Komut satiri araci (CLI). Ornek: `anti.exe version`, `anti.exe list`, `anti.exe status`.
- anti-config.json: Tasinabilir mod ve veri klasoru ayari (`"portable": true`, `"data_dir": "data"`).
- anti.portable   : Tasinabilir modu otomatik etkinlestiren isaret dosyasi.
- data/           : Sifrelenmis hesap veritabani (`cloud_accounts.db`), anahtar (`.mk`) ve takma adlar (`aliases.json`) burada tutulur.

Not: Tasinabilir modu kapatip standart kullanici dizinini (`~/.antigravity-agent`) kullanmak icin `anti-config.json` icinde `"portable": false` yapin ve `anti.portable` dosyasini kaldirin.

[EN] Portable Usage Guide
-------------------------
This folder stores all account data inside the local `data/` directory instead of your user home directory.

Files:
- anti-gui.exe    : Standalone desktop control panel (dynamically builds buttons and forms from `anti --help`).
- anti.exe        : Command-line interface (CLI). Example: `anti.exe version`, `anti.exe list`, `anti.exe status`.
- anti-config.json: Portable mode configuration (`"portable": true`, `"data_dir": "data"`).
- anti.portable   : Marker file that automatically enables portable mode.
- data/           : Stores the encrypted database (`cloud_accounts.db`), master key (`.mk`), and `aliases.json`.

Note: To disable portable mode and use `~/.antigravity-agent` instead, set `"portable": false` in `anti-config.json` and remove `anti.portable`.
'@
    $ReadmeText = $ReadmeTemplate.Replace("__VERSION__", $Version)
    [System.IO.File]::WriteAllText($ReadmePath, ($ReadmeText -replace "`r?`n", "`r`n") + "`r`n", $Utf8NoBom)

    $Artifacts = @(
        $AntiExePath,
        $GuiExePath,
        $PortableMarkerPath,
        $ConfigPath,
        $ReadmePath
    )

    if (-not $SkipZip) {
        Write-Host ("Creating archive {0}..." -f $ZipPath)
        if (Test-Path -LiteralPath $ZipPath) {
            Remove-Item -LiteralPath $ZipPath -Force
        }
        Compress-Archive -Path $BundleDir -DestinationPath $ZipPath -Force
        $Artifacts += $ZipPath
    }

    Write-Host ""
    Write-Host "Release artifacts generated:"
    Write-Host ("  Bundle dir : {0}" -f $BundleDir)
    Write-Host ("  Data dir   : {0}" -f $DataDir)
    foreach ($item in $Artifacts) {
        if (Test-Path -LiteralPath $item) {
            $fileInfo = Get-Item -LiteralPath $item
            $sizeKB = [Math]::Round(($fileInfo.Length / 1KB), 2)
            Write-Host ("  - {0} ({1} bytes / {2} KB)" -f $fileInfo.FullName, $fileInfo.Length, $sizeKB)
        }
    }
}
finally {
    $env:CGO_ENABLED = $PrevCgo
    $env:GOOS = $PrevGoos
    $env:GOARCH = $PrevGoarch
    Pop-Location
}
