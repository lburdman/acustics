// The stage: the room drawn as a wireframe, with its selected standing wave
// sampled on a volumetric lattice inside it.
//
// What is computed here and what is not
// -------------------------------------
// The ONLY physics evaluated in the browser is the standing-wave field itself,
//
//     p(x, y, z) = cos(nx·π·x/Lx) · cos(ny·π·y/Ly) · cos(nz·π·z/Lz)
//
// copied character for character from internal/modal/field.go — cos, not sin,
// endpoints inclusive, because rigid walls impose a Neumann boundary condition
// and are therefore pressure ANTINODES (ADR 0003). sin would put nodes at the
// walls and invert the entire picture. The decay envelope is the second and
// last local computation, and it is driven by tauS off the wire.
//
// Frequencies, RT60, tau, bandwidth, the Schroeder frequency, mode type and the
// overlap flags all arrive from the API. None of them is recomputed here.
//
// Absorption changes exactly two things on this stage: how fast the lattice
// fades, and nothing else. It never moves a frequency and never reshapes the
// standing pattern (ADR 0017). If the wave deforms when a material is added,
// the implementation is lying.
//
// The pressure scale is fixed at [−1, +1] and is never normalised — not per
// frame, not per mode, not per field (ADR 0012). There is no max-finding pass
// anywhere in this file.

import * as THREE from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';

const LIMEWASH = '#D7DEDA';
const PLASTER = '#EAEFEC';
const GRAPHITE = '#171D1E';
const BRONZE = '#A8630A';
const ULTRAMARINE = '#4F4CD6';

const MAX_POINTS = 12000;   // §7.10
const R0 = 0.055;           // world-space point radius at |p| = 1, in metres
const FOV_DEG = 38;
const STRIKE_S = 8;         // the strike window
const GAP_S = 0.25;         // the visible gap before the re-strike
const DISSOLVE_S = 0.22;    // cross-dissolve on mode change
const GRID_M = 0.5;         // floor grid spacing

// Which wall faces which way. The core is deliberately silent on this — a wall
// is named by the axis it spans, not by a compass point — so this is a
// rendering convention and nothing else. It matches geom's origin-edge rule:
// offsetM runs from x = 0 on walls A and C, and from y = 0 on walls B and D.
const WALL_PLANE = {
  WALL_A: { axis: 'y', at: 0 },
  WALL_C: { axis: 'y', at: 1 },
  WALL_B: { axis: 'x', at: 0 },
  WALL_D: { axis: 'x', at: 1 },
};

const VERT = `
attribute float amp;
uniform float uPhase;   // cos(2π·2·t), the oscillation in screen time
uniform float uEnv;     // the pressure envelope, e^(−t/(2·τ_display))
uniform float uR0;      // world-space radius at |p| = 1, metres
uniform float uScale;   // pixels per metre at unit depth
varying float vSigned;
varying float vSize;
void main() {
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  // Size carries the standing pattern, which is spatially fixed. Driving size
  // with the oscillation would blink the whole lattice out twice per cycle.
  float r = uR0 * abs(amp) * uEnv;
  float size = min(2.0 * r * uScale / max(-mv.z, 0.001), 56.0);
  vSize = size;
  vSigned = amp * uPhase * uEnv;
  gl_PointSize = size;
  gl_Position = projectionMatrix * mv;
  // A node has zero amplitude and must vanish completely, not survive as a
  // one-pixel speck: push sub-pixel points outside the clip volume.
  if (size < 1.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); }
}
`;

const FRAG = `
uniform vec3 uNeg;
uniform vec3 uZero;
uniform vec3 uPos;
uniform vec3 uRing;
varying float vSigned;
varying float vSize;
void main() {
  vec2 c = gl_PointCoord - 0.5;
  float d = length(c) * 2.0;
  if (d > 1.0) discard;
  // Clamped to [−1, 1] and never rescaled to the frame's own range (ADR 0012).
  float t = clamp(vSigned, -1.0, 1.0);
  vec3 col = t >= 0.0 ? mix(uZero, uPos, t) : mix(uZero, uNeg, -t);
  // A 1px ring keeps the lattice's structure readable at the instant the field
  // passes through zero and every point is exactly the page's own colour.
  float ringW = clamp(2.0 / max(vSize, 2.0), 0.02, 0.5);
  float ring = smoothstep(1.0 - ringW - 0.10, 1.0 - ringW, d);
  col = mix(col, uRing, ring * 0.20);   // --graphite-12, near enough at this size
  gl_FragColor = vec4(col, 1.0);
  #include <colorspace_fragment>
}
`;

