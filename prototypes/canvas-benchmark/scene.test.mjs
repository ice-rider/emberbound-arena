import test from 'node:test';
import assert from 'node:assert/strict';
import {formation,pixelRatio,percentile} from './scene.mjs';
test('cap backing buffer at 2x',()=>assert.deepEqual([.5,1,1.5,2,3].map(pixelRatio),[1,1,1.5,2,2]));
test('trace repeats and the teams stay on stage in both layouts',()=>{
  for(const [w,h] of [[360,800],[1366,768]]) for(let t=0;t<=30000;t+=100){
    const units=formation(w,h,t); assert.equal(new Set(units.map(u=>u.i)).size,10);
    assert.deepEqual(units,formation(w,h,t+3100)); assert.equal(units.filter(u=>!u.team).length,5);
    for(const u of units) assert.ok(u.x>0&&u.x<w&&u.y>0&&u.y<h);
  }
});
test('nearest-rank quantiles do not mutate samples',()=>{
  const values=[30,10,40,20];assert.equal(percentile(values,.5),20); assert.equal(percentile(values,.95),40);
  assert.deepEqual(values,[30,10,40,20]);assert.throws(()=>percentile([],.5));
});
