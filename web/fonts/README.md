# Self-hosted fonts

Three families, latin subset only, self-hosted for the same reason Three.js is
vendored (see `../vendor/three/README.md`): the frontend has no build step and no
network dependency, and `cmd/server -web web` must keep serving the whole page
from disk. There is no CDN link and no `@import` from a font service.

All three are licensed under the **SIL Open Font License, Version 1.1**, whose
full text is in `LICENSE-OFL-1.1.txt` beside these files.

| File | Family | Weights | Copyright |
|---|---|---|---|
| `bigshoulders-display-latin-var.woff2` | Big Shoulders Display | variable 700–800 | Copyright 2019 The Big Shoulders Project Authors (https://github.com/xotypeco/big_shoulders) |
| `archivo-latin-var.woff2` | Archivo | variable 400–600 | Copyright 2020 The Archivo Project Authors (https://github.com/Omnibus-Type/Archivo) |
| `ibmplexmono-latin-400.woff2` | IBM Plex Mono | 400 | Copyright © 2017 IBM Corp. with Reserved Font Name "Plex" |
| `ibmplexmono-latin-500.woff2` | IBM Plex Mono | 500 | as above |
| `ibmplexmono-latin-600.woff2` | IBM Plex Mono | 600 | as above |

About 101 KB in total. Big Shoulders Display and Archivo ship as variable fonts,
so one file covers each family's whole weight range. IBM Plex Mono has no
variable release on Google Fonts, so its three weights are three static files.

## Roles

Big Shoulders Display sets the H1 and the section H2s and nothing else. Archivo
sets prose, labels and buttons. IBM Plex Mono sets **every numeral on the page**
— the one typographic law here is that the display face never sets a number,
which is what keeps "shouting" and "measuring" visually separate. Plex Mono is
used because seven-column band tables have to align: it has real tabular
figures, a slashed zero and unambiguous `1`/`7`.

## Refreshing

    curl "https://fonts.googleapis.com/css2?family=Archivo:wght@400..600&display=swap"

with a browser `User-Agent`, then fetch the `woff2` from the `/* latin */` block
and keep the filenames above; `../style.css` declares the `@font-face` rules and
the weight ranges must keep matching. Re-copy `LICENSE-OFL-1.1.txt` if the
upstream licence text changes.
