package battle

// Effects belong to their recipient, retain their source, and never stack within
// the same kind. A guard is for exactly one hit; control locks signatures, not
// movement or ordinary attacks (Kirsa's identity is resource disruption).
type timedEffect struct {
	source, skill string
	amount        int
	until         uint32
}
type skillState struct {
	signature       Signature
	energy          int
	nextSkill       uint32
	pending         []*combatant
	release         uint32
	shield, control *timedEffect
}
type skillWorld struct {
	*combatWorld
	actors map[string]*skillState
}

func (w *skillWorld) Step(t Turn, rng *Random) []EventV2 {
	u := w.byID[t.Fighter.ID]
	s := w.actors[u.ID]
	if u.defeated {
		return nil
	}
	switch t.Phase {
	case Status:
		var out []EventV2
		for _, kind := range []string{"shield", "control"} {
			if e := *s.effect(kind); e != nil && e.until <= t.Tick {
				out = append(out, w.end(u.ID, kind, "expired"))
			}
		}
		if t.Tick > 0 && t.Tick%20 == 0 {
			out = append(out, w.charge(u.ID, 7)...)
		}
		return out
	case Declare:
		if s.pending != nil {
			return nil
		}
		if u.pending == nil && t.Tick >= u.nextAction && t.Tick >= s.nextSkill && s.energy == energyCap && s.control == nil {
			if targets := w.targets(u); len(targets) > 0 {
				skill := s.signature
				s.pending, s.release = targets, t.Tick+uint32(skill.WindupTicks)
				u.nextAction = s.release + uint32(skill.RecoveryTicks)
				s.nextSkill = t.Tick + skillCooldown
				ids := make([]string, len(targets))
				for i, v := range targets {
					ids[i] = v.ID
				}
				out := w.charge(u.ID, -energyCap)
				return append(out, EventV2{Kind: "cast", Actor: u.ID, Targets: ids, Skill: skill.ID, WindupTicks: uint32(skill.WindupTicks), RecoveryTicks: uint32(skill.RecoveryTicks)})
			}
		}
		var out []EventV2
		for _, e := range w.combatWorld.Step(t, rng) {
			switch e.Kind {
			case Move:
				out = append(out, EventV2{Kind: "move", Actor: e.Actor, From: &e.From, To: &e.To})
			case Cast:
				out = append(out, EventV2{Kind: "cast", Actor: e.Actor, Targets: []string{e.Target}, Skill: "basic", WindupTicks: e.Windup, RecoveryTicks: e.Recovery})
			}
		}
		return out
	case Resolve:
		if len(s.pending) > 0 && s.release == t.Tick {
			targets := s.pending
			s.pending = nil
			var out []EventV2
			for _, v := range targets {
				if v.hp > 0 {
					out = append(out, w.applySkill(t.Tick, u, v, s.signature)...)
				}
			}
			return out
		}
		if u.pending == nil || u.release != t.Tick {
			return nil
		}
		v := u.pending
		u.pending = nil
		if v.hp <= 0 || distance(u.pos, v.pos) > reach(u.Stats.RangeBands) {
			return nil
		}
		out := w.hit(u, v, "basic", hitAmount(u.Stats.Attack, 10000, v.Stats.Defense))
		if u.hp > 0 {
			out = append(out, w.charge(u.ID, 10)...)
		}
		return out
	case Defeats:
		if u.hp != 0 {
			return nil
		}
		u.defeated = true
		u.pending = nil
		s.pending = nil
		return append(w.endAll(u.ID, "defeated"), EventV2{Kind: "defeat", Target: u.ID})
	}
	return nil
}

func (w *skillWorld) charge(id string, delta int) []EventV2 {
	s := w.actors[id]
	value := min(energyCap, max(0, s.energy+delta))
	if s.energy == value {
		return nil
	}
	s.energy = value
	return []EventV2{{Kind: "energy", Target: id, Value: &value}}
}

func (s *skillState) effect(kind string) **timedEffect {
	if kind == "shield" {
		return &s.shield
	}
	return &s.control
}
func (w *skillWorld) end(id, kind, reason string) EventV2 {
	ref := w.actors[id].effect(kind)
	e := *ref
	*ref = nil
	return EventV2{Kind: "effect_ended", Actor: e.source, Target: id, Skill: e.skill, Effect: kind, Reason: reason}
}
func (w *skillWorld) endAll(id, reason string) []EventV2 {
	var out []EventV2
	for _, kind := range []string{"shield", "control"} {
		if *w.actors[id].effect(kind) != nil {
			out = append(out, w.end(id, kind, reason))
		}
	}
	return out
}
func (w *skillWorld) applyEffect(u, v *combatant, skill, kind string, amount int, until uint32) []EventV2 {
	var out []EventV2
	ref := w.actors[v.ID].effect(kind)
	if *ref != nil {
		out = append(out, w.end(v.ID, kind, "replaced"))
	}
	*ref = &timedEffect{u.ID, skill, amount, until}
	return append(out, EventV2{Kind: "effect_applied", Actor: u.ID, Target: v.ID, Skill: skill, Effect: kind, Amount: amount, UntilTick: until})
}

func (w *skillWorld) hit(u, v *combatant, skill string, raw int) []EventV2 {
	if v.hp <= 0 {
		return nil
	}
	var out []EventV2
	if guard := w.actors[v.ID].shield; guard != nil {
		absorbed := min(raw, guard.amount)
		raw -= absorbed
		remaining := 0
		out = append(out, EventV2{Kind: "shield_absorb", Actor: u.ID, Target: v.ID, Skill: skill, Amount: absorbed, Remaining: &remaining}, w.end(v.ID, "shield", "depleted"))
	}
	amount := min(v.hp, raw)
	if amount > 0 {
		v.hp -= amount
		out = append(out, EventV2{Kind: "damage", Actor: u.ID, Target: v.ID, Skill: skill, Amount: amount})
		if v.hp > 0 {
			out = append(out, w.charge(v.ID, 4)...)
		}
	}
	return out
}

func (w *skillWorld) applySkill(tick uint32, u, v *combatant, s Signature) []EventV2 {
	if v.hp <= 0 {
		return nil
	} // A target can be defeated between declaration and impact.
	switch s.Effect {
	case "physical", "arcane":
		def := v.Stats.Defense
		if s.Effect == "arcane" {
			def = v.Stats.Resistance
		}
		return w.hit(u, v, s.ID, hitAmount(u.Stats.Attack, s.AttackBps, def))
	case "heal":
		amount := min(v.Stats.HP-v.hp, int(int64(u.Stats.Attack)*int64(s.AttackBps)/10000))
		if amount == 0 {
			return nil
		}
		v.hp += amount
		return []EventV2{{Kind: "heal", Actor: u.ID, Target: v.ID, Skill: s.ID, Amount: amount}}
	case "guard":
		amount := max(1, int(int64(u.Stats.Attack)*int64(s.AttackBps)/10000))
		return w.applyEffect(u, v, s.ID, "shield", amount, tick+shieldDuration)
	case "energize":
		return w.charge(v.ID, s.EnergyPoints)
	case "drain":
		out := w.charge(v.ID, -s.EnergyPoints)
		// This overlay is part of classic-skills-v2, not a mutation to roster.v1.
		if s.ID == "plumb-mark" {
			return append(out, w.applyEffect(u, v, s.ID, "control", 1, tick+controlDuration)...)
		}
		return out
	}
	return nil
}
