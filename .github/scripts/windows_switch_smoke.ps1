# Runs the real javms-link.exe and javms.exe on Windows and checks the junction, the user variables in
# the registry and that the JDKs behind the junction survive. No other test runs the Windows code.
# It writes HKCU\Environment, so it runs only on a throwaway GitHub-hosted runner. [Claude, 2026-11-30]
param([Parameter(Mandatory = $true)][string]$BinDir)

$ErrorActionPreference = 'Stop'
# Exit codes are checked by hand, because some are expected to be non-zero. [Claude, 2026-11-30]
$PSNativeCommandUseErrorActionPreference = $false

# All four must hold. Why several: GITHUB_ACTIONS is also set by self-hosted runners and local runners
# such as act, and the last one is set only by the workflow step. [Claude, 2026-11-30]
if (-not $IsWindows -or $env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or
    $env:JAVMS_SMOKE_ON_DISPOSABLE_RUNNER -ne '1') {
    Write-Host 'Refusing to run: this test changes the user environment in the registry. It runs only on a disposable GitHub-hosted Windows runner, from javms-ci.yml.'
    exit 1
}

$helper = (Resolve-Path (Join-Path $BinDir 'javms-link.exe')).Path
$javms = (Resolve-Path (Join-Path $BinDir 'javms.exe')).Path
$root = Join-Path $env:RUNNER_TEMP 'javms smoke test'
if (Test-Path -LiteralPath $root) { throw "$root already exists" }
New-Item -ItemType Directory -Path $root | Out-Null

# Prints what was checked; on failure it names the check and both values. [Claude, 2026-11-30]
function Assert-Equal([string]$What, $Expected, $Actual) {
    if ("$Expected" -cne "$Actual") {
        Write-Host "::error title=Windows switch smoke test::$What"
        Write-Host "  expected: [$Expected]"
        Write-Host "  actual:   [$Actual]"
        throw "check failed: $What"
    }
    Write-Host "  ok: $What"
}

# Runs javms-link with --json and checks the exit code. [Claude, 2026-11-30]
function Invoke-Link([int]$ExpectedCode, [string[]]$Arguments) {
    Write-Host "> javms-link $($Arguments -join ' ')"
    $output = & $helper @Arguments --json
    $code = $LASTEXITCODE
    Write-Host "  $output"
    Assert-Equal "exit code of $($Arguments -join ' ')" $ExpectedCode $code
    return ($output | ConvertFrom-Json)
}

# Runs javms, expects success and returns stdout; stderr goes to the log. [Claude, 2026-11-30]
function Invoke-Javms([string[]]$Arguments) {
    Write-Host "> javms $($Arguments -join ' ')"
    $output = (& $javms @Arguments | Out-String).Trim()
    $code = $LASTEXITCODE
    Write-Host "  $output"
    Assert-Equal "exit code of javms $($Arguments -join ' ')" 0 $code
    return $output
}

$environmentKey = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)

