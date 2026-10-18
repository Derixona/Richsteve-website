/*
 * RCCU login scene.
 *
 * A small, hand-built 3D schoolboy: low-poly geometry, real joints, a walk
 * cycle and a schoolbag with a hinged flap. There is no rigged GLB in this
 * repository, so the character is assembled here from primitives instead of
 * being sold as an imported model. Everything is geometry -- the walk is a
 * joint animation, not a translated picture.
 *
 * The scene is decorative. The login form is ordinary HTML and works whether
 * this file loads, fails, or is never requested. The module only adds:
 *   - the canvas scene,
 *   - the class names the stylesheet uses to settle the panel,
 *   - the projected bag position the panel emerges from.
 *
 * Three.js is vendored under /static/assets/vendor/ (MIT, see its header).
 */

import * as THREE from "/static/assets/vendor/three.module.min.js";

const root = document.documentElement;
const canvas = document.getElementById("loginScene");
const panel = document.getElementById("loginForm");
const skipButton = document.getElementById("skipAnimation");

if (!canvas || !panel) {
  root.classList.add("no-scene");
} else {
  start();
}

function start() {
  const reduceMotion = window.matchMedia(
    "(prefers-reduced-motion: reduce)",
  ).matches;

  let renderer;
  try {
    renderer = new THREE.WebGLRenderer({
      canvas,
      antialias: true,
      alpha: true,
      powerPreference: "high-performance",
    });
    if (!renderer.getContext()) throw new Error("no webgl context");
  } catch (error) {
    root.classList.add("no-scene");
    return;
  }

  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.08;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;

  const scene = new THREE.Scene();
  scene.fog = new THREE.FogExp2(0x001c39, 0.028);

  const camera = new THREE.PerspectiveCamera(32, 1, 0.1, 60);
  camera.position.set(0.25, 1.72, 7.15);

  // --- lights ------------------------------------------------------------
  const hemi = new THREE.HemisphereLight(0xbcd6ff, 0x061426, 2.0);
  scene.add(hemi);

  const key = new THREE.DirectionalLight(0xffefcf, 3.0);
  key.position.set(3.6, 6.2, 4.4);
  key.castShadow = true;
  key.shadow.mapSize.set(1024, 1024);
  key.shadow.camera.near = 1;
  key.shadow.camera.far = 16;
  key.shadow.camera.left = -4;
  key.shadow.camera.right = 4;
  key.shadow.camera.top = 5;
  key.shadow.camera.bottom = -2;
  key.shadow.radius = 3;
  key.shadow.bias = -0.0008;
  scene.add(key);

  const rim = new THREE.DirectionalLight(0x6fa6ff, 2.4);
  rim.position.set(-4.5, 3.4, -2.6);
  scene.add(rim);

  const goldFill = new THREE.PointLight(0xffc94a, 8, 7, 2);
  goldFill.position.set(-1.4, 1.5, 2.0);
  scene.add(goldFill);

  // --- ground ------------------------------------------------------------
  const shadowCatcher = new THREE.Mesh(
    new THREE.PlaneGeometry(24, 24),
    new THREE.ShadowMaterial({ color: 0x00060f, opacity: 0.4 }),
  );
  shadowCatcher.rotation.x = -Math.PI / 2;
  shadowCatcher.receiveShadow = true;
  scene.add(shadowCatcher);

  const pool = new THREE.Mesh(
    new THREE.CircleGeometry(2.5, 64),
    new THREE.MeshBasicMaterial({
      color: 0xffd76a,
      transparent: true,
      opacity: 0.07,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    }),
  );
  pool.rotation.x = -Math.PI / 2;
  pool.position.set(-1.2, 0.006, 0.4);
  scene.add(pool);

  const ring = new THREE.Mesh(
    new THREE.RingGeometry(1.25, 1.27, 64),
    new THREE.MeshBasicMaterial({
      color: 0xfed65b,
      transparent: true,
      opacity: 0.22,
      side: THREE.DoubleSide,
      depthWrite: false,
    }),
  );
  ring.rotation.x = -Math.PI / 2;
  ring.position.set(-1.2, 0.008, 0.4);
  scene.add(ring);

  // --- materials ---------------------------------------------------------
  function standard(color, roughness, metalness) {
    return new THREE.MeshStandardMaterial({
      color,
      roughness: roughness === undefined ? 0.62 : roughness,
      metalness: metalness || 0,
    });
  }

  const materials = {
    skin: standard(0x7c4a2d, 0.64),
    skinShade: standard(0x693c22, 0.7),
    bagLining: standard(0xd8a92c, 0.42, 0.25),
    shirt: standard(0xf3f6fc, 0.84),
    shirtShade: standard(0xdfe6f2, 0.86),
    uniform: standard(0x0f2a4e, 0.7),
    uniformDark: standard(0x0a1d36, 0.72),
    bag: standard(0x0e315e, 0.54),
    bagDark: standard(0x081f3d, 0.58),
    gold: standard(0xe9bb43, 0.34, 0.35),
    goldBright: standard(0xffd76a, 0.28, 0.45),
    white: standard(0xffffff, 0.85),
    sock: standard(0xe9eff8, 0.9),
    shoe: standard(0x101822, 0.42),
    hair: standard(0x17100c, 0.78),
    eye: standard(0x171310, 0.38),
    eyeWhite: standard(0xf7f3ea, 0.5),
    mouth: standard(0x7b3f30, 0.7),
  };

  const glowMaterial = new THREE.MeshBasicMaterial({
    color: 0xffdf8a,
    transparent: true,
    opacity: 0,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });

  // --- geometry helpers --------------------------------------------------
  function piece(geometry, material, position) {
    const object = new THREE.Mesh(geometry, material);
    if (position) object.position.set(position[0], position[1], position[2]);
    object.castShadow = true;
    return object;
  }

  function capsule(radius, length, material) {
    return piece(
      new THREE.CapsuleGeometry(radius, length, 4, 14),
      material,
      [0, 0, 0],
    );
  }

  function box(width, height, depth, material) {
    return piece(new THREE.BoxGeometry(width, height, depth), material, [
      0, 0, 0,
    ]);
  }

  function sphere(radius, material, widthSegments, heightSegments) {
    return piece(
      new THREE.SphereGeometry(
        radius,
        widthSegments || 18,
        heightSegments || 14,
      ),
      material,
      [0, 0, 0],
    );
  }

  // --- the schoolboy -----------------------------------------------------
  //
  // Local axes: +y up, +z the direction he faces. The root turns him to walk
  // along +x, then back toward the camera.
  const boy = new THREE.Group();
  boy.position.set(-6.4, 0, 0);
  scene.add(boy);

  const body = new THREE.Group();
  boy.add(body);

  const hips = new THREE.Group();
  hips.position.y = 1.16;
  body.add(hips);

  const pelvis = sphere(1, materials.uniform);
  pelvis.scale.set(0.235, 0.17, 0.172);
  pelvis.position.set(0, 0.01, 0);
  hips.add(pelvis);

  const belt = piece(
    new THREE.TorusGeometry(0.2, 0.018, 8, 24),
    materials.uniformDark,
    [0, 0.08, 0],
  );
  belt.rotation.x = Math.PI / 2;
  belt.scale.set(1.1, 0.85, 1);
  hips.add(belt);

  const torso = new THREE.Group();
  torso.position.y = 0.06;
  hips.add(torso);

  const shirt = capsule(0.238, 0.55, materials.shirt);
  shirt.position.y = 0.36;
  shirt.scale.set(1.09, 1, 0.9);
  torso.add(shirt);

  // A soft side panel keeps the shirt from reading as a single white capsule.
  const shirtSide = capsule(0.185, 0.4, materials.shirtShade);
  shirtSide.position.set(0.15, 0.34, -0.05);
  shirtSide.scale.set(0.6, 1, 0.72);
  torso.add(shirtSide);

  const collarLeft = box(0.13, 0.045, 0.03, materials.white);
  collarLeft.position.set(-0.078, 0.755, 0.196);
  collarLeft.rotation.z = 0.52;
  torso.add(collarLeft);

  const collarRight = collarLeft.clone();
  collarRight.position.x = 0.078;
  collarRight.rotation.z = -0.52;
  torso.add(collarRight);

  const tieKnot = box(0.072, 0.058, 0.026, materials.uniform);
  tieKnot.position.set(0, 0.71, 0.224);
  torso.add(tieKnot);

  const tie = box(0.084, 0.29, 0.018, materials.uniform);
  tie.position.set(0, 0.545, 0.231);
  tie.rotation.x = -0.04;
  torso.add(tie);

  for (let stripe = 0; stripe < 3; stripe += 1) {
    const band = box(0.088, 0.023, 0.02, materials.gold);
    band.position.set(0, 0.635 - stripe * 0.078, 0.242);
    band.rotation.z = 0.5;
    band.scale.x = 0.92;
    torso.add(band);
  }

  const pocket = box(0.085, 0.06, 0.012, materials.shirtShade);
  pocket.position.set(-0.12, 0.53, 0.213);
  torso.add(pocket);

  const neck = capsule(0.068, 0.06, materials.skin);
  neck.position.y = 0.855;
  torso.add(neck);

  const head = new THREE.Group();
  head.position.y = 0.95;
  torso.add(head);

  const skull = sphere(0.225, materials.skin, 30, 24);
  skull.scale.set(0.97, 1.08, 0.96);
  skull.position.y = 0.06;
  head.add(skull);

  const jaw = sphere(0.16, materials.skin, 20, 16);
  jaw.scale.set(0.9, 0.78, 0.9);
  jaw.position.set(0, -0.06, 0.035);
  head.add(jaw);

  const hair = piece(
    new THREE.SphereGeometry(0.236, 30, 20, 0, Math.PI * 2, 0, Math.PI * 0.53),
    materials.hair,
    [0, 0.095, 0],
  );
  hair.scale.set(1.0, 1.06, 0.99);
  head.add(hair);

  // Short, tight crop at the temples.
  [-1, 1].forEach(function (side) {
    const temple = sphere(0.075, materials.hair, 12, 10);
    temple.scale.set(0.55, 0.85, 0.7);
    temple.position.set(side * 0.195, 0.115, -0.01);
    head.add(temple);
  });

  const earLeft = sphere(0.048, materials.skin, 12, 10);
  earLeft.scale.set(0.5, 1, 0.72);
  earLeft.position.set(-0.222, 0.02, 0.0);
  head.add(earLeft);
  const earRight = earLeft.clone();
  earRight.position.x = 0.222;
  head.add(earRight);

  function eye(side) {
    const white = sphere(0.041, materials.eyeWhite, 14, 12);
    white.scale.set(1, 0.6, 0.4);
    white.position.set(side * 0.083, 0.071, 0.198);
    head.add(white);

    const iris = sphere(0.019, materials.eye, 12, 12);
    iris.scale.set(1, 1, 0.65);
    iris.position.set(side * 0.083, 0.07, 0.224);
    head.add(iris);

    const glint = sphere(0.005, materials.white, 8, 8);
    glint.position.set(side * 0.078, 0.079, 0.237);
    head.add(glint);

    const brow = box(0.068, 0.013, 0.012, materials.hair);
    brow.position.set(side * 0.084, 0.127, 0.209);
    brow.rotation.z = side * -0.12;
    head.add(brow);
  }
  eye(-1);
  eye(1);

  const nose = sphere(0.032, materials.skinShade, 12, 10);
  nose.scale.set(0.85, 1.15, 0.9);
  nose.position.set(0, -0.012, 0.222);
  head.add(nose);

  const smile = piece(
    new THREE.TorusGeometry(0.056, 0.0095, 8, 24, Math.PI * 0.78),
    materials.mouth,
    [0, -0.052, 0.205],
  );
  smile.rotation.z = Math.PI + (Math.PI - Math.PI * 0.78) / 2;
  head.add(smile);

  // Arms ---------------------------------------------------------------
  function buildArm(side) {
    const shoulder = new THREE.Group();
    shoulder.position.set(side * 0.302, 0.7, 0);
    shoulder.rotation.z = side * 0.09;
    torso.add(shoulder);

    const sleeve = piece(
      new THREE.CylinderGeometry(0.099, 0.086, 0.2, 16),
      materials.shirt,
      [0, -0.075, 0],
    );
    shoulder.add(sleeve);

    const upper = capsule(0.062, 0.2, materials.skin);
    upper.position.y = -0.28;
    shoulder.add(upper);

    const elbow = new THREE.Group();
    elbow.position.y = -0.43;
    shoulder.add(elbow);

    const forearm = capsule(0.056, 0.2, materials.skin);
    forearm.position.y = -0.17;
    elbow.add(forearm);

    const hand = sphere(0.07, materials.skin, 14, 12);
    hand.scale.set(0.82, 1.12, 0.72);
    hand.position.y = -0.36;
    elbow.add(hand);

    return { shoulder, elbow, hand };
  }
  const armLeft = buildArm(-1);
  const armRight = buildArm(1);

  // Legs ---------------------------------------------------------------
  function buildLeg(side) {
    const hip = new THREE.Group();
    hip.position.set(side * 0.116, 0, 0);
    hips.add(hip);

    const shortLeg = piece(
      new THREE.CylinderGeometry(0.11, 0.094, 0.29, 16),
      materials.uniform,
      [0, -0.135, 0],
    );
    hip.add(shortLeg);

    const thigh = capsule(0.08, 0.3, materials.skin);
    thigh.position.y = -0.3;
    hip.add(thigh);

    const knee = new THREE.Group();
    knee.position.y = -0.52;
    hip.add(knee);

    const shin = capsule(0.066, 0.36, materials.skin);
    shin.position.y = -0.25;
    knee.add(shin);

    const sock = piece(
      new THREE.CylinderGeometry(0.071, 0.064, 0.1, 14),
      materials.sock,
      [0, -0.415, 0],
    );
    knee.add(sock);

    const foot = new THREE.Group();
    foot.position.y = -0.52;
    knee.add(foot);

    const shoe = box(0.155, 0.082, 0.29, materials.shoe);
    shoe.position.set(0, -0.038, 0.06);
    foot.add(shoe);

    const toe = sphere(0.076, materials.shoe, 14, 10);
    toe.scale.set(0.95, 0.52, 1.15);
    toe.position.set(0, -0.047, 0.19);
    foot.add(toe);

    const sole = box(0.162, 0.022, 0.305, materials.white);
    sole.position.set(0, -0.077, 0.062);
    foot.add(sole);

    return { hip, knee, foot };
  }
  const legLeft = buildLeg(-1);
  const legRight = buildLeg(1);

  // The schoolbag ------------------------------------------------------
  // Carried at his left side, then lifted in front so the flap can open.
  const bag = new THREE.Group();
  bag.position.set(-0.5, 1.08, 0.06);
  bag.rotation.y = 0.1;
  boy.add(bag);

  const bagShell = box(0.5, 0.4, 0.21, materials.bag);
  bagShell.position.y = -0.18;
  bag.add(bagShell);

  const bagPocket = box(0.38, 0.22, 0.055, materials.bagDark);
  bagPocket.position.set(0, -0.23, 0.13);
  bag.add(bagPocket);

  const bagEdge = box(0.51, 0.025, 0.22, materials.gold);
  bagEdge.position.set(0, -0.365, 0);
  bagEdge.scale.x = 0.98;
  bag.add(bagEdge);

  const handle = piece(
    new THREE.TorusGeometry(0.1, 0.017, 8, 18, Math.PI),
    materials.bagDark,
    [0, 0.035, 0],
  );
  handle.rotation.x = 0.1;
  bag.add(handle);

  const flapPivot = new THREE.Group();
  flapPivot.position.set(0, 0.025, 0.108);
  bag.add(flapPivot);

  const flap = box(0.515, 0.29, 0.045, materials.bag);
  flap.position.set(0, -0.142, 0.006);
  flapPivot.add(flap);

  const flapTrim = box(0.45, 0.022, 0.05, materials.gold);
  flapTrim.position.set(0, -0.264, 0.022);
  flapPivot.add(flapTrim);

  const flapLining = box(0.47, 0.255, 0.012, materials.bagLining);
  flapLining.position.set(0, -0.142, -0.022);
  flapPivot.add(flapLining);

  const clasp = box(0.06, 0.05, 0.03, materials.goldBright);
  clasp.position.set(0, -0.245, 0.036);
  flapPivot.add(clasp);

  const strapLeft = box(0.026, 0.2, 0.016, materials.gold);
  strapLeft.position.set(-0.11, -0.23, 0.162);
  bag.add(strapLeft);

  const strapRight = strapLeft.clone();
  strapRight.position.x = 0.11;
  bag.add(strapRight);

  const badge = piece(
    new THREE.CylinderGeometry(0.032, 0.032, 0.008, 18),
    materials.gold,
    [-0.095, 0.645, 0.214],
  );
  badge.rotation.x = Math.PI / 2;
  torso.add(badge);

  const bagInner = box(0.44, 0.03, 0.17, materials.bagDark);
  bagInner.position.set(0, 0.012, 0);
  bag.add(bagInner);

  const bagRim = box(0.48, 0.018, 0.018, materials.gold);
  bagRim.position.set(0, 0.026, 0.1);
  bag.add(bagRim);

  const bagGlow = new THREE.Mesh(
    new THREE.PlaneGeometry(0.42, 0.17),
    glowMaterial,
  );
  bagGlow.rotation.x = -Math.PI / 2;
  bagGlow.position.set(0, 0.035, 0);
  bag.add(bagGlow);

  const bagLight = new THREE.PointLight(0xffcf5f, 0, 1.6, 2);
  bagLight.position.set(0, 0.09, 0.02);
  bag.add(bagLight);

  // A sparse arc of motes that only appears while the bag is open.
  const motes = new THREE.Group();
  motes.position.set(0, 0.06, 0);
  bag.add(motes);
  const moteGeometry = new THREE.SphereGeometry(0.012, 6, 6);
  const moteMaterial = new THREE.MeshBasicMaterial({
    color: 0xffe19a,
    transparent: true,
    opacity: 0,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  for (let index = 0; index < 9; index += 1) {
    const mote = new THREE.Mesh(moteGeometry, moteMaterial);
    const angle = (index / 9) * Math.PI * 2;
    mote.userData.angle = angle;
    mote.userData.radius = 0.1 + (index % 3) * 0.045;
    mote.userData.speed = 0.45 + (index % 4) * 0.13;
    mote.scale.setScalar(0.5 + (index % 3) * 0.28);
    motes.add(mote);
  }

  // --- framing -----------------------------------------------------------
  let finalX = -1.5;
  let visibleWidth = 6.4;

  function frameScene() {
    const rect = canvas.getBoundingClientRect();
    const width = Math.max(1, rect.width);
    const height = Math.max(1, rect.height);

    renderer.setSize(width, height, false);
    camera.aspect = width / height;

    if (width < 700) {
      finalX = 0;
      camera.position.set(0, 1.82, 6.5);
      camera.lookAt(0, 1.31, 0);
      pool.position.x = 0;
      ring.position.x = 0;
    } else if (width < 1120) {
      finalX = -0.85;
      camera.position.set(0.1, 1.72, 7.6);
      camera.lookAt(0.05, 1.28, 0);
      pool.position.x = -0.7;
      ring.position.x = -0.7;
    } else {
      finalX = -1.3;
      camera.position.set(0.25, 1.72, 7.15);
      camera.lookAt(0.1, 1.26, 0);
      pool.position.x = -1.0;
      ring.position.x = -1.0;
    }

    camera.updateProjectionMatrix();
    lightTarget();
    renderOnce();
  }

  function lightTarget() {
    key.target.position.set(finalX + 0.4, 1.2, 0);
    key.target.updateMatrixWorld();
    scene.add(key.target);
  }

  // Where the open bag sits, projected onto the page. The stylesheet uses
  // these two numbers as the panel's starting point.
  const bagAnchor = new THREE.Object3D();
  scene.add(bagAnchor);
  bagAnchor.position.set(-0.5, 1.1, 0.4);

  function setPanelOrigin() {
    const rect = canvas.getBoundingClientRect();
    if (!rect.width || !rect.height) return;

    // offsetLeft/offsetTop, not getBoundingClientRect: the panel's entrance
    // animation has already applied its 0% transform (scaled down at the bag),
    // and a bounding rect would measure that transformed box. The offset chain
    // is the panel's settled layout position.
    let layoutX = 0;
    let layoutY = 0;
    let node = panel;
    while (node) {
      layoutX += node.offsetLeft;
      layoutY += node.offsetTop;
      node = node.offsetParent;
    }
    const centerX = layoutX + panel.offsetWidth / 2 + window.scrollX;
    const centerY = layoutY + panel.offsetHeight / 2 + window.scrollY;

    bagAnchor.position.set(finalX - 0.12, 1.22, 0.52);
    bagAnchor.updateMatrixWorld(true);

    const projected = bagAnchor
      .getWorldPosition(new THREE.Vector3())
      .project(camera);

    const pageX =
      rect.left + window.scrollX + ((projected.x + 1) / 2) * rect.width;
    const pageY =
      rect.top + window.scrollY + ((1 - projected.y) / 2) * rect.height;

    panel.style.setProperty("--emerge-x", Math.round(pageX - centerX) + "px");
    panel.style.setProperty("--emerge-y", Math.round(pageY - centerY) + "px");
  }

  // --- animation ---------------------------------------------------------
  const WALK_END = 1.12;
  const freezeParam = new URLSearchParams(window.location.search).get("sceneAt");
  const freezeAt =
    freezeParam === null ? null : Math.max(0, Number(freezeParam) || 0);
  let sequenceStart = 0;
  let animationTime = 0;
  let settled = false;
  let rafId = 0;
  let lastFrame = 0;

  const clamp = function (value) {
    return Math.min(1, Math.max(0, value));
  };
  const smooth = function (value) {
    const t = clamp(value);
    return t * t * (3 - 2 * t);
  };
  const lerp = function (from, to, amount) {
    return from + (to - from) * amount;
  };
  const easeOutCubic = function (value) {
    const t = 1 - clamp(value);
    return 1 - t * t * t;
  };

  function poseWalk(phase, amplitude) {
    const stride = Math.sin(phase);
    const opposite = Math.sin(phase + Math.PI);

    legLeft.hip.rotation.x = stride * 0.56 * amplitude;
    legRight.hip.rotation.x = opposite * 0.56 * amplitude;

    legLeft.knee.rotation.x =
      0.06 +
      Math.max(0, Math.sin(phase - 0.55)) * 0.95 * amplitude;
    legRight.knee.rotation.x =
      0.06 +
      Math.max(0, Math.sin(phase + Math.PI - 0.55)) * 0.95 * amplitude;

    legLeft.foot.rotation.x =
      -(legLeft.hip.rotation.x * 0.35 + legLeft.knee.rotation.x * 0.55) *
      amplitude;
    legRight.foot.rotation.x =
      -(legRight.hip.rotation.x * 0.35 + legRight.knee.rotation.x * 0.55) *
      amplitude;

    armLeft.shoulder.rotation.x = -stride * 0.5 * amplitude;
    armRight.shoulder.rotation.x = stride * 0.5 * amplitude;
    armLeft.shoulder.rotation.z = -0.09;
    armRight.shoulder.rotation.z = 0.09;
    armLeft.elbow.rotation.x = -0.14 - Math.max(0, -stride) * 0.16 * amplitude;
    armRight.elbow.rotation.x = -0.14 - Math.max(0, stride) * 0.16 * amplitude;

    body.position.y = Math.abs(Math.sin(phase)) * 0.035 * amplitude;
    torso.rotation.x = -0.045 * amplitude;
    torso.rotation.z = Math.sin(phase) * 0.025 * amplitude;
    head.rotation.x = 0.03 * amplitude;
    head.rotation.z = -Math.sin(phase) * 0.02 * amplitude;
    head.rotation.y = 0;

    bag.rotation.x = Math.sin(phase) * 0.1 * amplitude;
  }

  function poseArrival(openAmount, reachAmount, idleTime) {
    const breathe = Math.sin(idleTime * 1.5) * 0.007;

    body.position.y = breathe;
    torso.rotation.x = lerp(-0.02, -0.05, reachAmount);
    torso.rotation.z = 0;
    head.rotation.x = lerp(0.01, 0.13, reachAmount);
    head.rotation.y = lerp(0, 0.16, reachAmount);
    head.rotation.z = 0;

    bag.position.x = lerp(-0.5, -0.12, reachAmount);
    bag.position.y = lerp(1.08, 1.22, reachAmount) + breathe * 0.4;
    bag.position.z = lerp(0.06, 0.46, reachAmount);
    bag.rotation.y = lerp(0.1, 0.0, reachAmount);
    bag.rotation.x = 0;

    flapPivot.rotation.x = -openAmount * 2.15;

    armLeft.shoulder.rotation.x = lerp(-0.02, -0.2, reachAmount);
    armLeft.shoulder.rotation.z = lerp(-0.09, 0.34, reachAmount);
    armLeft.elbow.rotation.x = lerp(-0.14, -0.75, reachAmount);

    armRight.shoulder.rotation.x = lerp(-0.02, -0.22, reachAmount);
    armRight.shoulder.rotation.z = lerp(0.09, -0.26, reachAmount);
    armRight.elbow.rotation.x = lerp(-0.14, -0.72, reachAmount);

    legLeft.hip.rotation.x = 0;
    legRight.hip.rotation.x = 0;
    legLeft.knee.rotation.x = 0;
    legRight.knee.rotation.x = 0;
    legLeft.foot.rotation.x = 0;
    legRight.foot.rotation.x = 0;

    bagGlow.scale.setScalar(lerp(0.35, 1, openAmount));
    glowMaterial.opacity = openAmount * 0.4;
    bagLight.intensity = openAmount * 2.2;
    moteMaterial.opacity = openAmount * 0.75;
  }

  function update(t) {
    animationTime = t;

    if (t < WALK_END) {
      const walkProgress = easeOutCubic(t / WALK_END);
      const distance = (finalX + 6.4) * walkProgress;
      boy.position.x = -6.4 + distance;
      boy.rotation.y = Math.PI / 2;

      const gait = 1 - smooth((t - 0.94) / 0.24);
      poseWalk(distance * 4.7, gait);
    } else {
      boy.position.x = finalX;
      const turn = smooth((t - WALK_END) / 0.4);
      boy.rotation.y = lerp(Math.PI / 2, 0.1, turn);

      const reach = smooth((t - 1.0) / 0.42);
      const open = smooth((t - 1.2) / 0.4);
      poseArrival(open, reach, Math.max(0, t - 1.3));
    }

    if (t > 2.3 && !settled) settle();
  }

  function renderFrame(now) {
    rafId = requestAnimationFrame(renderFrame);
    if (document.hidden) return;
    if (now - lastFrame < 1000 / 60 - 2) return;
    lastFrame = now;
    if (!sequenceStart) sequenceStart = now;
    update((now - sequenceStart) / 1000);
    renderer.render(scene, camera);
  }

  function renderOnce() {
    renderer.render(scene, camera);
  }

  function settle() {
    if (settled) return;
    settled = true;
    root.classList.add("scene-settled");
    if (skipButton) skipButton.hidden = true;

    // Put the character in the finished pose even if the user skipped at the
    // very start, so the scene never freezes half-way through an action.
    boy.position.x = finalX;
    boy.rotation.y = 0.1;
    poseArrival(1, 1, 0);
    glowMaterial.opacity = 0.4;
    bagLight.intensity = 2.2;
    moteMaterial.opacity = 0.75;
    renderOnce();
  }

  // --- static / reduced-motion state ------------------------------------
  if (reduceMotion) {
    cancelAnimationFrame(rafId);
    boy.position.x = finalX;
    boy.rotation.y = 0.1;
    poseArrival(1, 1, 0);
    glowMaterial.opacity = 0.4;
    bagLight.intensity = 2.2;
    moteMaterial.opacity = 0.75;
    motes.children.forEach(function (mote, index) {
      const angle = mote.userData.angle;
      mote.position.set(
        Math.cos(angle) * mote.userData.radius,
        0.04 + (index % 4) * 0.05,
        Math.sin(angle) * mote.userData.radius,
      );
    });
    root.classList.add("scene-settled", "scene-static");
    if (skipButton) skipButton.hidden = true;
  } else if (freezeAt === null) {
    if (skipButton) {
      skipButton.hidden = false;
      skipButton.addEventListener("click", function () {
        settle();
        if (bagLight.intensity < 1) {
          poseArrival(1, 1, 0);
          glowMaterial.opacity = 0.4;
          bagLight.intensity = 2.2;
          moteMaterial.opacity = 0.75;
          renderOnce();
        }
      });
    }

    // Focusing the form at any point ends the intro immediately. Nobody has to
    // wait for a character to finish walking before they can type.
    panel.addEventListener(
      "focusin",
      function () {
        settle();
      },
      { once: true },
    );

    rafId = requestAnimationFrame(renderFrame);
  }

  // --- motes & final layout ---------------------------------------------
  const moteClock = { value: 0 };
  const originalUpdate = update;
  update = function (t) {
    originalUpdate(t);
    moteClock.value = t;
    if (t > 1.45) {
      motes.children.forEach(function (mote, index) {
        const angle =
          mote.userData.angle + (t - 1.45) * mote.userData.speed * 0.8;
        const lift = ((t - 1.45) * (0.35 + (index % 3) * 0.08)) % 0.32;
        mote.position.set(
          Math.cos(angle) * mote.userData.radius,
          0.04 + lift,
          Math.sin(angle) * mote.userData.radius,
        );
      });
    }
  };

  // --- lifecycle ---------------------------------------------------------
  const resizeObserver = new ResizeObserver(function () {
    frameScene();
    if (!reduceMotion) setPanelOrigin();
  });
  resizeObserver.observe(canvas);
  window.addEventListener("resize", function () {
    setPanelOrigin();
  });

  frameScene();
  setPanelOrigin();
  if (freezeAt !== null) {
    root.classList.add("scene-frozen");
    update(freezeAt);
    renderOnce();
  }
  root.classList.remove("no-scene");
  root.classList.add("scene-ready");

  // If the scene ever throws during a frame, remove the canvas rather than
  // leaving a broken rectangle over the page. The form is untouched.
  window.addEventListener(
    "error",
    function () {
      if (!root.classList.contains("scene-settled")) {
        root.classList.add("no-scene");
      }
    },
    { once: true },
  );

  window.addEventListener(
    "pagehide",
    function () {
      cancelAnimationFrame(rafId);
      resizeObserver.disconnect();
      renderer.setAnimationLoop(null);
      renderer.dispose();
      scene.traverse(function (object) {
        if (object.geometry) object.geometry.dispose();
      });
      Object.keys(materials).forEach(function (key) {
        materials[key].dispose();
      });
      glowMaterial.dispose();
    },
    { once: true },
  );
}
