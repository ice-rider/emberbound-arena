import assert from 'node:assert/strict';

// Only public fields: fixture seed and internal engine state never enter the
// browser or the report. Bind a result to the roster sent over the wire before
// comparing trajectories; a server which silently ignores formation must fail.
export function observe(replay, formation, encounter, skill) {
  assert.equal(replay.contractVersion, 'battle.v2');
  const fighters = new Map(replay.initialFighters.map(f => [f.fighterId, f]));
  assert.equal(fighters.size, 10);
  const picks = side => replay.initialFighters.filter(f => f.side === side)
    .map(({slot, heroId}) => ({slot, heroId})).sort((a,b) => a.slot - b.slot);
  assert.deepEqual(picks('attacker'), [...formation].sort((a,b) => a.slot - b.slot));
  assert.deepEqual(picks('defender'), [...encounter.defenders].sort((a,b) => a.slot - b.slot));
  const hero = id => {
    const fighter = fighters.get(id);
    assert.ok(fighter, 'unknown fighter: ' + id);
    return fighter.side + ':' + fighter.heroId;
  };
  const damage = replay.events.find(e => e.kind === 'damage');
  assert.ok(damage, 'valid formation produced no damage');
  const cast = replay.events.find(e => e.kind === 'cast' && e.skill === skill &&
    fighters.get(e.actor)?.side === 'defender');
  const defeat = replay.events.find(e => e.kind === 'defeat');
  const resources = new Map(replay.initialFighters.map(f =>
    [f.fighterId, { hp:f.hp, energy:f.energy }]));
  for (const e of replay.events) {
    if (e.kind === 'damage') resources.get(e.target).hp -= e.amount;
    if (e.kind === 'heal') resources.get(e.target).hp += e.amount;
    if (e.kind === 'energy') resources.get(e.target).energy = e.value;
    if (defeat && e.seq === defeat.seq) break;
  }
  return {
    snapshotId:replay.snapshotId, battleId:replay.battleId,
    rulesVersion:replay.rulesVersion, catalogVersion:replay.catalogVersion,
    count:replay.events.length, endTick:replay.endTick, outcome:replay.outcome, reason:replay.reason,
    firstDamage:{tick:damage.tick, to:hero(damage.target), amount:damage.amount},
    observedCast:cast ? {skill, tick:cast.tick, targets:cast.targets.map(hero)} : null,
    firstDefeat:defeat ? {tick:defeat.tick, hero:hero(defeat.target)} : null,
    resourcesAtFirstDefeatOrEnd:Object.fromEntries([...resources].map(([id,v]) => [hero(id),v])),
  };
}

export function unchangedFighters(replay) {
  return replay.initialFighters.map(f => [f.side, f.heroId, f.fighterId, f.hp, f.maxHp, f.energy, f.maxEnergy])
    .sort((a,b) => (a[0]+':'+a[1]).localeCompare(b[0]+':'+b[1]));
}
