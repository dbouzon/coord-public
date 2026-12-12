#!/usr/bin/env python3
"""Generate favicon + social preview assets from logo.jpg (repo root).

Run from the repo root: python assets/favicons/generate.py
Requires Pillow. Output goes to assets/favicons/ and assets/og-image.png.

Triggered automatically by .github/workflows/generate-assets.yml
whenever logo.jpg or this file changes.
"""
import base64
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "assets" / "favicons"
OUT.mkdir(parents=True, exist_ok=True)

src = Image.open(ROOT / "logo.jpg").convert("RGB")

# --- favicon mark: intertwined hexagons (left of the logo), square, black bg ---
crop = src.crop((0, 24, 116, 116))
w, h = crop.size
side = max(w, h)
sq = Image.new("RGB", (side, side), (0, 0, 0))
sq.paste(crop, ((side - w) // 2, (side - h) // 2))
for s in (16, 32, 48, 180, 192, 512):
    sq.resize((s, s), Image.LANCZOS).save(OUT / f"icon-{s}x{s}.png")
sq.resize((180, 180), Image.LANCZOS).save(OUT / "apple-touch-icon.png")
sq.resize((64, 64), Image.LANCZOS).save(OUT / "favicon.ico", sizes=[(16, 16), (32, 32), (48, 48)])

# --- SVG favicon wrapping the 192px raster ---
b64 = base64.b64encode((OUT / "icon-192x192.png").read_bytes()).decode()
(OUT / "favicon.svg").write_text(
    '<svg xmlns="http://www.w3.org/2000/svg" width="192" height="192" viewBox="0 0 192 192">'
    f'<image href="data:image/png;base64,{b64}" width="192" height="192"/></svg>\n'
)

# --- social preview 1200x600 with the full logo (GitHub social preview) ---
tw, th = 1200, 600
scale = min(tw * 0.92 / src.width, th * 0.75 / src.height)
logo = src.resize((max(1, int(src.width * scale)), max(1, int(src.height * scale))), Image.LANCZOS)
canvas = Image.new("RGB", (tw, th), (0, 0, 0))
canvas.paste(logo, ((tw - logo.width) // 2, (th - logo.height) // 2))
canvas.save(ROOT / "assets" / "og-image.png")

# --- M-COORD-SEO-04 : og:image 1080x566 JPEG (largeur ecran Android,
# ratio Open Graph 1.91:1, avis convergents Gemini + OpenAI), servie
# depuis front/assets comme toutes les images du site. ---
fw, fh = 1080, 566
scale = min(fw * 0.92 / src.width, fh * 0.75 / src.height)
logo = src.resize((max(1, int(src.width * scale)), max(1, int(src.height * scale))), Image.LANCZOS)
canvas = Image.new("RGB", (fw, fh), (0, 0, 0))
canvas.paste(logo, ((fw - logo.width) // 2, (fh - logo.height) // 2))
FRONT_ASSETS = ROOT / "front" / "assets"
FRONT_ASSETS.mkdir(parents=True, exist_ok=True)
canvas.save(FRONT_ASSETS / "og-image.jpg", "JPEG", quality=85, optimize=True)

# --- M-COORD-SEO-04 : les favicons et le manifest doivent etre SERVIS :
# copie dans front/assets/favicons (le FileServer ne lit que front/),
# plus favicon.ico a la racine du front (convention navigateurs). ---
FRONT_FAV = FRONT_ASSETS / "favicons"
FRONT_FAV.mkdir(parents=True, exist_ok=True)
for f in OUT.iterdir():
    if f.is_file():
        import shutil
        shutil.copy2(f, FRONT_FAV / f.name)
shutil = __import__("shutil")
shutil.copy2(FRONT_FAV / "favicon.ico", ROOT / "front" / "favicon.ico")

print("assets generated in", OUT)