# The stored text, without expanding %VARIABLES%, or $null if the value does not exist. [Claude, 2026-11-30]
function Get-UserValue([string]$Name) {
    return $environmentKey.GetValue($Name, $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
}

# The registry type of a value, or 'absent'. [Claude, 2026-11-30]
function Get-UserKind([string]$Name) {
    if ($null -eq (Get-UserValue $Name)) { return 'absent' }
    return "$($environmentKey.GetValueKind($Name))"
}

# Writes a value with its type; a $null text deletes it. [Claude, 2026-11-30]
function Set-UserValue([string]$Name, $Text, $Kind) {
    if ($null -eq $Text) { $environmentKey.DeleteValue($Name, $false) }
    else { $environmentKey.SetValue($Name, $Text, [Microsoft.Win32.RegistryValueKind]$Kind) }
}

# A fake Java home. Why fake: the helper and discovery only need the files to exist, and each one can
# be told apart through the junction. [Claude, 2026-11-30]
function New-FakeJdk([string]$Path, [string]$Version) {
    New-Item -ItemType Directory -Path (Join-Path $Path 'bin') -Force | Out-Null
    Set-Content -LiteralPath (Join-Path $Path 'bin\java.exe') -Value "fake java $Version"
    Set-Content -LiteralPath (Join-Path $Path 'release') -Value "JAVA_VERSION=`"$Version`"", 'JAVA_VENDOR="Smoke"', 'OS_ARCH="x86_64"'
}

# Checks that the link is a junction to Target and that Target's files are seen through it. [Claude, 2026-11-30]
function Assert-Junction([string]$Link, [string]$Target) {
    $item = Get-Item -LiteralPath $Link -Force
    Assert-Equal "$Link is a junction" 'Junction' $item.LinkType
    Assert-Equal "junction target" $Target (@($item.Target)[0])
    Assert-Equal 'java.exe read through the junction' (Get-Content -LiteralPath (Join-Path $Target 'bin\java.exe')) (Get-Content -LiteralPath (Join-Path $Link 'bin\java.exe'))
}

# Fails if switching or removing the junction touched the JDK behind it. [Claude, 2026-11-30]
function Assert-JdkIntact([string]$Path, [string]$Version) {
    Assert-Equal "$Path still has java.exe" "fake java $Version" (Get-Content -LiteralPath (Join-Path $Path 'bin\java.exe'))
    Assert-Equal "$Path still has its release file" $true (Test-Path -LiteralPath (Join-Path $Path 'release'))
}

$saved = foreach ($name in 'JAVA_HOME', 'Path') {
    [pscustomobject]@{ Name = $name; Text = (Get-UserValue $name); Kind = (Get-UserKind $name) }
}

try {
    Write-Host '::group::javms-link: junction'
    $one = Join-Path $root 'jdk one'
    $two = Join-Path $root 'jdk two'
    New-FakeJdk $one '17.0.1'
    New-FakeJdk $two '21.0.1'
    $link = Join-Path $root 'data dir\current'
    $null = Invoke-Link 4 @('show', '--link', $link)

    $result = Invoke-Link 0 @('set', '--link', $link, '--target', $one)
    Assert-Equal 'first set reports a change' $true $result.changed
    Assert-Junction $link $one

    $result = Invoke-Link 0 @('set', '--link', $link, '--target', $two)
    Assert-Equal 'second set reports a change' $true $result.changed
    Assert-Equal 'second set reports the previous target' $one $result.previous_target
    Assert-Junction $link $two
    Assert-JdkIntact $one '17.0.1'

    $result = Invoke-Link 0 @('set', '--link', $link, '--target', $two)
    Assert-Equal 'repeating a set changes nothing' $false $result.changed
    $leftovers = @(Get-ChildItem -LiteralPath (Split-Path $link) -Force | Where-Object { $_.Name -ne 'current' })
    Assert-Equal 'no temporary links are left next to the junction' '' ($leftovers.Name -join ', ')

    $result = Invoke-Link 0 @('show', '--link', $link)
    Assert-Equal 'show reports the target' $two $result.target
    Assert-Equal 'show finds java through the junction' $true $result.has_java
    Write-Host '::endgroup::'

    Write-Host '::group::javms-link: user environment'
    # An unexpanded variable and an empty entry must come through unchanged. [Claude, 2026-11-30]
    $seedPath = '%USERPROFILE%\javms-smoke-first;;C:\javms-smoke-second'
    $oldJavaHome = 'C:\javms-smoke-old-jdk'
    Set-UserValue 'Path' $seedPath 'ExpandString'
    Set-UserValue 'JAVA_HOME' $oldJavaHome 'String'

    $result = Invoke-Link 0 @('env', 'set', '--link', $link)
    Assert-Equal 'env set reports the replaced JAVA_HOME' $oldJavaHome $result.previous_java_home
    Assert-Equal 'JAVA_HOME is the junction' $link (Get-UserValue 'JAVA_HOME')
    Assert-Equal 'JAVA_HOME keeps its type' 'String' (Get-UserKind 'JAVA_HOME')
    Assert-Equal 'Path has the junction bin first, then the old entries' "$link\bin;$seedPath" (Get-UserValue 'Path')
    Assert-Equal 'Path keeps its type' 'ExpandString' (Get-UserKind 'Path')

    $result = Invoke-Link 0 @('env', 'set', '--link', $link)
    Assert-Equal 'repeating env set changes nothing' $false $result.changed
    Assert-Equal 'repeating env set adds no duplicate' "$link\bin;$seedPath" (Get-UserValue 'Path')

    $result = Invoke-Link 0 @('env', 'remove', '--link', $link)
    Assert-Equal 'env remove reports a change' $true $result.changed
    Assert-Equal 'env remove restores Path exactly' $seedPath (Get-UserValue 'Path')
    Assert-Equal 'Path still has its type' 'ExpandString' (Get-UserKind 'Path')
    Assert-Equal 'env remove deletes JAVA_HOME' 'absent' (Get-UserKind 'JAVA_HOME')
    $result = Invoke-Link 0 @('env', 'remove', '--link', $link)
    Assert-Equal 'repeating env remove changes nothing' $false $result.changed

    Set-UserValue 'Path' $null $null
    $null = Invoke-Link 0 @('env', 'set', '--link', $link)
    Assert-Equal 'a missing Path is created as REG_EXPAND_SZ' 'ExpandString' (Get-UserKind 'Path')
    Assert-Equal 'the new Path holds only the junction bin' "$link\bin" (Get-UserValue 'Path')
    Assert-Equal 'a missing JAVA_HOME is created as REG_SZ' 'String' (Get-UserKind 'JAVA_HOME')
    $null = Invoke-Link 0 @('env', 'remove', '--link', $link)
    Write-Host '::endgroup::'

    Write-Host '::group::javms-link: remove'
    $result = Invoke-Link 0 @('remove', '--link', $link)
    Assert-Equal 'remove reports a change' $true $result.changed
    Assert-Equal 'the junction is gone' $false (Test-Path -LiteralPath $link)
    Assert-JdkIntact $one '17.0.1'
    Assert-JdkIntact $two '21.0.1'
    $result = Invoke-Link 0 @('remove', '--link', $link)
    Assert-Equal 'repeating remove changes nothing' $false $result.changed

    # A real folder at the link path must be left alone. [Claude, 2026-11-30]
    $null = Invoke-Link 5 @('remove', '--link', $one)
    Assert-JdkIntact $one '17.0.1'
    Write-Host '::endgroup::'

    Write-Host '::group::javms switch end to end'
    $env:JAVMS_HOME = Join-Path $root 'javms home'
    $jdk17 = Join-Path $env:JAVMS_HOME 'jdk\temurin@17.0.1'
    $jdk21 = Join-Path $env:JAVMS_HOME 'jdk\temurin@21.0.1'
    New-FakeJdk $jdk17 '17.0.1'
    New-FakeJdk $jdk21 '21.0.1'
    # Only the two fake JDKs, so the runner's own JDKs cannot answer a selector. [Claude, 2026-11-30]
    New-Item -ItemType Directory -Path (Join-Path $env:JAVMS_HOME 'autodiscover') | Out-Null
    Set-Content -LiteralPath (Join-Path $env:JAVMS_HOME 'autodiscover\config.json') -Value '{"enabled":true,"sources":{"system":false,"jabba":false,"gradle":false,"intellij":false},"cache_ttl":0}'
    $current = Join-Path $env:JAVMS_HOME 'current'
    Set-UserValue 'Path' $seedPath 'ExpandString'
    Set-UserValue 'JAVA_HOME' $null $null
    foreach ($name in 'JAVMS_ACTIVE_JAVA_HOME', 'JAVA_HOME_BEFORE_JAVMS') {
        Remove-Item -ErrorAction SilentlyContinue "env:$name"
    }

    $null = Invoke-Javms @('switch', 'temurin@21')
    Assert-Junction $current $jdk21
    Assert-Equal 'switch sets the user JAVA_HOME' $current (Get-UserValue 'JAVA_HOME')
    Assert-Equal 'switch puts the junction bin first on the user Path' "$current\bin;$seedPath" (Get-UserValue 'Path')
    Assert-Equal 'switch --show' 'temurin@21.0.1' (Invoke-Javms @('switch', '--show'))

    # What a console opened after the switch would see. [Claude, 2026-11-30]
    $env:JAVA_HOME = $current
    $env:PATH = "$current\bin;$env:PATH"
    Assert-Equal 'current in a console on the junction' 'temurin@21.0.1' (Invoke-Javms @('current'))
    $null = Invoke-Javms @('switch', 'temurin@17')
    Assert-Equal 'the same console follows the next switch' 'temurin@17.0.1' (Invoke-Javms @('current'))
    Assert-JdkIntact $jdk21 '21.0.1'

    $null = Invoke-Javms @('switch', '--off')
    Assert-Equal 'switch --off removes the junction' $false (Test-Path -LiteralPath $current)
    Assert-Equal 'switch --off deletes the user JAVA_HOME' 'absent' (Get-UserKind 'JAVA_HOME')
    Assert-Equal 'switch --off restores the user Path' $seedPath (Get-UserValue 'Path')
    Assert-JdkIntact $jdk17 '17.0.1'
    Assert-JdkIntact $jdk21 '21.0.1'
    Write-Host '::endgroup::'

    Write-Host 'Windows switch smoke test passed.'
}
finally {
    # The runner is thrown away; restoring anyway keeps later steps of the job unaffected. [Claude, 2026-11-30]
    foreach ($value in $saved) { Set-UserValue $value.Name $value.Text $value.Kind }
    $environmentKey.Close()
}
