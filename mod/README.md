# FactoryAdmin Live

A mod for the dedicated server which lets FactoryAdmin change the running game: give and take items, look into inventories of
players and storages, teleport and heal players, take buildings down, unlock schematics, add coupons, set the time of day.
Since version 0.2.0 it also measures the landscape for the map and the 3D view, because a saved game does not contain it.
Since version 0.3.0 it also gives powers to players, sets rules of the whole game, changes recipes and speed of machines, adds and
kills creatures, and passes on the cheats that are built into the game.

**State:** it compiles for the Linux server with SML 3.12.1. FactoryAdmin 1.4.0 installs it, connects to it and shows whether it
answers. The controls are on the page **Editor** of FactoryAdmin 1.5.0, and in the menus of players
and of things on the map.

This guide goes from an empty Windows computer to a server with the mod and players who can join. The programs are installed
once. After an update of the game only [the last part](#after-an-update-of-the-game) is repeated.

1. [What you need](#1-what-you-need)
2. [Access to the engine](#2-access-to-the-engine)
3. [Programs](#3-programs)
4. [The project and Wwise](#4-the-project-and-wwise)
5. [Building](#5-building)
6. [Installing it on the server](#6-installing-it-on-the-server)
7. [Players](#7-players)
8. [After an update of the game](#after-an-update-of-the-game)
9. [When something fails](#when-something-fails)

## 1. What you need

* Windows 10 or 11, 64-bit, best with 32 GB of memory. The server itself can be anywhere, it is not needed for building
* About 100 GB of free space to be safe: the engine, Visual Studio, Wwise and the project take tens of gigabytes
* An account on [GitHub](https://github.com), on [Epic Games](https://www.epicgames.com) and on
  [Audiokinetic](https://www.audiokinetic.com), all free
* FactoryAdmin 1.4.0 or newer on the server

Everybody builds the mod on their own, because the engine is only for GitHub accounts linked with Epic Games.

## 2. Access to the engine

Satisfactory uses a modified Unreal Engine. Versions from the Epic Games Launcher do not work, but they may stay installed.

1. On [epicgames.com/account/connections](https://www.epicgames.com/account/connections) open *Accounts*. If GitHub is not among
   the linked accounts, choose *Show more*, *GitHub*, check that it is the right GitHub account and confirm *Authorize EpicGames*.
2. GitHub sends an invitation by e-mail. It is also at
   [github.com/orgs/EpicGames/invitation](https://github.com/orgs/EpicGames/invitation). Choose *Join Epic Games* and leave the
   seat for GitHub Copilot unticked. The membership gives Epic Games no access to your repositories.
3. Check that [EpicGames/UnrealEngine](https://github.com/EpicGames/UnrealEngine) opens. Do not download anything there.
4. Open [linker.ficsit.app/link](https://linker.ficsit.app/link) and allow it. This has to come after the previous steps, repeat it
   if you did it earlier.
5. Check that the [releases of the modified engine](https://github.com/satisfactorymodding/UnrealEngine/releases/latest) open.

A page that says 404 means no access yet: *Invitation not found* or no EpicGames in
[your organizations](https://github.com/settings/organizations) means that the invitation has expired. Unlink GitHub on the page
from step 1, link it again and accept the new invitation.

## 3. Programs

Install them in this order.

### Git

[git-scm.com](https://git-scm.com/download/win), with the default choices.

### Visual Studio 2022

[Visual Studio 2022 Community](https://aka.ms/vs/17/release/vs_community.exe), Professional works as well. If you have it already,
open *Visual Studio Installer* and choose *Modify*.

* *Workloads*: .NET desktop development, Desktop development with C++, Game development with C++
* *Individual components*, use the search field:
  * MSVC v143 - VS 2022 C++ x64/x86 build tools **(v14.38-17.8)** (Out of Support). The newest MSVC does not replace it, and the
    ARM64 and Spectre variants are something else
  * .NET 8.0 Runtime
  * .NET Framework 4.8.1 SDK

### Toolchain for Linux

From the [table in the documentation of Unreal Engine](https://dev.epicgames.com/documentation/unreal-engine/linux-development-requirements-for-unreal-engine?application_version=5.6#version-history)
take the row *5.6*, column *Cross-Compile Toolchain*: **v25 clang-18.1.0-based**. The *Native Toolchain* next to it is for
building on Linux. Run the installer and leave everything as it is. It must be installed before the engine.

### Unreal Engine 5.6.1-CSS

From the [releases of the modified engine](https://github.com/satisfactorymodding/UnrealEngine/releases/latest), *Assets*, download
these files into one folder and do not rename them:

* `UnrealEngine-CSS-Editor-Win64.exe`
* `UnrealEngine-CSS-Editor-Win64-1.bin`, `-2.bin`, `-3.bin`, and more if there are any

Files with *Linux* or *Debug* in their names, `.7z` files and the source code are not needed. Run the `.exe` and keep the offered
folder. The editor does not have to be started.

### Wwise 2025.1.6.9117

1. Install the *Audiokinetic Launcher* from [audiokinetic.com](https://www.audiokinetic.com/en/download/) and sign in.
2. Tab *Wwise*, change *Latest* to *All* and choose exactly **2025.1.6.9117**. Newer versions do not fit the project.
3. *Packages*: Authoring, SDK (C++).
4. *Deployment Platforms*: Linux, and under Microsoft, Windows: Visual Studio 2019 and Visual Studio 2022. These are only
   libraries, Visual Studio 2019 itself is not needed. The yellow triangle about spaces in the path is harmless when the path
   has none.
5. On the page with plug-ins untick everything. The box at the top right selects all with one click and nothing with the next.
6. *Install*, wait for *Install operation completed successfully*. Do not accept offers of newer versions later.

## 4. The project and Wwise

1. Make a folder for the project. Its path may have spaces but no accents, and shorter is better, for example `C:\Modding`. If the
   folder is synchronised by OneDrive or a similar service, exclude it.
2. Save [build.ps1](https://raw.githubusercontent.com/falco81/FactoryAdmin/main/mod/build.ps1) into it (right-click, *Save as*).
3. Open a command prompt in that folder and check the programs. Nothing is built yet:

   ```bat
   powershell -ExecutionPolicy Bypass -File build.ps1 -CheckOnly
   ```

   It lists what is missing. After installing it open a new window, otherwise the toolchain is not found.
4. When it says *Everything is there*, run it:

   ```bat
   powershell -ExecutionPolicy Bypass -File build.ps1
   ```

   It downloads the modding project and the source of the mod, and stops because Wwise is not in the project yet.
5. In the Audiokinetic Launcher, tab *Unreal Engine*, choose *Open other...* and in your folder
   `SatisfactoryModLoader\FactoryGame.uproject`.
6. *Integrate Wwise in Project...*, change *Latest* to *All* and choose **2025.1.6.9117**.
7. A red message says that the Wwise project does not exist. At *Wwise Project* click the small triangle and choose *New project*.
8. *Integrate*, accept the terms, wait for *Integration completed successfully* and close the launcher.

## 5. Building

Run the same command once more:

```bat
powershell -ExecutionPolicy Bypass -File build.ps1
```

It builds the editor, then the mod for the Linux server. On a fast computer it takes a few minutes, on a slower one it can be
hours. Warnings about *Unreachable code*, *deprecated* and *Gather required* come from the project and are harmless, and so are
letters written one under another.

After the mod it takes the pictures of items, buildings and unlocks out of the **game installed on the same computer**, from Steam or
Epic Games, and once more after every update of the game. If the script does not find the game, give it the folder:

```bat
powershell -ExecutionPolicy Bypass -File build.ps1 -Game "D:\Games\Satisfactory"
```

The program for it is in `mod/pictures`. It reads the files of the game with [CUE4Parse](https://github.com/FabianFG/CUE4Parse) and needs
.NET 10. If you do not have it, the script downloads it from Microsoft into the folder of the project. The pictures go only into your
package and to your server, they belong to the game and are not in this repository. When this step fails, the mod is still built and
FactoryAdmin shows names without pictures. Its log is `result\3-icons.log`.

In the same step it takes **shapes and surfaces of buildings** for the 3D map, which may take several minutes and makes the package
larger. Its log is `result\4-models.log`. When it fails, the 3D map draws simple shapes.

At the end it takes the landscape: ground with its kinds of soil, rocks, arches, caves, trees and water. It reads the whole map of the game,
so the first time it may take up to an hour. The log is `result\5-land.log`. When it fails, the 3D map draws the landscape that the mod has
measured. Like the pictures and shapes it stays in your package and on your server, never in FactoryAdmin.

At the end it says *Done*. The package is `result\FactoryAdminLive.zip`, the logs are next to it.

## 6. Installing it on the server

1. In FactoryAdmin open **Updates**, section **FactoryAdmin Live**.
2. **Upload a new build** and choose `FactoryAdminLive.zip`.
3. Confirm. With *Restart the server right away* FactoryAdmin saves the game, puts the mod in place together with the right version
   of the Satisfactory Mod Loader, updates the other mods to versions that fit, and starts the server again.
4. When the game is loaded, the section says **connected**.

FactoryAdmin prepares the port and the secret by itself. If the mod does not answer, **Show the reason** gives its lines from the log.

## 7. Players

Players do not need FactoryAdmin Live. They do need the **Satisfactory Mod Loader**, because the game lets nobody without it join a
server with mods. Players on PlayStation and Xbox cannot have it, so they cannot join.

1. Close the game and install the [Satisfactory Mod Manager](https://smm.ficsit.app/).
2. Choose the installation of the game in it, find *Satisfactory Mod Loader* and install it.
3. Install everything that FactoryAdmin lists on the page **Mods**, tab **For players**, in the same versions.
4. Start the game from the Mod Manager.
5. In the game open **Server Manager**, *Add Server*, enter the address and the port 7777 and join from there. *Join Game* often ends
   with *Encryption token missing*.

| Message | Meaning |
| --- | --- |
| Cannot connect to a modded server on a vanilla game client | The player has no mod loader, or did not start the game with it |
| Encryption token missing | Join through *Server Manager*. It also appears while the server is still starting |

## After an update of the game

* **A small patch**: usually nothing, the mod goes on working.
* **A larger update**: wait until a new [Satisfactory Mod Loader](https://ficsit.app/mod/SML) is out, and do not update the server
  before that. Then
  1. update the game server on the page **Updates**
  2. run the script again in the same folder:

     ```bat
     powershell -ExecutionPolicy Bypass -File build.ps1
     ```

  3. upload the new `result\FactoryAdminLive.zip` on the page **Updates**
  4. players update the mod loader in the Mod Manager

The script starts by taking its own newest version from GitHub, then it takes the newest source of the mod and the newest mod loader by itself, and builds only what has
changed. If the game has moved to another engine or another Wwise, it stops and says which version to install. A larger update can
also need changes in the source of the mod, then the build fails until they are made. Another version of the mod loader can be
chosen with `-Sml v3.12.1`.

Do not delete the folder of the project, the engine, Visual Studio and Wwise, all of them are used again.

## When something fails

| What happens | What to do |
| --- | --- |
| A program is missing although it is installed | Open a new command prompt. For MSVC check that it is exactly 14.38 |
| The folder cannot be used | Its path has accents or special characters, or it is the root of a drive |
| *Action paths are longer than 260 characters* | Move the project into a folder with a shorter path |
| The build fails | The script names the log to look into or to send. Logs contain the name of your Windows account in paths |
| There are no pictures | The game has to be installed on the computer with the script, or give its folder with `-Game`. The log is `result\3-icons.log`, the next run tries it again |
| The 3D map has no rocks and trees | Look into **Layers**. If they are not there, the package has no landscape, the log is `result\5-land.log` |
| The 3D map has only boxes and cylinders | Look into **Layers**, **Buildings as in the game**. If it is not there, the package has no shapes, the log is `result\4-models.log` |
| The map shows water or land wrongly | Stand near it in the game, open the menu of that place on the map and choose **What is at this place?** |
| *This build is for a newer version of the game* | Update the game server first, then upload the package again |
| *There is no version for this server and game* | The catalogue does not have a fitting mod loader yet, or a mod is held at an old version on the page **Mods** |
| The mod does not answer | **Updates**, **Show the reason**. Until the server is restarted from FactoryAdmin the mod has no port |

## How it talks to FactoryAdmin

* It listens on 127.0.0.1 only, and only when `FactoryGame/Saved/FactoryAdmin/live.json` has a port and a token of at least
  32 characters: `{"port": 8190, "token": "..."}`. FactoryAdmin writes the file while the game is stopped and also closes the port
  from outside. Every request must carry the token in `X-FactoryAdmin-Token`.
* Requests are `POST /live` with JSON such as `{"action": "give", "player": "<id>", "item": "Desc_IronPlate_C", "count": 100}`.
  Errors are `{"error": "code"}`.
* Cheats of the game are called by their names, as the game itself lists them. FactoryAdmin offers only chosen ones.
* The steps for Windows follow the
  [documentation of modding](https://docs.ficsit.app/satisfactory-modding/latest/Development/BeginnersGuide/dependencies.html).
