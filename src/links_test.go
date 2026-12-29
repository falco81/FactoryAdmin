package main

import "testing"

func TestLinkedAccount(t *testing.T) {
	steam, epic := playerKey("Steam:1", "x"), playerKey("Epic:2", "x")
	g := &Game{links: map[string]string{epic: steam}}
	if g.keyOf("Epic:2", "Falco") != steam || g.keyOf("Steam:1", "Falco") != steam || g.keyOf("Epic:3", "Falco") == steam {
		t.Fatal("a joined account belongs to the player, others do not")
	}
	old := []Client{{ID: 1, Key: epic}, {ID: 2, Key: "B"}}
	g.clients = old
	if got := g.rekey(func(c Client) bool { return c.Key == epic }, steam); len(got) != 1 || got[0] != 1 || g.clients[0].Key != steam || g.clients[1].Key != "B" || old[0].Key != epic {
		t.Fatalf("%v %+v", got, g.clients)
	}
}
