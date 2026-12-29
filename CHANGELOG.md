# Changes

## 1.9.4 (2026-12-29)

* When a backup is restored on a server with another version of the game, its mods cannot be put back. The page Mods says
  so now and installs them with one button, before there was no such button
* The list of mods is restored also when they were installed without FactoryAdmin

## 1.9.3 (2026-12-29)

* The 3D map makes coarse shapes for the distance itself where the game has none, so that large factories are drawn faster

## 1.9.2 (2026-12-29)

* Trains on the 3D map go along their tracks, also through curves, switches and slopes, and have all their cars
* Trains, trucks and drones no longer stand across their way, on both maps
* Drones and vehicles lean with the slope

For the following run `build.ps1` again and upload the new package of FactoryAdmin Live. It can wait, only machines in the distance change:

* The coarse shapes of machines that 1.9.1 promised are really taken now

## 1.9.1 (2026-12-29)

* Buildings on the 3D map have the colours that they have in the game: those of the factory, own colours, metals and the grey of foundations.
  They come from the saved game
* Miners, containers, stations, refineries and other machines were white and grey where the game has its paint
* Machines without own shades of dirt no longer have dark stripes that belong to something else
* The station above the Space Elevator is at the end of its rope and not near the ground

For the following run `build.ps1` again and upload the new package of FactoryAdmin Live. It does not read the landscape again:

* Conveyor lifts have both of their heads, only the part between them was drawn
* Constructors, assemblers and other machines keep their own coarse shape in the distance instead of a box with a picture

## 1.9.0 (2026-12-29)

* Accounts of one person can be joined into one player. Who links Steam with Epic is reported by the game under another account and looked
  like a new player without the role. The page of the player offers to join them, an account can be taken out again
* The sea is one surface up to the horizon, without lines, squares and changes of colour where the known bottom ends. Fog lies only in the
  south, where the world of the game ends, and the sea goes over into it slowly
* The station above the Space Elevator, by the phase of the game, at the height where it is in the game

For the following run `build.ps1` again and upload the new package of FactoryAdmin Live:

* Surfaces of buildings, resource nodes and rocks are read from the game itself, many of them were grey or had a wrong picture
* Moving parts were missing: arms of the Space Elevator, power storage, miners, truck stations and others
* The tower and the rope of the Space Elevator are in their height and whole
* Trucks, trains, drones and other vehicles have their real shape, also while they move

## 1.8.1 (2026-12-29)

Only the application changes, the package of FactoryAdmin Live stays as it is.

* The 3D map no longer jumps between simple and real shapes while the camera turns or comes nearer. What is drawn depends on how large it looks,
  a part changes back later than it has changed, and belts and rails do not take the room of machines any more
* Simple shapes in the distance have the colour of the real ones
* The sea goes on to the horizon instead of ending at the border of the land, and fog lies where the world of the game ends
* Huge rocks that the game has far behind the border as its horizon are not drawn, they floated in the air
* While shapes are being loaded, the picture changes a few times a second instead of after each file

## 1.8.0 (2026-12-29)

Run `mod/build.ps1` again and upload the package on the page **Updates**. Without it the map looks the same as before.

* The landscape of the 3D map comes from the files of the game: ground every 2 metres with its kinds of soil, rocks, arches, overhangs, caves,
  trees and water. The script takes it out of the game installed on your computer, the whole map at once, nothing has to be measured
* What is drawn depends on how large it looks. On a slower graphics card there is less of it
* No trees are drawn where the factory stands
* **Layers** can turn off rocks and trees. The flat map has the colours of the ground too
* Without the landscape in the package the measured one is drawn as before
* Buildings that were grey get their surfaces, and near ones no longer turn into a rough hull. This was a mistake in the script
* A backup of FactoryAdmin contains the landscape too

## 1.7.0 (2026-12-29)

Run `mod/build.ps1` again and upload the package on the page **Updates**. Without it the map looks the same as before.

