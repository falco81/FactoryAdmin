# FactoryAdmin Live

A mod for the dedicated server which lets FactoryAdmin change the running game: give and take items, look into inventories of
players and storages, teleport and heal players, take buildings down, unlock schematics, add coupons, set the time of day.

**State: the source is written against the headers of SML 3.12.1, but it has not been compiled or run yet.** FactoryAdmin does
not use it yet and the package does not contain it.

* Players do not need the mod, it is only on the server.
* It listens on 127.0.0.1 only, and only when `FactoryGame/Saved/FactoryAdmin/live.json` has a port and a token of at least
  32 characters: `{"port": 8190, "token": "..."}`. Every request must carry the token in `X-FactoryAdmin-Token`.
* Requests are `POST /live` with JSON such as `{"action": "give", "player": "<id>", "item": "Desc_IronPlate_C", "count": 100}`.
  Errors are `{"error": "code"}`.

## Building

It needs the engine of the Satisfactory modding community, which is only for GitHub accounts linked with Epic Games, and Wwise.
See the [documentation of modding](https://docs.ficsit.app/satisfactory-modding/latest/Development/BeginnersGuide/dependencies.html).
Put `FactoryAdminLive` into `Mods/GameFeatures/` of the
[SatisfactoryModLoader](https://github.com/satisfactorymodding/SatisfactoryModLoader) project and package it with Alpakit for
LinuxServer.
