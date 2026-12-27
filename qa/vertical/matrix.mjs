// Offline design experiment; does not add 600 ceremonial cases to every PR.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { observe, unchangedFighters } from './observe.mjs';

const [binary, destination] = process.argv.slice(2);
if (!binary || !destination) throw Error('usage: node qa/vertical/matrix.mjs <battle-trial binary> <output.json>');
const catalogFile = fileURLToPath(new URL('../../content/catalog/v1/roster.json', import.meta.url));
const catalog = JSON.parse(readFileSync(catalogFile, 'utf8'));
const probe = {'sluice-echo':'spillway','kite-crossing':'kite-line','amber-weir':'afterglass'};
const report = {dataset:catalog.catalogVersion, method:'100 common synthetic seeds; only attacker slots differ', encounters:[]};
for (const [i, encounter] of catalog.encounters.entries()) {
  const identity = team => team.map(p=>p.heroId).sort();
  assert.deepEqual(identity(encounter.baseline), identity(encounter.counterFormation));
  const rows = [], totals = {baseline:{},counterFormation:{}};
  let changedWinner = 0, reversedWin = 0;
  for (let n=0; n<100; n++) {
    const seed = n.toString(16).padStart(16,'0');
    // Equal trial identity and entropy within each pair: no id-based tie
    // resolution can masquerade as an effect of formation.
    const battleId = 'b-' + (i*100+n).toString(16).padStart(32,'0');
    const row = {seedIndex:n};
    let baseline;
    for (const key of ['baseline','counterFormation']) {
      const formation = encounter[key];
      const input = JSON.stringify({encounterId:encounter.encounterId, formation});
      const replay = JSON.parse(execFileSync(resolve(binary),
        ['-catalog',catalogFile,'-battle-id',battleId,'-seed',seed],{input,encoding:'utf8',timeout:15000,maxBuffer:16<<20}));
      const observed = observe(replay, formation, encounter, probe[encounter.encounterId]);
      if (key === 'baseline') baseline = unchangedFighters(replay);
      else assert.deepEqual(unchangedFighters(replay),baseline,'changed combatant resources');
      row[key] = observed;
      const bucket = observed.outcome+' / '+observed.reason;
      totals[key][bucket] = (totals[key][bucket] || 0)+1;
    }
    changedWinner += Number(row.baseline.outcome !== row.counterFormation.outcome);
    reversedWin += Number(new Set([row.baseline.outcome,row.counterFormation.outcome]).size === 2 &&
      [row.baseline.outcome,row.counterFormation.outcome].every(v=>['attacker_win','defender_win'].includes(v)));
    rows.push(row);
  }
  report.encounters.push({encounterId:encounter.encounterId, totals, changedWinner, reversedWin, rows});
  console.log(encounter.encounterId, JSON.stringify({totals,changedWinner,reversedWin}));
}
writeFileSync(destination, JSON.stringify(report,null,2)+'\n');