* The 3D map draws real shapes and surfaces of buildings instead of cylinders and boxes. The script takes them out of the game installed on your computer.
  They are only in your package and on your server, never in FactoryAdmin
* Buildings near the camera are drawn whole, farther ones coarse and the farthest as simple shapes. On a slower graphics card the distance gets shorter by itself
* Belts, pipes and rails are put together from pieces of the right length
* **Layers** can turn it off with **Buildings as in the game**
* The colours of buildings are the default ones of the game, colours chosen by players are not shown yet
* A backup of FactoryAdmin contains the shapes too

## 1.6.2 (2026-12-29)

* Longer names of items were cut off and ran into the next picture in the list for giving items
* The number of items in a slot does not cover a corner of the picture any more

## 1.6.1 (2026-12-29)

Build FactoryAdmin Live 0.3.1 with `mod/build.ps1` and upload it on the page **Updates**, then use **Measure the whole map**.

* Pictures of items and buildings were white, because the modding project has only empty ones. The script takes them out of the game installed
  on the same computer now. White pictures from before are removed, names are shown until the new ones come
* The map showed water in dry valleys. FactoryAdmin Live 0.3.0 took every surface with a name like water for water, also where the game hides it.
  Pieces of the map with water are measured once more, and water that is not there any more disappears
* Powers of a player have their own line on the card of the player, only the role is next to the name

## 1.6.0 (2026-12-29)

Most of this needs FactoryAdmin Live 0.3.0. Build it with `mod/build.ps1` and upload it on the page **Updates**.

* Own roles: a name, a tag, commands in the chat, exemption from the rules, and powers in the game
* Powers: invincible, unlimited material, flying, left alone by creatures. A role gives them to everybody who has it, and a single player can
  have them set differently. They come back after every connection and restart
* Pictures of items, buildings and unlocks from the game. The script that builds the mod takes them out and puts them into its package
* **Editor** in four parts. Items are chosen from pictures with a search, an inventory is shown by its slots
* Rules of the whole game: no power, no fuel, free building, free unlocks, fast production, speed of the game and of the day, phase of
  the Space Elevator, slots of inventories, features of the game
* Players: kill, revive, knock down, empty the inventory, maximum health, creatures and vehicles put near them, creatures around killed
* Machines on the map: recipe, speed and pause
* Cheats that are built into the game, with the weather, trains, pipes, power and progress. The game does not tell whether they did something
* The mod finds the surface of water better, also where it is only a flat picture. Use **Measure the whole map** once more
* **What is at this place?** in the menu of the map tells what the game has there

## 1.5.5 (2026-12-29)

* Water without a bottom, as at the edges of the world, was measured but not kept. The map drew the flat ground with the grid instead. Use
  **Measure the whole map** once more after the update
* The flat ground is drawn only where nothing was measured yet. Where the world has neither land nor water, the map shows an empty depth
* **Measure the whole map** measures everything anew when nothing is missing, and the panel tells how many pieces were not loaded completely

## 1.5.4 (2026-12-29)

* The landscape is measured many times faster with FactoryAdmin Live 0.2.3. It loads squares of 4 × 4 pieces at once instead of every piece
  alone. The distance between samples stays the same, and a piece that was not loaded completely is not taken for a finished one any more.
  Build it with `mod/build.ps1`
* Measuring goes on by itself after a restart of FactoryAdmin or of the game
* Backups contain the measured landscape, your picture of the map, the installed mods and additions to the service of the game. A restore puts
  the mods back when the game has the same build, and never loses land that was measured after the backup

## 1.5.3 (2026-12-29)

* FactoryAdmin Live up to 0.2.1 brought the whole game down when FactoryAdmin asked it about a connected player. FactoryAdmin does not
  use these versions any more, the page Updates tells it. FactoryAdmin Live 0.2.2 has it fixed. Build it with `mod/build.ps1`

