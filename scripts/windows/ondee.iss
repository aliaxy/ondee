; Inno Setup 6 modern per-user Windows installer for ondee (zero-UAC, upgrades cleanly).
#ifndef MyAppVersion
  #define MyAppVersion "0.7.0"
#endif
#ifndef StageDir
  #define StageDir "..\..\dist\win-stage"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif
#ifndef IconPath
  #define IconPath "..\..\dist\ondee.ico"
#endif

[Setup]
AppId={{8F6D5A92-4C3B-4E91-9A2D-1E7C0D6B4F11}
AppName=ondee
AppVersion={#MyAppVersion}
AppVerName=ondee {#MyAppVersion}
AppPublisher=ondee
AppPublisherURL=https://github.com/aliaxy/ondee
AppSupportURL=https://github.com/aliaxy/ondee/issues
AppUpdatesURL=https://github.com/aliaxy/ondee/releases
DefaultDirName={autopf}\ondee
DefaultGroupName=ondee
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
WizardStyle=modern
Compression=lzma2/ultra64
SolidCompression=yes
SetupIconFile={#IconPath}
UninstallDisplayIcon={app}\ondee.ico
OutputDir={#OutputDir}
OutputBaseFilename=ondee-{#MyAppVersion}-windows-amd64-setup
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
#if FileExists(CompilerPath + "Languages\ChineseSimplified.isl")
Name: "chinesesimplified"; MessagesFile: "compiler:Languages\ChineseSimplified.isl"
#endif

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#StageDir}\ondee.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#IconPath}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\scripts\windows\*"; DestDir: "{app}\scripts\windows"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\ondee"; Filename: "{app}\ondee.exe"; IconFilename: "{app}\ondee.ico"
Name: "{autodesktop}\ondee"; Filename: "{app}\ondee.exe"; IconFilename: "{app}\ondee.ico"; Tasks: desktopicon

[Run]
Filename: "{app}\ondee.exe"; Description: "{cm:LaunchProgram,ondee}"; Flags: nowait postinstall skipifsilent

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  // Stop any running background ondee.exe so in-place upgrades never hit a file lock.
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM ondee.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;
