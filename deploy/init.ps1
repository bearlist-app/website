$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
if(Test-Path -LiteralPath .env){Write-Output 'Existing .env preserved';exit 0}
function New-BearSiteSecret {
 $buffer=New-Object byte[] 32
 $rng=[Security.Cryptography.RandomNumberGenerator]::Create()
 try{$rng.GetBytes($buffer);return [BitConverter]::ToString($buffer).Replace('-','')}finally{$rng.Dispose()}
}
$envText=(Get-Content -Raw .env.example).Replace('SITE_ADMIN_PASSWORD=',"SITE_ADMIN_PASSWORD=$(New-BearSiteSecret)").Replace('SITE_BACKUP_KEY=',"SITE_BACKUP_KEY=$(New-BearSiteSecret)")
New-Item -Path .env -ItemType File -Value $envText | Out-Null
Write-Output 'Created .env with unique secrets. Protect and back up this file.'