## 1.5.2 (2026-12-29)

* FactoryAdmin Live could stay without its port after a restart of the server and then did not answer. FactoryAdmin now gives it a port
  without remains of connections, and FactoryAdmin Live 0.2.1 tries again when the port cannot be opened
* FactoryAdmin Live 0.2.1 opens its port also when the game runs with `-multihome=::`. Build it with `mod/build.ps1`

## 1.5.1 (2026-12-29)

* `./install` prepares a new game server so that it listens on IPv6 as well as IPv4, when the system has IPv6. Before, a name with an
  IPv6 address could make connecting slow, because the game listened on IPv4 only. The service of a game server that is there already is
  not changed, `README.md` tells how to do it

## 1.5.0 (2026-12-29)

* New page **Editor** for the running game, with the mod FactoryAdmin Live: give and take items, look into inventories, heal and
  teleport players, add coupons, set the time of day, unlock milestones, recipes and research. Nobody is disconnected
* The same in the menus of players, and on the map and in the 3D view with a right-click: contents of storages, teleport a player to
  a building, dismantle a building with or without giving the material to somebody
* Before something is dismantled or unlocked, the game is saved as `FactoryAdmin-before-edit`, at most once in 15 minutes. Every
  change is written to Records
* The overview shows whether the passwords of the server are set, and shows and copies them. The game does not tell them, so a
  password that was set before this version has to be entered once. They are kept encrypted, and looking at them is recorded
* The mod FactoryAdmin Live has a picture and a description
* **Foundations, walls and other parts are shown again with Satisfactory 1.2.** The game writes them in a new form, which was read
  wrongly, so none were found
* **Landscape** with water on the map and in the 3D view. A saved game does not contain it, so FactoryAdmin Live 0.2.0 measures it in
  the running game: by itself around players, on request around the factory or on the whole map. The result is kept on the server
* The 3D view has a sky, sunlight, shadows, haze, plates on floors and panels on walls
* **Players** on the map: a list with places, show or follow one of them, a figure and a column of light that is seen from far away
* Layers: landscape, water, shadows, grid and map picture can be turned off, floors, walls, beams, belts and pipes are separate, and in
  the 3D view also single kinds of buildings
* `mod/build.ps1` looks for its own newer version on GitHub first, before it checks the installed programs

## 1.4.0 (2026-12-29)

* **FactoryAdmin Live** on the page Updates: upload the package of the own mod, FactoryAdmin installs it with a fitting
  Satisfactory Mod Loader, updates the other mods, restarts the game and shows whether the mod answers. The port and the secret of
  the mod are prepared automatically and the port is closed from outside. Controls for the running game are not there yet
* A package for a newer game than the server has is refused, because the server would not start with it
* What uploaded mods need is now taken from the catalogue in a version that suits them, and an uploaded package replaces the older
  one only after everything it needs has been found
* `mod/build.ps1` can be run again after every update of the game: it takes the newest script, source and mod loader by itself
* The whole way from an empty Windows computer to a server with the mod and players who can join is described in `mod/README.md`

## 1.3.0 (2026-12-29)

* **3D view** of the factory on the page Live factory: foundations, walls, machines, belts with their curves, pipes, rails and
  wires, as they stand in the newest saved game. Trains, vehicles, drones and players move through it with live data
* The browser draws everything on its own graphics card. The server sends the whole factory once for each saved game
* Click a building to see what it is, right-click for actions, double-click to go there, or follow a player or a vehicle
* Buildings are simple shapes of about the real size. The game does not store the terrain in a save, so the ground is flat

## 1.2.0 (2026-12-29)

Server rules, warnings and bans work like in OpenTTDAdmin:

* The text of the rules is numbered: how to behave first, then your own rules, then what the server keeps by itself
* **Where players see it**: switches put the rules into the message after the first join, after every later join, or into the
  answer to `!rules`. The rest of the message stays as you wrote it
