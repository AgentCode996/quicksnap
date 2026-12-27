#ifndef MyAppVersion
  #define MyAppVersion "1.0.13"
#endif
[Setup]
AppId={{B8F5C0F7-06BA-45B0-AC24-71A79DFFD5E2}
AppName=QuickSnap 轻截公开版
AppVersion={#MyAppVersion}
AppVerName=QuickSnap 轻截公开版 {#MyAppVersion}
AppPublisher=QuickSnap
DefaultDirName={localappdata}\Programs\QuickSnapPublic
DefaultGroupName=QuickSnap Public
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=no
DisableStartupPrompt=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
WizardStyle=modern
SetupIconFile=..\assets\QuickSnap.ico
UninstallDisplayIcon={app}\QuickSnap.exe
UninstallDisplayName=QuickSnap 轻截公开版
AppMutex=Local\QuickSnap.Public
SetupMutex=Local\QuickSnap.Public.Setup
CloseApplications=no
RestartApplications=no
Compression=lzma2
SolidCompression=yes
OutputDir=..\dist
OutputBaseFilename=QuickSnap-v{#MyAppVersion}-Windows-x64-Setup
VersionInfoVersion={#MyAppVersion}.0
VersionInfoProductVersion={#MyAppVersion}
VersionInfoProductTextVersion={#MyAppVersion}
VersionInfoCompany=QuickSnap
VersionInfoDescription=QuickSnap Windows Installer
VersionInfoProductName=QuickSnap
Uninstallable=yes
UsePreviousAppDir=yes
SetupLogging=yes

[Languages]
Name: "chinesesimp"; MessagesFile: "compiler:Default.isl,compiler:Languages\ChineseSimplified.isl"

[Tasks]
Name: "startmenuicon"; Description: "在开始菜单创建 QuickSnap 公开版快捷方式"
Name: "desktopicon"; Description: "在桌面创建 QuickSnap 公开版快捷方式"; Flags: unchecked

[Files]
Source: "..\QuickSnap.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\Help.html"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\CHANGELOG.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\THIRD-PARTY.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\NOTICE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\third-party\*"; DestDir: "{app}\third-party"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{userprograms}\QuickSnap Public\QuickSnap Public"; Filename: "{app}\QuickSnap.exe"; WorkingDir: "{app}"; IconFilename: "{app}\QuickSnap.exe"; Tasks: startmenuicon
Name: "{userdesktop}\QuickSnap Public"; Filename: "{app}\QuickSnap.exe"; WorkingDir: "{app}"; IconFilename: "{app}\QuickSnap.exe"; Tasks: desktopicon

[Code]
const
  StartupKey = 'Software\Microsoft\Windows\CurrentVersion\Run';

function DirectoryHasFiles(const Dir: String): Boolean;
var
  Rec: TFindRec;
begin
  Result := False;
  if FindFirst(AddBackslash(Dir) + '*', Rec) then begin
    try
      repeat
        if (Rec.Name <> '.') and (Rec.Name <> '..') then begin
          Result := True;
          Break;
        end;
      until not FindNext(Rec);
    finally
      FindClose(Rec);
    end;
  end;
end;

function KnownBackup(const FileName, OldDir, BackupDir: String): Boolean;
var
  SourceFile: String;
begin
  SourceFile := AddBackslash(OldDir) + FileName;
  Result := not FileExists(SourceFile);
  if not Result then
    Result := CopyFile(SourceFile, AddBackslash(BackupDir) + FileName, False);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  OldDir, BackupDir: String;
begin
  Result := '';
  OldDir := ExpandConstant('{app}');
  if not DirExists(OldDir) then
    Exit;
  if not FileExists(AddBackslash(OldDir) + 'QuickSnap.exe') then begin
    if DirectoryHasFiles(OldDir) then
      Result := '安装目录内包含其他文件，未识别到已有 QuickSnap。请保留这些文件，不要覆盖其他程序；确认默认 QuickSnap 专用目录为空后重试。';
    Exit;
  end;
  { Keep only known program files, not arbitrary user data. A failed backup
    stops setup rather than replacing an installation that cannot be restored. }
  BackupDir := OldDir + '.backup';
  if not ForceDirectories(BackupDir) then begin
    Result := '无法创建旧版备份目录，安装已停止。';
    Exit;
  end;
  if not (KnownBackup('QuickSnap.exe', OldDir, BackupDir) and
          KnownBackup('README.md', OldDir, BackupDir) and
          KnownBackup('Help.html', OldDir, BackupDir) and
          KnownBackup('CHANGELOG.md', OldDir, BackupDir) and
          KnownBackup('THIRD-PARTY.txt', OldDir, BackupDir) and
          KnownBackup('LICENSE', OldDir, BackupDir) and
          KnownBackup('NOTICE', OldDir, BackupDir)) then
    Result := '无法备份旧版文件，安装已停止，请关闭 QuickSnap 后重试。';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  StartupCommand, ExpectedCommand: String;
begin
  if CurUninstallStep = usUninstall then begin
    ExpectedCommand := '"' + ExpandConstant('{app}\QuickSnap.exe') + '" --minimized';
    if RegQueryStringValue(HKCU, StartupKey, 'QuickSnapPublic', StartupCommand) and
       (CompareText(StartupCommand, ExpectedCommand) = 0) then
      RegDeleteValue(HKCU, StartupKey, 'QuickSnapPublic');
  end;
end;
