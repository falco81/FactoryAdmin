# FactoryAdmin Live

A mod for the dedicated server which lets FactoryAdmin change the running game: give and take items, look into inventories of
players and storages, teleport and heal players, take buildings down, unlock schematics, add coupons, set the time of day.

**State: the source is written against the headers of SML 3.12.1, but it has not been compiled or run yet.** FactoryAdmin does
not use it yet and the package does not contain it.

* Players do not need this mod, it is only on the server. They do need the Satisfactory Mod Loader, because the game does not
  let anybody without it join a server with mods. Players on consoles cannot have it.
* It listens on 127.0.0.1 only, and only when `FactoryGame/Saved/FactoryAdmin/live.json` has a port and a token of at least
  32 characters: `{"port": 8190, "token": "..."}`. Every request must carry the token in `X-FactoryAdmin-Token`.
* Requests are `POST /live` with JSON such as `{"action": "give", "player": "<id>", "item": "Desc_IronPlate_C", "count": 100}`.
  Errors are `{"error": "code"}`.

## Building on Windows

The engine is only for GitHub accounts linked with Epic Games, so everybody builds it on their own computer. Count with tens of
gigabytes and several hours for the first time. The steps follow the
[documentation of modding](https://docs.ficsit.app/satisfactory-modding/latest/Development/BeginnersGuide/dependencies.html).

1. **Git for Windows** from [git-scm.com](https://git-scm.com/download/win), with the default choices.
2. **Visual Studio 2022 Community** from [aka.ms](https://aka.ms/vs/17/release/vs_community.exe).
   * Workloads: *.NET desktop development*, *Desktop development with C++*, *Game development with C++*
   * Individual components: *MSVC v143 - VS 2022 C++ x64/x86 build tools (v14.38-17.8) (Out of Support)*,
     *.NET 8.0 Runtime*, *.NET Framework 4.8.1 SDK*
3. **Toolchain for Linux** *v25 clang-18.1.0-based* from the
   [documentation of Unreal Engine](https://dev.epicgames.com/documentation/unreal-engine/linux-development-requirements-for-unreal-engine?application_version=5.6#version-history).
   Install it before the engine.
4. **Unreal Engine 5.6.1-CSS**: from the
   [releases](https://github.com/satisfactorymodding/UnrealEngine/releases/latest) download `UnrealEngine-CSS-Editor-Win64.exe`
   and the `.bin` files next to it into one folder and run the `.exe`. If the page says 404, link the accounts first:
   [Epic Games](https://www.unrealengine.com/en-US/ue-on-github), then [the modders](https://linker.ficsit.app/link).
5. **Wwise 2025.1.6.9117**: the Audiokinetic Launcher from [audiokinetic.com](https://www.audiokinetic.com/en/download/).
   Under *Wwise* change *Latest* to *All* and install that version with
   * Packages: *Authoring*, *SDK (C++)*
   * Deployment platforms: *Linux*, and for Windows *Visual Studio 2019*, *Visual Studio 2022*, *Game Core*
   * no plug-ins
6. Download [build.ps1](https://raw.githubusercontent.com/falco81/FactoryAdmin/main/mod/build.ps1) (right-click, save as) into the
   folder where the project should be, without accents in its path, and run it there in PowerShell:

   ```powershell
   powershell -ExecutionPolicy Bypass -File build.ps1
   ```

   It says what is missing. The first time it stops and asks you to put Wwise into the project, then run it again.

The result is `result\FactoryAdminLive.zip` in the same folder. Upload it in FactoryAdmin on the page **Mods** as your own file. When a
build fails, the script names the log to send. Logs contain the name of your Windows account in paths.