* **Automatic ban**: choose which disconnections count (rude words, flooding, names like the team, idle players), within how
  many days and for how long. Rules that lead to a ban are marked
* Bans can be edited: the rule that was broken, the reason and the length. The rule can also be chosen for a new ban.
  **Allow again** frees all addresses of the player, before the other ones brought the ban back
* New rule **Names like the server team**. The server cannot change names, so it warns and then disconnects
* Warnings and disconnections survive a restart of FactoryAdmin. For each rule you choose when warnings are forgotten, or never.
  The card of a player shows how many disconnections are left before a ban and when warnings end
* The chat says why somebody is being disconnected or banned. A player who is already being disconnected is not punished twice
* Votes: only players who have been here for a while have a voice, who left has none, a player kept by a vote is spared for a
  while, and votes are in the record of the rules

## 1.1.1 (2026-12-29)

* Live data with Satisfactory 1.2.6, which does not know the function of Ficsit Remote Monitoring on the port of the game
  (`bad_function`). FactoryAdmin turns on the web server of the mod with the next restart from FactoryAdmin and uses that. If
  its port 8080 is taken, it picks a free one. The port is closed from outside by the firewall table of FactoryAdmin, unless
  the web server had been turned on before

## 1.1.0 (2026-12-29)

* The catalogue of mods has categories with numbers, the best known mods first, filtering by tags, ordering and pictures,
  like the one in OpenTTDAdmin. Details of a mod show its picture, facts, description and versions
* The whole catalogue is kept on the server, so it opens quickly and works while ficsit.app does not
* Updates: information and pictures of mods are refreshed by a button with a progress bar, or by a plan
* Roles have tags such as [Admin] or [VIP]. They are shown in front of names in messages of the server and in the web
  interface. The game does not let a server rename players. A player whose own name begins with a tag gets it removed there
* Live data: reading no longer sends an empty header of the mod, uses the web server of the mod when the port of the game does
  not know it, and works when an answer about players cannot be read. When the mod is silent, **Show the reason** shows the
  answer of the game and lines about the mod from its log
* Versions of a mod are listed from the newest one
* Installed mods show their pictures and categories

## 1.0.3 (2026-12-29)

* Live data turn on again. Ficsit Remote Monitoring 1.5 has to be in `Mods/GameFeatures`, but FactoryAdmin put it right into
  `Mods`, so the game never started it. Mods are now installed where they belong, and those already installed are moved with
  the next restart of the game from FactoryAdmin
* When the mod is installed but does not answer, the pages say so and offer a restart instead of installing it again
* Chat and control of machines work with the new settings of Ficsit Remote Monitoring, or say what to turn on in the game
* The number at Updates no longer counts the offer of the experimental version of the game
* Server rules have a new switch: the game runs all the time, even when nobody plays
* The state of the server says that the game is paused because nobody plays

## 1.0.2 (2026-12-29)

* While a save or a new game is being loaded, the interface says so. It no longer reports a lost connection with an error,
  because the game does not answer until the loading is done. After five minutes of silence the error is shown again

## 1.0.1 (2026-12-29)

First release on GitHub. It turns on live updates from the page Updates.

* New release key. Upgrade from 1.0.0 once by hand with `./install --upgrade`, because 1.0.0 trusts another key.
  All later versions can be installed from the page Updates

## 1.0.0 (2026-12-28)

First version, made from OpenTTDAdmin 1.23.0 for the Satisfactory dedicated server.

* Factory map, factory, world, players, chat, messages, server rules, game settings, mods, blueprints, saved games, backups,
  console, records, administrators, status and updates, in English and Czech
* Admin panel over the map (Alt+Q)
* Live data and chat through the mod Ficsit Remote Monitoring, installed with one button
* Kick and ban through a table of its own in the firewall
* Installer for Debian 12 and 13, which can prepare a server without the game too
