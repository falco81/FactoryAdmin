# Changes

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
