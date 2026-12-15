$env:Path="$PSScriptRoot\ucrt64\bin;$env:Path"
& "$PSScriptRoot\ucrt64\bin\gcc.exe" -std=gnu11 -O3 -s -shared src/native/view.c -o stage/engine/mcview.dll -lavcodec -lavutil -lswscale -lgdi32 -ldxguid -ld3d11 -ldxgi
if ($LASTEXITCODE -ne 0) {throw 'native build failed'}
& C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe /nologo /win32icon:src\MacCast.ico /codepage:65001 /target:winexe /optimize+ /platform:x64 /out:stage\MacCast.exe src\MacCast.cs src\Media.cs

