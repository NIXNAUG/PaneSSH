# 打微软商店用的 MSIX 包。在 Windows 上，从仓库根目录运行：
#
#   powershell -ExecutionPolicy Bypass -File packaging\store\pack.ps1
#
# 需要 Go 和 Windows SDK（makepri、makeappx）。结果在 build\store。包没有签名：上传
# 到合作伙伴中心后由商店签名，不能直接双击安装。
#
# identity.json 里的三项要和合作伙伴中心「产品管理 → 产品标识」页面上的完全一致。
$ErrorActionPreference = 'Stop'

$here = $PSScriptRoot
$root = (Resolve-Path (Join-Path $here '..\..')).Path
$out = Join-Path $root 'build\store'
$layout = Join-Path $out 'layout'
$id = Get-Content -Raw -Encoding UTF8 (Join-Path $here 'identity.json') | ConvertFrom-Json
$version = (Get-Content -Raw -Encoding UTF8 (Join-Path $root 'mygo.json') | ConvertFrom-Json).version

# 商店要求四段版本号，最后一段必须是 0
$parts = @($version.Split('.')) + '0', '0', '0'
$msixVersion = ($parts[0..2] -join '.') + '.0'

$sdk = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" |
    Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
if (-not $sdk) { throw '没有找到 Windows SDK' }
$sdk = $sdk.DirectoryName

function Run($exe) {
    & $exe @args | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "$(Split-Path $exe -Leaf) 失败：$LASTEXITCODE" }
}

if (Test-Path $layout) { Remove-Item -Recurse -Force $layout }
New-Item -ItemType Directory -Force $layout | Out-Null

Push-Location $root
try { Run 'go' tool mygo build -platform windows/amd64 -skip-installer -o (Join-Path $out 'exe') } finally { Pop-Location }
$built = Join-Path $out 'exe\windows-amd64'
Get-ChildItem $built -Exclude '.mygo-files' | Copy-Item -Recurse -Destination $layout
Copy-Item -Recurse (Join-Path $here 'Assets') $layout

$esc = { param($s) [Security.SecurityElement]::Escape($s) }
$manifest = [IO.File]::ReadAllText((Join-Path $here 'AppxManifest.xml'))
$manifest = $manifest.Replace('{{NAME}}', (& $esc $id.name)).Replace('{{PUBLISHER}}', (& $esc $id.publisher))
$manifest = $manifest.Replace('{{PUBLISHER_DISPLAY}}', (& $esc $id.publisherDisplayName)).Replace('{{VERSION}}', $msixVersion)
[IO.File]::WriteAllText((Join-Path $layout 'AppxManifest.xml'), $manifest)

# resources.pri 让 Windows 按缩放比例选图标。不拆成多个文件，所以去掉 packaging 一节。
$config = Join-Path $out 'priconfig.xml'
Run (Join-Path $sdk 'makepri.exe') createconfig /cf $config /dq en-US /o
$xml = [xml](Get-Content -Raw $config)
$node = $xml.resources.SelectSingleNode('packaging')
if ($node) { $xml.resources.RemoveChild($node) | Out-Null }
$xml.Save($config)
Run (Join-Path $sdk 'makepri.exe') new /pr $layout /cf $config /mn (Join-Path $layout 'AppxManifest.xml') /of (Join-Path $layout 'resources.pri') /o

$package = Join-Path $out "PaneSSH-$version-store.msix"
Run (Join-Path $sdk 'makeappx.exe') pack /o /h SHA256 /d $layout /p $package
Write-Host "完成：$package（$msixVersion）"
