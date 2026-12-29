<#
Builds the mod FactoryAdmin Live for the Linux dedicated server on Windows.

    powershell -ExecutionPolicy Bypass -File build.ps1 [-Folder D:\Modding] [-CheckOnly]

It needs programs that you install by hand, see README.md next to this file. The script checks them first and says what is
missing. It then downloads the modding project and the source of the mod next to itself, or into the given folder, builds
them and puts the result and the logs into the folder "result". It can be run again at any time, finished parts are not repeated.
#>
param(
    [string]$Folder = '',
    [switch]$CheckOnly
)
$ErrorActionPreference = 'Stop'
$SmlTag = 'v3.12.1'
$EngineName = '5.6.1-CSS'
$Wwise = '2025.1.6.9117'
$Mod = 'FactoryAdminLive'

function Say($Text) { Write-Host ''; Write-Host "== $Text" -ForegroundColor Cyan }
function Stop-Build($Text) { Write-Host ''; Write-Host $Text -ForegroundColor Red; exit 1 }

# Windows PowerShell takes notes on the error output of programs for errors, so they are only judged by the exit code.
function Invoke-Program([string]$Program, [string[]]$Arguments, [string]$Log) {
    $before = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        if ($Log) { & $Program @Arguments 2>&1 | ForEach-Object { "$_" } | Tee-Object -FilePath $Log | Out-Host }
        else { & $Program @Arguments 2>&1 | ForEach-Object { "$_" } | Out-Host }
        return $LASTEXITCODE
    } finally { $ErrorActionPreference = $before }
}

