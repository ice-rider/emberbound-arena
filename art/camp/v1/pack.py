"""Pack the supplied original illustrated master; hashes depend on Pillow and libwebp."""
from pathlib import Path
from PIL import Image, ImageOps
p=Path(__file__).parent
im=Image.open(p/'ash-weir-source.png').convert('RGB')
for name,size,q in [('ash-weir',(600,1067),73),('ash-weir-small',(392,697),64),('ash-weir-preview',(360,640),86)]:
    sample=ImageOps.fit(im,size,method=Image.Resampling.LANCZOS,centering=(.5,.51))
    sample.save(p/(name+'.webp'),format='WEBP',method=6,quality=q)
print(im.size)
