# ProxVN brand assets

The connected **P** combines the ProxVN initial with an outgoing route. A white
monogram sits inside a neutral dark tile with a quiet border, so the same mark
works on both light and dark interfaces. Its open counter and separate arrow
remain legible in browser tabs and compact console navigation.

- Canonical mark: `src/frontend/assets/img/logo.svg`
- Browser icon: `src/frontend/favicon.svg`
- Fileserver mark: `src/backend/cmd/fileserver/static/logo.svg`
- Application icons: `src/frontend/assets/img/icon-192.png`, `icon-512.png`
- Social preview: `src/frontend/assets/img/og.svg` and `og.png` (1200 × 630)
- Legibility preview: `docs/brand-preview.png`

Keep the mark square and leave at least one quarter of its width as clear space
when used alone. Use the complete tile without changing its proportions or
recoloring the symbol. The SVG and application icons keep their rounded corners
transparent. The minimum display size is 16 × 16 px; 24 px or larger is preferred
in navigation. Pair it with the name **ProxVN** in mixed case.

Use only black, white, and neutral grays throughout the identity. The mark uses
`#141414` and `#ffffff`; the social card uses `#101010` with neutral gray rules and
secondary text. There are no colored accents, gradients, glows, or shadows. On
the website, map interface colors through the shared theme tokens rather than
copying asset colors into individual components.

The 1200 × 630 social card keeps the logo, headline, connection diagram, and
protocol labels inside a 64 px safe area. Its copy describes the product without
invented traffic, performance, or revenue claims.

To regenerate all PNG exports and synchronized SVG copies, install CairoSVG and
Pillow, then run:

```sh
python3 -m pip install cairosvg pillow
python3 scripts/build-brand.py
```

The social SVG uses locally installed Inter with DejaVu Sans and system sans-serif
fallbacks. Install Inter for matching text metrics when rebuilding the social
preview. The legibility sheet uses local DejaVu Sans. Asset rendering makes no
network requests. Rebuilding with the same source files, fonts, and rendering
dependencies produces the same PNG bytes.

The website generator uses `ASSET_REV` to refresh immutable browser caches when
artwork or browser code changes without changing the tunnel protocol version.
Keep that revision aligned with the asset URLs in `console/index.html` and the
console logo references. Regenerate the site after changing the revision.
