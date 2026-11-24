#Requires -RunAsAdministrator
param([Parameter(Mandatory=$true)][uri]$SupportUrl)
$ErrorActionPreference='Stop'
if(-not $SupportUrl.IsAbsoluteUri -or $SupportUrl.Scheme -ne 'https' -or $SupportUrl.UserInfo){throw 'Enter the HTTPS address of your support site.'}
$user=Get-LocalUser -Name ConmiSupport
$admins=Get-LocalGroup -SID 'S-1-5-32-544'
if(Get-LocalGroupMember -Group $admins | Where-Object SID -eq $user.SID){throw 'Support must be a standard account.'}
$hive="Registry::HKEY_USERS\$($user.SID.Value)"
if(-not (Test-Path $hive)){throw 'Sign in to the ConmiSupport kiosk once, then switch to the administrator without signing out of the kiosk.'}
$edge="$hive\Software\Policies\Microsoft\Edge"
$block="$edge\URLBlocklist"
$allow="$edge\URLAllowlist"
if((Test-Path $block) -or (Test-Path $allow)){throw 'Existing Edge URL policy detected. Review it before proceeding.'}
Write-Host "Only ConmiSupport will be restricted to $($SupportUrl.GetLeftPart('Authority')). Use a dedicated support host."
if((Read-Host 'Type ConmiSupport to apply') -cne 'ConmiSupport'){return}
try {
 New-Item -Path $allow -Force | Out-Null
 New-ItemProperty $allow -Name '1' -PropertyType String -Value ($SupportUrl.GetLeftPart('Authority')+'/') | Out-Null
 New-Item -Path $block -Force | Out-Null
 New-ItemProperty $block -Name '1' -PropertyType String -Value '*' | Out-Null
} catch {
 if(Test-Path $block){Remove-Item -LiteralPath $block}
 if(Test-Path $allow){Remove-Item -LiteralPath $allow}
 throw
}
Write-Host 'Restart Edge in the kiosk. Check both the support form and an external link. The support site must work without external login or navigation.'