/**
 * Evaluate the standing-wave field at one point. Copied from
 * internal/modal/field.go: cos, not sin.
 */
export function fieldAt(room, mode, x, y, z) {
  return (
    Math.cos((mode.nx * Math.PI * x) / room.lx) *
    Math.cos((mode.ny * Math.PI * y) / room.ly) *
    Math.cos((mode.nz * Math.PI * z) / room.lz)
  );
}

/** Sample step and per-axis counts, inclusive of both walls (§4.1). */
export function latticeShape(room) {
  const volume = room.lx * room.ly * room.lz;
  let s = Math.min(0.30, Math.max(0.10, Math.cbrt(volume / MAX_POINTS)));
  let nx, ny, nz;
  // Rigid walls are pressure antinodes, so the boundary samples are the loudest
  // points in the room; dropping them would invert the story.
  for (let guard = 0; guard < 200; guard++) {
    nx = Math.max(2, Math.round(room.lx / s) + 1);
    ny = Math.max(2, Math.round(room.ly / s) + 1);
    nz = Math.max(2, Math.round(room.lz / s) + 1);
    if (nx * ny * nz <= MAX_POINTS) break;
    s *= 1.03;
  }
  return { s, nx, ny, nz, count: nx * ny * nz };
}

export function createStage(canvas, options = {}) {
  const onError = options.onError || (() => {});

  let renderer;
  try {
    renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: false });
  } catch (err) {
    onError(err);
    return null;
  }
  if (!renderer.getContext()) {
    onError(new Error('no WebGL context'));
    return null;
  }

  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.setClearColor(new THREE.Color(LIMEWASH), 1);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(FOV_DEG, 1, 0.05, 500);

  const controls = new OrbitControls(camera, canvas);
  controls.enablePan = false;
  controls.enableDamping = true;
  controls.dampingFactor = 0.08;
  // Polar is measured from straight up, so clamping to [10°, 88°] keeps the
  // camera above the floor plane at every zoom level.
  controls.minPolarAngle = THREE.MathUtils.degToRad(10);
  controls.maxPolarAngle = THREE.MathUtils.degToRad(88);

  const shellGroup = new THREE.Group();
  const apertureGroup = new THREE.Group();
  const labelGroup = new THREE.Group();
  const nodalGroup = new THREE.Group();
  scene.add(shellGroup, apertureGroup, labelGroup, nodalGroup);

  const uniforms = {
    uPhase: { value: 1 },
    uEnv: { value: 1 },
    uR0: { value: R0 },
    uScale: { value: 500 },
    uNeg: { value: new THREE.Color(ULTRAMARINE) },
    uZero: { value: new THREE.Color(LIMEWASH) },
    uPos: { value: new THREE.Color(BRONZE) },
    uRing: { value: new THREE.Color(GRAPHITE) },
  };
  const pointMaterial = new THREE.ShaderMaterial({
    uniforms, vertexShader: VERT, fragmentShader: FRAG, transparent: false,
  });
  let points = null;

  const state = {
    room: null,
    mode: null,
    tauS: null,
    partner: null,
    shape: null,
    ampsTo: null,
    ampsFrom: null,
    dissolveStart: 0,
    playing: true,
    reducedMotion: false,
    running: false,
    onScreen: true,
    clockStart: 0,
    frameHandle: 0,
    framedOnce: false,
    disposed: false,
  };

  // ── Geometry helpers ─────────────────────────────────────────────────────

  // Room coordinates are (x, y, z) with z up; three.js is y-up. This mapping
  // is right-handed, so the room is not mirrored, and it centres the box on the
  // origin so orbiting rotates about the room's middle.
  function toThree(room, x, y, z, out = new THREE.Vector3()) {
    return out.set(x - room.lx / 2, z - room.lz / 2, -(y - room.ly / 2));
  }

  function clearGroup(group) {
    for (const child of group.children.slice()) {
      group.remove(child);
      child.geometry?.dispose();
      if (child.material) {
        if (child.material.map) child.material.map.dispose();
        child.material.dispose();
      }
    }
  }

  // WebGL renders every line at one device pixel regardless of `linewidth`, so
  // the room's edges are thin boxes instead. Their thickness scales with the
  // room, which keeps them at roughly two pixels at the default framing.
  function edgeMesh(a, b, thickness, material) {
    const dir = new THREE.Vector3().subVectors(b, a);
    const len = dir.length();
    const geom = new THREE.BoxGeometry(thickness, len, thickness);
    const mesh = new THREE.Mesh(geom, material);
    mesh.position.copy(a).add(b).multiplyScalar(0.5);
    mesh.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), dir.normalize());
    return mesh;
  }

  function buildShell(room) {
    clearGroup(shellGroup);
    clearGroup(labelGroup);

    const diagonal = Math.hypot(room.lx, room.ly, room.lz);
    const thickness = diagonal * 0.0037;
    const graphite = new THREE.MeshBasicMaterial({ color: new THREE.Color(GRAPHITE) });

    const c = [];
    for (const z of [0, room.lz]) {
      for (const y of [0, room.ly]) {
        for (const x of [0, room.lx]) c.push(toThree(room, x, y, z));
      }
    }
    // Indices into c: bit 0 = x, bit 1 = y, bit 2 = z.
    const edges = [
      [0, 1], [2, 3], [4, 5], [6, 7],
      [0, 2], [1, 3], [4, 6], [5, 7],
      [0, 4], [1, 5], [2, 6], [3, 7],
    ];
    for (const [i, j] of edges) shellGroup.add(edgeMesh(c[i], c[j], thickness, graphite));

    // Floor grid, 0.5 m.
    const gridPts = [];
    for (let x = GRID_M; x < room.lx - 1e-9; x += GRID_M) {
      gridPts.push(toThree(room, x, 0, 0), toThree(room, x, room.ly, 0));
    }
    for (let y = GRID_M; y < room.ly - 1e-9; y += GRID_M) {
      gridPts.push(toThree(room, 0, y, 0), toThree(room, room.lx, y, 0));
    }
    if (gridPts.length) {
      const g = new THREE.BufferGeometry().setFromPoints(gridPts);
      shellGroup.add(new THREE.LineSegments(g, new THREE.LineBasicMaterial({
        color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.12,
      })));
    }

    // Wall letters, so the naming used in the controls means something in
    // space. They stand clear of the footprint and carry a plaster chip behind
    // them, so a letter for a wall facing away from the camera still reads as a
    // label rather than as something drawn on the near wall.
    const out = Math.max(0.45, diagonal * 0.11);
    const letterAt = {
      WALL_A: toThree(room, room.lx / 2, -out, 0),
      WALL_C: toThree(room, room.lx / 2, room.ly + out, 0),
      WALL_B: toThree(room, -out, room.ly / 2, 0),
      WALL_D: toThree(room, room.lx + out, room.ly / 2, 0),
    };
    for (const [wall, pos] of Object.entries(letterAt)) {
      const sprite = makeLetterSprite(wall.slice(-1));
      sprite.position.copy(pos);
      sprite.scale.setScalar(diagonal * 0.08);
      labelGroup.add(sprite);
    }
  }

  function makeLetterSprite(letter) {
    const size = 64;
    const cv = document.createElement('canvas');
    cv.width = size; cv.height = size;
    const ctx = cv.getContext('2d');
    ctx.fillStyle = PLASTER;
    ctx.beginPath();
    ctx.arc(size / 2, size / 2, 22, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = GRAPHITE;
    ctx.font = '600 30px "IBM Plex Mono", monospace';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(letter, size / 2, size / 2 + 2);
    const tex = new THREE.CanvasTexture(cv);
    tex.colorSpace = THREE.SRGBColorSpace;
    return new THREE.Sprite(new THREE.SpriteMaterial({
      map: tex, transparent: true, depthTest: false,
    }));
  }

  // Openings are drawn in graphite, not in a pressure hue, because they are
  // material and not field. The rectangle comes from the response's placements
  // array whenever one exists, so the picture is the geometry the core resolved.
  function buildApertures(room, placements) {
    clearGroup(apertureGroup);
    for (const p of placements || []) {
      const plane = WALL_PLANE[p.onWall];
      if (!plane) continue;
      const corners = apertureCorners(room, p, plane);
      if (!corners) continue;

      const geom = new THREE.BufferGeometry();
      const pos = new Float32Array(4 * 3);
      corners.forEach((v, i) => { pos[i * 3] = v.x; pos[i * 3 + 1] = v.y; pos[i * 3 + 2] = v.z; });
      geom.setAttribute('position', new THREE.BufferAttribute(pos, 3));
      geom.setAttribute('uv', new THREE.BufferAttribute(new Float32Array([0, 0, 1, 0, 1, 1, 0, 1]), 2));
      geom.setIndex([0, 1, 2, 0, 2, 3]);

      const tex = apertureTexture(p);
      apertureGroup.add(new THREE.Mesh(geom, new THREE.MeshBasicMaterial({
        map: tex, transparent: true, side: THREE.DoubleSide, depthWrite: false,
      })));
    }
  }

  function apertureCorners(room, p, plane) {
    const w = p.widthM;
    const h = p.heightM;
    const z0 = p.sillM;
    const z1 = p.sillM + h;
    const a = p.offsetM;
    const b = p.offsetM + w;
    if (!(w > 0 && h > 0)) return null;

    // Nudged a few millimetres clear of the wall plane so the fill and the
    // wireframe never fight over the same depth.
    const eps = 0.004;
    if (plane.axis === 'y') {
      const y = plane.at === 0 ? -eps : room.ly + eps;
      return [
        toThree(room, a, y, z0), toThree(room, b, y, z0),
        toThree(room, b, y, z1), toThree(room, a, y, z1),
      ];
    }
    const x = plane.at === 0 ? -eps : room.lx + eps;
    return [
      toThree(room, x, a, z0), toThree(room, x, b, z0),
      toThree(room, x, b, z1), toThree(room, x, a, z1),
    ];
  }

  // Door: graphite at 14% with a fine outline. Window: 45° cross-hatch with the
  // same outline. Drawn into a texture sized in world units, so the hatch pitch
  // is constant in metres rather than stretching with the opening.
  function apertureTexture(p) {
    const px = 180;
    const cv = document.createElement('canvas');
    cv.width = Math.max(8, Math.round(p.widthM * px));
    cv.height = Math.max(8, Math.round(p.heightM * px));
    const ctx = cv.getContext('2d');
    ctx.clearRect(0, 0, cv.width, cv.height);

    if (p.kind === 'DOOR') {
      ctx.fillStyle = 'rgba(23,29,30,0.14)';
      ctx.fillRect(0, 0, cv.width, cv.height);
    } else {
      ctx.strokeStyle = 'rgba(23,29,30,0.30)';
      ctx.lineWidth = 1;
      const pitch = 12;
      for (let i = -cv.height; i < cv.width + cv.height; i += pitch) {
        ctx.beginPath(); ctx.moveTo(i, 0); ctx.lineTo(i + cv.height, cv.height); ctx.stroke();
        ctx.beginPath(); ctx.moveTo(i, cv.height); ctx.lineTo(i + cv.height, 0); ctx.stroke();
      }
    }
    ctx.strokeStyle = GRAPHITE;
    ctx.lineWidth = 3;
    ctx.strokeRect(1.5, 1.5, cv.width - 3, cv.height - 3);

    const tex = new THREE.CanvasTexture(cv);
    tex.colorSpace = THREE.SRGBColorSpace;
    // The texture is drawn top-down; the quad's v runs bottom-up.
    tex.flipY = true;
    return tex;
  }

  // The dashed silhouette of a bracketed partner's nodal planes: the two modes
  // are heard as one peak, so the second one's geometry belongs on screen too.
  function buildNodalOutline(room, partner) {
    clearGroup(nodalGroup);
    if (!partner) return;

    const planes = [];
    for (let k = 0; k < partner.nx && planes.length < 12; k++) {
      planes.push({ axis: 'x', at: (room.lx * (2 * k + 1)) / (2 * partner.nx) });
    }
    for (let k = 0; k < partner.ny && planes.length < 12; k++) {
      planes.push({ axis: 'y', at: (room.ly * (2 * k + 1)) / (2 * partner.ny) });
    }
    for (let k = 0; k < partner.nz && planes.length < 12; k++) {
      planes.push({ axis: 'z', at: (room.lz * (2 * k + 1)) / (2 * partner.nz) });
    }
    if (!planes.length) return;

    const pts = [];
    for (const pl of planes) {
      let quad;
      if (pl.axis === 'x') {
        quad = [[pl.at, 0, 0], [pl.at, room.ly, 0], [pl.at, room.ly, room.lz], [pl.at, 0, room.lz]];
      } else if (pl.axis === 'y') {
        quad = [[0, pl.at, 0], [room.lx, pl.at, 0], [room.lx, pl.at, room.lz], [0, pl.at, room.lz]];
      } else {
        quad = [[0, 0, pl.at], [room.lx, 0, pl.at], [room.lx, room.ly, pl.at], [0, room.ly, pl.at]];
      }
      for (let i = 0; i < 4; i++) {
        const a = quad[i];
        const b = quad[(i + 1) % 4];
        pts.push(toThree(room, a[0], a[1], a[2]), toThree(room, b[0], b[1], b[2]));
      }
    }
    const geom = new THREE.BufferGeometry().setFromPoints(pts);
    const line = new THREE.LineSegments(geom, new THREE.LineDashedMaterial({
      color: new THREE.Color(GRAPHITE), transparent: true, opacity: 0.45,
      dashSize: 0.09, gapSize: 0.07,
    }));
    line.computeLineDistances();
    nodalGroup.add(line);
  }

  // ── The lattice ──────────────────────────────────────────────────────────

  function buildLattice(room, mode, forceRebuild) {
    const shape = latticeShape(room);
    const rebuildGeometry =
      forceRebuild || !points || !state.shape || state.shape.count !== shape.count;

    const amps = new Float32Array(shape.count);
    let positions = rebuildGeometry ? new Float32Array(shape.count * 3) : null;

    let i = 0;
    const v = new THREE.Vector3();
    for (let iz = 0; iz < shape.nz; iz++) {
      const z = (room.lz * iz) / (shape.nz - 1);
      const cz = Math.cos((mode.nz * Math.PI * z) / room.lz);
      for (let iy = 0; iy < shape.ny; iy++) {
        const y = (room.ly * iy) / (shape.ny - 1);
        const cy = Math.cos((mode.ny * Math.PI * y) / room.ly);
        for (let ix = 0; ix < shape.nx; ix++) {
          const x = (room.lx * ix) / (shape.nx - 1);
          amps[i] = Math.cos((mode.nx * Math.PI * x) / room.lx) * cy * cz;
          if (positions) {
            toThree(room, x, y, z, v);
            positions[i * 3] = v.x; positions[i * 3 + 1] = v.y; positions[i * 3 + 2] = v.z;
          }
          i++;
        }
      }
    }

    if (rebuildGeometry) {
      if (points) {
        scene.remove(points);
        points.geometry.dispose();
        points = null;
      }
      const geom = new THREE.BufferGeometry();
      geom.setAttribute('position', new THREE.BufferAttribute(positions, 3));
      geom.setAttribute('amp', new THREE.BufferAttribute(new Float32Array(amps), 1));
      points = new THREE.Points(geom, pointMaterial);
      points.frustumCulled = false;
      scene.add(points);
      state.ampsFrom = null;
    } else {
      // Same grid, new mode: cross-dissolve the old amplitudes into the new.
      state.ampsFrom = Float32Array.from(points.geometry.getAttribute('amp').array);
    }

    state.shape = shape;
    state.ampsTo = amps;
    state.dissolveStart = performance.now();
    if (!state.ampsFrom) writeAmps(amps);
  }

  function writeAmps(source) {
    if (!points) return;
    const attr = points.geometry.getAttribute('amp');
    attr.array.set(source);
    attr.needsUpdate = true;
  }

  function stepDissolve(now) {
    if (!state.ampsFrom || !points) return;
    const t = (now - state.dissolveStart) / (DISSOLVE_S * 1000);
    if (state.reducedMotion || t >= 1) {
      writeAmps(state.ampsTo);
      state.ampsFrom = null;
      return;
    }
    const k = 1 - Math.pow(1 - t, 3);
    const attr = points.geometry.getAttribute('amp');
    const out = attr.array;
    for (let i = 0; i < out.length; i++) {
      out[i] = state.ampsFrom[i] + (state.ampsTo[i] - state.ampsFrom[i]) * k;
    }
    attr.needsUpdate = true;
  }

  // ── Camera ───────────────────────────────────────────────────────────────

  function frameRoom(room, { animate = true } = {}) {
    const diagonal = Math.hypot(room.lx, room.ly, room.lz);
    const radius = diagonal / 2;
    const vFov = THREE.MathUtils.degToRad(FOV_DEG);
    const aspect = camera.aspect || 1;
    const hFov = 2 * Math.atan(Math.tan(vFov / 2) * aspect);
    const fitFov = Math.min(vFov, hFov);
    const distance = (radius / Math.sin(fitFov / 2)) * 1.12; // 12% margin

    controls.minDistance = 0.6 * diagonal;
    controls.maxDistance = 3 * diagonal;

    const azim = THREE.MathUtils.degToRad(38);
    const elev = THREE.MathUtils.degToRad(22);
    const d = THREE.MathUtils.clamp(distance, controls.minDistance, controls.maxDistance);
    const target = new THREE.Vector3(0, 0, 0);
    const to = new THREE.Vector3(
      d * Math.cos(elev) * Math.sin(azim),
      d * Math.sin(elev),
      d * Math.cos(elev) * Math.cos(azim),
    );

    if (!animate || state.reducedMotion) {
      camera.position.copy(to);
      controls.target.copy(target);
      controls.update();
      return;
    }
    const from = camera.position.clone();
    const start = performance.now();
    const tick = () => {
      const t = Math.min(1, (performance.now() - start) / 400);
      const k = 1 - Math.pow(1 - t, 3);
      camera.position.lerpVectors(from, to, k);
      controls.update();
      if (t < 1) requestAnimationFrame(tick);
    };
    tick();
  }

  // ── Loop ─────────────────────────────────────────────────────────────────

  function resize() {
    const rect = canvas.getBoundingClientRect();
    const w = Math.max(1, Math.round(rect.width));
    const h = Math.max(1, Math.round(rect.height));
    renderer.setSize(w, h, false);
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
    const buffer = renderer.getDrawingBufferSize(new THREE.Vector2());
    uniforms.uScale.value = (buffer.y / 2) / Math.tan(THREE.MathUtils.degToRad(FOV_DEG) / 2);
    render();
  }

  function render() {
    controls.update();
    renderer.render(scene, camera);
  }

  function envelopeAt(tSeconds) {
    if (!state.tauS || !state.mode) return 1;
    // Slow time: one second of screen time is two cycles of the selected mode,
    // so the slowdown factor is S = f/2 and the decay is stretched by exactly
    // the same factor. The number of rings before silence is therefore
    // physically exact; only the clock is stretched.
    const S = state.mode.freqHz / 2;
    const tauDisplay = state.tauS * S;
    // THE PRESSURE ENVELOPE DECAYS IN 2τ, NOT τ. tauS is the ENERGY time
    // constant: E(t) = E₀·e^(−t/τ). Pressure is the square root of energy, so
    // its envelope is e^(−t/(2τ)) (ADR 0017). Using τ here would make every
    // room look exactly twice as dead as it is — for the untreated reference
    // room, 179 ms instead of the true 358 ms.
    return Math.exp(-tSeconds / (2 * tauDisplay));
  }

  function frame() {
    state.frameHandle = 0;
    if (state.disposed) return;
    const now = performance.now();
    stepDissolve(now);

    if (state.playing && !state.reducedMotion) {
      const elapsed = (now - state.clockStart) / 1000;
      const cycle = STRIKE_S + GAP_S;
      const t = elapsed % cycle;
      if (t > STRIKE_S) {
        // The visible gap before the re-strike, so the loop restart does not
        // read as the animation glitching.
        uniforms.uPhase.value = 1;
        uniforms.uEnv.value = 0;
      } else {
        uniforms.uPhase.value = Math.cos(2 * Math.PI * 2 * t);
        uniforms.uEnv.value = envelopeAt(t);
      }
    }

    render();
    if (state.running) state.frameHandle = requestAnimationFrame(frame);
  }

  function start() {
    if (state.running || state.disposed) return;
    state.running = true;
    if (!state.frameHandle) state.frameHandle = requestAnimationFrame(frame);
  }

  function stop() {
    state.running = false;
    if (state.frameHandle) cancelAnimationFrame(state.frameHandle);
    state.frameHandle = 0;
  }

  function refreshRunning() {
    // Under reduced motion a paused stage needs no loop at all: it holds one
    // frame, and orbiting repaints through the controls' own change event.
    const idle = state.reducedMotion && !state.playing;
    const wants = state.onScreen && !document.hidden && !state.disposed && !idle;
    if (wants) start(); else stop();
  }

  // Orbiting while the loop is stopped still has to repaint. It must not go
  // through render(), because render() calls controls.update(), which dispatches
  // 'change' again — that is an infinite recursion, and it is silent until the
  // stack blows.
  let pendingRender = 0;
  function scheduleRender() {
    if (state.running || pendingRender) return;
    pendingRender = requestAnimationFrame(() => {
      pendingRender = 0;
      if (!state.disposed) renderer.render(scene, camera);
    });
  }
  controls.addEventListener('change', scheduleRender);

  function strike() {
    state.clockStart = performance.now();
    uniforms.uPhase.value = 1;
    uniforms.uEnv.value = 1;
    if (state.reducedMotion) render();
    else refreshRunning();
  }

  const resizeObserver = new ResizeObserver(resize);
  resizeObserver.observe(canvas);

  const intersectionObserver = new IntersectionObserver((entries) => {
    state.onScreen = entries.some((e) => e.isIntersecting);
    refreshRunning();
  }, { threshold: 0 });
  intersectionObserver.observe(canvas);

  const onVisibility = () => refreshRunning();
  document.addEventListener('visibilitychange', onVisibility);

  canvas.addEventListener('dblclick', () => {
    if (state.room) frameRoom(state.room);
  });

  resize();

  // ── Public surface ───────────────────────────────────────────────────────

  return {
    /** Rebuild the shell, the openings and the lattice. */
    setScene({ room, placements, mode, tauS, partner, reframe }) {
      const roomChanged =
        !state.room ||
        state.room.lx !== room.lx || state.room.ly !== room.ly || state.room.lz !== room.lz;

      if (roomChanged) {
        buildShell(room);
      }
      buildApertures(room, placements);
      buildNodalOutline(room, partner);

      const modeChanged =
        !state.mode || !mode ||
        state.mode.nx !== mode.nx || state.mode.ny !== mode.ny || state.mode.nz !== mode.nz;

      state.room = { ...room };
      state.tauS = tauS;
      state.partner = partner;

      if (mode) {
        state.mode = mode;
        if (roomChanged || modeChanged) {
          buildLattice(room, mode, roomChanged);
          strike();
        }
      } else if (points) {
        scene.remove(points);
        points.geometry.dispose();
        points = null;
        state.shape = null;
        state.mode = null;
      }

      if (roomChanged || reframe) {
        // The very first framing has no previous camera to move from.
        frameRoom(room, { animate: state.framedOnce });
        state.framedOnce = true;
      }
      resize();
      refreshRunning();
    },

    strike,
    resetView() { if (state.room) frameRoom(state.room); },

    setPlaying(playing) {
      state.playing = playing;
      if (playing) strike();
      else render();
    },
    isPlaying() { return state.playing; },

    setReducedMotion(reduced) {
      state.reducedMotion = reduced;
      controls.enableDamping = !reduced;
      if (reduced) {
        // One static frame at t = 0: peak compression, full amplitude.
        uniforms.uPhase.value = 1;
        uniforms.uEnv.value = 1;
        state.playing = false;
      } else {
        state.playing = true;
      }
      refreshRunning();
      render();
    },

    /** Run a single strike even under reduced motion — user-initiated motion. */
    playOnce() {
      const wasReduced = state.reducedMotion;
      state.reducedMotion = false;
      state.playing = true;
      strike();
      window.setTimeout(() => {
        state.reducedMotion = wasReduced;
        if (wasReduced) {
          state.playing = false;
          uniforms.uPhase.value = 1;
          uniforms.uEnv.value = 1;
          refreshRunning();
          render();
        }
      }, STRIKE_S * 1000);
    },

    dispose() {
      state.disposed = true;
      stop();
      if (pendingRender) cancelAnimationFrame(pendingRender);
      resizeObserver.disconnect();
      intersectionObserver.disconnect();
      document.removeEventListener('visibilitychange', onVisibility);
      controls.dispose();
      renderer.dispose();
    },
  };
}
