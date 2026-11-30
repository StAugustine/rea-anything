import * as THREE from "three";
import { EffectComposer } from "three/addons/postprocessing/EffectComposer.js";
import { OutputPass } from "three/addons/postprocessing/OutputPass.js";
import { RenderPass } from "three/addons/postprocessing/RenderPass.js";
import { UnrealBloomPass } from "three/addons/postprocessing/UnrealBloomPass.js";

const globeRadius = 1.6;
const rippleSlots = 6;
const rippleLife = 2.6;
const background = 0x070707;
const warm = new THREE.Color("#ebe7df");
const accent = new THREE.Color("#ff5b1f");

const displaceChunk = `
uniform float uTime;
uniform vec3 uMouse;
uniform float uMouseForce;
uniform vec4 uRipples[${rippleSlots}];
float glow;
vec3 displace(vec3 p) {
  vec3 d = p - uMouse;
  float push = smoothstep(1.15, 0.0, length(d)) * uMouseForce;
  p += normalize(d + 1e-5) * push * 0.55;
  glow = push * 0.7;
  for (int i = 0; i < ${rippleSlots}; i++) {
    vec4 r = uRipples[i];
    float age = uTime - r.w;
    if (age > 0.0 && age < ${rippleLife.toFixed(1)}) {
      vec3 o = p - r.xyz;
      float band = exp(-pow((length(o) - age * 2.4) * 3.2, 2.0)) * (1.0 - age / ${rippleLife.toFixed(1)});
      p += normalize(o + 1e-5) * band * 0.4;
      glow += band * 1.4;
    }
  }
  return p;
}
`;

const pointVertex = `
${displaceChunk}
attribute float aSeed;
attribute float aScale;
uniform float uSize;
uniform float uPixelRatio;
uniform float uIntro;
uniform float uAccentMix;
uniform float uOpacity;
uniform float uFade;
uniform float uDepthFade;
uniform float uScan;
uniform float uScanLevel;
uniform vec3 uColorA;
uniform vec3 uColorB;
varying vec3 vColor;
varying float vAlpha;
void main() {
  vec3 local = position;
  local += normalize(local + 1e-5) * sin(uTime * 0.8 + aSeed * 6.2831) * 0.02;
  float t = clamp(uIntro * 1.7 - aSeed * 0.7, 0.0, 1.0);
  t = 1.0 - pow(1.0 - t, 3.0);
  vec3 scattered = local * (3.5 + aSeed * 5.0) + vec3(sin(aSeed * 91.0), cos(aSeed * 47.0), sin(aSeed * 13.0)) * 3.0;
  local = mix(scattered, local, t);
  float scanY = sin(uTime * 0.35) * 1.7;
  float scan = exp(-pow((local.y - scanY) * 12.0, 2.0)) * uScan * uScanLevel;
  vec4 world = modelMatrix * vec4(local, 1.0);
  world.xyz = displace(world.xyz);
  vec4 mv = viewMatrix * world;
  gl_Position = projectionMatrix * mv;
  float facing = dot(normalize(world.xyz - (modelMatrix * vec4(0.0, 0.0, 0.0, 1.0)).xyz), normalize(cameraPosition - world.xyz));
  float depth = mix(1.0, 0.28 + 0.72 * smoothstep(-0.55, 0.45, facing), uDepthFade);
  float twinkle = 0.6 + 0.4 * sin(uTime * (0.8 + aSeed * 2.4) + aSeed * 40.0);
  float marked = step(1.0 - uAccentMix, fract(aSeed * 13.7));
  float heat = clamp(marked + glow + scan, 0.0, 1.0);
  vColor = mix(uColorA, uColorB, heat) * (1.0 + glow * 1.6 + scan * 1.2);
  float near = smoothstep(2.5, 5.0, -mv.z);
  vAlpha = uOpacity * uFade * twinkle * depth * near * (0.55 + glow + scan) * t;
  gl_PointSize = min(uSize * aScale * uPixelRatio * (1.0 + glow * 0.9 + scan * 0.6) / max(-mv.z, 0.5), 28.0 * uPixelRatio);
}
`;

