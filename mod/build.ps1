<#
Builds the mod FactoryAdmin Live for the Linux dedicated server on Windows.

    powershell -ExecutionPolicy Bypass -File build.ps1 [-Folder D:\Modding] [-Sml v3.12.1] [-Game D:\Satisfactory] [-CheckOnly]

It needs programs that you install by hand, see README.md next to this file. The script checks them first and says what is
missing. It then downloads the modding project and the source of the mod next to itself, or into the given folder, builds
them and puts the result and the logs into the folder "result".

Run it again after an update of the game or of the mod. It first takes its own newest version from GitHub, then the newest source of the mod and the
newest Satisfactory Mod Loader (another one can be chosen with -Sml), and builds only what has changed. When the game has moved
to another engine or another Wwise, it stops and says what to install.

Pictures of items and buildings are taken out of the game installed on this computer. If it is not found, give its folder with -Game.
#>
param(
    [string]$Folder = '',
    [string]$Sml = '',
    [string]$Game = '',
    [switch]$CheckOnly
)
$ErrorActionPreference = 'Stop'
$EngineName = '5.6.1-CSS'       # these are only for the first run, later the modding project says what it needs
$Wwise = '2025.1.6.9117'
$FirstWwise = $Wwise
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

if ($Sml -and $Sml -notmatch '^v\d+\.\d+\.\d+$') { Stop-Build 'The version of the mod loader has the form v3.12.1' }

# ---- the newest version of this script and of the mod ----
New-Item -ItemType Directory -Force $Folder, $Result | Out-Null
if (Get-Command git -ErrorAction SilentlyContinue) {
    Say 'Looking for a newer version of this script and of the mod'
    if (Test-Path "$Source\.git") { $failed = Invoke-Program git @('-C', $Source, 'pull', '--ff-only') }
    else { $failed = Invoke-Program git @('clone', '--depth', '1', '--filter=blob:none', '--sparse', 'https://github.com/falco81/FactoryAdmin.git', $Source) }
    if (-not $failed) { $failed = Invoke-Program git @('-C', $Source, 'sparse-checkout', 'set', 'mod') }
    $newest = "$Source\mod\build.ps1"
    if ($failed -and -not (Test-Path $newest)) { Stop-Build 'The source of the mod could not be downloaded.' }
    if ($failed) { Write-Host 'GitHub could not be reached, going on with what is here.' -ForegroundColor Yellow }
    $text = { param($File) [IO.File]::ReadAllText($File).Replace("`r", '') }
    if (-not $failed -and -not $env:FACTORYADMIN_BUILD -and (Test-Path $newest) -and (& $text $newest) -cne (& $text $PSCommandPath)) {
        Say 'Continuing with a newer version of this script'
        Copy-Item -Force $newest $PSCommandPath
        $env:FACTORYADMIN_BUILD = '1'
        try { & $PSCommandPath @PSBoundParameters } finally { $env:FACTORYADMIN_BUILD = '' }
        exit $LASTEXITCODE
    }
}

# ---- what must be installed ----
function Read-Needs {
    if (-not (Test-Path $Uproject)) { return }
    $script:EngineName = (Get-Content -Raw $Uproject | ConvertFrom-Json).EngineAssociation
    $steps = "$Project\.github\workflows\build.yml"
    if ((Test-Path $steps) -and ((Get-Content -Raw $steps) -match '--sdk-version "([0-9.]+)"')) { $script:Wwise = $Matches[1] }
}

