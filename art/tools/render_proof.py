"""Rebuild the editorial proof plate. Developer dependency: Inkscape CLI, Pillow, DejaVu fonts."""
from pathlib import Path
import subprocess
import tempfile
from itertools import combinations
from PIL import Image, ImageDraw, ImageFont

ART = Path(__file__).resolve().parents[1]
OUT = ART / "previews" / "role-proof.png"
FONTS = Path("/usr/share/fonts/truetype/dejavu")
def font(n, family="DejaVuSans"):
    return ImageFont.truetype(str(FONTS / (family + ".ttf")), n)
def txt(x, y, msg, n, color, family="DejaVuSans"):
    draw.text((x, y), msg, font=font(n, family), fill=color)
def paste(image, x, y):
    plate.paste(image, (x, y), image)
def mono(image):
    flat = Image.new("RGBA", image.size, "#292f36")
    flat.putalpha(image.getchannel("A"))
    return flat
HEROES = [
    ("orra", "Orra", "The Kiln Porter", "I   /   WARDEN", "Arch  /  square base", "E6D0AC"),
    ("iven", "Iven", "Tide Cantor", "II  /   SUPPORT", "Crescent  /  long pleat", "D4DFCB"),
    ("vey", "Vey", "Snowfold Courier", "III /   SKIRMISHER", "Paper kite  /  broken diagonal", "CFDEE0"),
]
plate = Image.new("RGB", (1092, 650), "#f4eddd")
draw = ImageDraw.Draw(plate)
txt(28, 17, "EMBERBOUND  /  FIELD NOTES", 14, "#404642", "DejaVuSansMono")
txt(24, 40, "Three ways to carry an ember", 35, "#272f30", "DejaVuSerif")
txt(897, 32, "ART DIRECTION", 15, "#3a4441", "DejaVuSansMono")
txt(897, 57, "PLATE  01—03", 15, "#3a4441", "DejaVuSansMono")
masks = {}
with tempfile.TemporaryDirectory() as tmp:
    for i, (slug, name, epithet, role, shape, bg) in enumerate(HEROES):
        x = 25 + i * 350
        out = Path(tmp) / (slug + ".png")
        subprocess.run(["inkscape", str(ART / "heroes" / (slug + ".svg")),
                        "--export-width=480", "--export-filename=" + str(out)],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        with Image.open(out) as rendered:
            base = rendered.convert("RGBA")
        assert base.size == (480, 480)
        alpha = base.getchannel("A")
        bbox = alpha.getbbox()
        assert bbox and min(bbox[:2]) > 0 and max(bbox[2:]) < 480, (slug, bbox)
        draw.rectangle((x, 104, x + 341, 385), fill="#" + bg)
        draw.line((x+14, 127, x+326, 127), fill="#a49e90")
        txt(x+14, 110, role, 10, "#343a37", "DejaVuSansMono")
        paste(base.resize((288,288), Image.Resampling.LANCZOS), x+25, 115)
        draw.text((x+9,395), name, font=font(29,"DejaVuSerif"), fill="#293434")
        txt(x+11, 432, epithet, 16, "#364440")
        txt(x+11, 458, shape, 12, "#454b47", "DejaVuSansMono")
        draw.line((x+9, 487, x+326, 487), fill="#999585")
        small = base.resize((96,96), Image.Resampling.LANCZOS).resize((48,48), Image.Resampling.LANCZOS)
        masks[slug] = set((k % 48, k // 48) for k,v in enumerate(small.getchannel("A").get_flattened_data() if hasattr(alpha,"get_flattened_data") else small.getchannel("A").getdata()) if v >= 128)
        silhouette = mono(small)
        paste(small, x+23, 521)
        paste(silhouette, x+99, 521)
        paste(silhouette.resize((96,96), Image.Resampling.NEAREST), x+208, 496)
        txt(x+10, 591, "48px RGB", 10, "#343a37", "DejaVuSansMono")
        txt(x+88, 591, "48px INK", 10, "#343a37", "DejaVuSansMono")
        txt(x+210, 591, "INK ×2", 10, "#343a37", "DejaVuSansMono")
draw.line((26,615,1065,615), fill="#a09c91")
txt(27, 625, "ORIGINAL VECTOR STUDIES     /     HALF-SCALE PROOF: 96 → 48 UI PIXELS", 11, "#414943", "DejaVuSansMono")
txt(943, 625, "ART–07    01", 11, "#414943", "DejaVuSansMono")
OUT.parent.mkdir(exist_ok=True)
plate.quantize(colors=256, dither=Image.Dither.NONE).save(OUT, optimize=True)
print("Proof:", OUT.name, OUT.stat().st_size, "bytes")
for a, b in combinations(masks, 2):
    iou = len(masks[a] & masks[b]) / len(masks[a] | masks[b])
    print(f"{a}/{b} alpha-mask IoU: {iou:.3f}")