const pointFragment = `
varying vec3 vColor;
varying float vAlpha;
void main() {
  float d = length(gl_PointCoord - 0.5);
  float a = smoothstep(0.5, 0.0, d);
  gl_FragColor = vec4(vColor, a * a * vAlpha);
}
`;

const lineVertex = `
${displaceChunk}
attribute float aT;
attribute float aEdge;
attribute float aLong;
varying float vT;
varying float vEdge;
varying float vLong;
varying float vGlow;
varying float vDepth;
void main() {
  vec4 world = modelMatrix * vec4(position, 1.0);
  world.xyz = displace(world.xyz);
  vec4 mv = viewMatrix * world;
  gl_Position = projectionMatrix * mv;
  float facing = dot(normalize(world.xyz - (modelMatrix * vec4(0.0, 0.0, 0.0, 1.0)).xyz), normalize(cameraPosition - world.xyz));
  vDepth = 0.18 + 0.82 * smoothstep(-0.5, 0.4, facing);
  vT = aT;
  vEdge = aEdge;
  vLong = aLong;
  vGlow = glow;
}
`;

const lineFragment = `
uniform float uTime;
uniform float uIntro;
uniform float uFade;
uniform vec3 uColorA;
uniform vec3 uColorB;
varying float vT;
varying float vEdge;
varying float vLong;
varying float vGlow;
varying float vDepth;
void main() {
  float phase = fract(uTime * (0.12 + vEdge * 0.3) + vEdge * 9.0);
  float carries = max(vLong, step(0.55, vEdge));
  float packet = smoothstep(0.09, 0.0, abs(vT - phase)) * carries;
  float heat = clamp(packet + vGlow + vLong * 0.35, 0.0, 1.0);
  vec3 color = mix(uColorA, uColorB, heat) * (1.0 + packet * 2.5 + vGlow);
  float alpha = (0.09 + vLong * 0.1 + packet * 0.9 + vGlow * 0.5) * vDepth;
  gl_FragColor = vec4(color, alpha * smoothstep(0.55, 1.0, uIntro) * uFade);
}
`;

const rimVertex = `
varying vec3 vNormal;
varying vec3 vView;
void main() {
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  vNormal = normalize(normalMatrix * normal);
  vView = normalize(-mv.xyz);
  gl_Position = projectionMatrix * mv;
}
`;

const rimFragment = `
uniform vec3 uColorB;
uniform float uIntro;
uniform float uFade;
uniform float uPulse;
varying vec3 vNormal;
varying vec3 vView;
void main() {
  float rim = pow(1.0 - max(dot(vNormal, vView), 0.0), 3.0);
  float strength = rim * (0.55 + uPulse * 0.35) * smoothstep(0.3, 1.0, uIntro) * uFade;
  gl_FragColor = vec4(uColorB * strength, strength);
}
`;

type Shared = {
  uTime: THREE.IUniform<number>;
  uMouse: THREE.IUniform<THREE.Vector3>;
  uMouseForce: THREE.IUniform<number>;
  uRipples: THREE.IUniform<THREE.Vector4[]>;
  uPixelRatio: THREE.IUniform<number>;
  uIntro: THREE.IUniform<number>;
  uFade: THREE.IUniform<number>;
  uPulse: THREE.IUniform<number>;
  uScanLevel: THREE.IUniform<number>;
  uColorA: THREE.IUniform<THREE.Color>;
  uColorB: THREE.IUniform<THREE.Color>;
};

type PointLook = {
  size: number;
  opacity: number;
  accentMix: number;
  depthFade: boolean;
  scan: boolean;
};

