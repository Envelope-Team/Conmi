[CmdletBinding()]
param([Parameter(Mandatory)][string]$ToolsRoot,[Parameter(Mandatory)][string]$Jdk)
$ErrorActionPreference = 'Stop'
$cache = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Conmi\compose'
if ($env:CONMI_BUILD_CACHE) { $cache = $env:CONMI_BUILD_CACHE }
$gradle = Join-Path $cache 'gradle-8.9\bin\gradle.bat'
if (!(Test-Path -LiteralPath $gradle)) {
    $gradleHome = $env:GRADLE_USER_HOME
    if (!$gradleHome) { $gradleHome = Join-Path ([Environment]::GetFolderPath('UserProfile')) '.gradle' }
    $cached = Get-Item -Path (Join-Path $gradleHome 'wrapper\dists\gradle-8.9-*\*\gradle-8.9\bin\gradle.bat') -ErrorAction SilentlyContinue | Select-Object -First 1
    $installed = Get-Command gradle.bat -ErrorAction SilentlyContinue
    if ($cached) { $gradle = $cached.FullName }
    elseif ($installed) { $gradle = $installed.Source }
    else {
        New-Item -ItemType Directory -Force $cache | Out-Null
        $url = 'https://services.gradle.org/distributions/gradle-8.9-bin.zip'
        $zip = Join-Path $cache 'gradle-8.9-bin.zip'
        $expected = (Invoke-RestMethod -Uri ($url+'.sha256')).Trim()
        if ($expected -notmatch '^[0-9a-f]{64}$') { throw 'Invalid Gradle checksum.' }
        if (!(Test-Path $zip) -or (Get-FileHash $zip).Hash -ne $expected) { Invoke-WebRequest -UseBasicParsing $url -OutFile $zip }
        if ((Get-FileHash $zip).Hash -ne $expected) { throw 'Gradle distribution checksum mismatch.' }
        Expand-Archive -LiteralPath $zip -DestinationPath $cache -Force
    }
}
$sdk = $env:ANDROID_HOME
if (!$sdk) { $sdk = $env:ANDROID_SDK_ROOT }
if (!$sdk) {
    $studioSdk = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Android\Sdk'
    if (Test-Path (Join-Path $studioSdk 'platforms\android-35\android.jar')) { $sdk = $studioSdk }
}
if (!$sdk) {
    $sdk = Join-Path $cache 'sdk'
    foreach ($entry in @(@('platform\android-35','platforms\android-35'),@('build\android-15','build-tools\35.0.0'))) {
        $target=Join-Path $sdk $entry[1]
        if (!(Test-Path (Join-Path $target 'source.properties'))) {
            New-Item -Force -ItemType Directory (Split-Path $target) | Out-Null
            Copy-Item -Recurse -LiteralPath (Join-Path $ToolsRoot $entry[0]) -Destination $target
        }
    }
}
$oldJava=$env:JAVA_HOME
$oldSdk=$env:ANDROID_HOME
$oldGradle=$env:GRADLE_USER_HOME
$oldPassword=$env:CONMI_SIGN_PASSWORD
try {
    $env:JAVA_HOME=$Jdk
    $env:ANDROID_HOME=$sdk
    if (!$oldGradle -and $env:CONMI_BUILD_CACHE) { $env:GRADLE_USER_HOME=Join-Path $cache 'gradle-home' }
    $env:CONMI_SIGN_PASSWORD=$null
    & $gradle -p (Split-Path $PSScriptRoot) --no-daemon --console=plain :app:assembleRelease
    if ($LASTEXITCODE -ne 0) { throw 'Compose compilation failed.' }
} finally {
    $env:JAVA_HOME=$oldJava
    $env:ANDROID_HOME=$oldSdk
    $env:GRADLE_USER_HOME=$oldGradle
    $env:CONMI_SIGN_PASSWORD=$oldPassword
}
