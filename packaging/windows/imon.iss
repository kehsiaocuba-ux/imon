; Inno Setup script for the imon Windows installer (https://jrsoftware.org/isinfo.php).
;
; Build the executables first, from the repository root:
;     go run ./tools/release -targets windows
; then compile the installer (Inno Setup 6.3 or newer):
;     ISCC /DAppVersion=3.2.0 packaging\windows\imon.iss
; Output: dist\imon-<version>-windows-setup.exe
;
; One installer for every 64-bit Windows PC: it installs the native ARM64
; build on ARM devices and the x64 build everywhere else. It installs for the
; current user (no administrator rights needed) and upgrades earlier versions,
; including the former Python-based imon (same AppId). The user's data
; (%AppData%\imon) is never touched by the installer or the uninstaller.
;
; The "startup" task (checked by default) starts imon in the background when
; the user signs in (icon in the notification area, next to the clock); the
; same setting is in imon's Options menu. A running imon is closed before
; installing and uninstalling ("imon.exe --quit") and started again after
; an upgrade.
;
; When imon is already installed, the first page asks what to do: upgrade
; (or repair), change the options (the tasks, shown as they are now), or
; uninstall.

#ifndef AppVersion
  #define AppVersion "3.2.0"
#endif
#define AppName "imon"
#define AppPublisher "Alejandro Castaneda"
#define AppURL "https://github.com/kehsiaocuba-ux/imon"
#define Dist "..\..\dist"

[Setup]
AppId={{0A7D27A4-159E-45C2-AFE2-8C9E738554B6}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}/issues
AppUpdatesURL={#AppURL}/releases
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
LicenseFile=..\..\LICENSE
OutputDir={#Dist}
OutputBaseFilename={#AppName}-{#AppVersion}-windows-setup
SetupIconFile={#Dist}\imon.ico
UninstallDisplayIcon={app}\imon.exe
UninstallDisplayName={#AppName}
VersionInfoVersion={#AppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ChangesEnvironment=yes
CloseApplications=yes

[Tasks]
Name: "startup"; Description: "Start imon when I sign in to Windows (runs in the background, icon next to the clock)"; GroupDescription: "Monitoring:"
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"
Name: "addtopath"; Description: "Add imon to the PATH (use 'imon-cli' in any terminal)"; GroupDescription: "Command line:"; Flags: unchecked

[InstallDelete]
; files of the former Python (PyInstaller) version
Type: filesandordirs; Name: "{app}\_internal"
Type: files; Name: "{app}\install.ps1"
Type: files; Name: "{app}\uninstall.ps1"
; "Change the options": the desktop icon was unchecked
Type: files; Name: "{autodesktop}\imon.lnk"; Tasks: not desktopicon

[Files]
Source: "{#Dist}\windows-amd64\imon.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: not IsArm64
Source: "{#Dist}\windows-amd64\imon-cli.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: not IsArm64
Source: "{#Dist}\windows-arm64\imon.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: IsArm64
Source: "{#Dist}\windows-arm64\imon-cli.exe"; DestDir: "{app}"; Flags: ignoreversion; Check: IsArm64
Source: "{#Dist}\windows-amd64\imon-guide.pdf"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Dist}\windows-amd64\imon-cli-examples.mp4"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion

[Icons]
Name: "{group}\imon"; Filename: "{app}\imon.exe"; Comment: "Monitor your internet connection and websites"
Name: "{group}\imon guide (PDF)"; Filename: "{app}\imon-guide.pdf"; Comment: "How to run and administer imon and imon-cli, with examples"
Name: "{group}\imon command line examples (video)"; Filename: "{app}\imon-cli-examples.mp4"; Comment: "The imon-cli commands running, with their output"
Name: "{group}\Uninstall imon"; Filename: "{uninstallexe}"
Name: "{autodesktop}\imon"; Filename: "{app}\imon.exe"; Comment: "Monitor your internet connection and websites"; Tasks: desktopicon

[Registry]
; start with Windows: the same value as imon's "Start imon when Windows starts" option
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "imon"; \
    ValueData: """{app}\imon.exe"" --background"; Flags: uninsdeletevalue; Tasks: startup
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: none; ValueName: "imon"; \
    Flags: deletevalue uninsdeletevalue; Tasks: not startup
; append the install folder to the user's PATH when the task is selected
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; \
    ValueData: "{olddata};{app}"; Tasks: addtopath; Check: NeedsAddPath('{app}')

[Run]
Filename: "{app}\imon.exe"; Description: "Start imon now"; Flags: nowait postinstall skipifsilent
; a silent upgrade starts imon again if it was running
Filename: "{app}\imon.exe"; Parameters: "--background"; Flags: nowait; Check: RestartSilently

[UninstallRun]
; close a running imon (it saves, records why it stops and removes its icon) before its files are deleted
Filename: "{app}\imon.exe"; Parameters: "--quit --uninstall"; Flags: runhidden waituntilterminated skipifdoesntexist; RunOnceId: "StopImon"

[Code]
const
  UninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{0A7D27A4-159E-45C2-AFE2-8C9E738554B6}_is1';
  ModeUpgrade = 0;
  ModeChange = 1;
  ModeUninstall = 2;

var
  InstalledVersion, InstalledDir, UninstallCmd: String;
  Compared: Integer;           // installed version compared with this one: -1 older, 0 same, 1 newer
  MaintenancePage: TInputOptionWizardPage;
  WasRunning, Leaving: Boolean;

// FindInstall reads the uninstall entry of an installed imon (this user, or all users).
function FindInstall(): Boolean;
var
  Roots: array[0..2] of Integer;
  I: Integer;
begin
  Result := False;
  Roots[0] := HKCU;
  Roots[1] := HKLM64;
  Roots[2] := HKLM32;
  for I := 0 to 2 do
    if RegQueryStringValue(Roots[I], UninstallKey, 'UninstallString', UninstallCmd) then
    begin
      if not RegQueryStringValue(Roots[I], UninstallKey, 'DisplayVersion', InstalledVersion) then
        InstalledVersion := '';
      if not RegQueryStringValue(Roots[I], UninstallKey, 'InstallLocation', InstalledDir) then
        InstalledDir := '';
      Result := True;
      exit;
    end;
end;

// VersionPart takes the next number of a dotted version.
function VersionPart(var S: String): Integer;
var
  P: Integer;
begin
  P := Pos('.', S);
  if P = 0 then
  begin
    Result := StrToIntDef(S, 0);
    S := '';
  end else
  begin
    Result := StrToIntDef(Copy(S, 1, P - 1), 0);
    S := Copy(S, P + 1, Length(S));
  end;
end;

function CompareVersions(A, B: String): Integer;
var
  I, X, Y: Integer;
begin
  Result := 0;
  for I := 1 to 4 do
  begin
    X := VersionPart(A);
    Y := VersionPart(B);
    if X < Y then
    begin
      Result := -1;
      exit;
    end;
    if X > Y then
    begin
      Result := 1;
      exit;
    end;
  end;
end;

function Mode(): Integer;
begin
  if MaintenancePage = nil then
    Result := -1
  else
    Result := MaintenancePage.SelectedValueIndex;
end;

function NeedsAddPath(Param: string): boolean;
var
  OrigPath: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
  begin
    Result := True;
    exit;
  end;
  Result := Pos(';' + Uppercase(ExpandConstant(Param)) + ';', ';' + Uppercase(OrigPath) + ';') = 0;
end;

// RemovePath takes Dir out of the user's PATH (the "command line" task was unchecked, or uninstalling).
procedure RemovePath(Dir: String);
var
  Path: String;
  P: Integer;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', Path) then
    exit;
  P := Pos(';' + Uppercase(Dir) + ';', ';' + Uppercase(Path) + ';');
  if P = 0 then
    exit;
  Delete(Path, P - 1, Length(Dir) + 1);
  if (Length(Path) > 0) and (Path[1] = ';') then
    Delete(Path, 1, 1);
  RegWriteExpandStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', Path);
end;

// SelectCurrentTasks checks the tasks as they are now on this computer (they
// may have been changed in imon's Options menu since the last installation).
procedure SelectCurrentTasks();
var
  Value: String;
begin
  if RegQueryStringValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'imon', Value) then
    WizardSelectTasks('startup')
  else
    WizardSelectTasks('!startup');
  if FileExists(ExpandConstant('{autodesktop}\imon.lnk')) then
    WizardSelectTasks('desktopicon')
  else
    WizardSelectTasks('!desktopicon');
  if (InstalledDir <> '') and not NeedsAddPath(RemoveBackslashUnlessRoot(InstalledDir)) then
    WizardSelectTasks('addtopath')
  else
    WizardSelectTasks('!addtopath');
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if MaintenancePage = nil then
    exit;
  // the license was accepted and the folder chosen when imon was installed
  if (PageID = wpLicense) or (PageID = wpSelectDir) or (PageID = wpSelectProgramGroup) then
    Result := True;
  // an upgrade keeps the options as they are
  if (PageID = wpSelectTasks) and (Mode() = ModeUpgrade) then
    Result := True;
end;

// Uninstall runs imon's uninstaller (it closes imon first) and tells how it went.
procedure Uninstall();
var
  Code: Integer;
begin
  if MsgBox('Uninstall imon ' + InstalledVersion + '?' + #13#10#13#10 +
      'Your settings, websites and history stay in your AppData\Roaming\imon folder (delete it to remove them too).',
      mbConfirmation, MB_YESNO) <> IDYES then
    exit;
  if not ShellExec('', RemoveQuotes(UninstallCmd), '/SILENT /NORESTART', '', SW_SHOW, ewWaitUntilTerminated, Code) then
    MsgBox('The uninstaller could not be started: ' + SysErrorMessage(Code), mbError, MB_OK)
  else if FindInstall() then
    MsgBox('imon was not uninstalled (the uninstaller stopped or was cancelled).', mbInformation, MB_OK)
  else
    MsgBox('imon was uninstalled.', mbInformation, MB_OK);
  Leaving := True;
  WizardForm.Close;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if (MaintenancePage <> nil) and (CurPageID = MaintenancePage.ID) then
  begin
    if Mode() = ModeUninstall then
    begin
      Uninstall();
      Result := False;
    end else
      SelectCurrentTasks();
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  if Leaving then
    Confirm := False;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if MaintenancePage = nil then
    exit;
  if (CurPageID = MaintenancePage.ID) and (Mode() = ModeUninstall) then
    WizardForm.NextButton.Caption := 'Uninstall'
  else if (CurPageID = wpReady) and (Mode() = ModeUpgrade) and (Compared < 0) then
    WizardForm.NextButton.Caption := 'Upgrade';
  if CurPageID = wpFinished then
    case Mode() of
      ModeUpgrade:
        if Compared < 0 then
          WizardForm.FinishedLabel.Caption := 'imon was upgraded from ' + InstalledVersion + ' to {#AppVersion}. ' +
            'Your settings, websites and history were kept.'
        else
          WizardForm.FinishedLabel.Caption := 'imon {#AppVersion} was installed again. Your settings, websites and history were kept.';
      ModeChange:
        if Compared < 0 then
          WizardForm.FinishedLabel.Caption := 'imon was upgraded from ' + InstalledVersion + ' to {#AppVersion} with the options you chose. ' +
            'Your settings, websites and history were kept.'
        else
          WizardForm.FinishedLabel.Caption := 'imon {#AppVersion} is installed with the options you chose. ' +
            'Your settings, websites and history were kept.';
    end;
end;

// AddLine adds a paragraph to the summary of the Ready page.
procedure AddLine(var S: String; Line, NewLine: String);
begin
  if Line = '' then
    exit;
  if S <> '' then
    S := S + NewLine + NewLine;
  S := S + Line;
end;

// the Ready page tells what Setup is about to do
function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo, MemoComponentsInfo,
  MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result := '';
  case Mode() of
    ModeUpgrade:
      case Compared of
        -1: AddLine(Result, 'Upgrade imon ' + InstalledVersion + ' to {#AppVersion}, keeping your settings, websites and history.', NewLine);
        0:  AddLine(Result, 'Install imon {#AppVersion} again (repair), keeping your settings, websites and history.', NewLine);
      else
        AddLine(Result, 'Replace imon ' + InstalledVersion + ' with the older imon {#AppVersion}, keeping your settings, websites and history.', NewLine);
      end;
    ModeChange:
      AddLine(Result, 'Install imon {#AppVersion} with the options below, keeping your settings, websites and history.', NewLine);
  end;
  if FindWindowByClassName('imonMainWindow') <> 0 then
    AddLine(Result, 'imon is running: Setup closes it first (it saves your history and records why it stopped), ' +
      'then starts it again when you click Finish.', NewLine);
  AddLine(Result, MemoDirInfo, NewLine);
  AddLine(Result, MemoGroupInfo, NewLine);
  AddLine(Result, MemoTasksInfo, NewLine);
end;

// the caption of the Next button follows the choice on the maintenance page
procedure MaintenanceChoiceClick(Sender: TObject);
begin
  CurPageChanged(MaintenancePage.ID);
end;

procedure InitializeWizard();
var
  First, Change: String;
begin
  WizardForm.ReadyMemo.WordWrap := True; // the summary of the Ready page has long lines
  WizardForm.ReadyMemo.ScrollBars := ssVertical;
  if not FindInstall() then
    exit;
  Compared := CompareVersions(InstalledVersion, '{#AppVersion}');
  if InstalledVersion = '' then
    InstalledVersion := '(an earlier version)';
  case Compared of
    -1: begin
          First := 'Upgrade to imon {#AppVersion} (recommended)';
          Change := 'Upgrade and change the options (start with Windows, desktop icon, command line)';
        end;
    0:  begin
          First := 'Repair: install imon {#AppVersion} again';
          Change := 'Change the options (start with Windows, desktop icon, command line)';
        end;
  else
    begin
      First := 'Replace it with the older imon {#AppVersion}';
      Change := 'Replace it with imon {#AppVersion} and change the options';
    end;
  end;
  MaintenancePage := CreateInputOptionPage(wpWelcome, 'imon is already installed',
    'imon ' + InstalledVersion + ' is installed on this computer. What do you want to do?',
    'Your settings, websites and history are kept whatever you choose. If imon is running, Setup closes it ' +
    'first (it records why it stopped) and starts it again when it is done.',
    True, False);
  MaintenancePage.Add(First);
  MaintenancePage.Add(Change);
  MaintenancePage.Add('Uninstall imon');
  MaintenancePage.SelectedValueIndex := ModeUpgrade;
  MaintenancePage.CheckListBox.OnClickCheck := @MaintenanceChoiceClick;
end;

// close a running imon before its files are replaced (it is started again afterwards)
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
  Exe: String;
begin
  Result := '';
  WasRunning := FindWindowByClassName('imonMainWindow') <> 0;
  Exe := ExpandConstant('{app}\imon.exe');
  if FileExists(Exe) then
    Exec(Exe, '--quit', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function RestartSilently(): Boolean;
begin
  Result := WasRunning and WizardSilent;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and not WizardIsTaskSelected('addtopath') then
    RemovePath(ExpandConstant('{app}'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RemovePath(ExpandConstant('{app}'));
end;
