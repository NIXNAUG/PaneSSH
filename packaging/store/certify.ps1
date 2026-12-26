# 用 Windows 应用认证工具包检查 try.ps1 签过名的包，和商店审核时跑的是同一套检查。
$ErrorActionPreference = 'Stop'

$out = Join-Path (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path 'build\store'
$kit = "${env:ProgramFiles(x86)}\Windows Kits\10\App Certification Kit\appcert.exe"
$package = (Get-ChildItem (Join-Path $out 'try\*.msix') | Select-Object -First 1).FullName
$file = Join-Path $out 'report.xml'

& $kit reset | Out-Host
& $kit test -appxpackagepath $package -reportoutputpath $file | Out-Host
[xml]$report = Get-Content -Raw $file
foreach ($test in $report.SelectNodes('//TEST')) {
    $result = $test.SelectSingleNode('RESULT').InnerText.Trim()
    "$result`t$($test.NAME)"
    if ($result -ne 'PASS') {
        foreach ($m in $test.SelectNodes('MESSAGES/MESSAGE')) { "`t$($m.TEXT)" }
    }
}
"总结果：$($report.REPORT.OVERALL_RESULT)"
if ($report.REPORT.OVERALL_RESULT -eq 'FAIL') { exit 1 }
