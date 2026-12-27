import test from "node:test";
import assert from "node:assert/strict";
import {rotateVanguard} from "../dist/engine/squad.js";
import {readRoute} from "../dist/shared/routes.js";
test("Vanguard rotation leaves the entity source intact",()=>{
 const line = Object.freeze(["a","b","c"]); assert.deepEqual(rotateVanguard(line),["b","c","a"]); assert.deepEqual(line,["a","b","c"]); assert.deepEqual(rotateVanguard([]),[]);
});
test("Unknown routes return to camp; named deep links resolve",()=>{
 for(const route of ["camp","battle","formation"]) assert.equal(readRoute("#"+route), route);
 assert.equal(readRoute("#typo"),"camp");
});
