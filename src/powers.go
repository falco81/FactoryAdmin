package main

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Powers are advantages that a player has in the game for as long as they belong to them. They come from the role of
// the player, or are set for one player, which has priority over the role. The own mod carries them out.
//
//	god   no damage
//	free  building and crafting cost nothing
//	fly   flying without a jetpack
//	calm  creatures do not attack
var powerNames = []string{"god", "free", "fly", "calm"}

const (
	powersOption  = "player_powers"  // what is set for single players: key → power → on
	appliedOption = "powers_applied" // what was switched on by FactoryAdmin and has to be switched off again
	powersEvery   = 10 * time.Second
)

type powers struct {
	srv     *server
	mu      sync.Mutex // for the maps
	run     sync.Mutex // one round at a time
	own     map[string]map[string]bool
	applied map[string]map[string]bool
	failed  string // the last trouble, so that the log does not repeat it
	soon    chan struct{}
}

func (p *powers) load() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.own, p.applied, p.soon = map[string]map[string]bool{}, map[string]map[string]bool{}, make(chan struct{}, 1)
	for name, to := range map[string]*map[string]map[string]bool{powersOption: &p.own, appliedOption: &p.applied} {
		text, err := p.srv.db.option(name)
		if err != nil {
			return err
		}
		if text != "" {
			if err := json.Unmarshal([]byte(text), to); err != nil {
				log.Printf("powers: %s: %v", name, err)
			}
		}
		if *to == nil {
			*to = map[string]map[string]bool{}
		}
	}
	return nil
}

// all returns what is set for single players.
func (p *powers) all() map[string]map[string]bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]map[string]bool{}
	for k, v := range p.own {
		out[k] = maps.Clone(v)
	}
	return out
}

// wantedPowers decides about one player: from the role, unless it is set for the player.
func wantedPowers(fromRole []string, own map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, x := range fromRole {
		out[x] = true
	}
	maps.Copy(out, own)
	return out
}

// powerChanges compares what should be with what is. Powers that nobody asked for are left as the game has them,
// except those which FactoryAdmin switched on before.
func powerChanges(want, applied, now map[string]bool) (change, keep map[string]bool) {
	change, keep = map[string]bool{}, map[string]bool{}
	for _, x := range powerNames {
		on, decided := want[x]
		if !decided && !applied[x] {
			continue
		}
		if now[x] != on {
			change[x] = on
		}
		if on {
			keep[x] = true
		}
	}
	return change, keep
}

func (p *powers) hurry() {
	select {
	case p.soon <- struct{}{}:
	default:
	}
}

func (p *powers) watch(ctx context.Context) {
	tick := time.NewTicker(powersEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-p.soon:
		}
		err := p.apply(ctx)
		text := ""
		if err != nil {
			text = err.Error()
		}
		if text != "" && text != p.failed {
			log.Printf("powers of players: %v", err)
		}
		p.failed = text
	}
}

// needed tells whether there is anything to look after, so that the game is not asked in vain.
func (p *powers) needed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.own) > 0 || len(p.applied) > 0 || slices.ContainsFunc(p.srv.roles.list(), func(r roleKind) bool { return len(r.Powers) > 0 })
}

// twins finds the player of the mod who is the client. Two of the same name cannot be told apart, so none of them is.
func twins(clients []Client, players []editPlayer) map[string]editPlayer {
	out := map[string]editPlayer{}
	for _, c := range clients {
		// After a reconnection the same person may be there twice for a while, which is no trouble.
		other := slices.ContainsFunc(clients, func(x Client) bool { return x.Name == c.Name && x.Key != c.Key })
		found := slices.DeleteFunc(slices.Clone(players), func(x editPlayer) bool { return x.Name != c.Name })
		if c.Key != "" && c.Key != noKey && !other && len(found) == 1 {
			out[c.Key] = found[0]
		}
	}
	return out
}

func (p *powers) apply(ctx context.Context) error {
	p.run.Lock()
	defer p.run.Unlock()
	now := p.srv.game.snapshot()
	if !p.needed() || len(now.Clients) == 0 || !now.Game.Connected || !now.Game.Running || !p.srv.mods.ownAtLeast(ownPowers) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var state struct{ Players []editPlayer }
	if err := p.srv.mods.own(ctx, map[string]any{"action": "state"}, &state); err != nil {
		return nil // the game is starting or the mod is silent, which the page Updates tells
	}
	var trouble error
	changed := false
	for key, player := range twins(now.Clients, state.Players) {
		if player.Powers == nil {
			continue
		}
		p.mu.Lock()
		want, before := wantedPowers(p.srv.roles.kind(p.srv.roleOf(key)).Powers, p.own[key]), maps.Clone(p.applied[key])
		p.mu.Unlock()
		change, keep := powerChanges(want, before, player.Powers)
		for name, on := range change {
			if err := p.srv.mods.own(ctx, map[string]any{"action": "power", "player": player.ID, "power": name, "on": on}, nil); err != nil {
				trouble = err
				if before[name] { // it still has to be switched off
					keep[name] = true
				} else if on {
					delete(keep, name)
				}
			}
		}
		if !maps.Equal(keep, before) {
			p.mu.Lock()
			if p.applied[key] = keep; len(keep) == 0 {
				delete(p.applied, key)
			}
			p.mu.Unlock()
			changed = true
		}
	}
	if changed {
		p.mu.Lock()
		text, _ := json.Marshal(p.applied)
		p.mu.Unlock()
		if err := p.srv.db.setJSONOption(appliedOption, json.RawMessage(text)); err != nil {
			return err
		}
	}
	return trouble
}

// postPowers sets the powers of one player. A power that is not in the request follows the role.
func (s *server) postPowers(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Key    string
		Powers map[string]bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Key = strings.ToUpper(in.Key)
	if in.Key == noKey || !validKey(in.Key) || !validPowers(slices.Collect(maps.Keys(in.Powers))) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	own := s.powers.all()
	if own[in.Key] = in.Powers; len(in.Powers) == 0 {
		delete(own, in.Key)
	}
	if err := s.db.setJSONOption(powersOption, own); err != nil {
		oops(w, err)
		return
	}
	s.powers.mu.Lock()
	s.powers.own = own
	s.powers.mu.Unlock()
	s.powers.hurry()
	list := []string{}
	for _, x := range powerNames {
		if on, set := in.Powers[x]; set {
			list = append(list, map[bool]string{true: "+", false: "−"}[on]+x)
		}
	}
	s.log(a, "player_powers", "%s: %s", s.db.playerName(in.Key), cmp.Or(strings.Join(list, " "), "–"))
	s.hub.broadcast("history", nil)
	reply(w, ok)
}

func validPowers(list []string) bool {
	return !slices.ContainsFunc(list, func(x string) bool { return !slices.Contains(powerNames, x) })
}
