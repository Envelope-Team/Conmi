$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)
$rows=New-Object 'System.Collections.Generic.List[object]'
$warnings=New-Object 'System.Collections.Generic.List[string]'
$ids=@{}
function Add-App($name,$path,$aumid,$source,$icon='') {
 if(-not $name){return}
 if($path -and $path.StartsWith('\\')){return}
 if($path -and [IO.Path]::GetFileName($path) -match '^(unins|uninstall|setup|installer)'){return}
 if($path){$path=[Environment]::ExpandEnvironmentVariables($path); if(-not (Test-Path -LiteralPath $path -PathType Leaf)){ $path='' }}
 if($aumid -and $aumid.Contains('!')){$id='aumid:'+$aumid.ToLowerInvariant()}
 elseif($path -and [IO.Path]::GetExtension($path) -ieq '.exe'){$id='exe:'+[IO.Path]::GetFullPath($path).ToLowerInvariant()}
 else {return}
 if($ids.ContainsKey($id)){return};$ids[$id]=$true
 $rows.Add([pscustomobject]@{Id=$id;Name=[string]$name;Path=[string]$path;Icon=[string]$icon;Source=[string]$source;Protected=$false})
}
# Registered launchable apps of this user, including MSIX/UWP. No other-user enumeration.
try {
 $start=Get-StartApps
 $packages=@{};Get-AppxPackage | ForEach-Object {$packages[$_.PackageFamilyName]=$_}
 foreach($app in $start){
  if($app.AppID -like '*!*') {
   $family,$entry=$app.AppID.Split('!',2);$exe='';$icon='';$pkg=$packages[$family]
   if($pkg){try{$m=Get-AppxPackageManifest -Package $pkg.PackageFullName;$node=$m.Package.Applications.Application | Where-Object {$_.Id -eq $entry} | Select-Object -First 1;if($node.Executable){$exe=Join-Path $pkg.InstallLocation $node.Executable};$logo=$node.VisualElements.Square44x44Logo;if($logo){$candidate=Join-Path $pkg.InstallLocation $logo;if(Test-Path -LiteralPath $candidate){$icon=$candidate}}}catch{}}
   Add-App $app.Name $exe $app.AppID 'StartApps / MSIX' $icon
  }
 }
}catch{$warnings.Add('Packaged discovery unavailable: '+$_.Exception.Message)}
# Limited recursion ONLY in the two Start Menu roots, never the whole disk.
try {
 $shell=New-Object -ComObject WScript.Shell
 foreach($root in @([Environment]::GetFolderPath('StartMenu'),[Environment]::GetFolderPath('CommonStartMenu'))){
  if($root.StartsWith('\\')){continue}
  Get-ChildItem -LiteralPath $root -Filter '*.lnk' -Recurse -ErrorAction SilentlyContinue | ForEach-Object {
   try{$link=$shell.CreateShortcut($_.FullName);Add-App $_.BaseName $link.TargetPath '' 'Start Menu shortcut'}catch{}
  }
 }
 [void][Runtime.InteropServices.Marshal]::ReleaseComObject($shell)
}catch{$warnings.Add('Shortcut discovery unavailable: '+$_.Exception.Message)}
# Uninstall metadata is enrichment, never the sole catalogue or an uninstall command to execute.
foreach($key in @('HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*','HKCU:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*')){
 Get-ItemProperty $key -ErrorAction SilentlyContinue | Where-Object {$_.DisplayName -and -not $_.SystemComponent} | ForEach-Object {
  $path=([string]$_.DisplayIcon -replace ',\s*-?\d+$','').Trim('"')
  if($path -and [IO.Path]::GetExtension($path) -ieq '.exe'){Add-App $_.DisplayName $path '' 'Uninstall metadata'}
 }
}
# Running Win32 apps without Start Menu entries will be learned by the foreground monitor.
@{Apps=@($rows.ToArray());Warnings=@($warnings.ToArray())} | ConvertTo-Json -Depth 5 -Compress