function Test-Installed {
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
if ($engine -and (Test-Path "$engine\Engine\Build\Build.version")) {
    $v = Get-Content -Raw "$engine\Engine\Build\Build.version" | ConvertFrom-Json
    if (-not $EngineName.StartsWith("$($v.MajorVersion).$($v.MinorVersion).$($v.PatchVersion)")) { $engine = $null }
}
if (-not $engine -or -not (Test-Path "$engine\Engine\Build\BatchFiles\RunUAT.bat")) { $missing += "Unreal Engine $EngineName`: https://github.com/satisfactorymodding/UnrealEngine/releases" }

$toolchain = 'v25'
if ($engine -and (Test-Path "$engine\Engine\Config\Linux\Linux_SDK.json") -and ((Get-Content -Raw "$engine\Engine\Config\Linux\Linux_SDK.json") -match '"MainVersion"\s*:\s*"(v\d+)')) { $toolchain = $Matches[1] }
$clang = [Environment]::GetEnvironmentVariable('LINUX_MULTIARCH_ROOT', 'Machine')
if (-not $clang) { $clang = $env:LINUX_MULTIARCH_ROOT }
if (-not $clang -or -not (Test-Path $clang) -or $clang -notmatch "$toolchain(_|\b)") { $missing += "Cross-compile toolchain for Linux $toolchain, which Unreal Engine $EngineName needs" }
else { $env:LINUX_MULTIARCH_ROOT = $clang }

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
$script:engine = $engine
}
Read-Needs
Test-Installed
if ($CheckOnly) { Write-Host 'Everything is there.' -ForegroundColor Green; exit 0 }

# ---- sources ----
$SmlUrl = 'https://github.com/satisfactorymodding/SatisfactoryModLoader.git'
$have = ''
if (Test-Path $Uproject) { $have = 'v' + (Get-Content -Raw "$Project\Mods\SML\SML.uplugin" | ConvertFrom-Json).SemVersion }
$SmlTag = $Sml
if (-not $SmlTag) {
    $ErrorActionPreference = 'Continue'
    $versions = @(& git ls-remote --tags --refs $SmlUrl 2>$null | ForEach-Object { if ($_ -match 'refs/tags/v(\d+\.\d+\.\d+)$') { [version]$Matches[1] } } | Sort-Object)
    $ErrorActionPreference = 'Stop'
    if ($versions.Count) { $SmlTag = "v$($versions[-1])" } else { $SmlTag = $have }
}
if (-not $SmlTag) { Stop-Build 'The newest version of the Satisfactory Mod Loader could not be found, check the connection.' }
if (-not $have) {
    Say "Downloading the modding project $SmlTag"
    if (Invoke-Program git @('-c', 'advice.detachedHead=false', 'clone', '-c', 'core.longpaths=true', '--quiet', '--depth', '1', '--branch', $SmlTag, $SmlUrl, $Project)) { Stop-Build 'The modding project could not be downloaded.' }
} elseif ($have -ne $SmlTag) {
    Say "Changing the modding project from $have to $SmlTag"
    # Wwise changes some files of the project when it is put in. They are set aside and brought back.
    $git = @('-C', $Project, '-c', 'advice.detachedHead=false', '-c', 'user.name=build', '-c', 'user.email=build@localhost')
    if (Invoke-Program git ($git + @('fetch', '--quiet', '--depth', '1', $SmlUrl, "+refs/tags/${SmlTag}:refs/tags/$SmlTag"))) { Stop-Build "Version $SmlTag could not be downloaded." }
    $changed = @(& git -C $Project status --porcelain --untracked-files=no).Count
    if ($changed -and (Invoke-Program git ($git + @('stash', 'push', '--quiet')))) { Stop-Build 'The changes in the modding project could not be set aside.' }
    if (Invoke-Program git ($git + @('checkout', '--quiet', $SmlTag))) {
        if ($changed) { Invoke-Program git ($git + @('stash', 'pop', '--quiet')) | Out-Null }
        Stop-Build "The modding project could not be changed to $SmlTag."
    }
    if ($changed -and (Invoke-Program git ($git + @('stash', 'pop', '--quiet')))) {
        Invoke-Program git ($git + @('reset', '--hard', '--quiet')) | Out-Null
        Write-Host 'Local changes of the modding project do not fit the new version and were left out. They stay in "git stash".' -ForegroundColor Yellow
    }
}
$engineBefore = $EngineName
Read-Needs
if ($EngineName -ne $engineBefore) { Test-Installed }

