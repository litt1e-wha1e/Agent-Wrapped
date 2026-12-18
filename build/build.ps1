# Windows x64. Run from a source checkout with Go, Node.js and NSIS on PATH.
[CmdletBinding()]
param(
    [switch]$SkipInstall,
    [switch]$PortableOnly,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
$Project = Split-Path -Parent $PSScriptRoot
Push-Location -LiteralPath $Project
function Invoke-BuildProgram {
    param([string]$Tool, [string[]]$Arguments)
    & $Tool @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Tool returned $LASTEXITCODE" }
}
try {
    if ($env:OS -ne 'Windows_NT') { throw 'This script targets Windows x64.' }
    $env:CGO_ENABLED = '0'
    $env:GOARCH = 'amd64'
    $env:GOOS = 'windows'
    New-Item -ItemType Directory -Force -Path 'dist' | Out-Null
    if (-not $SkipInstall) {
        Invoke-BuildProgram 'npm.cmd' @('--prefix','frontend','ci','--no-audit','--no-fund')
    }
    Invoke-BuildProgram 'npm.cmd' @('--prefix','frontend','test')
    Invoke-BuildProgram 'npm.cmd' @('--prefix','frontend','run','build')
    Invoke-BuildProgram 'go' @('mod','download')
    Invoke-BuildProgram 'go' @('mod','verify')
    Invoke-BuildProgram 'go' @('run','github.com/tc-hib/go-winres@v0.3.3','make','--arch','amd64','--in','build/windows.json','--file-version','1.2.0','--product-version','1.2.0')
    Invoke-BuildProgram 'go' @('test','./...')
    Invoke-BuildProgram 'go' @('vet','./...')
    Invoke-BuildProgram 'go' @('build','-buildvcs=false','-tags','desktop,production','-trimpath','-ldflags','-H=windowsgui -s -w','-o','dist/AgentWrapped.exe','.')
    if ($SelfTest) {
        & '.\dist\AgentWrapped.exe' --self-test | Out-String | Write-Output
        if ($LASTEXITCODE -ne 0) { throw "WebView self-test returned $LASTEXITCODE" }
    }
    if (-not $PortableOnly) {
        if (-not $env:NSISDIR) {
            $Nsis = Get-Command 'makensis.exe' -ErrorAction SilentlyContinue
            if ($Nsis) { $env:NSISDIR = Split-Path -Parent $Nsis.Source }
            else { $env:NSISDIR = Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'NSIS' }
        }
        $Compiler = Join-Path $env:NSISDIR 'makensis.exe'
        if (-not (Test-Path -LiteralPath $Compiler)) { throw 'Install NSIS 3 or use -PortableOnly.' }
        Invoke-BuildProgram 'node' @('build/notices.mjs')
        Invoke-BuildProgram $Compiler @('/INPUTCHARSET','UTF8','/V2','build\installer.nsi')
    }
    Get-ChildItem -LiteralPath 'dist' -Filter '*.exe' | Get-FileHash -Algorithm SHA256
}
finally {
    Pop-Location
}
