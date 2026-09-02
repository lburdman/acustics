# Vendored Three.js

Three.js r185.1, MIT licensed (see `LICENSE`), vendored rather than loaded from a CDN.

## Why vendored

The frontend has no build step and no package manager, and that property is worth
keeping: `cmd/server -web web` serves these files directly. A CDN would add a
network dependency to a tool that otherwise runs entirely offline, and would break
under a strict content-security policy.

## Layout

    three.module.min.js              entry point; imports ./three.core.min.js
    three.core.min.js                must stay beside the entry point
    addons/controls/OrbitControls.js imports the bare specifier "three"

`OrbitControls.js` resolves `three` through the import map declared in
`index.html`. There is no bundler; the browser resolves these natively.

## Upgrading

    npm pack three@<version>

and copy the same four paths out of the tarball. Check that
`three.module.min.js` still imports `./three.core.min.js` and that
`OrbitControls.js` still imports the bare `three`; if either changes, the import
map in `index.html` must change with it.