function mulberry32(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function landmass(x: number, y: number, z: number): number {
  return (
    Math.sin(x * 3.1 + 0.7) * Math.cos(y * 2.6 - 1.2) +
    Math.sin(z * 3.7 + 2.1) * 0.8 +
    Math.sin((x + y) * 5.3) * 0.35 +
    Math.cos((y - z) * 6.1 + 0.4) * 0.3
  );
}

function pointGeometry(positions: number[], scales: number[], random: () => number): THREE.BufferGeometry {
  const geometry = new THREE.BufferGeometry();
  const seeds = scales.map(() => random());
  geometry.setAttribute("position", new THREE.Float32BufferAttribute(positions, 3));
  geometry.setAttribute("aScale", new THREE.Float32BufferAttribute(scales, 1));
  geometry.setAttribute("aSeed", new THREE.Float32BufferAttribute(seeds, 1));
  return geometry;
}

function pointMaterial(shared: Shared, look: PointLook): THREE.ShaderMaterial {
  return new THREE.ShaderMaterial({
    vertexShader: pointVertex,
    fragmentShader: pointFragment,
    uniforms: {
      ...shared,
      uSize: { value: look.size },
      uOpacity: { value: look.opacity },
      uAccentMix: { value: look.accentMix },
      uDepthFade: { value: look.depthFade ? 1 : 0 },
      uScan: { value: look.scan ? 1 : 0 },
    },
    transparent: true,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
  });
}

function globePoints(random: () => number, density: number) {
  const land: THREE.Vector3[] = [];
  const positions: number[] = [];
  const scales: number[] = [];
  const candidates = Math.round(30000 * density);
  const golden = Math.PI * (3 - Math.sqrt(5));
  for (let i = 0; i < candidates; i += 1) {
    const y = 1 - (i / (candidates - 1)) * 2;
    const ring = Math.sqrt(1 - y * y);
    const theta = golden * i;
    const x = Math.cos(theta) * ring;
    const z = Math.sin(theta) * ring;
    const isLand = landmass(x, y, z) > 0.28;
    if (!isLand && random() > 0.1) {
      continue;
    }
    const r = globeRadius * (1 + (random() - 0.5) * 0.012);
    positions.push(x * r, y * r, z * r);
    scales.push(isLand ? 0.9 + random() * 0.7 : 0.55);
    if (isLand) {
      land.push(new THREE.Vector3(x, y, z));
    }
  }
  const core = Math.round(700 * density);
  for (let i = 0; i < core; i += 1) {
    const dir = new THREE.Vector3(random() - 0.5, random() - 0.5, random() - 0.5).normalize();
    const r = Math.pow(random(), 0.6) * globeRadius * 0.82;
    positions.push(dir.x * r, dir.y * r, dir.z * r);
    scales.push(0.5 + random() * 0.6);
  }
  return { positions, scales, land };
}

function arcPoints(a: THREE.Vector3, b: THREE.Vector3, segments: number, lift: number): THREE.Vector3[] {
  const angle = a.angleTo(b);
  const sinAngle = Math.sin(angle) || 1;
  const points: THREE.Vector3[] = [];
  for (let i = 0; i <= segments; i += 1) {
    const t = i / segments;
    const wa = Math.sin((1 - t) * angle) / sinAngle;
    const wb = Math.sin(t * angle) / sinAngle;
    const dir = new THREE.Vector3().addScaledVector(a, wa).addScaledVector(b, wb).normalize();
    points.push(dir.multiplyScalar(globeRadius * (1.012 + lift * Math.sin(Math.PI * t))));
  }
  return points;
}

function routeNetwork(land: THREE.Vector3[], random: () => number, count: number) {
  const nodes: THREE.Vector3[] = [];
  for (let i = 0; i < count && land.length > 0; i += 1) {
    const pick = land[Math.floor(random() * land.length)];
    if (pick) {
      nodes.push(pick.clone());
    }
  }
  const positions: number[] = [];
  const ts: number[] = [];
  const edges: number[] = [];
  const longs: number[] = [];
  const seen = new Set<string>();
  const addArc = (from: THREE.Vector3, to: THREE.Vector3, isLong: boolean) => {
    const angle = from.angleTo(to);
    const segments = isLong ? 36 : 8;
    const points = arcPoints(from, to, segments, isLong ? angle * 0.22 : 0.01);
    const edge = random();
    for (let i = 0; i < segments; i += 1) {
      const p = points[i];
      const q = points[i + 1];
      if (!p || !q) {
        continue;
      }
      positions.push(p.x, p.y, p.z, q.x, q.y, q.z);
      ts.push(i / segments, (i + 1) / segments);
      edges.push(edge, edge);
      longs.push(isLong ? 1 : 0, isLong ? 1 : 0);
    }
  };
  nodes.forEach((node, index) => {
    const nearest = nodes
      .map((other, otherIndex) => ({ otherIndex, distance: node.distanceToSquared(other) }))
      .filter((entry) => entry.otherIndex !== index)
      .sort((left, right) => left.distance - right.distance)
      .slice(0, 2);
    for (const { otherIndex } of nearest) {
      const key = index < otherIndex ? `${index}-${otherIndex}` : `${otherIndex}-${index}`;
      const other = nodes[otherIndex];
      if (!seen.has(key) && other) {
        seen.add(key);
        addArc(node, other, false);
      }
    }
    if (random() < 0.22) {
      const far = nodes[Math.floor(random() * nodes.length)];
      if (far && far !== node && node.angleTo(far) > 0.6) {
        addArc(node, far, true);
      }
    }
  });
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute("position", new THREE.Float32BufferAttribute(positions, 3));
  geometry.setAttribute("aT", new THREE.Float32BufferAttribute(ts, 1));
  geometry.setAttribute("aEdge", new THREE.Float32BufferAttribute(edges, 1));
  geometry.setAttribute("aLong", new THREE.Float32BufferAttribute(longs, 1));
  return { geometry, nodes };
}

function orbitRing(random: () => number, radius: number, count: number, dashes: number) {
  const positions: number[] = [];
  const scales: number[] = [];
  for (let i = 0; i < count; i += 1) {
    const angle = random() * Math.PI * 2;
    if (dashes > 0 && Math.sin(angle * dashes) < -0.2) {
      continue;
    }
    const r = radius + (random() - 0.5) * 0.06;
    positions.push(Math.cos(angle) * r, (random() - 0.5) * 0.03, Math.sin(angle) * r);
    scales.push(0.5 + random() * 0.8);
  }
  const satellites = 3 + Math.floor(random() * 3);
  for (let i = 0; i < satellites; i += 1) {
    const angle = random() * Math.PI * 2;
    positions.push(Math.cos(angle) * radius, 0, Math.sin(angle) * radius);
    scales.push(4.5);
  }
  return { positions, scales };
}

function dustField(random: () => number, count: number) {
  const positions: number[] = [];
  const scales: number[] = [];
  for (let i = 0; i < count; i += 1) {
    const dir = new THREE.Vector3(random() - 0.5, random() - 0.5, random() - 0.5).normalize();
    const r = 5 + random() * 9;
    positions.push(dir.x * r, dir.y * r * 0.7, dir.z * r - 3);
    scales.push(0.4 + random() * 1.2);
  }
  return { positions, scales };
}

const hexDigits = "0123456789abcdef";
const labels = ["entry", "jni", "socket", "dlopen", "crypto", "intent", "Manifest", "ioctl", "https", "objc_msgSend"];

function addressLabel(random: () => number): string {
  let address = "0x00";
  for (let i = 0; i < 6; i += 1) {
    address += hexDigits[Math.floor(random() * 16)] ?? "0";
  }
  return `${address} · ${labels[Math.floor(random() * labels.length)] ?? "entry"}`;
}

type Pose = { x: number; y: number; scale: number; fade: number; scan: number };

const poses: Record<string, Pose> = {
  hero: { x: 0, y: -0.55, scale: 1, fade: 1, scan: 1 },
  showcase: { x: 0, y: 0.2, scale: 1.9, fade: 0.42, scan: 0 },
  stats: { x: 3.3, y: 0.1, scale: 0.78, fade: 0.85, scan: 0.4 },
  how: { x: -3.5, y: 0.25, scale: 0.85, fade: 0.7, scan: 0.6 },
  upload: { x: 0, y: 0, scale: 1.3, fade: 0.85, scan: 1 },
  maps: { x: 0, y: -4.3, scale: 2.7, fade: 0.6, scan: 0.3 },
};

const heroPose: Pose = { x: 0, y: -0.55, scale: 1, fade: 1, scan: 1 };

function narrowPose(name: string, pose: Pose): Pose {
  if (name === "hero") {
    return { ...pose, y: -1.15 };
  }
  return { x: pose.x * 0.12, y: pose.y * 1.1, scale: pose.scale * 0.92, fade: pose.fade * 0.62, scan: pose.scan };
}

export type HeroSceneOptions = {
  canvas: HTMLCanvasElement;
  root: HTMLElement;
  labelLayer: HTMLElement;
  labelClass: string;
  reducedMotion: boolean;
};

export function startHeroScene(options: HeroSceneOptions): () => void {
  const { canvas, root, labelLayer, labelClass, reducedMotion } = options;
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: false, powerPreference: "high-performance" });
  renderer.setClearColor(0x000000, 1);
  const compact = window.innerWidth < 720;
  const density = compact ? 0.55 : 1;
  const random = mulberry32(20261130);

  const scene = new THREE.Scene();
  scene.background = new THREE.Color(background);
  const camera = new THREE.PerspectiveCamera(38, 1, 0.1, 100);
  const cameraDistance = compact ? 11.5 : 9;
  camera.position.set(0, 0, cameraDistance);

  const shared: Shared = {
    uTime: { value: 0 },
    uMouse: { value: new THREE.Vector3(0, 0, 99) },
    uMouseForce: { value: 0 },
    uRipples: { value: Array.from({ length: rippleSlots }, () => new THREE.Vector4(0, 0, 0, -100)) },
    uPixelRatio: { value: 1 },
    uIntro: { value: reducedMotion ? 1 : 0 },
    uFade: { value: 1 },
    uPulse: { value: 0 },
    uScanLevel: { value: 1 },
    uColorA: { value: warm.clone() },
    uColorB: { value: accent.clone() },
  };

  const world = new THREE.Group();
  const globe = new THREE.Group();
  world.add(globe);
  scene.add(world);

  const disposables: { dispose: () => void }[] = [];
  const track = <T extends { dispose: () => void }>(item: T): T => {
    disposables.push(item);
    return item;
  };

  const surface = globePoints(random, density);
  globe.add(
    new THREE.Points(
      track(pointGeometry(surface.positions, surface.scales, random)),
      track(pointMaterial(shared, { size: 34, opacity: 0.85, accentMix: 0.07, depthFade: true, scan: true })),
    ),
  );

  const network = routeNetwork(surface.land, random, compact ? 70 : 120);
  track(network.geometry);
  globe.add(
    new THREE.LineSegments(
      network.geometry,
      track(
        new THREE.ShaderMaterial({
          vertexShader: lineVertex,
          fragmentShader: lineFragment,
          uniforms: { ...shared },
          transparent: true,
          depthWrite: false,
          blending: THREE.AdditiveBlending,
        }),
      ),
    ),
  );

  const nodePositions = network.nodes.flatMap((node) => {
    const p = node.clone().multiplyScalar(globeRadius * 1.014);
    return [p.x, p.y, p.z];
  });
  globe.add(
    new THREE.Points(
      track(pointGeometry(nodePositions, network.nodes.map(() => 2.4 + random() * 1.6), random)),
      track(pointMaterial(shared, { size: 40, opacity: 1, accentMix: 0.4, depthFade: true, scan: false })),
    ),
  );

  const rim = new THREE.Mesh(
    track(new THREE.SphereGeometry(globeRadius * 1.1, 64, 64)),
    track(
      new THREE.ShaderMaterial({
        vertexShader: rimVertex,
        fragmentShader: rimFragment,
        uniforms: { ...shared },
        transparent: true,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
      }),
    ),
  );
  world.add(rim);

  const hitSphere = new THREE.Mesh(track(new THREE.SphereGeometry(globeRadius, 32, 32)), track(new THREE.MeshBasicMaterial({ visible: false })));
  globe.add(hitSphere);

  const rings = [
    { radius: 2.35, tilt: new THREE.Euler(1.18, 0, 0.32), speed: 0.16, dashes: 0, accentMix: 0.5, count: 1800 },
    { radius: 2.95, tilt: new THREE.Euler(1.92, 0.2, -0.55), speed: -0.1, dashes: 14, accentMix: 0.05, count: 1700 },
    { radius: 3.7, tilt: new THREE.Euler(1.42, -0.3, 0.92), speed: 0.06, dashes: 5, accentMix: 0.15, count: 2000 },
  ].map((ring) => {
    const holder = new THREE.Group();
    holder.rotation.copy(ring.tilt);
    const data = orbitRing(random, ring.radius, Math.round(ring.count * density), ring.dashes);
    const points = new THREE.Points(
      track(pointGeometry(data.positions, data.scales, random)),
      track(pointMaterial(shared, { size: 22, opacity: 0.75, accentMix: ring.accentMix, depthFade: false, scan: false })),
    );
    holder.add(points);
    world.add(holder);
    return { points, speed: ring.speed };
  });

  const dust = dustField(random, Math.round(1600 * density));
  const dustPoints = new THREE.Points(
    track(pointGeometry(dust.positions, dust.scales, random)),
    track(pointMaterial(shared, { size: 26, opacity: 0.32, accentMix: 0.12, depthFade: false, scan: false })),
  );
  scene.add(dustPoints);

  const shockGeometry = track(new THREE.RingGeometry(0.96, 1, 96));
  const shocks = Array.from({ length: rippleSlots }, () => {
    const material = track(
      new THREE.MeshBasicMaterial({ color: accent, transparent: true, opacity: 0, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide }),
    );
    const mesh = new THREE.Mesh(shockGeometry, material);
    mesh.visible = false;
    scene.add(mesh);
    return { mesh, material, start: -100 };
  });

  const composer = new EffectComposer(renderer);
  composer.addPass(new RenderPass(scene, camera));
  const bloom = new UnrealBloomPass(new THREE.Vector2(1, 1), 0.7, 0.55, 0.05);
  composer.addPass(bloom);
  composer.addPass(new OutputPass());

  const resize = () => {
    const width = Math.max(1, canvas.clientWidth);
    const height = Math.max(1, canvas.clientHeight);
    const ratio = Math.min(window.devicePixelRatio || 1, compact ? 1.5 : 1.75);
    renderer.setPixelRatio(ratio);
    renderer.setSize(width, height, false);
    composer.setPixelRatio(ratio);
    composer.setSize(width, height);
    shared.uPixelRatio.value = ratio * (height / 900);
    camera.aspect = width / height;
    camera.position.z = width / height < 0.9 ? cameraDistance * 1.25 : cameraDistance;
    camera.updateProjectionMatrix();
  };
  resize();

  const sections = Array.from(root.querySelectorAll<HTMLElement>("[data-scene]"));
  const targetPose = (): Pose => {
    const middle = window.innerHeight * 0.5;
    const narrow = window.innerWidth / Math.max(1, window.innerHeight) < 0.9;
    let chosen = "hero";
    let closest = Number.POSITIVE_INFINITY;
    for (const section of sections) {
      const rect = section.getBoundingClientRect();
      const distance = rect.top <= middle && rect.bottom >= middle ? 0 : Math.min(Math.abs(rect.top - middle), Math.abs(rect.bottom - middle));
      if (distance < closest) {
        closest = distance;
        chosen = section.dataset.scene ?? "hero";
      }
    }
    const pose = poses[chosen] ?? heroPose;
    return narrow ? narrowPose(chosen, pose) : pose;
  };
  const pose: Pose = { ...targetPose() };

  const pointer = new THREE.Vector2(0, 0);
  const pointerTarget = new THREE.Vector2(0, 0);
  const raycaster = new THREE.Raycaster();
  const plane = new THREE.Plane(new THREE.Vector3(0, 0, 1), 0);
  const mouseWorld = new THREE.Vector3(0, 0, 99);
  let hovering = false;
  let dragging = false;
  let pressed = false;
  let lastX = 0;
  let lastY = 0;
  let moved = 0;
  let spinVelocity = 0;
  let tiltTarget = 0.18;
  let tilt = 0.18;
  let rippleIndex = 0;

  const toNdc = (event: PointerEvent) => new THREE.Vector2((event.clientX / window.innerWidth) * 2 - 1, -(event.clientY / window.innerHeight) * 2 + 1);

  const isQuiet = (target: EventTarget | null) =>
    target instanceof Element && target.closest("a, button, input, label, select, textarea, summary, [data-scene-quiet]") !== null;

  const spawnLabel = (event: PointerEvent) => {
    const label = document.createElement("span");
    label.className = labelClass;
    label.textContent = addressLabel(random);
    label.style.left = `${event.clientX}px`;
    label.style.top = `${event.clientY}px`;
    labelLayer.appendChild(label);
    window.setTimeout(() => label.remove(), 1600);
  };

  const pulse = (event: PointerEvent) => {
    raycaster.setFromCamera(toNdc(event), camera);
    const hit = raycaster.intersectObject(hitSphere, false)[0];
    const origin = hit ? hit.point.clone() : (raycaster.ray.intersectPlane(plane, new THREE.Vector3()) ?? new THREE.Vector3());
    const now = shared.uTime.value;
    const slot = rippleIndex % rippleSlots;
    rippleIndex += 1;
    shared.uRipples.value[slot]?.set(origin.x, origin.y, origin.z, now);
    const shock = shocks[slot];
    if (shock) {
      shock.start = now;
      shock.mesh.position.copy(origin);
      shock.mesh.lookAt(camera.position);
      shock.mesh.visible = true;
    }
    shared.uPulse.value = 1;
    spinVelocity += (random() - 0.5) * 0.02;
    spawnLabel(event);
  };

  const onMove = (event: PointerEvent) => {
    const ndc = toNdc(event);
    pointerTarget.copy(ndc);
    if (event.pointerType !== "touch") {
      raycaster.setFromCamera(ndc, camera);
      const hit = raycaster.intersectObject(hitSphere, false)[0];
      if (hit) {
        mouseWorld.copy(hit.point);
      } else {
        raycaster.ray.intersectPlane(plane, mouseWorld);
      }
      hovering = true;
    }
    if (!pressed) {
      return;
    }
    const dx = event.clientX - lastX;
    const dy = event.clientY - lastY;
    moved += Math.abs(dx) + Math.abs(dy);
    lastX = event.clientX;
    lastY = event.clientY;
    if (dragging) {
      spinVelocity = dx * 0.0045;
      tiltTarget = THREE.MathUtils.clamp(tiltTarget + dy * 0.003, -0.7, 0.9);
    }
  };

  const onDown = (event: PointerEvent) => {
    if (event.button !== 0 || isQuiet(event.target)) {
      return;
    }
    pressed = true;
    dragging = event.target instanceof Element && event.target.closest("[data-scene-drag]") !== null;
    moved = 0;
    lastX = event.clientX;
    lastY = event.clientY;
    if (dragging) {
      root.dataset.dragging = "true";
    }
  };

  const release = () => {
    pressed = false;
    dragging = false;
    delete root.dataset.dragging;
  };

  const onUp = (event: PointerEvent) => {
    if (!pressed) {
      return;
    }
    const tapped = moved < 6 && !isQuiet(event.target) && (window.getSelection()?.isCollapsed ?? true);
    release();
    if (tapped) {
      pulse(event);
    }
  };

  const onLeave = () => {
    hovering = false;
    release();
  };

  const timer = new THREE.Timer();
  const bornAt = performance.now();
  let frame = 0;
  let pageVisible = !document.hidden;

  const render = (settle: boolean) => {
    timer.update();
    const dt = reducedMotion ? 0 : Math.min(timer.getDelta(), 1 / 20);
    shared.uTime.value = reducedMotion ? 4 : shared.uTime.value + dt;
    const time = shared.uTime.value;
    shared.uIntro.value = reducedMotion ? 1 : Math.min(1, (performance.now() - bornAt) / 2800);

    const target = targetPose();
    const ease = settle ? 1 : 1 - Math.pow(0.03, dt);
    pose.x += (target.x - pose.x) * ease;
    pose.y += (target.y - pose.y) * ease;
    pose.scale += (target.scale - pose.scale) * ease;
    pose.fade += (target.fade - pose.fade) * ease;
    pose.scan += (target.scan - pose.scan) * ease;
    world.position.set(pose.x, pose.y, 0);
    world.scale.setScalar(pose.scale);
    shared.uFade.value = pose.fade;
    shared.uScanLevel.value = pose.scan;

    pointer.lerp(pointerTarget, 1 - Math.pow(0.001, dt));
    shared.uMouse.value.lerp(mouseWorld, 1 - Math.pow(0.0005, dt));
    shared.uMouseForce.value = THREE.MathUtils.lerp(shared.uMouseForce.value, hovering ? 1 : 0, 1 - Math.pow(0.01, dt));
    shared.uPulse.value *= Math.pow(0.02, dt);

    spinVelocity *= Math.pow(0.08, dt);
    globe.rotation.y += dt * 0.09 + spinVelocity;
    tilt = THREE.MathUtils.lerp(tilt, tiltTarget, 1 - Math.pow(0.02, dt));
    globe.rotation.x = tilt;
    tiltTarget = THREE.MathUtils.lerp(tiltTarget, 0.18, 1 - Math.pow(0.6, dt));

    rings.forEach((ring) => {
      ring.points.rotation.y += dt * ring.speed + spinVelocity * 0.4;
    });
    dustPoints.rotation.y = time * -0.012;
    dustPoints.position.y = window.scrollY * 0.0012;

    camera.position.x = pointer.x * 0.55;
    camera.position.y = pointer.y * 0.35;
    camera.lookAt(0, 0, 0);

    shocks.forEach((shock) => {
      const age = time - shock.start;
      if (age < 0 || age > 1.4) {
        shock.mesh.visible = false;
        return;
      }
      shock.mesh.scale.setScalar((0.1 + age * 2.6) * pose.scale);
      shock.material.opacity = Math.pow(1 - age / 1.4, 2) * 0.9;
    });

    composer.render();
  };

  const loop = () => {
    frame = 0;
    if (!pageVisible) {
      return;
    }
    render(false);
    frame = requestAnimationFrame(loop);
  };

  const wake = () => {
    if (frame === 0 && pageVisible) {
      timer.update();
      frame = requestAnimationFrame(loop);
    }
  };

  const still = () => {
    if (frame === 0) {
      frame = requestAnimationFrame(() => {
        frame = 0;
        render(true);
      });
    }
  };

  const resizeObserver = new ResizeObserver(() => {
    resize();
    if (reducedMotion) {
      still();
    }
  });
  resizeObserver.observe(canvas);

  const onVisibility = () => {
    pageVisible = !document.hidden;
    wake();
  };

  if (reducedMotion) {
    render(true);
    window.addEventListener("scroll", still, { passive: true });
  } else {
    window.addEventListener("pointermove", onMove, { passive: true });
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", release);
    document.documentElement.addEventListener("pointerleave", onLeave);
    document.addEventListener("visibilitychange", onVisibility);
    wake();
  }

  return () => {
    cancelAnimationFrame(frame);
    resizeObserver.disconnect();
    window.removeEventListener("scroll", still);
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerdown", onDown);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("pointercancel", release);
    document.documentElement.removeEventListener("pointerleave", onLeave);
    document.removeEventListener("visibilitychange", onVisibility);
    disposables.forEach((item) => item.dispose());
    bloom.dispose();
    composer.dispose();
    renderer.dispose();
  };
}
