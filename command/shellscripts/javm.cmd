@echo off
setlocal DisableDelayedExpansion
set "_JAVMS_EXECUTABLE=::JAVMS::"

if not exist "%_JAVMS_EXECUTABLE%" (
    >&2 echo javms: executable not found at "%_JAVMS_EXECUTABLE%". Regenerate this wrapper with "javms init cmd".
    endlocal & exit /b 9009
)

::JAVMS_DEFAULT_INIT::

:javms_dispatch
if /i "%~1"=="use" goto javms_environment_command
if /i "%~1"=="deactivate" goto javms_environment_command

"%_JAVMS_EXECUTABLE%" %*
set "_JAVMS_EXIT_CODE=%ERRORLEVEL%"
endlocal & exit /b %_JAVMS_EXIT_CODE%

:javms_initialize_default
set "_JAVMS_APPLY_DEFAULT=1"
goto javms_environment_command

:javms_environment_command
set "_JAVMS_TEMP_DIR=%TEMP%\javms-%RANDOM%-%RANDOM%-%RANDOM%"
2>nul mkdir "%_JAVMS_TEMP_DIR%"
if errorlevel 1 goto javms_environment_command
set "_JAVMS_ENV_FILE=%_JAVMS_TEMP_DIR%\environment"

if defined _JAVMS_APPLY_DEFAULT goto javms_run_default
"%_JAVMS_EXECUTABLE%" %~1 --fd3 "%_JAVMS_ENV_FILE%" %2 %3 %4 %5 %6 %7 %8 %9
goto javms_environment_result

:javms_run_default
"%_JAVMS_EXECUTABLE%" use --fd3 "%_JAVMS_ENV_FILE%" --default

:javms_environment_result
set "_JAVMS_EXIT_CODE=%ERRORLEVEL%"

if not "%_JAVMS_EXIT_CODE%"=="0" if defined _JAVMS_APPLY_DEFAULT goto javms_skip_default
if not "%_JAVMS_EXIT_CODE%"=="0" goto javms_cleanup
if not exist "%_JAVMS_ENV_FILE%" if defined _JAVMS_APPLY_DEFAULT goto javms_skip_default
if not exist "%_JAVMS_ENV_FILE%" goto javms_missing_environment

rem Without a JAVA_HOME record, deactivate leaves JAVA_HOME as it is.
set "_JAVMS_NEW_JAVA_HOME=%JAVA_HOME%"
rem PATH is applied unconditionally below, so a file without its record is refused.
set "_JAVMS_HAS_PATH="
for /f "usebackq tokens=1,2,* delims=	" %%A in ("%_JAVMS_ENV_FILE%") do (
    if /i "%%A"=="SET" if /i "%%B"=="PATH" set "_JAVMS_NEW_PATH=%%C"
    if /i "%%A"=="SET" if /i "%%B"=="PATH" set "_JAVMS_HAS_PATH=1"
    if /i "%%A"=="SET" if /i "%%B"=="JAVA_HOME" set "_JAVMS_NEW_JAVA_HOME=%%C"
    if /i "%%A"=="UNSET" if /i "%%B"=="JAVA_HOME" set "_JAVMS_NEW_JAVA_HOME="
    if /i "%%A"=="SET" if /i "%%B"=="JAVA_HOME_BEFORE_JAVMS" set "_JAVMS_NEW_JAVA_HOME_BEFORE_JAVMS=%%C"
    if /i "%%A"=="UNSET" if /i "%%B"=="JAVA_HOME_BEFORE_JAVMS" set "_JAVMS_UNSET_JAVA_HOME_BEFORE_JAVMS=1"
    if /i "%%A"=="SET" if /i "%%B"=="JAVMS_ACTIVE_JAVA_HOME" set "_JAVMS_NEW_JAVMS_ACTIVE_JAVA_HOME=%%C"
)

if not defined _JAVMS_HAS_PATH if defined _JAVMS_APPLY_DEFAULT goto javms_skip_default
if not defined _JAVMS_HAS_PATH goto javms_incomplete_environment
if defined _JAVMS_APPLY_DEFAULT goto javms_apply_default
if /i "%~1"=="use" goto javms_apply_use
goto javms_apply_deactivate

:javms_incomplete_environment
>&2 echo javms: environment update file is incomplete.
set "_JAVMS_EXIT_CODE=1"
goto javms_cleanup

:javms_missing_environment
>&2 echo javms: environment update file was not created.
set "_JAVMS_EXIT_CODE=1"

:javms_cleanup
del /q "%_JAVMS_ENV_FILE%" >nul 2>&1
rmdir "%_JAVMS_TEMP_DIR%" >nul 2>&1
endlocal & exit /b %_JAVMS_EXIT_CODE%

:javms_skip_default
del /q "%_JAVMS_ENV_FILE%" >nul 2>&1
rmdir "%_JAVMS_TEMP_DIR%" >nul 2>&1
endlocal & set "_JAVMS_DEFAULT_INITIALIZED=1"
goto javms_after_default

:javms_apply_default
del /q "%_JAVMS_ENV_FILE%" >nul 2>&1
rmdir "%_JAVMS_TEMP_DIR%" >nul 2>&1
endlocal & set "PATH=%_JAVMS_NEW_PATH%" & set "JAVA_HOME=%_JAVMS_NEW_JAVA_HOME%" & set "JAVA_HOME_BEFORE_JAVMS=%_JAVMS_NEW_JAVA_HOME_BEFORE_JAVMS%" & set "JAVMS_ACTIVE_JAVA_HOME=%_JAVMS_NEW_JAVMS_ACTIVE_JAVA_HOME%" & set "_JAVMS_DEFAULT_INITIALIZED=1"

:javms_after_default
setlocal DisableDelayedExpansion
set "_JAVMS_EXECUTABLE=::JAVMS::"
goto javms_dispatch

:javms_apply_use
del /q "%_JAVMS_ENV_FILE%" >nul 2>&1
rmdir "%_JAVMS_TEMP_DIR%" >nul 2>&1
endlocal & set "PATH=%_JAVMS_NEW_PATH%" & set "JAVA_HOME=%_JAVMS_NEW_JAVA_HOME%" & set "JAVA_HOME_BEFORE_JAVMS=%_JAVMS_NEW_JAVA_HOME_BEFORE_JAVMS%" & set "JAVMS_ACTIVE_JAVA_HOME=%_JAVMS_NEW_JAVMS_ACTIVE_JAVA_HOME%" & set "_JAVMS_DEFAULT_INITIALIZED=1" & exit /b %_JAVMS_EXIT_CODE%

:javms_apply_deactivate
del /q "%_JAVMS_ENV_FILE%" >nul 2>&1
rmdir "%_JAVMS_TEMP_DIR%" >nul 2>&1
endlocal & set "PATH=%_JAVMS_NEW_PATH%" & set "JAVA_HOME=%_JAVMS_NEW_JAVA_HOME%" & set "JAVA_HOME_BEFORE_JAVMS=" & set "JAVMS_ACTIVE_JAVA_HOME=" & set "_JAVMS_DEFAULT_INITIALIZED=1" & exit /b %_JAVMS_EXIT_CODE%