if (-not $Folder) { $Folder = $PSScriptRoot }
if ($Folder -notmatch '^[A-Za-z]:\\[A-Za-z0-9_ .()\\-]+$') { Stop-Build "The folder $Folder cannot be used. Choose one on a drive, without accents and special characters." }
$Folder = $Folder.TrimEnd('\')
$Project = "$Folder\SatisfactoryModLoader"
$Uproject = "$Project\FactoryGame.uproject"
$Source = "$Folder\FactoryAdmin"
$Result = "$Folder\result"

# ---- what must be installed ----
Say 'Checking what is installed'
$missing = @()

if (-not (Get-Command git -ErrorAction SilentlyContinue)) { $missing += 'Git for Windows: https://git-scm.com/download/win' }

$vswhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
$vs = $null
if (Test-Path $vswhere) { $vs = & $vswhere -products * -version '[17.0,18.0)' -requires Microsoft.VisualStudio.Component.VC.14.38.17.8.x86.x64 -property installationPath | Select-Object -First 1 }
if (-not $vs) { $missing += 'Visual Studio 2022 with the component "MSVC v143 - VS 2022 C++ x64/x86 build tools (v14.38-17.8)"' }

$engine = $null
$builds = Get-ItemProperty 'HKCU:\SOFTWARE\Epic Games\Unreal Engine\Builds' -ErrorAction SilentlyContinue
if ($builds) {
    $entry = $builds.PSObject.Properties | Where-Object { $_.Name -eq $EngineName } | Select-Object -First 1
    if ($entry) { $engine = "$($entry.Value)".Replace('/', '\').TrimEnd('\') }
}
if (-not $engine -and (Test-Path 'C:\Program Files\Unreal Engine - CSS\Engine')) { $engine = 'C:\Program Files\Unreal Engine - CSS' }
if (-not $engine -or -not (Test-Path "$engine\Engine\Build\BatchFiles\RunUAT.bat")) { $missing += "Unreal Engine $EngineName`: https://github.com/satisfactorymodding/UnrealEngine/releases" }

$clang = [Environment]::GetEnvironmentVariable('LINUX_MULTIARCH_ROOT', 'Machine')
if (-not $clang) { $clang = $env:LINUX_MULTIARCH_ROOT }
if (-not $clang -or -not (Test-Path $clang)) { $missing += 'Cross-compile toolchain for Linux v25 (clang 18.1.0)' }
else {
    $env:LINUX_MULTIARCH_ROOT = $clang
    if ($clang -notmatch 'v25') { Write-Host "Warning: the toolchain is $clang, version v25 is expected" -ForegroundColor Yellow }
}

if ($missing.Count) {
    Write-Host 'Install these first, the steps are in README.md. Then open a new window and run the script again:' -ForegroundColor Yellow
    $missing | ForEach-Object { Write-Host "  * $_" -ForegroundColor Yellow }
    exit 1
}
Write-Host "Folder: $Folder"
if ($Folder.Length -gt 80) { Write-Host 'Warning: the path of the folder is long, some tools may fail with names over 260 characters' -ForegroundColor Yellow }
Write-Host "Engine: $engine"
Write-Host "Visual Studio: $vs"
Write-Host "Toolchain: $clang"
$drive = Get-PSDrive -Name $Folder.Substring(0, 1)
$free = [math]::Round($drive.Free / 1GB)
Write-Host "Free space on $($drive.Name): $free GB"
if ($free -lt 40) { Write-Host 'Warning: there may not be enough space' -ForegroundColor Yellow }
if ($CheckOnly) { Write-Host 'Everything is there.' -ForegroundColor Green; exit 0 }

# ---- sources ----
New-Item -ItemType Directory -Force $Folder, $Result | Out-Null
if (-not (Test-Path $Uproject)) {
    Say "Downloading the modding project $SmlTag"
    if (Invoke-Program git @('-c', 'advice.detachedHead=false', 'clone', '-c', 'core.longpaths=true', '--quiet', '--depth', '1', '--branch', $SmlTag, 'https://github.com/satisfactorymodding/SatisfactoryModLoader.git', $Project)) { Stop-Build 'The modding project could not be downloaded.' }
}
Say 'Downloading the newest source of the mod'
if (Test-Path "$Source\.git") { $failed = Invoke-Program git @('-C', $Source, 'pull', '--ff-only') }
else { $failed = Invoke-Program git @('clone', '--depth', '1', '--filter=blob:none', '--sparse', 'https://github.com/falco81/FactoryAdmin.git', $Source) }
if (-not $failed) { $failed = Invoke-Program git @('-C', $Source, 'sparse-checkout', 'set', 'mod') }
if ($failed) { Stop-Build 'The source of the mod could not be downloaded.' }

# Only the source is replaced. What has been built stays, so that the next build is quick.
$target = "$Project\Mods\$Mod"
New-Item -ItemType Directory -Force "$target\Content" | Out-Null
foreach ($part in 'Source', 'Config') { if (Test-Path "$target\$part") { Remove-Item -Recurse -Force "$target\$part" } }
Copy-Item -Recurse -Force "$Source\mod\$Mod\*" $target

if (-not (Test-Path "$Project\Plugins\Wwise\Wwise.uplugin")) {
    Write-Host ''
    Write-Host 'One step is left for you, Wwise has to be put into the project:' -ForegroundColor Yellow
    Write-Host '  1. Audiokinetic Launcher, sign in, tab Unreal Engine, Open other...'
    Write-Host "  2. choose $Uproject"
    Write-Host "  3. Integrate Wwise in Project..., change Latest to All, choose $Wwise"
    Write-Host '  4. Wwise Project: the small triangle, New project. Then Integrate'
    Write-Host 'After "Integration completed successfully" close the launcher and run this script again.'
    exit 2
}

# ---- building ----
$editorLog = "$Result\1-editor.log"
Say 'Building the editor, the first time it may take hours'
if (Invoke-Program "$engine\Engine\Build\BatchFiles\Build.bat" @('FactoryEditor', 'Win64', 'Development', "-project=$Uproject", '-waitmutex') $editorLog) { Stop-Build "The editor was not built. Send $editorLog" }

$modLog = "$Result\2-mod.log"
$zip = "$Project\Saved\ArchivedPlugins\$Mod\$Mod-LinuxServer.zip"
if (Test-Path $zip) { Remove-Item $zip }
Say 'Building the mod for the Linux server'
# The game for Windows is not needed, and its files would have paths over 260 characters in a longer folder.
$arguments = @("-ScriptsForProject=$Uproject", 'PackagePlugin', "-project=$Uproject", '-clientconfig=Shipping', '-serverconfig=Shipping', '-utf8output', "-DLCName=$Mod", '-build', '-server', '-serverplatform=Linux', '-noclient', '-skipbuildclient', '-nocompileeditor', '-installed')
if (Invoke-Program "$engine\Engine\Build\BatchFiles\RunUAT.bat" $arguments $modLog) { Stop-Build "The mod was not built. Send $modLog" }
if (-not (Test-Path $zip)) { Stop-Build "The build ended without the file $zip. Send $modLog" }

Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try { $names = $archive.Entries | ForEach-Object { $_.FullName.Replace('\', '/') } } finally { $archive.Dispose() }
if ($names -notcontains "$Mod.uplugin" -or -not ($names | Where-Object { $_ -like 'Binaries/Linux/*.so' })) { Stop-Build "The package does not contain the mod for Linux. Send $modLog" }
Copy-Item -Force $zip "$Result\$Mod.zip"
Write-Host ''
Write-Host "Done: $Result\$Mod.zip" -ForegroundColor Green
Write-Host 'Upload it in FactoryAdmin on the page Mods as your own file.'