# Only the source is replaced. What has been built stays, so that the next build is quick.
$target = "$Project\Mods\$Mod"
New-Item -ItemType Directory -Force "$target\Content" | Out-Null
foreach ($part in 'Source', 'Config', 'Resources') { if (Test-Path "$target\$part") { Remove-Item -Recurse -Force "$target\$part" } }
Copy-Item -Recurse -Force "$Source\mod\$Mod\*" $target

# The mod is built against this version of the loader, so the server needs at least this one.
$loader = Get-Content -Raw "$Project\Mods\SML\SML.uplugin" | ConvertFrom-Json
$plugin = [IO.File]::ReadAllText("$target\$Mod.uplugin")
$plugin = $plugin -replace '("SemVersion"\s*:\s*")\^[0-9.]+"', "`${1}^$($loader.SemVersion)`""
$plugin = $plugin -replace '("GameVersion"\s*:\s*")[^"]*"', "`${1}$($loader.GameVersion)`""
[IO.File]::WriteAllText("$target\$Mod.uplugin", $plugin)

# Which Wwise the project has is remembered with a sum of its description, which changes with every other version.
$wwisePlugin = "$Project\Plugins\Wwise\Wwise.uplugin"
$wwiseNote = "$Folder\wwise.json"
if (Test-Path $wwisePlugin) {
    $sum = (Get-FileHash $wwisePlugin).Hash
    $noted = $null
    if (Test-Path $wwiseNote) { $noted = Get-Content -Raw $wwiseNote | ConvertFrom-Json }
    elseif ($have) { $noted = [pscustomobject]@{version = $FirstWwise; sum = $sum } }
    if ($noted -and $noted.version -ne $Wwise -and $noted.sum -eq $sum) {
        if (-not (Test-Path $wwiseNote)) { $noted | ConvertTo-Json | Set-Content -Encoding ASCII $wwiseNote }
        Write-Host ''
        Write-Host "The new version of the project needs Wwise $Wwise instead of $($noted.version):" -ForegroundColor Yellow
        Write-Host '  1. Audiokinetic Launcher, tab Wwise, change Latest to All, install that version with the same choices as before (README.md)'
        Write-Host "  2. tab Unreal Engine, project $Uproject"
        Write-Host "  3. change its Wwise integration, Latest to All, choose $Wwise"
        Write-Host 'Then close the launcher and run this script again.'
        exit 2
    }
    [pscustomobject]@{version = $Wwise; sum = $sum } | ConvertTo-Json | Set-Content -Encoding ASCII $wwiseNote
} else {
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
Say 'Building the editor, the first time it may take long'
if (Invoke-Program "$engine\Engine\Build\BatchFiles\Build.bat" @('FactoryEditor', 'Win64', 'Development', "-project=$Uproject", '-waitmutex') $editorLog) { Stop-Build "The editor was not built. Send $editorLog" }

$modLog = "$Result\2-mod.log"
$zip = "$Project\Saved\ArchivedPlugins\$Mod\$Mod-LinuxServer.zip"
if (Test-Path $zip) { Remove-Item $zip }
Say 'Building the mod for the Linux server'
# The game for Windows is not needed, and its files would have paths over 260 characters in a longer folder.
$arguments = @("-ScriptsForProject=$Uproject", 'PackagePlugin', "-project=$Uproject", '-clientconfig=Shipping', '-serverconfig=Shipping', '-utf8output', "-DLCName=$Mod", '-build', '-server', '-serverplatform=Linux', '-noclient', '-skipbuildclient', '-nocompileeditor', '-installed')
if (Invoke-Program "$engine\Engine\Build\BatchFiles\RunUAT.bat" $arguments $modLog) { Stop-Build "The mod was not built. Send $modLog" }
if (-not (Test-Path $zip)) { Stop-Build "The build ended without the file $zip. Send $modLog" }

# ---- pictures of items and buildings ----
# They come out of the game installed on this computer, the modding project has only white ones. They are made again for another
# version of the game or of the project. The mod works without them, so a failure here does not stop anything.
function Test-Game([string]$Path) { return $Path -and (Test-Path -LiteralPath "$Path\FactoryGame\Content\Paks\global.utoc") -and (Test-Path -LiteralPath "$Path\CommunityResources\FactoryGame.usmap") }

function Find-Game {
    $places = @()
    if (Test-Path "$Folder\game.txt") { $places += (Get-Content "$Folder\game.txt" -TotalCount 1 -Encoding UTF8) }
    $steam = @()
    foreach ($key in 'HKCU:\Software\Valve\Steam', 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam', 'HKLM:\SOFTWARE\Valve\Steam') {
        $entry = Get-ItemProperty $key -ErrorAction SilentlyContinue
        foreach ($name in 'SteamPath', 'InstallPath') { if ($entry -and $entry.PSObject.Properties[$name]) { $steam += $entry.$name.Replace('/', '\') } }
    }
    foreach ($root in @($steam)) {
        $list = "$root\steamapps\libraryfolders.vdf"
        if (Test-Path -LiteralPath $list) {
            foreach ($found in [regex]::Matches([IO.File]::ReadAllText($list), '"path"\s+"([^"]+)"')) { $steam += $found.Groups[1].Value.Replace('\\', '\') }
        }
    }
    foreach ($root in $steam) { $places += "$root\steamapps\common\Satisfactory" }
    foreach ($file in Get-ChildItem "$env:ProgramData\Epic\EpicGamesLauncher\Data\Manifests\*.item" -ErrorAction SilentlyContinue) {
        try { $places += (Get-Content -Raw -Encoding UTF8 -LiteralPath $file.FullName | ConvertFrom-Json).InstallLocation.Replace('/', '\') } catch { }
    }
    foreach ($drive in [IO.DriveInfo]::GetDrives()) {
        if ($drive.DriveType -eq 'Fixed' -and $drive.IsReady) {
            foreach ($path in 'SteamLibrary\steamapps\common\Satisfactory', 'Steam\steamapps\common\Satisfactory', 'Program Files (x86)\Steam\steamapps\common\Satisfactory', 'Program Files\Epic Games\SatisfactoryEarlyAccess', 'Program Files\Epic Games\Satisfactory', 'Epic Games\Satisfactory', 'Games\Satisfactory') { $places += $drive.Name + $path }
        }
    }
    foreach ($place in $places) { if (Test-Game $place) { return $place } }
    return ''
}

# The program that reads the files of the game needs .NET 10. If it is not installed, it is put into the folder of the project only.
function Get-Dotnet {
    $have = Get-Command dotnet -ErrorAction SilentlyContinue
    if ($have) {
        $kits = & $have.Source --list-sdks
        if ($kits -match '^10\.') { return $have.Source }
    }
    $own = "$Folder\dotnet"
    if (-not (Test-Path "$own\dotnet.exe") -or -not ((& "$own\dotnet.exe" --list-sdks) -match '^10\.')) {
        Say 'Downloading .NET 10 into the folder of the project'
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        $installer = "$Folder\dotnet-install.ps1"
        Invoke-WebRequest -UseBasicParsing 'https://dot.net/v1/dotnet-install.ps1' -OutFile $installer
        & $installer -Channel 10.0 -InstallDir $own -NoPath | Out-Host
        Remove-Item $installer
    }
    return "$own\dotnet.exe"
}

$icons = "$Folder\icons"
$models = "$Folder\models"
$land = "$Folder\land"
$iconLog = "$Result\3-icons.log"
$noPictures = "Send $iconLog"
$gameFolder = $Game.TrimEnd('\')
if ($gameFolder -and -not (Test-Game $gameFolder)) { Write-Host "$gameFolder is not a folder of the game, looking for it elsewhere." -ForegroundColor Yellow; $gameFolder = '' }
if (-not $gameFolder) { $gameFolder = Find-Game }
if (-not $gameFolder) {
    $noPictures = 'The game was not found on this computer. Run the script again with its folder: -Game "D:\Games\Satisfactory"'
} else {
    [IO.File]::WriteAllText("$Folder\game.txt", $gameFolder)
    $data = Get-Item -LiteralPath "$gameFolder\FactoryGame\Content\Paks\global.utoc"
    $tool = "$Source\mod\pictures"
    $shapeHash = "$((Get-FileHash "$tool\Models.cs").Hash) $((Get-FileHash "$tool\Names.cs").Hash)"
    $key = "$SmlTag $($data.Length) $($data.LastWriteTimeUtc.Ticks) $((Get-FileHash "$tool\Program.cs").Hash)"
    # The landscape does not depend on what was changed in Models.cs since these two, so that it is not read again for nothing.
    $landEnd = (Get-FileHash "$tool\Land.cs").Hash
    $names = (Get-FileHash "$tool\Names.cs").Hash
    $landKeys = @("$key $shapeHash $landEnd") + (@('23FF1751D583EED16DD6CA9F1D228A46BB581FFD2C2DBD4414B82E3606453B68', '972199223D49DB2B1CA0AA0E37E018D07FC2AE7E48F744AEBB6E9DAC003F7A90', '91F553101804A27895992011B556D76AEB9759D9B46ABE73B9EEFA1E75CC6AFD', '3F91DFB3A5FBE72F38679FFA63C29DF899537164C429332D0F6A432CC0626EAB') | ForEach-Object { "$key $_ $names $landEnd" })
    $jobs = @(
        @{ To = $icons; List = 'icons.json'; Key = $key; More = @(); Log = $iconLog; Text = 'the pictures of items and buildings' },
        @{ To = $models; List = 'models.json'; Key = "$key $shapeHash"; More = @('models'); Log = "$Result\4-models.log"; Text = 'the shapes and surfaces of buildings, it may take several minutes,' },
        @{ To = $land; List = 'land.json'; Key = $landKeys[0]; Same = $landKeys; More = @('land'); Log = "$Result\5-land.log"; Text = 'the landscape with rocks, trees and water, it may take up to an hour,' }
    ) | Where-Object { -not (Test-Path "$($_.To)\pictures.done") -or (@($_.Key) + @($_.Same)) -notcontains (Get-Content "$($_.To)\pictures.done" -TotalCount 1) }
    if ($jobs) {
        try {
            $dotnet = Get-Dotnet
            $env:DOTNET_CLI_TELEMETRY_OPTOUT = '1'
            $env:DOTNET_NOLOGO = '1'
            Say 'Building the program that reads the game'
            $failed = Invoke-Program $dotnet @('build', "$tool\pictures.csproj", '-c', 'Release', '-o', "$Folder\pictures", '--artifacts-path', "$Folder\pictures\build", '--source', 'https://api.nuget.org/v3/index.json') $iconLog
            foreach ($job in $jobs) {
                if ($failed) { break }
                Say "Taking $($job.Text) out of the game in $gameFolder"
                $new = "$($job.To).new"
                if (Test-Path $new) { Remove-Item -Recurse -Force $new }
                $bad = Invoke-Program $dotnet (@("$Folder\pictures\pictures.dll", $gameFolder, "$Project\Content", $new, $engine) + $job.More) $job.Log
                if ($bad -and -not $job.More) {
                    # What the files of the game look like helps to find out why.
                    Copy-Item "$gameFolder\CommunityResources\FactoryGame.usmap", "$gameFolder\CommunityResources\CustomVersions.json" $Result
                    $noPictures = "Send $iconLog and $Result\FactoryGame.usmap"
                }
                if (-not $bad -and (Test-Path "$new\$($job.List)")) {
                    Set-Content -Encoding ASCII "$new\pictures.done" $job.Key
                    if (Test-Path $job.To) { Remove-Item -Recurse -Force $job.To }
                    Move-Item $new $job.To
                }
            }
        } catch {
            Write-Host "$_" -ForegroundColor Yellow
            "$_" | Out-File -Append $iconLog
        }
    }
}
# Without the mark they are the white ones of an older version of this script.
$pictures = @()
if (Test-Path "$icons\pictures.done") { $pictures = @(Get-ChildItem "$icons\*" -Include '*.png', 'icons.json') }
$ground = @()
if (Test-Path "$land\pictures.done") { $ground = @(Get-ChildItem "$land\*" -Include '*.png', '*.bin', 'land.json') }
$shapes = @()
if (Test-Path "$models\pictures.done") { $shapes = @(Get-ChildItem "$models\*" -Include '*.png', '*.bin', 'models.json') }

Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try { $names = $archive.Entries | ForEach-Object { $_.FullName.Replace('\', '/') } } finally { $archive.Dispose() }
if ($names -notcontains "$Mod.uplugin" -or -not ($names | Where-Object { $_ -like 'Binaries/Linux/*.so' })) { Stop-Build "The package does not contain the mod for Linux. Send $modLog" }
Copy-Item -Force $zip "$Result\$Mod.zip"

# The version is read from the package itself, so that it is what was really built.
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try {
    $reader = New-Object IO.StreamReader ($archive.GetEntry("$Mod.uplugin").Open())
    try { $built = ($reader.ReadToEnd() | ConvertFrom-Json).SemVersion } finally { $reader.Dispose() }
} finally { $archive.Dispose() }

# FactoryAdmin shows from this when and for what the package was built.
$note = [ordered]@{ built = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ'); sml = $loader.SemVersion; source = "$(& git -C $Source rev-parse --short HEAD)" } | ConvertTo-Json
$archive = [IO.Compression.ZipFile]::Open("$Result\$Mod.zip", [IO.Compression.ZipArchiveMode]::Update)
try {
    $writer = New-Object IO.StreamWriter ($archive.CreateEntry('build.json').Open())
    try { $writer.Write($note) } finally { $writer.Dispose() }
    foreach ($picture in $pictures) { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $picture.FullName, "icons/$($picture.Name)") | Out-Null }
    foreach ($shape in $shapes) { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $shape.FullName, "models/$($shape.Name)") | Out-Null }
    foreach ($piece in $ground) { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $piece.FullName, "land/$($piece.Name)") | Out-Null }
} finally { $archive.Dispose() }
Write-Host ''
Write-Host "Done: $Result\$Mod.zip" -ForegroundColor Green
Write-Host "FactoryAdmin Live $built" -ForegroundColor Green
if ($pictures.Count) { Write-Host "Pictures of items and buildings: $($pictures.Count - 1)" -ForegroundColor Green }
else { Write-Host "The pictures of items and buildings are missing, the mod works without them. $noPictures" -ForegroundColor Yellow }
if ($shapes.Count) { Write-Host "Shapes of buildings for the 3D map: $(@($shapes | Where-Object { $_.Extension -eq '.bin' }).Count)" -ForegroundColor Green }
else { Write-Host "The shapes of buildings are missing, the 3D map draws simple ones instead. Send $Result\4-models.log" -ForegroundColor Yellow }
if ($ground.Count) { Write-Host "Landscape for the 3D map: $([int](($ground | Measure-Object Length -Sum).Sum / 1MB)) MB" -ForegroundColor Green }
else { Write-Host "The landscape is missing, the 3D map draws the measured one instead. Send $Result\5-land.log" -ForegroundColor Yellow }
Write-Host "Built for Satisfactory Mod Loader $($loader.SemVersion). Upload it in FactoryAdmin on the page Updates, section FactoryAdmin Live."
