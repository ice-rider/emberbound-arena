"""Rebuild mobile art locally: python3 art/tools/build_battle.py (Pillow + DejaVu Sans)."""
from pathlib import Path
from math import sin,cos,pi
import json
from PIL import Image,ImageDraw,ImageFont,ImageOps

ART=Path(__file__).resolve().parents[1]
OUT=ART/'battle/v1'
M=ART/'masters'
PROOF=ART/'previews'
IDS='orra iven vey tovrin saeli brannoc neme kirsa elun drost'.split()
NAMES='Орра Ивен Вей Товрин Саэли Браннок Нэме Кирса Элун Дрост'.split()
POSES='idle breathe windup attack recover hit ko'.split()
FX='impact heal control magic guard energy'.split()
R=Image.Resampling.LANCZOS
PIVOT=(48,92)
def blank(w,h): return Image.new('RGBA',(w,h))
def warp(im,lean=0,sy=1,shift=0):
    # Inverse mapping with stance fixed to ground y=275. Source is a 288x288 master.
    return im.transform(im.size,Image.Transform.AFFINE,(1,lean/sy,-lean*275/sy-shift,0,1/sy,275-275/sy),Image.Resampling.BICUBIC)
def knocked(im):
    body=im.crop(im.getbbox()).resize((im.getbbox()[2]-im.getbbox()[0],im.getbbox()[3]-im.getbbox()[1]),R)
    body=body.rotate(76,Image.Resampling.BICUBIC,expand=True)
    body.thumbnail((246,112),R)
    result=blank(288,288);result.alpha_composite(body,((288-body.width)//2,275-body.height))
    return result
def character_poses(index):
    page=Image.open(M/f'craft-{index//2+1}.webp').convert('RGBA')
    y=index%2*288
    a,b,c=[page.crop((x,y,x+288,y+288)) for x in (0,288,576)]
    # Three distinct illustrations, not three transforms of the same stance.
    # Secondary inbetweens are bounded additive cloth/body lean; no blending two faces together.
    return [v.resize((96,96),R) for v in (a,warp(a,-.008,1.015),b,c,warp(c,-.05,.965,-2),warp(a,-.125,.91),knocked(b))]
def fx(kind,k):
    s=4;im=blank(64*s,64*s);d=ImageDraw.Draw(im);p=k/3
    def poly(pts,c):d.polygon([(round(x*s),round(y*s)) for x,y in pts],fill=c)
    def line(pts,c,w):d.line([(round(x*s),round(y*s)) for x,y in pts],fill=c,width=max(1,round(w*s)),joint='curve')
    def gem(x,y,v,c):poly([(x,y-v),(x+v*.45,y),(x,y+v),(x-v*.45,y)],c)
    def curve(a,b,c):
        return [((1-t)**2*a[0]+2*(1-t)*t*b[0]+t*t*c[0],(1-t)**2*a[1]+2*(1-t)*t*b[1]+t*t*c[1]) for t in (j/18 for j in range(19))]
    if kind=='impact':
        for j,ang in enumerate((-.8,-.25,.25,.75,2.1,2.8,3.55,4.35)):
            rad=(13+8*p)*(1 if j%2 else 1.28);r0=3+10*p
            x,y=32+cos(ang)*r0,32+sin(ang)*r0
            poly([(x-sin(ang)*2.1,y+cos(ang)*2.1),(32+cos(ang)*rad,32+sin(ang)*rad),(x+sin(ang)*2.1,y-cos(ang)*2.1)],'#ffb25d' if j%2 else '#fff2bb')
        gem(32,32,8*(1-p)+1,'#fffae5')
    elif kind=='heal':
        # Two curling threads meet in a new leaf: never a medical cross.
        for side in (-1,1):
            x=32+side*(8+9*p);y=41-p*16
            line(curve((32,52),(32+side*25,33),(x,y-8)),'#66d4bc',2.4)
            poly([(x-2,y),(x+side*10,y-8),(x+side*6,y+1),(x,y+4)],'#a5f1c1')
        gem(32,35-p*16,6-p*2,'#efe6ac');gem(26,35-p*15,2,'#efefbc')
    elif kind=='control':
        # Surveyor's crossed lines and suspended weights.
        for side in (-1,1):
            x=32+side*(18-6*p);y=18+7*p
            line([(x-side*5,y-6),(x,y),(32-side*7,41)],'#f59898',1.8)
            gem(32-side*7,44,5,'#ffdfaa')
        line([(21,32),(29,27),(35,37),(43,31)],'#fff0d0',2)
    elif kind=='magic':
        for j in range(3):
            x=10+p*10+j*5;y=36-j*5
            line(curve((x,y+6),(x+11,y-6),(x+22,y-1)),'#9b95e4',2)
            gem(x+24,y-1,4-j*.4,'#e1dafa')
    elif kind=='guard':
        for side in (-1,1):
            x=32+side*(20-4*p)
            line([(32+side*4,13+p*3),(x,22),(x,39),(32+side*6,49-p*2)],'#edbd74',2.5)
            line([(x-side*4,25),(x-side*4,36)],'#e8f2d4',1.4)
        gem(32,17,4,'#f8eaca')
    else:
        for i in range(3):
            x=10+i*12+p*7;y=34-3*i
            poly([(x-4,y),(x+2,y-7),(x+8,y-6),(x+3,y+1),(x+6,y),(x-3,y+9),(x,y)],'#ffcd72' if i!=1 else '#fff0bd')
    if k==3:im.putalpha(im.getchannel('A').point(lambda a:a*.72))
    return im.resize((64,64),R)
def save(im,path,quality,steps=15):
    # Palette-sized alpha suppresses watercolor matte noise at 1x without palettising the face or costume.
    if im.mode=='RGBA':
        a=im.getchannel('A').point(lambda v:round(round(v/255*steps)*255/steps))
        im=im.copy();im.putalpha(a)
    im.save(path,'WEBP',quality=quality,method=6,alpha_quality=75)
def font(size,bold=False): return ImageFont.truetype('DejaVuSans'+('-Bold' if bold else '')+'.ttf',size)
def main():
    OUT.mkdir(parents=True,exist_ok=True);PROOF.mkdir(exist_ok=True)
    sheet=blank(672,960)
    for row in range(len(IDS)):
        for col,im in enumerate(character_poses(row)): sheet.alpha_composite(im,(col*96,row*96))
    save(sheet,OUT/'heroes.webp',44,7)
    portraits=Image.open(M/'faces.webp').convert('RGBA').resize((640,64),R)
    save(portraits,OUT/'portraits.webp',66)
    effects=blank(256,384)
    for row,name in enumerate(FX):
        for col in range(4): effects.alpha_composite(fx(name,col),(col*64,row*64))
    save(effects,OUT/'fx.webp',55,7)
    arena=Image.open(M/'sluice.webp').convert('RGB').resize((405,720),R)
    save(arena,OUT/'arena.webp',46)
    manifest={'version':1,'facing':'right','assets':{a:a+'.webp' for a in ('heroes','portraits','fx','arena')},'heroCell':96,'portraitCell':64,'fxCell':64,'poses':{n:i for i,n in enumerate(POSES)},'heroes':{id:{'row':i,'pivot':list(PIVOT),'cast':c} for i,(id,c) in enumerate(zip(IDS,[(75,54),(74,44),(81,30),(78,45),(77,40),(75,64),(79,42),(79,46),(75,40),(81,56)]))},'effects':{n:{'row':i,'frames':4} for i,n in enumerate(FX)}}
    (OUT/'manifest.json').write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+'\n')
    # Draw evidence from actual decoded production art, not a higher-resolution mock.
    sheet=Image.open(OUT/'heroes.webp').convert('RGBA');effects=Image.open(OUT/'fx.webp').convert('RGBA')
    book=Image.new('RGB',(800,530),'#172a32');d=ImageDraw.Draw(book)
    d.text((24,16),'THE SLUICE OF LANTERNS',font=font(24,True),fill='#f9dc9e');d.text((24,51),'FIELD REGISTER   /   MOBILE COMBAT • NATIVE 96 + 48 PX',font=font(12),fill='#9ec6c0')
    for n,id in enumerate(IDS):
        x=24+(n%5)*153;y=83+(n//5)*190
        d.line((x,y,x+134,y),fill='#657c77');d.text((x,y+6),f'{n+1:02d} / '+NAMES[n],font=font(14,True),fill='#ecdbba')
        tile=sheet.crop((0,n*96,96,n*96+96))
        book.paste(tile,(x,y+34),tile);small=tile.resize((48,48),R);book.paste(small,(x+83,y+81),small)
        face=portraits.crop((64*n,0,64*n+64,64)).resize((36,36),R);book.paste(face,(x+3,y+135),face)
        d.text((x+44,y+147),id.upper(),font=font(10),fill='#b2c9c4')
    d.text((24,491),'Original cast / first battle • illustrations, not UI placeholders',font=font(13),fill='#b1c9c4');book.save(PROOF/'battle-roster.png',optimize=True)
    e=Image.new('RGB',(376,432),'#172a32');d=ImageDraw.Draw(e)
    for i,name in enumerate(FX):
        y=12+i*69;d.text((10,y+23),name.upper(),fill='#edd8ab',font=font(11,True))
        for j in range(4):
            t=effects.crop((j*64,i*64,(j+1)*64,(i+1)*64));e.paste(t,(89+69*j,y),t)
    e.save(PROOF/'battle-effects.png',optimize=True)
    field=ImageOps.fit(Image.open(OUT/'arena.webp').convert('RGBA'),(360,800));d=ImageDraw.Draw(field)
    layout=[(0,51,441,0),(1,36,548,0),(2,123,599,3),(3,72,690,2),(4,137,483,0),(5,299,452,2),(6,284,556,0),(7,239,631,5),(8,302,710,0),(9,225,506,3)]
    for n,x,foot,pose in sorted(layout,key=lambda z:z[2]):
        side=n<5;size=round(84+(foot-440)*.05)
        d.ellipse((x-19,foot-4,x+19,foot+3),fill='#4c5751',outline='#93d7be' if side else '#d89174',width=2)
        if not side:d.line((x-6,foot+2,x+7,foot+2),fill='#eead91',width=1)
        im=sheet.crop((pose*96,n*96,(pose+1)*96,(n+1)*96)).resize((size,size),R)
        if not side: im=ImageOps.mirror(im)
        field.alpha_composite(im,(x-size//2,foot-round(size*92/96)));d=ImageDraw.Draw(field)
        y=foot-size+3;d.rounded_rectangle((x-15,y,x+16,y+3),radius=1,fill='#232e31');d.line((x-13,y+1,x+8,y+1),fill='#b1ead4' if side else '#ffb290',width=1)
    f=effects.crop((64,0,128,64)).resize((46,46),R);field.alpha_composite(f,(199,581))
    # No static UI baked into the production battlefield.
    field.convert('RGB').save(PROOF/'battle-field-360x800.png',optimize=True)
    for n,id in enumerate(IDS):
        raw=sheet.crop((0,n*96,672,(n+1)*96));assert raw.getchannel('A').getextrema()==(0,255)
        poses=[raw.crop((j*96,0,(j+1)*96,96)).getchannel('A') for j in range(7)]
        assert all(p.getbbox() and p.getbbox()[3]<=95 for p in poses),id
        assert len({p.tobytes() for p in poses})==7,id
    print('10 heroes; 30 distinct painted poses + 40 derived motions; 10 portraits; 24 FX frames')
    print(', '.join(f'{p.name}={p.stat().st_size}' for p in sorted(OUT.iterdir())))
if __name__=='__main__':main()
