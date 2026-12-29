# FactoryAdmin

Web administration for a Satisfactory dedicated server, with a live map of the factory in the browser.
It is the sister of [OpenTTDAdmin](https://github.com/falco81/OpenTTDAdmin) and looks and works the same way.

## Features

* **Factory map**: everything that is built, read from the newest save, with moving players, trains, vehicles and drones,
  search, layers and operations on the right mouse button. A picture of your own can lie under it
* **3D view** of the factory in the browser: buildings, belts, pipes, rails and wires as simple shapes of about the real size, or as in the game with your own build of FactoryAdmin Live,
  moving trains, vehicles, drones and players, a click tells what it is. The graphics card of the visitor draws it, the server
  only sends the places. It needs WebGL 2. The landscape with rocks, trees and water comes with your own build of FactoryAdmin Live too,
  without it the mod measures the ground in the running game
* **Admin panel** over the map: every page of the interface beside it, with a first page of quick actions. The button
  above the map or Alt+Q opens it, in full screen too
* **Overview**: server state, start, stop, restart, save, name and passwords of the server, development over 90 days
* **Status**: performance of the game and of the server, with charts for up to 90 days and an export
* **Players**: everybody who has ever been on the server, with visits, addresses, accounts, names, chat and incidents,
  search, notes, more accounts of one person joined into one player, own roles with tags, rights and powers in the game, warnings, kick, and bans with the broken rule, a reason and a length
* **Factory**: power with circuits and switches, production and consumption of every item, machines, trains, vehicles,
  stock, unlocks. Machines and power switches can be switched from here
* **World**: lists of buildings, stations, vehicles, signs, crates, with a way to the map
* **Server rules**: words for players and rules that the server keeps by itself: planned restart, reserved places, idle
  players, closed at night, rude words, flooding, names like the team, automatic bans for chosen offences, votes, goals of
  the factory, a new game by itself. Players read them numbered after joining or with `!rules`
* **Messages** in the chat of the game: templates with a sender and a colour, and automatic messages for 21 events
* **Chat** with players in both directions, with history and commands
* **Game settings**: options of the server, Advanced Game Settings, network and performance, with descriptions
* **Mods**: catalogue of ficsit.app with categories and pictures, dependencies, updates, own files, settings, a list for players
* **Blueprints**: copy between games, download, upload
* **Saved games**: save, load, upload, download, delete, new game, which game starts with the server
* **Backups** of everything, locked with a password, to other servers or a folder, by a schedule, with restore
* **Console**, record of administrator actions, server log, administrator accounts
* **Layers** on the map and in the 3D view: floors, walls, machines, landscape, water, shadows and others can be turned off
* **Players on the map**, also in 3D, with a view that follows them
* **Editor** of the running game: items and inventories with pictures, teleport, dismantling, unlocks, coupons, time of day, rules of
  the whole game, recipes and speed of machines, creatures and vehicles, cheats built into the game
* **Powers** for a role or a single player: invincible, unlimited material, flying, left alone by creatures
* **Updates** of FactoryAdmin (signed) and of the game server from Steam, with automatic return to the previous version
* English and Czech, switched instantly without reloading, dark and light

## What needs a mod

The dedicated server has an official API for its state, options, saves and console. It says nothing about the chat, the
places of players or the power grid. For these FactoryAdmin uses the mod
[Ficsit Remote Monitoring](https://ficsit.app/mod/FicsitRemoteMonitoring), which it installs with one button
(**Turn on live data**). **Every player then needs the Satisfactory Mod Loader in the game too.**

| | without mods | with Ficsit Remote Monitoring |
| --- | --- | --- |
| state, saves, settings, backups, updates, mods, blueprints, console | yes | yes |
| players: who, when, from where, kick, ban, reserved places, night | yes | yes |
| map and world | from the last save | from the last save, with live players, trains, vehicles and drones |
| factory | what is built and unlocked | live figures and control |
| chat, messages, votes, rules of the chat, idle players | – | yes |

An own mod, **FactoryAdmin Live**, changes the running game: items, inventories, places and powers of players, buildings, machines, unlocks, rules. Its
package also brings pictures of items and shapes of buildings from the game. It has to be built on a Windows
computer once and after larger updates of the game, then its package is uploaded on the page Updates. The whole way, step by
step, including what players have to install, is in [mod/README.md](mod/README.md).

Satisfactory has no kick and no ban. FactoryAdmin blocks the address in the firewall instead, only for the ports of the
game and in a table of its own (`inet factoryadmin`). A kick lasts two minutes, then the player may return. A banned player
who returns from another address is recognised by the account and blocked again. Players behind one address share the block.

The game cannot be paused by hand either. The setting *Pause when nobody plays* is on the page Game settings.

## Requirements

* Debian 12 or 13 on x86_64, with systemd and access to its package repositories. A minimal system is enough, the
  installer adds everything that is missing
* Satisfactory dedicated server 1.0 or newer running as a systemd service under its own user, or no game at all:
  FactoryAdmin then installs it
* About 150 MB of free memory plus MariaDB, more with a very large factory

## Installation

Download the newest package from the directory [release](release), then as root:

    tar xzf FactoryAdmin-VERSION.tar.gz
    cd FactoryAdmin-VERSION
    ./install

The installer asks for the web address, the service and directory of the game, the first administrator and the firewall. It
installs nginx and MariaDB, creates the database and a self-signed certificate, and starts the service `factoryadmin`.
It does not touch the game server. It can be run again if it was interrupted.

    ./install --help       all options
    ./install --upgrade    offline upgrade, see below

After the first sign-in press **Connect** and enter the administrator password of the game server. FactoryAdmin exchanges
it for a permanent token and does not store it. A new server that belongs to nobody is claimed the same way.

### Server without Satisfactory

When there is no game in the directory, the installer offers to prepare the server for it. It creates the user `steam`,
SteamCMD, the directory and the service `satisfactory`. Then open **Updates** and press **Install**. The same without the web:

    systemctl start factoryadmin-game-update@public

### IPv6 for the game

A server prepared by the installer listens on IPv4 and IPv6. One that was there before may listen on IPv4 only. When its name
has an IPv6 address as well, connecting is then slow, because the game tries IPv6 first. Look at the ports 7777 and 8888:

    ss -lntup | grep -E ':(7777|8888)\b'

`*` or `[::]` means both, `0.0.0.0` means IPv4 only. To add IPv6, run `systemctl edit satisfactory`, enter these lines with your
own command from `systemctl cat satisfactory`, and restart the game on the page **Overview**:

    [Service]
    ExecStart=
    ExecStart=/home/steam/satisfactory/FactoryServer.sh -unattended -Port=7777 -ReliablePort=8888 -multihome=::

If IPv6 is later switched off in the system, remove `-multihome=::` again.

### Firewall

With rules in `/etc/iptables/rules.v4` and `rules.v6` (iptables-persistent) or with ufw the installer asks whether to open the
ports 80 and 443 for the web, and 7777 (TCP, UDP) and 8888 (TCP) for the game. It adds only missing rules in front of the
final REJECT, keeps a copy of the file as `rules.v4.before-FactoryAdmin`, and changes nothing that is there. When you say no,
the firewall stays as it is.

## Updates

### FactoryAdmin

Open **Updates** and press **Check for updates**. The game server keeps running and players notice nothing. Every release is
signed with an Ed25519 key, and nothing is installed unless the signatures of the list of releases, of the package and of the
checksums inside it are valid. The releases are read from the directory [release](release) of this repository; if they ever move,
change the address under **Source of updates** on the same page. By hand, offline, unpack the new package and run as root:

    ./install --upgrade

This is also the way when the release key has been replaced, and **from version 1.0.0, which does not know the present key**.
It asks nothing and does not check the signature, only whether the package is complete. Both ways keep settings, database,
certificate and administrators. The previous version is backed up first and restored if anything fails.

### The game server

The page **Updates** also offers the newest builds from Steam, stable and experimental. The update runs as the user of the
game in this order: save, backup to all places of the page Backups, message to players, stop, copy of the present version
(when there is enough space), SteamCMD, start, check that the server answers. If something fails, the copy comes back.

If the service of the game runs SteamCMD in `ExecStartPre`, every restart updates the game too. The page says so. The
experimental branch then cannot be used, because the next start would return the stable one.

### Regular checks

The page can look for new versions of FactoryAdmin, the game and mods every day or every week. New versions appear as a number
in the menu. Nothing is installed without a click.

### Information and pictures of mods

The catalogue is a copy kept in `/var/lib/FactoryAdmin/mods`. **Update now** refreshes names, descriptions, categories and
pictures with a progress bar, or a plan does it every day or week. All pictures take a few hundred MB; without them only those
that somebody looks at are downloaded. The server needs access to `api.ficsit.app` and `storage.ficsit.app`.

## Backups

One file holds the database of FactoryAdmin, its configuration, the configuration of the game, the running game, other saves,
blueprints, mods with their settings, shapes of buildings, the landscape and your picture of the map. Only the programs, the HTTPS certificate
and the firewall are not in it. Mods are put back when the game has the same build as in the backup. The file is locked with your password in the format of `openssl enc`, so it can be
opened without this program; `RESTORE.md` beside each backup says how. Places can be a folder, SFTP, SCP, FTP, FTPS or a Windows
share. Restore a backup on the page Backups or as root:

    /opt/FactoryAdmin/bin/factoryadmin restore FILE          only shows what is in it
    /opt/FactoryAdmin/bin/factoryadmin restore FILE --yes    [--only app|game]

## Settings that wait for a restart

The game writes its configuration files when it ends, so changes of `Engine.ini` and `Game.ini` made meanwhile would be lost.
FactoryAdmin keeps them and writes them while the server is stopped. Use the buttons of FactoryAdmin to restart, not
`systemctl restart`. The same is true for changes of mods.

## The map picture

The map is drawn from positions of buildings on a plain background. The map picture of the game belongs to Coffee Stain Studios
and is not included. If you have a picture of the whole world, add it under **Layers**. It has to end exactly at the edges of
the world: x −324698.832031 to 425301.832031, y −375000 to 375000.

## Files

| Path | |
| --- | --- |
| `/opt/FactoryAdmin` | program and web files |
| `/etc/FactoryAdmin` | configuration, certificate and key (`tls/server.crt`, `tls/server.key`) |
| `/var/lib/FactoryAdmin` | token of the game, keys of backups, downloaded mods, list of blocked addresses |
| `/var/backups/FactoryAdmin` | a place for backups on this server |
| `/etc/nginx/conf.d/FactoryAdmin.conf` | web server |
| `/etc/systemd/system/factoryadmin*` | the service, updates, the list of blocked addresses |
| `/etc/polkit-1/rules.d/50-FactoryAdmin.rules` | what the service may do with systemd |

Create an administrator or reset a password (type it and press Enter):

    /opt/FactoryAdmin/bin/factoryadmin set-password NAME

## Security

The web service runs as the user of the game server, not as root, and listens only on 127.0.0.1 behind nginx. Through polkit
it may start, stop and restart the game service, start signed updates and updates of the game, and reload the list of blocked
addresses, nothing else. Passwords of administrators are stored as Argon2id. Passwords and keys of backup places are
encrypted with a key outside the database. Passwords and tokens are removed from the shown log.

The connection to the API of the game does not check its certificate, because the game makes it by itself. FactoryAdmin
therefore connects only to a loopback address.

## Building

    ./build.sh            tests and a package in dist/, needs Go 1.26 or newer, nothing is downloaded
    tools/release.sh      a signed release in release/, see the comment in the file

Tests with real saves: `FACTORYADMIN_TEST_SAVES=/directory go test .` in `src`.

## License

MIT, see [LICENSE.md](LICENSE.md) and [THIRD-PARTY.md](THIRD-PARTY.md). Satisfactory is a trademark of Coffee Stain Studios.
This project is not connected with them.
