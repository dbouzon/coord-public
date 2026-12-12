# Assets Coord

Images web genérées à partir de `logo.jpg` (racine du repo).

## Contenu

- `favicons/` : favicon.ico (16/32/48 px), icônes PNG (16 à 512 px), favicon.svg, apple-touch-icon, `site.webmanifest`.
- `og-image.png` : image de partage social (Open Graph / GitHub social preview), 1200×600 px.

## Génération

Tout est généré automatiquement par le workflow `.github/workflows/generate-assets.yml`
à chaque modification de `logo.jpg` ou `favicons/generate.py`. Pour regénérer manuellement :

```sh
pip install pillow
python assets/favicons/generate.py
```

## Intégration HTML

```html
<link rel="icon" href="/assets/favicons/favicon.ico" sizes="any">
<link rel="icon" href="/assets/favicons/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/assets/favicons/apple-touch-icon.png">
<link rel="manifest" href="/assets/favicons/site.webmanifest">
<meta property="og:image" content="/assets/og-image.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="600">
<meta name="twitter:card" content="summary_large_image">
```

## GitHub social preview

Dans les réglages du repo (Settings > Social preview), charger `og-image.png` (PNG < 1 Mo, 1200×600).
