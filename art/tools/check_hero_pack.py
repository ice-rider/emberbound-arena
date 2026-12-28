#!/usr/bin/env python3
"""Stage 04 hero-art technical checker. Run on a candidate release root + optional private source root.
Validates decoded runtime contract and recorded provenance hashes, not copyright clearance or artistic quality.
Dependencies: Pillow. Non-zero exit means technical rejection.
"""
import argparse, hashlib, json, re, sys
from pathlib import Path
from PIL import Image
POSES=("idle","breathe","windup","attack","recover","hit","ko")
HERO_ID=re.compile(r"^[a-z][a-z0-9-]{1,39}$")
def pack_budget(n, individual_faces):
    # Existing base 10 → 360 KiB; lazy 3 with separate faces → 224 KiB.
    # Split future lazy groups by their visible, not global, roster.
    return (36*n + 37*individual_faces)*1024 if individual_faces != n else (224*n//3)*1024
HQ_FULL_BUDGET=64*1024
HQ_PORTRAIT_BUDGET=48*1024
def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()
def fail(condition,msg):
    if not condition: raise ValueError(msg)
def alpha(p):
    with Image.open(p) as im:
        fail(im.mode=="RGBA",f"{p.name}: expected RGBA (transparency, not a baked background)")
        im.load()
        return im.copy()
def verify_source(p):
    im=alpha(p);w,h=im.size
    fail(w==h and w>=1024 and w%2==0,f"{p.name}: need square even-dimension source >=1024")
    for x,y in [(0,0),(w//2,0),(0,h//2),(w//2,h//2)]:
        a=im.crop((x,y,x+w//2,y+h//2)).getchannel("A")
        fail(a.getextrema()==(0,255),f"{p.name}: missing transparency or opaque pixels within quadrant")
    return {"size":im.size,"sha256":sha(p)}
def inspect_candidate(release,source,pack,ids, *, portrait_dir=None, provenance=None):
    fail(len(ids)==len(set(ids)) and 1 <= len(ids) <= 10, "pack requires 1–10 unique IDs")
    fail(all(HERO_ID.fullmatch(i) for i in ids),"bad hero ID")
    root=release/"art"/"battle"/pack
    fullbody_dir=release/"art"/"hero-detail"
    # HQ portrait masters are optional private resources, absent in the public starter pack.
    if portrait_dir is None and (release/"portraits-hq").is_dir():
        portrait_dir=release/"portraits-hq"
    provenance_data = None
    if provenance:
        provenance_data=json.loads(provenance.read_text())
        fail(provenance_data.get("format")=="emberbound.hero-art-provenance.v1","provenance format")
        fail(provenance_data.get("thirdPartyAssets")==[] and bool(provenance_data.get("sourceGeneration")), "missing original-art provenance statement")
        for hero in ids:
            entry=provenance_data.get("heroes",{}).get(hero,{})
            for field in ("sourceMaster","privatePortrait"):
                record=entry.get(field,{})
                fail(re.fullmatch(r"[a-f0-9]{64}",record.get("sha256","")) and type(record.get("bytes")) is int and record["bytes"]>0, f"{hero}: missing provenance hash/size {field}")
        fail(provenance_data.get("poses")=={p:("illustrated" if p in ("idle","windup","attack") else "derived") for p in POSES},"provenance key/derived declaration")
        fail(set(provenance_data.get("packs",{}).get(pack,[]))==set(ids),"provenance pack IDs")
        for record_path,record in {**provenance_data.get("publicRuntimeFiles",{}), **provenance_data.get("separateSharedResources",{})}.items():
            # Restrict paths to project's art subtree and prevent traversal.
            path=Path(record_path)
            fail(not path.is_absolute() and ".." not in path.parts and path.parts[:1]==("art",),"unsafe provenance runtime path")
            f=release/path
            fail(f.is_file() and f.stat().st_size==record["bytes"] and sha(f)==record["sha256"],f"{record_path}: provenance bytes/hash mismatch")
    m=json.loads((root/"manifest.json").read_text())
    fail(m.get("version")==1 and m.get("facing")=="right","manifest version/facing")
    fail(m.get("heroCell")==96 and m.get("portraitCell")==64,"renderer cell contract")
    fail(m.get("poses")=={p:i for i,p in enumerate(POSES)},"pose order/offset")
    fail(m.get("assets",{}).get("heroes")=="heroes.webp" and m.get("assets",{}).get("portraits")=="portraits.webp","atlas asset names")
    fail(set(m.get("heroes",{}))==set(ids),"manifest must cover exact GD-approved ID list")
    a=alpha(root/"heroes.webp");b=alpha(root/"portraits.webp")
    fail(a.size==(96*len(POSES),96*len(ids)),f"bad atlas dimensions {a.size}")
    fail(b.size==(64*len(ids),64),"bad portrait atlas dimensions")
    files=[root/"manifest.json",root/"heroes.webp",root/"portraits.webp"];rows={}
    for i,hero in enumerate(ids):
        row=m["heroes"][hero]; fail(row["row"]==i,f"{hero}: wrong atlas row")
        fail(row["pivot"]==[48,92],f"{hero}: pivot not [48,92]")
        cells=[];distinct=set();cast=row["cast"]
        fail(len(cast)==2 and all(type(v) is int and 0<v<96 for v in cast),f"{hero}: cast out of cell")
        for j,pose in enumerate(POSES):
            c=a.crop((96*j,96*i,96*(j+1),96*(i+1)))
            mask=c.getchannel("A");bb=mask.getbbox()
            fail(bb is not None,f"{hero}/{pose}: empty alpha")
            x0,y0,x1,y1=bb
            fail(0<x0<x1<96 and 0<y0<y1<96,f"{hero}/{pose}: clipped or no transparent margin {bb}")
            fail(abs(y1-92)<=1,f"{hero}/{pose}: ground registration {y1}")
            fail(x1-x0>=20 and y1-y0>=18,f"{hero}/{pose}: mostly empty cell")
            # RGB bytes under zero alpha are not identity-bearing (WebP may rewrite them).
            # Clear invisible components before comparing packed frame pixels.
            visible=c.copy();clear=mask.point(lambda a: 255 if a==0 else 0)
            visible.paste((0,0,0,0),(0,0,96,96),clear)
            distinct.add(hashlib.sha256(visible.tobytes()).hexdigest());cells.append(bb)
        fail(len(distinct)==7,f"{hero}: duplicate frame pixels")
        x0,y0,x1,y1=cells[3];cx,cy=cast
        fail(x0-2<=cx<=x1+2 and y0-2<=cy<=y1+2,f"{hero}: cast anchor outside release silhouette bounds")
        fail(b.crop((64*i,0,64*(i+1),64)).getchannel("A").getbbox() is not None,f"{hero}: empty portrait")
        hq=fullbody_dir/(hero+".webp");hi=alpha(hq);face=None
        fail(hi.width<=352 and hi.height<=440 and max(hi.size)>=300 and hi.getchannel("A").getbbox(),f"{hero}: fullbody dimensions/alpha")
        fail(hq.stat().st_size<=HQ_FULL_BUDGET,f"{hero}: fullbody HQ budget")
        if portrait_dir is not None:
            face=portrait_dir/(hero+".webp");fi=alpha(face)
            fail(fi.size==(320,320) and fi.getchannel("A").getbbox(),f"{hero}: portrait HQ contract")
            fail(face.stat().st_size<=HQ_PORTRAIT_BUDGET,f"{hero}: face HQ budget")
            if provenance_data:
                fr=provenance_data["heroes"][hero]["privatePortrait"]
                fail(sha(face)==fr["sha256"] and face.stat().st_size==fr["bytes"],f"{hero}: private portrait hash")
        if "collectionPortrait" in row:
            fail(row["collectionPortrait"]==hero+".webp",f"{hero}: unsafe or mismatched collectionPortrait")
            pp=root/row["collectionPortrait"];pm=alpha(pp);fail(pm.size==(320,320) and pm.getchannel("A").getbbox(),f"{hero}: collection portrait dimensions/alpha")
            fail(pp.stat().st_size<=HQ_PORTRAIT_BUDGET,f"{hero}: collection portrait budget")
            files.append(pp)
        src=None
        if source is not None:
            pp=source/(hero+"-keys.png");src=verify_source(pp)
            if provenance_data:
                source_record=provenance_data["heroes"][hero]["sourceMaster"]
                fail(source_record["filename"]==hero+"-keys.png" and source_record["sha256"]==src["sha256"],f"{hero}: master provenance mismatch")
        if provenance_data:
            required={str((root/"manifest.json").relative_to(release)),str((root/"heroes.webp").relative_to(release)),str((root/"portraits.webp").relative_to(release)),str(hq.relative_to(release))}
            if "collectionPortrait" in row:required.add(str((root/row["collectionPortrait"]).relative_to(release)))
            fail(required.issubset(provenance_data["publicRuntimeFiles"]),f"{hero}: incomplete public runtime provenance")
        rows[hero]={"pivot":row["pivot"],"cast":cast,"bounds":cells,"fullbody_bytes":hq.stat().st_size,"portrait_bytes":face.stat().st_size if face else None,"source":src}
    fx_info=None
    if "effects" in m:
        fail(m.get("fxCell")==64 and m.get("assets",{}).get("fx")=="fx.webp", "separate FX contract")
        effects=m.get("effects",{})
        required_effects=("impact","heal","control","magic","guard","energy")
        fail(set(effects)==set(required_effects),"unexpected shared FX types")
        fail(set((d["row"],d["frames"]) for d in effects.values())==set((i,4) for i in range(6)),"unexpected FX rows/frames")
        fxa=alpha(root/"fx.webp")
        fail(fxa.size==(256,384),"incorrect shared FX atlas dimensions")
        for row in range(6):
            for col in range(4):
                bb=fxa.crop((col*64,row*64,(col+1)*64,(row+1)*64)).getchannel("A").getbbox()
                fail(bb and 0<bb[0]<bb[2]<64 and 0<bb[1]<bb[3]<64,"FX cell blank or clipped")
        fx_info={"cells":24,"bytes":(root/"fx.webp").stat().st_size}
    total=sum(f.stat().st_size for f in files)
    budget=pack_budget(len(ids),sum("collectionPortrait" in m["heroes"][hero] for hero in ids))
    fail(total<=budget,f"pack budget breached: {total} > {budget}")
    return {"status":"TECHNICAL_PASS","scope":"Requires separate human art review + actual-browser acceptance. No legal rights determination.", "source_masters_verified":source is not None,"private_portraits_verified":portrait_dir is not None,"provenance_hashes_verified":provenance_data is not None,"shared_fx":fx_info,"pack":pack,"heroes":len(ids),"cells":len(ids)*7,"pack_bytes":total,"pack_budget_bytes":budget,"files":{f.name:sha(f) for f in files},"rows":rows}
def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument("--release",type=Path,required=True);p.add_argument("--source",type=Path);p.add_argument("--provenance",type=Path,required=True);p.add_argument("--portrait-dir",type=Path);p.add_argument("--pack",required=True);p.add_argument("--ids",required=True,nargs="+");p.add_argument("--report",type=Path)
    args=p.parse_args()
    try:
        fail(re.fullmatch(r"[a-z0-9][a-z0-9-]{0,40}",args.pack),"unsafe pack name")
        r=inspect_candidate(args.release,args.source,args.pack,args.ids,portrait_dir=args.portrait_dir,provenance=args.provenance)
    except (ValueError,KeyError,OSError,TypeError) as exc:
        print("TECHNICAL_FAIL:",exc,file=sys.stderr);return 1
    msg=json.dumps(r,indent=2)
    if args.report:args.report.write_text(msg+"\n")
    else:print(msg)
    return 0
if __name__=="__main__":sys.exit(main())
