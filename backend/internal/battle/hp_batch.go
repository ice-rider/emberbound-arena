package battle

import "slices"

// hpIntent is collected during Resolve. HP and living-target eligibility
// remain unchanged until every scheduled action has been visited.
type hpIntent struct {
	actor, target *combatant
	skill         string
	amount        int
	heal          bool
}

type hpTotals struct {
	damage, heal, remaining int
	lost                    bool
}

// All effects that resolve this tick are applied before incoming hits, then
// shields are consumed in stable intent order. Opposing HP deltas cancel
// before clipping once at either boundary. Project only effective net change
// in canonical intent order; never show an impossible intermediate KO/revive.
func (w *skillWorld) flushHP() []EventV2 {
	if len(w.intents) == 0 {
		return nil
	}
	intents := w.intents
	w.intents = nil
	var out []EventV2
	totals := map[string]*hpTotals{}
	for i := range intents {
		in := &intents[i]
		v := in.target
		if v.hp == 0 {
			in.amount = 0
			continue
		} // defense against an already defeated target
		sum := totals[v.ID]
		if sum == nil {
			sum = &hpTotals{}
			totals[v.ID] = sum
		}
		if in.heal {
			sum.heal += in.amount
			continue
		}
		if guard := w.actors[v.ID].shield; guard != nil {
			absorbed := min(in.amount, guard.amount)
			in.amount -= absorbed
			remaining := 0
			out = append(out, EventV2{Kind: "shield_absorb", Actor: in.actor.ID, Target: v.ID, Skill: in.skill, Amount: absorbed, Remaining: &remaining}, w.end(v.ID, "shield", "depleted"))
		}
		sum.damage += in.amount
	}
	for _, u := range w.units {
		if sum := totals[u.ID]; sum != nil {
			sum.remaining = min(u.Stats.HP-u.hp, max(-u.hp, sum.heal-sum.damage))
		}
	}
	// Only the winning sign contributes visible effective deltas. Stable order
	// determines source attribution, never the final accumulated HP.
	for _, in := range intents {
		v := in.target
		sum := totals[v.ID]
		if sum == nil || sum.remaining == 0 || in.heal != (sum.remaining > 0) || in.amount == 0 {
			continue
		}
		amount := min(in.amount, absolute(sum.remaining))
		kind := "damage"
		delta := -amount
		if in.heal {
			kind = "heal"
			delta = amount
		}
		v.hp += delta
		sum.remaining -= delta
		out = append(out, EventV2{Kind: kind, Actor: in.actor.ID, Target: v.ID, Skill: in.skill, Amount: amount})
		if !in.heal {
			sum.lost = true
		}
	}
	ids := make([]string, 0, len(totals))
	for id := range totals {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if totals[id].lost && w.byID[id].hp > 0 {
			out = append(out, w.charge(id, 4)...)
		}
	}
	return out
}
