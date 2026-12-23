@echo off
setlocal EnableExtensions DisableDelayedExpansion

if not defined JAVA_VERSION set "JAVA_VERSION=21"

echo ^>^>^> Exercising discovery/ls-remote
call javms ls-remote 21 || exit /b 1
call javms ls --details || exit /b 1

echo ^>^>^> Installing JDK %JAVA_VERSION% ^(idempotent^)
call javms install "%JAVA_VERSION%" || exit /b 1

rem deactivate must restore this value. Clear JAVA_HOME_BEFORE_JAVMS so a value
rem left by an earlier use cannot take its place.
set "ORIGINAL_JAVA_HOME=C:\javms-ci\original-java-home"
set "JAVA_HOME=%ORIGINAL_JAVA_HOME%"
set "JAVA_HOME_BEFORE_JAVMS="
set "JAVMS_ACTIVE_JAVA_HOME="
set "ORIGINAL_PATH=%PATH%"
echo ^>^>^> Using JDK %JAVA_VERSION%
call javms use "%JAVA_VERSION%" || exit /b 1

if not defined JAVA_HOME (
    >&2 echo JAVA_HOME is empty
    exit /b 1
)
if not exist "%JAVA_HOME%\bin\java.exe" (
    >&2 echo java.exe not found in "%JAVA_HOME%\bin"
    exit /b 1
)

where java || exit /b 1
java --version || exit /b 1

for /f "usebackq delims=" %%H in (`call javms which "%JAVA_VERSION%" --home`) do set "EXPECTED_JAVA_HOME=%%H"
if /i not "%JAVA_HOME%"=="%EXPECTED_JAVA_HOME%" (
    >&2 echo JAVA_HOME "%JAVA_HOME%" does not match javms which "%EXPECTED_JAVA_HOME%"
    exit /b 1
)

if not "%JAVA_HOME_BEFORE_JAVMS%"=="%ORIGINAL_JAVA_HOME%" (
    >&2 echo JAVA_HOME_BEFORE_JAVMS "%JAVA_HOME_BEFORE_JAVMS%" does not match "%ORIGINAL_JAVA_HOME%"
    exit /b 1
)

echo ^>^>^> Deactivating JDK
call javms deactivate || exit /b 1
if not "%JAVA_HOME%"=="%ORIGINAL_JAVA_HOME%" (
    >&2 echo JAVA_HOME "%JAVA_HOME%" was not restored to "%ORIGINAL_JAVA_HOME%"
    exit /b 1
)
if defined JAVA_HOME_BEFORE_JAVMS (
    >&2 echo JAVA_HOME_BEFORE_JAVMS is still set after deactivate
    exit /b 1
)
if not "%PATH%"=="%ORIGINAL_PATH%" (
    >&2 echo PATH was not restored after deactivate
    exit /b 1
)
if defined JAVMS_ACTIVE_JAVA_HOME (
    >&2 echo JAVMS_ACTIVE_JAVA_HOME is still set after deactivate
    exit /b 1
)

echo ^>^>^> CMD integration OK
exit /b 0
