// Pure inputs: no random state, network, player data or external assets.
export const DPR_CAP = 2;
export const DURATION = 30000;
export function pixelRatio(dpr) { return Math.min(DPR_CAP, Math.max(1, dpr || 1)); }
export function formation(w, h, ms) {
  const scale = Math.min(w / 430, h / 580, 1.65);
  return Array.from({length:10}, (_, i) => {
    const team = Math.floor(i / 5), lane = i % 5, facing = team ? -1 : 1;
    const phase = ((ms + lane * 373 + team * 413) % 3100) / 3100;
    const thrust = Math.max(0, 1 - Math.abs(phase - 0.6) * 8);
    return {i, team, lane, facing, scale, thrust,
      x: w / 2 - facing * scale * (94 + (lane % 2) * 26 - thrust * 39),
      y: h / 2 + scale * ((lane - 2) * 68 + 7 * Math.sin(phase * 2 * Math.PI))};
  });
}
export function percentile(samples, q) {
  if (!samples.length || !(q > 0 && q <= 1)) throw new RangeError('samples/quantile');
  return [...samples].sort((a,b) => a-b)[Math.ceil(samples.length*q)-1];
}
function polygon(ctx, color, points) {
  ctx.fillStyle = color; ctx.beginPath(); ctx.moveTo(...points[0]);
  for (const point of points.slice(1)) ctx.lineTo(...point);
  ctx.closePath(); ctx.fill();
}
function sprite(team,lane) {
  const c=document.createElement('canvas'); c.width=c.height=64;
  const g=c.getContext('2d'); g.translate(0,2);
  const cloak=team?'#bd7556':'#72a89b', armor=team?'#766979':'#657685';
  // Five variations: hood height, pennon, trim and weapon silhouette.
  polygon(g,cloak,[[9,48],[17,22],[26,18],[34,25],[31,51]]);
  polygon(g,armor,[[18,24],[27,22],[34,31],[30,42],[17,41]]);
  g.fillStyle='#cec5a2'; g.fillRect(20,14,10,9);
  polygon(g,armor,[[17,17],[21,8-lane],[29,7],[33,17]]);
  g.fillStyle='#26272b'; g.fillRect(25,16,6,2); g.fillRect(17,41,6,12); g.fillRect(28,40,5,14);
  polygon(g,'#c5a16d',[[18,25],[25,28],[23,40],[19,43],[14,37],[13,28]]);
  polygon(g,'#bec9be',[[29,31],[47+lane*2,13-lane],[49+lane*2,12-lane],[47+lane*2,18],[32,35]]);
  return c;
}
export function start(canvas, output) {
  const g=canvas.getContext('2d',{alpha:false});
  const sprites=Array.from({length:10},(_,i)=>sprite(i>=5,i%5));
  let w,h,r;
  function fit() {
    w=canvas.clientWidth; h=canvas.clientHeight; r=pixelRatio(devicePixelRatio);
    canvas.width=Math.round(w*r); canvas.height=Math.round(h*r); g.setTransform(r,0,0,r,0,0);
    g.imageSmoothingEnabled=false;
  }
  fit(); window.addEventListener('resize', fit);
  let first=null, previous=null, result=null;
  const intervals=[], drawCosts=[];
  function render(ts) {
    if(first===null) first=ts;
    if(previous!==null) intervals.push(ts-previous);
    previous=ts;
    const before=performance.now();
    g.fillStyle='#171c1e'; g.fillRect(0,0,w,h);
    const units=formation(w,h,ts-first);
    for(const u of units) {
      g.fillStyle=u.lane%2?'#23292b':'#262b2c';
      if(!u.team) g.fillRect(w*.07, h/2+(u.lane-2.45)*68*u.scale,w*.86,59*u.scale);
    }
    for(const u of units) {
      g.save(); g.translate(u.x,u.y); g.scale(u.facing*u.scale,u.scale);
      g.fillStyle='#151819'; g.beginPath(); g.ellipse(0,17,18,4,0,0,Math.PI*2); g.fill();
      g.drawImage(sprites[u.i],-24,-36); g.restore();
    }
    drawCosts.push(performance.now()-before);
    if(ts-first >= DURATION) {
      result={viewport:[w,h],devicePixelRatio,renderRatio:r,backing:[canvas.width,canvas.height],
        elapsed:ts-first,sprites:sprites.length,intervals,drawCosts};
      output.textContent='Complete • p50 '+percentile(intervals,.5).toFixed(1)+' ms • p95 '+percentile(intervals,.95).toFixed(1)+' ms';
      window.dispatchEvent(new Event('benchmark-done'));
    } else requestAnimationFrame(render);
  }
  output.textContent='Fixed scene • 5 × 5 • sampling for 30 s';
  requestAnimationFrame(render);
  return {result:()=>result};
}
if(typeof document!=='undefined') window.benchmark=start(document.querySelector('canvas'),document.querySelector('output'));
