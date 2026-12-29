package main

import (
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Everything else that the game can change while it runs. The mod only does what it is told, what may be asked is decided here.

type ruleKind struct {
	Switch bool    // can be switched off again
	Save   bool    // cannot be taken back, the game is saved first
	Least  float64 // for rules with a number
	Most   float64
}

var worldRules = map[string]ruleKind{
	"nopower": {Switch: true}, "nocost": {Switch: true}, "nofuel": {Switch: true}, "fastcraft": {Switch: true}, "fastbuild": {Switch: true},
	"nounlock": {Switch: true}, "nospiders": {Switch: true}, "fight": {Switch: true},
	"map": {Save: true}, "blueprints": {Save: true}, "customizer": {Save: true}, "efficiency": {Save: true}, "overclock": {Save: true}, "boost": {Save: true}, "daisy": {Save: true},
	"milestones": {Save: true}, "shop": {Save: true}, "research": {Save: true},
	"slots": {Save: true, Least: 1, Most: 200}, "armslots": {Save: true, Least: 1, Most: 10}, "depotlimit": {Save: true, Least: 1, Most: 100}, "depotslots": {Save: true, Least: 1, Most: 100},
	"phase": {Save: true, Least: 0, Most: 20}, "speed": {Least: 0.1, Most: 10}, "dayspeed": {Least: 0, Most: 1000},
}

const (
	creaturePath = "/Game/FactoryGame/Character/Creature/"
	vehiclePath  = "/Game/FactoryGame/Buildable/Vehicle/"
	weatherPath  = "/Game/FactoryGame/World/Environment/Weather/"
)

// assets makes the paths of classes from "folder/name".
func assets(root string, names ...string) (out []string) {
	for _, n := range names {
		short := n[strings.LastIndex(n, "/")+1:]
		out = append(out, root+n+"."+short+"_C")
	}
	return out
}

var spawnable = append(assets(creaturePath,
	"Wildlife/SpaceRabbit/Char_SpaceRabbit", "Wildlife/SpaceGiraffe/Char_SpaceGiraffe", "Wildlife/NonFlyingBird/Char_NonFlyingBird", "Wildlife/Beetle/Char_Beetle",
	"Enemy/Hog/Char_Hog", "Enemy/Hog/AlphaHog/Char_AlphaHog", "Enemy/Hog/CliffHog/Char_CliffHog", "Enemy/Hog/NuclearHog/Char_NuclearHog", "Enemy/Hog/Johnny/Char_Johnny",
	"Enemy/Spitter/SpitterForest/Char_SpitterForestSmall", "Enemy/Spitter/SpitterForest/Char_SpitterForestAlpha", "Enemy/Spitter/SpitterForestRed/Char_SpitterForestRedSmall", "Enemy/Spitter/SpitterForestRed/Char_SpitterForestRedAlpha",
	"Enemy/Spitter/SpitterDesert/Char_SpitterDesertSmall", "Enemy/Spitter/SpitterDesert/Char_SpitterDesertAlpha", "Enemy/Spitter/SpitterAquatic/Char_SpitterAquaticSmall", "Enemy/Spitter/SpitterAquatic/Char_SpitterAquaticAlpha",
	"Enemy/Stinger/SmallStinger/Char_Stinger_Child", "Enemy/Stinger/Char_Stinger", "Enemy/Stinger/BigStinger/Char_EliteStinger", "Enemy/CrabHatcher/Char_CrabHatcher", "Enemy/CrabHatcher/Char_BigCrabHatcher"),
	assets(vehiclePath, "Tractor/BP_Tractor", "Truck/BP_Truck", "Truck/BP_FluidTruck", "Explorer/BP_Explorer", "Golfcart/BP_Golfcart", "Golfcart/BP_GolfcartGold")...)

type cheatValue struct {
	Name   string   `json:"name"` // of the parameter in the game
	Kind   string   `json:"kind"` // bool, number or class
	Least  float64  `json:"least"`
	Most   float64  `json:"most"`
	Choice []string `json:"choice,omitempty"`
}

// cheat is one function of the cheats built into the game.
type cheat struct {
	Name  string      `json:"name"`
	Group string      `json:"group"`
	Save  bool        `json:"save"` // cannot be taken back
	Value *cheatValue `json:"value,omitempty"`
}

func numberValue(name string, least, most float64) *cheatValue {
	return &cheatValue{Name: name, Kind: "number", Least: least, Most: most}
}

func boolValue(name string) *cheatValue { return &cheatValue{Name: name, Kind: "bool"} }

var cheats = []cheat{
	{"ForceSetWeatherType", "world", false, &cheatValue{Name: "Reaction", Kind: "class", Choice: assets(weatherPath,
		"BP_Weather_Clear", "BP_Weather_Clear_aurora", "BP_Weather_Default", "BP_Weather_DoubleRainbow", "BP_Weather_Rain_Light", "BP_Weather_Rain_Medium", "BP_Weather_Rain_Heavy", "BP_Weather_Windy_Weak", "BP_Weather_Windy_Medium", "BP_Weather_Windy_Strong")}},
	{"TriggerRandomWorldEvent", "world", false, nil}, {"SpawnFallingGiftBundle", "world", false, nil}, {"Creature_ForceSpawnCreatures", "world", false, nil},
	{"SetPlanetMovementEnabled", "world", false, boolValue("enabled")}, {"SetPlanetSpeedMultiplier", "world", false, numberValue("multiplier", 0, 1000)}, {"SetPlanetPositionDeg", "world", false, numberValue("value", 0, 360)},
	{"SetNumberOfDaysSinceLastDeath", "world", false, numberValue("newNumberOfDaysSinceLastDeath", 0, 100000)}, {"PlayerAllFly", "world", false, boolValue("flyModeEnabled")},
	{"CollectAllCrates", "world", true, nil}, {"BringAllUnpossessedPawnsHere", "world", true, nil}, {"Map_Reveal", "world", true, nil}, {"Map_Hide", "world", true, nil}, {"PurgeAllBeaconsFromSave", "world", true, nil},

	{"Trains_FillAllFreightCars", "traffic", true, numberValue("pct", 0, 1)}, {"Trains_EmptyAllFreightCars", "traffic", true, nil}, {"Trains_RerailAll", "traffic", false, nil}, {"Trains_ValidateAndFixConnections", "traffic", true, nil},
	{"Trains_DismantleAll", "traffic", true, nil}, {"PurgeAllTrainState", "traffic", true, nil}, {"Vehicle_BringIdleDrones", "traffic", true, nil},
	{"Circuit_ResetFuses", "traffic", false, nil}, {"Circuit_RebuildAll", "traffic", true, nil}, {"Pipe_FillFirstInEachNetwork", "traffic", true, nil}, {"Pipe_EmptyAll", "traffic", true, nil}, {"Pipe_ResetAll", "traffic", true, nil},

	{"GiveActiveMilestoneSchematic", "progress", true, nil}, {"GiveAvailableSchematics", "progress", true, nil}, {"GiveSchematicsOfTier", "progress", true, numberValue("tier", 0, 20)}, {"GiveStorySchematics", "progress", true, nil},
	{"GivePrototypeSchematics", "progress", true, nil}, {"GiveCheatSchematics", "progress", true, nil}, {"GiveAllResearchTrees", "progress", true, nil}, {"CompleteResearch", "progress", true, nil},
	{"UnlockScannableResource", "progress", true, &cheatValue{Name: "resourceDescriptor", Kind: "class", Choice: []string{"Desc_OreIron_C", "Desc_OreCopper_C", "Desc_Stone_C", "Desc_Coal_C", "Desc_OreGold_C", "Desc_RawQuartz_C", "Desc_Sulfur_C", "Desc_OreBauxite_C", "Desc_OreUranium_C", "Desc_SAM_C", "Desc_LiquidOil_C", "Desc_NitrogenGas_C", "Desc_Water_C"}}},
	{"SetSAMIntensity", "progress", true, numberValue("newSAMIntensity", 0, 10)}, {"SetCentralStorageUploadSpeed", "progress", true, numberValue("seconds", 0.1, 3600)}, {"SetTradingPostLevel", "progress", true, numberValue("inLevel", 0, 20)},
	{"SkipOnboarding", "progress", true, nil}, {"ResetGamePhases", "progress", true, nil}, {"ResetSchematics", "progress", true, nil}, {"ResetRecipes", "progress", true, nil},
}

// knownCheats leaves out the cheats that this version of the game does not have.
func knownCheats(have []string) []cheat {
	names := map[string]bool{}
	for _, x := range have {
		names[strings.ToLower(x)] = true // the game may spell them with other capital letters
	}
	return slices.DeleteFunc(slices.Clone(cheats), func(c cheat) bool { return !names["server_"+strings.ToLower(c.Name)] })
}

// fits tells whether a value may be sent to the game.
func (v *cheatValue) fits(x any) bool {
	switch v.Kind {
	case "bool":
		_, ok := x.(bool)
		return ok
	case "number":
		n, ok := x.(float64)
		return ok && n >= v.Least && n <= v.Most
	}
	s, ok := x.(string)
	return ok && slices.Contains(v.Choice, s)
}

var recipeName = regexp.MustCompile(`^[A-Za-z0-9_.\-]{0,200}$`)

type cheatRequest struct {
	Action, Player, Name string // Name is only for the record
	What, Class, Recipe  string
	Building             string
	On, Set              bool
	Value                any
	Speed, X, Y          float64
	Count                int
	Paused               *bool
}

// postCheat is for everything that needs the mod 0.3.0.
func (s *server) postCheat(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in cheatRequest
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Player) > 200 || len(in.Name) > 200 || in.Building != "" && !editName.MatchString(in.Building) || !recipeName.MatchString(in.Recipe) || !(math.Abs(in.X) < 1e6 && math.Abs(in.Y) < 1e6) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	do, save, record := in.request()
	if do == nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	out := map[string]any{}
	err := s.newMod()
	if err == nil && save {
		err = s.saveBeforeEdit(r.Context())
	}
	if err == nil {
		err = s.mods.own(r.Context(), do, &out)
	}
	if err != nil {
		oops(w, err)
		return
	}
	if record != "" {
		s.log(a, "live_cheat", "%s", record)
	}
	reply(w, out)
}

func formatNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func (s *server) newMod() error {
	if !s.mods.ownAtLeast(ownPowers) {
		return codeError("own_newer")
	}
	return nil
}

// request makes the request for the mod, nil when it is not allowed. The record is empty for questions.
func (in cheatRequest) request() (do map[string]any, save bool, record string) {
	who := cleanText(in.Name)
	number, isNumber := in.Value.(float64)
	do = map[string]any{"action": in.Action}
	switch in.Action {
	case "rule":
		k, known := worldRules[in.What]
		if !known || k.Most > 0 && (!isNumber || number < k.Least || number > k.Most) {
			return nil, false, ""
		}
		do["rule"], do["on"] = in.What, in.On
		record = in.What
		if k.Most > 0 {
			do["value"] = number
			record += " " + formatNumber(number)
		} else if k.Switch {
			record += map[bool]string{true: " +", false: " −"}[in.On]
		}
		return do, k.Save, record
	case "life":
		if !slices.Contains([]string{"kill", "revive", "trip", "empty", "most"}, in.What) || in.What == "most" && (!isNumber || number < 1 || number > 100000) {
			return nil, false, ""
		}
		do["player"], do["what"], do["value"] = in.Player, in.What, number
		return do, in.What == "empty", who + ": " + in.What
	case "spawn":
		if !slices.Contains(spawnable, in.Class) || in.Count < 1 || in.Count > 50 {
			return nil, false, ""
		}
		do["player"], do["class"], do["count"] = in.Player, in.Class, in.Count
		return do, true, who + ": " + formatNumber(float64(in.Count)) + "× " + in.Class[strings.LastIndex(in.Class, ".")+1:]
	case "hunt":
		if !isNumber || number < 0 || number > 10000 {
			return nil, false, ""
		}
		do["player"], do["value"] = in.Player, number
		return do, true, strings.TrimSpace(who + " hunt " + formatNumber(number) + " m")
	case "machine":
		do["building"] = in.Building
		if !in.Set {
			return do, false, ""
		}
		do["set"] = true
		record = in.Building
		if in.Recipe != "" {
			do["recipe"] = in.Recipe
			record += " " + in.Recipe
		}
		if in.Speed > 0 {
			if in.Speed > 10 {
				return nil, false, ""
			}
			do["speed"] = in.Speed
			record += " " + formatNumber(in.Speed*100) + " %"
		}
		if in.Paused != nil {
			do["paused"] = *in.Paused
			record += map[bool]string{true: " paused", false: " running"}[*in.Paused]
		}
		return do, false, record
	case "place":
		do["x"], do["y"] = in.X, in.Y
		return do, false, ""
	case "cheat":
		i := slices.IndexFunc(cheats, func(c cheat) bool { return c.Name == in.What })
		if i < 0 {
			return nil, false, ""
		}
		c := cheats[i]
		do["function"], do["player"] = "Server_"+c.Name, in.Player
		record = c.Name
		if c.Value != nil {
			if !c.Value.fits(in.Value) {
				return nil, false, ""
			}
			do["values"] = map[string]any{c.Value.Name: in.Value}
			switch x := in.Value.(type) {
			case bool:
				record += map[bool]string{true: " +", false: " −"}[x]
			case float64:
				record += " " + formatNumber(x)
			case string:
				record += " " + x[strings.LastIndex(x, ".")+1:]
			}
		}
		return do, c.Save, record
	}
	return nil, false, ""
}

// getCheats tells what is switched on, and what this build of the mod and of the game offers.
func (s *server) getCheats(w http.ResponseWriter, r *http.Request, _ *Admin) {
	if err := s.newMod(); err != nil {
		reply(w, map[string]bool{"old": true})
		return
	}
	rules := map[string]any{}
	if err := s.mods.own(r.Context(), map[string]any{"action": "rules"}, &rules); err != nil {
		oops(w, err)
		return
	}
	var have struct{ Cheats []string }
	if err := s.mods.own(r.Context(), map[string]any{"action": "cheats"}, &have); err != nil && err != codeError("own_no_function") {
		oops(w, err)
		return
	}
	rules["cheats"], rules["spawn"] = knownCheats(have.Cheats), spawnable
	replyPacked(w, r, rules)
}
