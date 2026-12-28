#!/usr/bin/env python3
"""Build a candidate atlas from independently illustrated RGBA key sheets.

Run only on an isolated output directory. Artwork/provenance approval is manual.
Deps: Pillow, numpy, scipy.
"""
import argparse
import json
import re
from pathlib import Path
import numpy as np
from PIL import Image
from scipy import ndimage as ndi

LANCZOS = Image.Resampling.LANCZOS
POSES = ("idle", "breathe", "windup", "attack", "recover", "hit", "ko")


def clean(cel):
    """Trim alpha and discard isolated flecks (inspect the crop before acceptance)."""
    pixels = np.asarray(cel.convert("RGBA")).copy()
    a = pixels[:, :, 3]
    labels, n = ndi.label(a > 60)
    if n == 0:
        raise ValueError("empty cel")
    counts = np.bincount(labels.ravel())
    counts[0] = 0
    size = counts.max()
    keep = np.zeros(len(counts), bool)
    for k, area in enumerate(ndi.find_objects(labels), 1):
        if area is None or counts[k] < max(32, size * .0022):
            continue
        yr, xr = area
        hh, ww = a.shape
        small = yr.stop - yr.start < .1 * hh or xr.stop - xr.start < .1 * ww
        edge = yr.start < 3 or yr.stop > hh - 3 or xr.start < 3 or xr.stop > ww - 3
        if small and edge and counts[k] < .08 * size:
            continue
        keep[k] = True
    mask = ndi.binary_dilation(keep[labels], iterations=2)
    pixels[:, :, 3] = np.where(mask, a, 0)
    out = Image.fromarray(pixels)
    return out.crop(out.getchannel("A").getbbox())


def read_keys(path):
    with Image.open(path) as raw:
        w, h = raw.size
        if raw.mode != "RGBA" or w != h or w < 1024 or w % 2:
            raise ValueError(f"{path.name}: expected square RGBA PNG of at least 1024px")
        if raw.getchannel("A").getextrema() != (0, 255):
            raise ValueError(f"{path.name}: expected transparent background")
        rects = ((0, 0, w//2, h//2), (w//2, 0, w, h//2),
                 (0, h//2, w//2, h), (w//2, h//2, w, h))
        return [clean(raw.crop(rect)) for rect in rects]


def place(image, wh=(84, 86), foot=92, anchor=48):
    image = image.copy()
    image.thumbnail(wh, LANCZOS)
    cell = Image.new("RGBA", (96, 96))
    x = max(1, min(95-image.width, anchor-image.width//2))
    cell.alpha_composite(image, (x, foot-image.height))
    return cell


def rotate(image, deg):
    result = image.rotate(deg, expand=True, resample=Image.Resampling.BICUBIC)
    return result.crop(result.getchannel("A").getbbox())


def make_states(idle, windup, attack):
    """Three independently illustrated keys, four derived postures, not motion capture."""
    breathe = idle.resize((int(idle.width*1.022), int(idle.height*.979)), LANCZOS)
    ko = rotate(idle, 75)
    ko = ko.resize((ko.width, max(1, int(ko.height*.65))), LANCZOS)
    return [
        place(idle), place(breathe, (85, 84)),
        place(windup, (89, 83), 92, 46), place(attack, (91, 86), 92, 49),
        place(rotate(attack, 8), (83, 80), 92, 48),
        place(rotate(idle, 14), (85, 81), 91, 44),
        place(ko, (86, 41), 92, 47)
    ]


def portrait(image):
    image = image.copy()
    image.thumbnail((318, 319), LANCZOS)
    result = Image.new("RGBA", (320, 320))
    result.alpha_composite(image, ((320-image.width)//2, 320-image.height))
    return result


def pack(source, manifest, output, pack_id, ids):
    if output.exists() and any(output.iterdir()):
        raise ValueError("output must be a new empty isolated directory")
    if not 1 <= len(ids) <= 10 or len(ids) != len(set(ids)) or set(ids) != set(manifest["heroes"]):
        raise ValueError("IDs must exactly match the manifest template (1–10)")
    if any(not re.fullmatch(r"[a-z][a-z0-9-]{1,39}", i) for i in ids):
        raise ValueError("invalid hero ID")
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,40}", pack_id):
        raise ValueError("invalid pack ID")
    if (manifest["version"], manifest["facing"], manifest["heroCell"], manifest["portraitCell"]) != (1,"right",96,64):
        raise ValueError("unsupported renderer template")
    if manifest["poses"] != {pose:i for i,pose in enumerate(POSES)}:
        raise ValueError("unexpected pose index")
    out = output/"art"/"battle"/pack_id
    out.mkdir(parents=True, exist_ok=True)
    full_dir = output/"art"/"hero-detail"
    full_dir.mkdir(parents=True, exist_ok=True)
    private_face = output/"portraits-hq"
    private_face.mkdir(parents=True, exist_ok=True)
    atlas = Image.new("RGBA", (7*96, len(ids)*96))
    thumbs = Image.new("RGBA", (len(ids)*64, 64))
    for row, hero in enumerate(ids):
        if manifest["heroes"][hero]["row"] != row or manifest["heroes"][hero]["pivot"] != [48,92]:
            raise ValueError(f"{hero}: unsupported row or pivot")
        face_src,idle,windup,attack = read_keys(source/(hero+"-keys.png"))
        frames = make_states(idle, windup, attack)
        for col, cell in enumerate(frames):
            bb = cell.getchannel("A").getbbox()
            if bb is None or not (0 < bb[0] < bb[2] < 96 and 0 < bb[1] < bb[3] < 96):
                raise ValueError(f"{hero}/{POSES[col]}: clipped pose")
            atlas.alpha_composite(cell, (96*col,96*row))
        face = portrait(face_src)
        thumbs.alpha_composite(face.resize((64,64),LANCZOS),(64*row,0))
        face.save(private_face/(hero+".webp"),quality=85,method=6)
        if "collectionPortrait" in manifest["heroes"][hero]:
            if manifest["heroes"][hero]["collectionPortrait"] != hero+".webp":
                raise ValueError(f"{hero}: invalid collection portrait path")
            face.save(out/(hero+".webp"),quality=82,method=6)
        idle.thumbnail((352,440), LANCZOS)
        idle.save(full_dir/(hero+".webp"),quality=85,alpha_quality=94,method=6)
        # Candidate only: art reviewer must verify cast origin at active hand/tool.
        pix = np.asarray(frames[3])[:,:,3]
        yy,xx = np.where(pix>90)
        right = int(np.percentile(xx,97))
        manifest["heroes"][hero]["cast"] = [
            right, round(float(np.median(yy[xx>=right])))
        ]
    atlas.save(out/"heroes.webp",quality=90,alpha_quality=95,method=6)
    thumbs.save(out/"portraits.webp",quality=89,alpha_quality=95,method=6)
    (out/"manifest.json").write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+"\n")
    print(f"Candidate {pack_id}: {len(ids)} heroes / {len(ids)*7} cells. Art and provenance review required.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--manifest-template", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--pack", required=True)
    parser.add_argument("--ids", nargs="+", required=True)
    args = parser.parse_args()
    pack(args.source, json.loads(args.manifest_template.read_text()), args.output, args.pack, args.ids)


if __name__ == "__main__":
    main()
