# 试装 pack.ps1 打好的包：用临时证书签一份，安装，启动，看窗口有没有出来、数据是不是写在
# 包自己的文件夹里，再卸载。给 GitHub 的机器用，会往本机加一张临时证书，不要在自己的
# 电脑上运行。
$ErrorActionPreference = 'Stop'

$out = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path 'build\store'
$try = Join-Path $out 'try'
New-Item -ItemType Directory -Force $try | Out-Null
$package = Get-ChildItem (Join-Path $out '*.msix') | Select-Object -First 1
$copy = Join-Path $try $package.Name
Copy-Item -Force $package.FullName $copy

$id = Get-Content -Raw -Encoding UTF8 (Join-Path $PSScriptRoot 'identity.json') | ConvertFrom-Json
$cert = New-SelfSignedCertificate -Type Custom -Subject $id.publisher -KeyUsage DigitalSignature `
    -CertStoreLocation Cert:\CurrentUser\My -TextExtension '2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}'
$file = Join-Path $env:RUNNER_TEMP 'try.cer'
Export-Certificate -Cert $cert -FilePath $file | Out-Null
Import-Certificate -FilePath $file -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
$sign = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" |
    Sort-Object { [version]$_.Directory.Parent.Parent.Name } | Select-Object -Last 1
& $sign.FullName sign /fd SHA256 /sha1 $cert.Thumbprint $copy | Out-Host
if ($LASTEXITCODE -ne 0) { throw '签名失败' }

# 装过发布版的人：数据应当接过来，原来的不动
$old = Join-Path $env:APPDATA 'PaneSSH'
New-Item -ItemType Directory -Force $old | Out-Null
Set-Content (Join-Path $old 'taken-over.txt') 'old'

Add-AppxPackage $copy
$app = Get-AppxPackage $id.name
if (-not $app) { throw '没有装上' }
Start-Process "shell:AppsFolder\$($app.PackageFamilyName)!PaneSSH"
Start-Sleep 20

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$screen = [Windows.Forms.Screen]::PrimaryScreen.Bounds
$shot = New-Object Drawing.Bitmap $screen.Width, $screen.Height
[Drawing.Graphics]::FromImage($shot).CopyFromScreen($screen.Location, [Drawing.Point]::Empty, $screen.Size)
$shot.Save((Join-Path $try 'screen.png'))

$process = Get-Process PaneSSH -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $process) { throw '启动后退出了' }
"进程 $($process.Id)，窗口：$($process.MainWindowTitle)"
$data = Join-Path $env:LOCALAPPDATA "Packages\$($app.PackageFamilyName)\LocalState\data"
Get-ChildItem -Recurse $data | ForEach-Object { $_.FullName.Substring($data.Length) }
if (-not (Test-Path (Join-Path $data 'taken-over.txt'))) { throw '没有接过发布版的数据' }
if (-not (Test-Path (Join-Path $old 'taken-over.txt'))) { throw '动了发布版的数据' }
if ((Get-ChildItem $old).Count -ne 1) { throw '往发布版的数据文件夹里写了东西' }
if ($process.MainWindowHandle -eq 0) { throw '窗口没有出来' }

$process | Stop-Process -Force
Start-Sleep 2
Remove-AppxPackage $app.PackageFullName
if (Test-Path $data) { throw '卸载后数据还在' }
'试装通过'
