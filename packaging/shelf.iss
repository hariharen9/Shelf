; Optional Inno Setup script to package dist\Shelf.exe into a standalone Shelf-Setup.exe
; Build first with: .\scripts\build.ps1
; Then compile with Inno Setup: iscc packaging\shelf.iss

[Setup]
AppName=Shelf
AppVersion=1.5.0
AppPublisher=Hariharen
AppPublisherURL=https://hariharen.space
DefaultDirName={localappdata}\Programs\Shelf
DefaultGroupName=Shelf
UninstallDisplayIcon={app}\Shelf.ico
OutputDir=..\dist
OutputBaseFilename=Shelf-Setup
SetupIconFile=..\dist\Shelf.ico
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
WizardStyle=modern

[Tasks]
Name: "desktopicon"; Description: "Create a &Desktop shortcut"; GroupDescription: "Additional icons:"; Flags: unchecked
Name: "startup"; Description: "Start Shelf automatically with &Windows (minimized to tray)"; GroupDescription: "Startup:"
Name: "sendto"; Description: "Add 'Send to Shelf' to Windows Explorer right-click menu"; GroupDescription: "Integration:"

[Files]
Source: "..\dist\Shelf.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\Shelf.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\Shelf.apk"; DestDir: "{app}"; Flags: ignoreversion skipifsourcedoesntexist

[Icons]
Name: "{group}\Shelf"; Filename: "{app}\Shelf.exe"; IconFilename: "{app}\Shelf.ico"
Name: "{autodesktop}\Shelf"; Filename: "{app}\Shelf.exe"; IconFilename: "{app}\Shelf.ico"; Tasks: desktopicon
Name: "{userappdata}\Microsoft\Windows\SendTo\Shelf"; Filename: "{app}\Shelf.exe"; Parameters: "-send"; IconFilename: "{app}\Shelf.ico"; Tasks: sendto

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Shelf"; ValueData: """{app}\Shelf.exe"" -minimized"; Flags: uninsdeletevalue; Tasks: startup

[Run]
Filename: "{app}\Shelf.exe"; Description: "Launch Shelf"; Flags: nowait postinstall skipifsilent
