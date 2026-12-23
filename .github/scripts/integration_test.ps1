#!/usr/bin/env pwsh
# Intended to be dot-sourced after initializing: iex "$(javms init pwsh)"
# Example:
#   $ErrorActionPreference = 'Stop'
#   Invoke-Expression (javms init pwsh)
#   . .github/scripts/integration_test.ps1
#
# Optional: set $env:JAVA_VERSION = "21"

$ErrorActionPreference = 'Stop'

# Resolve Java version
$javaVersion = if ($env:JAVA_VERSION -and $env:JAVA_VERSION -ne '') { $env:JAVA_VERSION } else { '25' }

Write-Host '>>> Exercising discovery/ls-remote'
javms ls-remote 21
javms ls --details

Write-Host ">>> Installing JDK $javaVersion (idempotent)"
javms install "$javaVersion"

# deactivate must restore this value. Clear JAVA_HOME_BEFORE_JAVMS so a value
# left by an earlier use cannot take its place.
$originalJavaHome = 'C:\javms-ci\original-java-home'
$env:JAVA_HOME = $originalJavaHome
Remove-Item -ErrorAction SilentlyContinue -Path env:JAVA_HOME_BEFORE_JAVMS
Remove-Item -ErrorAction SilentlyContinue -Path env:JAVMS_ACTIVE_JAVA_HOME
$originalPath = $env:PATH

Write-Host ">>> Using JDK $javaVersion"
javms use "$javaVersion"

Write-Host '>>> Validations'
if (-not $env:JAVA_HOME -or $env:JAVA_HOME -eq '') { Write-Error 'JAVA_HOME is empty'; exit 1 }
if (-not (Test-Path (Join-Path $env:JAVA_HOME 'bin/java.exe'))) { Write-Error "java.exe not found in $env:JAVA_HOME/bin"; exit 1 }

# java resolution on PATH
$javaCmd = Get-Command java -ErrorAction Stop
$javaPath = $javaCmd.Source
Write-Host "java on PATH: $javaPath"
java --version

# Internal mapping
$expectHome = javms which "$javaVersion" --home
if ($env:JAVA_HOME -ne $expectHome) { Write-Error "JAVA_HOME ($env:JAVA_HOME) != javms which ($expectHome)"; exit 1 }

# Ensure java on PATH points to current JAVA_HOME
$javaPathNorm = [System.IO.Path]::GetFullPath($javaPath)
$javaHomeNorm = [System.IO.Path]::GetFullPath($env:JAVA_HOME)

if ($javaPathNorm.StartsWith($javaHomeNorm, [StringComparison]::OrdinalIgnoreCase)) {
  Write-Host 'OK: java on PATH matches JAVA_HOME'
} else {
  Write-Error "java on PATH ($javaPathNorm) does not match JAVA_HOME ($javaHomeNorm)"
  exit 1
}

if ($env:JAVA_HOME_BEFORE_JAVMS -ne $originalJavaHome) { Write-Error "JAVA_HOME_BEFORE_JAVMS ($env:JAVA_HOME_BEFORE_JAVMS) != $originalJavaHome"; exit 1 }

Write-Host '>>> Deactivating JDK'
javms deactivate
if ($env:JAVA_HOME -ne $originalJavaHome) { Write-Error "deactivate left JAVA_HOME=$env:JAVA_HOME, want $originalJavaHome"; exit 1 }
if (Test-Path env:JAVA_HOME_BEFORE_JAVMS) { Write-Error 'JAVA_HOME_BEFORE_JAVMS is still set after deactivate'; exit 1 }
if ($env:PATH -ne $originalPath) { Write-Error "deactivate left PATH=$env:PATH, want $originalPath"; exit 1 }
if (Test-Path env:JAVMS_ACTIVE_JAVA_HOME) { Write-Error 'JAVMS_ACTIVE_JAVA_HOME is still set after deactivate'; exit 1 }

Write-Host '>>> Done.'
