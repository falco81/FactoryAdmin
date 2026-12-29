'use strict';
/* The factory in 3D. The server sends one block of numbers per saved game, the graphics card of the browser does the rest.
   The axes are those of the game: X east, Y south, Z up, here in metres. */

const G3 = {on: false, cv: null, over: null, gl: null, groups: [], stamp: -1, loading: false, eye: [0, 0, 0], at: [0, 0, 0], yaw: -1.1, pitch: 0.65, far: 260, ground: 0, keys: new Set(), pick: null, follow: null, moving: new Map(), land: null, landStamp: 0, asked: 0, last: 0, placed: false};
try { G3.on = localStorage.getItem('map-3d') === '1'; } catch (e) { /* optional */ }

/** Light, sky and shadows are the same for everything that is drawn. */
const LIGHT = `
uniform vec3 eye; uniform float fog; uniform mat4 sunView; uniform bool shaded; uniform highp sampler2DShadow shade;
const vec3 SUN = normalize(vec3(-0.5, -0.62, 0.72));
vec3 heaven(vec3 d) {
  float up = clamp(d.z, 0.0, 1.0), s = max(dot(d, SUN), 0.0);
  vec3 c = mix(vec3(0.76, 0.83, 0.85), vec3(0.26, 0.47, 0.72), pow(up, 0.55));
  return c + vec3(1.0, 0.78, 0.5) * (0.28 * pow(s, 10.0) + 0.5 * pow(s, 300.0));
}
vec3 depth(vec3 v) { return mix(heaven(v), vec3(0.2, 0.28, 0.34), smoothstep(0.0, 0.5, -v.z)); } // where the world has no ground
float lit(vec3 w, vec3 n) {
  if (!shaded) return 1.0;
  vec4 p = sunView * vec4(w + n * 0.35, 1); vec3 q = p.xyz * 0.5 + 0.5; float e = max(abs(p.x), abs(p.y)); if (e > 1.0 || q.z > 1.0) return 1.0;
  float o = 0.0; vec2 t = 1.0 / vec2(textureSize(shade, 0));
  for (int x = 0; x < 2; x++) for (int y = 0; y < 2; y++) o += texture(shade, vec3(q.xy + (vec2(x, y) - 0.5) * 1.5 * t, q.z - 0.0009));
  return mix(o * 0.25, 1.0, smoothstep(0.85, 1.0, e));
}
vec3 shine(vec3 c, vec3 n, vec3 w, float gloss) {
  float sun = max(dot(n, SUN), 0.0); if (sun > 0.0) sun *= lit(w, n);
  vec3 to = normalize(-w); float spot = pow(max(dot(n, normalize(to + SUN)), 0.0), 40.0) * gloss * sun;
  return c * (mix(vec3(0.33, 0.32, 0.31), vec3(0.52, 0.6, 0.68), n.z * 0.5 + 0.5) + vec3(0.78, 0.7, 0.58) * sun) + spot * vec3(1.0, 0.93, 0.8);
}
vec3 haze(vec3 c, vec3 w) { float l = length(w); vec3 d = w / max(l, 0.001); return mix(heaven(vec3(d.xy, max(d.z, 0.02))), c, exp(-l * fog)); }
float noise(vec2 p) { vec2 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f); vec4 h = fract(sin(vec4(dot(i, vec2(127.1, 311.7)), dot(i + vec2(1, 0), vec2(127.1, 311.7)), dot(i + vec2(0, 1), vec2(127.1, 311.7)), dot(i + 1.0, vec2(127.1, 311.7)))) * 43758.5453); return mix(mix(h.x, h.y, f.x), mix(h.z, h.w, f.x), f.y); }
`;
const VERTEX = `#version 300 es
precision highp float; precision highp int;
layout(location=0) in vec3 p; layout(location=1) in vec3 n; layout(location=2) in vec4 at; layout(location=3) in vec4 q; layout(location=4) in uint num;
uniform mat4 view; uniform vec3 eye, size, off; uniform int along; uniform float whole, grow; uniform int base;
uniform bool toned; uniform vec3 tones[3], paints[200];
out vec3 vn, vp, vu; out vec3 vs, vl; flat out int id; flat out vec3 dye;
vec3 turn(vec4 r, vec3 v) { vec3 t = 2.0 * cross(r.xyz, v); return v + r.w * t + cross(r.xyz, t); }
void main() {
  float len = at.w == 0.0 ? whole : at.w; vec3 s = size, l = p * size + off;
  if (along == 1) { l.x = (p.x + 0.5) * len; s.x = abs(len); } else if (along == 2) { l.z = p.z * len; s.z = abs(len); }
  l += sign(p - vec3(0, 0, 0.5)) * grow;
  vec4 r = normalize(q); vec3 w = turn(r, l) + (at.xyz - eye);
  vn = turn(r, n); vp = w; vu = p - vec3(0, 0, 0.5); vs = s; vl = l; id = base < 0 ? int(num & 16777215u) : base + gl_InstanceID; int k = int(num >> 24u) * 2; dye = toned ? tones[0] + tones[1] * paints[k] + tones[2] * paints[k + 1] : vec3(-1); gl_Position = view * vec4(w, 1);
}`;
const FRAGMENT = `#version 300 es
precision highp float; precision highp int;
in vec3 vn, vp, vu, vs, vl; flat in int id; flat in vec3 dye;
uniform vec3 colour; uniform float edges, alpha; uniform int mode, plan;
${LIGHT}
out vec4 frag;
float line(float x, float every, float wide, float blur) { float a = abs(fract(x / every + 0.5) - 0.5) * every; return (1.0 - smoothstep(wide, wide + blur, a)) * clamp(1.6 - blur * 5.0 / every, 0.0, 1.0); }
void main() {
  if (mode == 1) { frag = vec4(float(id & 255), float((id >> 8) & 255), float((id >> 16) & 255), 255.0) / 255.0; return; }
  if (mode == 2) { frag = vec4(colour, alpha); return; }
  if (mode == 3) { frag = vec4(1); return; }
  vec3 n = normalize(vn), c = dye.x < 0.0 ? colour : dye * 0.85 + colour * 0.15; float far = length(vp), blur = 0.02 + far * 0.0018, gloss = 0.25;
  vec3 g = vp + eye; c *= 0.95 + 0.1 * noise(g.xy * 0.35 + g.z) ;
  vec3 side = abs(vu) * 2.0;
  if (plan == 1 && side.z > 0.999) { // plates of a floor
    float b = max(line(vl.x + 4.0, 4.0, 0.03, blur), line(vl.y + 4.0, 4.0, 0.03, blur)), rim = max(line(vl.x + 4.0, 8.0, 0.16, blur), line(vl.y + 4.0, 8.0, 0.16, blur));
    c *= 1.0 - 0.2 * b; c = mix(c, c * 0.66, rim * 0.8); c *= 0.97 + 0.06 * noise(g.xy * 3.0) * clamp(1.3 - far * 0.01, 0.0, 1.0); gloss = 0.12;
  } else if (plan == 1) c *= 0.82;
  else if (plan == 2) { c *= 1.0 - 0.18 * line(vl.z, 1.0, 0.03, blur) - 0.1 * line(vl.y + 4.0, 2.0, 0.03, blur); }
  else if (plan == 3 && side.z > 0.999) { c = mix(c, c * 1.5, line(g.x + g.y, 1.0, 0.06, blur)); }
  if (edges > 0.5) { // darker rims make single parts visible
    vec3 d = (0.5 - abs(vu)) * vs; float a = min(d.x, min(d.y, d.z)), b = max(d.x, max(d.y, d.z)), m = d.x + d.y + d.z - a - b, w = far * 0.0014;
    c *= 1.0 - 0.3 * (1.0 - smoothstep(0.03, 0.06 + w, m)) * clamp(1.4 - w * 1.2, 0.0, 1.0) * step(0.3, b);
  }
  frag = vec4(haze(shine(c, n, vp, gloss), vp), 1);
}`;
const SKY_V = `#version 300 es
precision highp float; layout(location=0) in vec2 p; uniform vec3 front, right, up; uniform vec2 wide; out vec3 d;
void main() { vec2 q = p * 2.0 - 1.0; d = front + right * q.x * wide.x + up * q.y * wide.y; gl_Position = vec4(q, 0.9999999, 1); }`;
const SKY_F = `#version 300 es
precision highp float; in vec3 d; uniform bool abyss; out vec4 frag;
${LIGHT}
void main() { vec3 v = normalize(d); vec3 c = depth(v);
  if (abyss && v.z < -0.001 && eye.z > -340.0) { // fog lies under the edge of the world
    float t = (-350.0 - eye.z) / v.z; vec2 q = (eye.xy + v.xy * t) * 0.00045; float k = noise(q) * 0.5 + noise(q * 2.7 + 5.0) * 0.3 + noise(q * 7.0) * 0.2; c = mix(heaven(vec3(v.xy, 0.02)), mix(vec3(0.55, 0.62, 0.66), vec3(0.66, 0.72, 0.75), smoothstep(0.25, 0.8, k)), exp(-t * fog * 0.8)); }
  if (v.z > 0.02) { vec2 q = v.xy / (v.z + 0.12) * 1.6; float k = noise(q) * 0.5 + noise(q * 2.3 + 7.0) * 0.3 + noise(q * 5.1) * 0.2; c = mix(c, vec3(0.97, 0.97, 0.95), smoothstep(0.52, 0.85, k) * 0.55 * smoothstep(0.02, 0.25, v.z)); }
  c = mix(c, vec3(1.0, 0.96, 0.86), smoothstep(0.9996, 0.9998, dot(v, SUN))); frag = vec4(c, 1); }`;
const GROUND_V = `#version 300 es
precision highp float; layout(location=0) in vec2 p; uniform mat4 view; uniform vec3 eye; uniform vec4 box; uniform float height; out vec3 w; out vec2 uv;
void main() { vec2 g = mix(box.xy - 12000.0, box.zw + 12000.0, p); uv = (g - box.xy) / (box.zw - box.xy); w = vec3(g, height) - eye; gl_Position = view * vec4(w, 1); }`;
const GROUND_F = `#version 300 es
precision highp float; precision highp int; precision highp isampler2D; in vec3 w; in vec2 uv; uniform sampler2D picture; uniform bool there, known, lines; uniform isampler2D land; uniform vec4 field; out vec4 frag;
${LIGHT}
float grid(vec2 g, float step) { vec2 a = abs(fract(g / step - 0.5) - 0.5) * step, d = fwidth(g); vec2 l = 1.0 - smoothstep(d * 0.5, d * 1.6, a); return max(l.x, l.y) * clamp(1.0 - max(d.x, d.y) * 4.0 / step, 0.0, 1.0); }
void main() {
  vec2 g = w.xy + eye.xy; float l = max(grid(g, 8.0) * 0.35, max(grid(g, 100.0) * 0.7, grid(g, 1000.0)));
  if (known) { int s = int(field.w); ivec2 i = clamp(ivec2(floor((g - field.xy) / field.z)), ivec2(0), ivec2(s - 2)); { // it stands only for what is not measured
    ivec4 h = ivec4(texelFetch(land, i, 0).r, texelFetch(land, i + 1, 0).r, texelFetch(land, i + ivec2(1, 0), 0).r, texelFetch(land, i + ivec2(0, 1), 0).r); if (min(min(h.x, h.y), min(h.z, h.w)) > -32768) discard; } }
  bool inside = there && all(lessThan(abs(uv - 0.5), vec2(0.5))); vec3 pic = texture(picture, uv).rgb * 0.85; vec3 c = inside ? pic : mix(vec3(0.33, 0.36, 0.25), vec3(0.42, 0.4, 0.29), noise(g * 0.013) * 0.6 + noise(g * 0.11) * 0.4) * (0.92 + 0.12 * noise(g * 0.9));
  if (lines) c = mix(c, vec3(0.75, 0.78, 0.7), l * 0.3);
  frag = vec4(haze(shine(c, vec3(0, 0, 1), w, 0.0), w), 1);
}`;
/** The measured land: one square net for each piece, coarser when it is far. Its rim hangs down, so no gaps are seen. */
const LAND_V = `#version 300 es
precision highp float; precision highp int; precision highp isampler2D;
layout(location=0) in vec2 p; layout(location=1) in vec3 at;
uniform mat4 view; uniform vec3 eye; uniform isampler2D land, water; uniform vec4 field; uniform bool wet, soil; uniform int cells, piece; uniform float unit;
out vec3 w, n; out float none, deep, rim;
int high(ivec2 i) { int h = texelFetch(land, clamp(i, ivec2(0), ivec2(int(field.w) - 1)), 0).r; return h == -32767 ? -32768 : h; } // -32767: measured, there is nothing
void main() {
  int step = int(at.z); vec2 q = clamp(p, 0.0, float(cells)); ivec2 i = ivec2(at.xy) + ivec2(q) * (piece / cells); i = min(i, ivec2(int(field.w) - 1));
  int a = high(i), b = texelFetch(water, i, 0).r; none = a == -32768 || wet && b == -32768 ? 1.0 : 0.0; deep = wet ? float(b - a) * unit : 0.0;
  float z = float(wet ? b : a) * unit; if (wet && b != -32768 && a == -32768) { none = 0.0; deep = 50.0; }
  if (none > 0.5) z = field.z == 0.0 ? 0.0 : eye.z - 500.0;
  int k = max(1, step); int x0 = high(i - ivec2(k, 0)), x1 = high(i + ivec2(k, 0)), y0 = high(i - ivec2(0, k)), y1 = high(i + ivec2(0, k)); rim = !wet && !soil && min(min(x0, x1), min(y0, y1)) == -32768 ? 1.0 : 0.0; if (x0 == -32768) x0 = a; if (x1 == -32768) x1 = a; if (y0 == -32768) y0 = a; if (y1 == -32768) y1 = a;
  n = wet ? vec3(0, 0, 1) : normalize(vec3(float(x0 - x1) * unit, float(y0 - y1) * unit, float(2 * k) * field.z));
  if (!wet && q != p) z -= 4.0 + float(step) * 3.0;
  w = vec3(field.xy + vec2(i) * field.z, z) - eye; gl_Position = view * vec4(w, 1);
}`;
/** The same water in the land that is known and on the open sea around it, or there would be a line between them. */
const WATER = `vec4 water(vec2 g, vec3 w, float deep) {
  float far = length(w); vec2 r = vec2(noise(g * 0.5) - 0.5, noise(g * 0.5 + 40.0) - 0.5) * 0.12 * clamp(1.2 - far * 0.002, 0.0, 1.0); vec3 k = normalize(vec3(r, 1)), to = normalize(-w); float f = 0.06 + 0.7 * pow(1.0 - max(dot(k, to), 0.0), 4.0);
  vec3 c = mix(vec3(0.16, 0.5, 0.52), vec3(0.04, 0.2, 0.32), 1.0 - exp(-deep * 0.12)) * (0.55 + 0.45 * lit(w, vec3(0, 0, 1))), up = reflect(-to, k); up.z = abs(up.z);
  c = mix(c, heaven(up), f) + pow(max(dot(k, normalize(to + SUN)), 0.0), 220.0) * vec3(1.0, 0.9, 0.7) * 0.7 / (1.0 + far * 0.0006);
  return vec4(haze(c, w), mix(0.45, 0.97, 1.0 - exp(-deep * 0.35)));
}
// how much the bottom is unknown, and how much of the sea is seen: its end is not a straight line
vec2 seaAt(sampler2D sea, vec2 g, vec4 around) { vec2 bend = (vec2(noise(g * 0.0011), noise(g * 0.0011 + 70.0)) - 0.5) * 1100.0 + (vec2(noise(g * 0.0045), noise(g * 0.0045 + 30.0)) - 0.5) * 260.0; return vec2(texture(sea, (g - around.xy) / around.zw).r, texture(sea, (g + bend - around.xy) / around.zw).g); }`;
const LAND_F = `#version 300 es
precision highp float; precision highp int; precision highp sampler2DArray; in vec3 w, n; in float none, deep, rim; uniform bool wet, there, plain, soil; uniform sampler2D picture, slopes, ground, sea; uniform vec4 around; uniform float height; uniform bool open; uniform sampler2DArray kinds; uniform vec4 box, field; uniform vec3 means[24]; out vec4 frag;
${LIGHT}
${WATER}
void main() {
  if (none > 0.001) discard;
  if (plain) { frag = vec4(0); return; }
  vec2 g = w.xy + eye.xy; vec3 m = normalize(n); float far = length(w);
  if (wet) {
    if (deep <= 0.0) discard;
    float d = deep, seen = 1.0; if (open && abs(w.z + eye.z - height) < 1.5) { vec2 o = seaAt(sea, g, around); d = mix(d, 60.0, o.r * o.r); seen = smoothstep(0.0, 1.0, o.g); } // where nobody knows the bottom, the sea is deep
    vec4 c = water(g, w, d); frag = vec4(c.rgb, c.a * seen); return;
  }
  if (soil) { // what lies there in the game: a colour for each point, and near also the texture of its kind
    vec2 at = (g - field.xy) / field.z, uv = (at + 0.5) / field.w; vec2 s = texture(slopes, uv).rg; m = normalize(vec3(s, sqrt(max(0.02, 1.0 - dot(s, s))))); vec3 c = texture(ground, uv).rgb;
    float near = clamp(1.25 - far / 700.0, 0.0, 1.0); ivec2 i = ivec2(floor(at)); vec2 f = fract(at), dx = dFdx(g), dy = dFdy(g);
    if (near > 0.0) { vec3 sum = vec3(0); for (int k = 0; k < 4; k++) { ivec2 o = ivec2(k & 1, k >> 1); int q = clamp(int(round(255.0 - texelFetch(ground, clamp(i + o, ivec2(0), ivec2(int(field.w) - 1)), 0).a * 255.0)), 0, 23);
      sum += textureGrad(kinds, vec3(g / 3.2, float(q)), dx / 3.2, dy / 3.2).rgb / max(means[q], vec3(0.05)) * (o.x == 1 ? f.x : 1.0 - f.x) * (o.y == 1 ? f.y : 1.0 - f.y); } c *= mix(vec3(1), sum, near); }
    c *= 0.88 + 0.24 * noise(g * 0.03) * noise(g * 0.007 + 9.0) + 0.06 * noise(g * 0.21);
    frag = vec4(haze(shine(c, m, w, 0.0), w), 1); return;
  }
  float a = noise(g * 0.016), b = noise(g * 0.13), d = noise(g * 1.1) * clamp(1.3 - far * 0.004, 0.0, 1.0), z = w.z + eye.z;
  vec3 grass = mix(vec3(0.29, 0.35, 0.18), vec3(0.45, 0.43, 0.25), smoothstep(0.25, 0.8, a * 0.65 + b * 0.35)), sand = mix(vec3(0.66, 0.55, 0.38), vec3(0.58, 0.47, 0.33), b), rock = mix(vec3(0.42, 0.38, 0.34), vec3(0.55, 0.49, 0.42), noise(vec2(z * 0.35, (g.x + g.y) * 0.05)));
  vec3 c = mix(grass, sand, smoothstep(0.62, 0.8, noise(g * 0.0035 + 3.0) * 0.8 + a * 0.2)); c = mix(rock, c, smoothstep(0.62, 0.82, m.z + (b - 0.5) * 0.12)); c *= 0.86 + 0.22 * d + 0.08 * b;
  if (there) c = mix(c, texture(picture, (g - box.xy) / (box.zw - box.xy)).rgb * 0.95, 0.85);
  frag = vec4(mix(haze(shine(c, m, w, 0.0), w), depth(normalize(w)), rim * 0.8), 1);
}`;

const rgb = (c) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16) / 255);
const sub3 = (a, b) => [a[0] - b[0], a[1] - b[1], a[2] - b[2]], dot3 = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
const cross3 = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
const unit3 = (a) => { const l = Math.hypot(...a) || 1; return a.map((x) => x / l); };

/* ---- forms ---- */

/** Every form lies in the cube from -0.5 to 0.5, its bottom at 0: six numbers for each corner. */
function makeForms() {
  const v = [], forms = [], corner = (p, n) => v.push(...p, ...n);
  const flat = (...pts) => { const n = unit3(cross3(sub3(pts[1], pts[0]), sub3(pts[2], pts[0]))); for (let i = 2; i < pts.length; i++) { corner(pts[0], n); corner(pts[i - 1], n); corner(pts[i], n); } };
  const form = (f) => { const from = v.length / 6; f(); forms.push([from, v.length / 6 - from]); };
  const a = -0.5, b = 0.5;
  form(() => { flat([a, a, 1], [b, a, 1], [b, b, 1], [a, b, 1]); flat([a, b, 0], [b, b, 0], [b, a, 0], [a, a, 0]); flat([b, a, 0], [b, b, 0], [b, b, 1], [b, a, 1]); flat([a, b, 0], [a, a, 0], [a, a, 1], [a, b, 1]); flat([b, b, 0], [a, b, 0], [a, b, 1], [b, b, 1]); flat([a, a, 0], [b, a, 0], [b, a, 1], [a, a, 1]); });
  const N = 16, round = (i) => [Math.cos(i / N * 2 * Math.PI) / 2, Math.sin(i / N * 2 * Math.PI) / 2];
  const barrel = (put) => { for (let i = 0; i < N; i++) { const p = round(i), q = round(i + 1), side = (r, z) => put([r[0], r[1], z], [r[0] * 2, r[1] * 2, 0]); side(p, 0); side(q, 0); side(q, 1); side(p, 0); side(q, 1); side(p, 1); for (const z of [0, 1]) { const n = [0, 0, z * 2 - 1]; put([0, 0, z], n); put([p[0], p[1], z], n); put([q[0], q[1], z], n); } } };
  form(() => barrel(corner));
  form(() => { flat([a, a, 1], [b, a, 0], [b, b, 0], [a, b, 1]); flat([a, b, 0], [b, b, 0], [b, a, 0], [a, a, 0]); flat([a, b, 0], [a, a, 0], [a, a, 1], [a, b, 1]); flat([a, a, 0], [b, a, 0], [a, a, 1]); flat([b, b, 0], [a, b, 0], [a, b, 1]); });
  form(() => barrel((p, n) => corner([p[2] - 0.5, p[1], p[0] + 0.5], [n[2], n[1], n[0]])));
  form(() => { const at = (i, j) => { const r = round(i), u = j / 5 * Math.PI / 2; return [[r[0] * Math.cos(u), r[1] * Math.cos(u), Math.sin(u)], unit3([r[0] * 2 * Math.cos(u), r[1] * 2 * Math.cos(u), Math.sin(u)])]; }; for (let i = 0; i < N; i++) for (let j = 0; j < 5; j++) for (const [x, y] of [[0, 0], [1, 0], [1, 1], [0, 0], [1, 1], [0, 1]]) corner(...at(i + x, j + y)); });
  return [new Float32Array(v), forms];
}

/* ---- the graphics card ---- */

function startGL() {
  const gl = G3.cv.getContext('webgl2', {antialias: true, alpha: false, powerPreference: 'high-performance'});
  if (!gl) return false;
  const program = (vs, fs) => {
    const p = gl.createProgram();
    for (const [kind, text] of [[gl.VERTEX_SHADER, vs], [gl.FRAGMENT_SHADER, fs]]) { const s = gl.createShader(kind); gl.shaderSource(s, text); gl.compileShader(s); if (!gl.getShaderParameter(s, gl.COMPILE_STATUS) && !gl.isContextLost()) throw new Error(gl.getShaderInfoLog(s)); gl.attachShader(p, s); }
    gl.linkProgram(p); const u = {};
    for (let i = 0, n = gl.getProgramParameter(p, gl.ACTIVE_UNIFORMS) || 0; i < n; i++) { const name = gl.getActiveUniform(p, i).name; u[name] = gl.getUniformLocation(p, name); }
    return {p, u};
  };
  G3.gl = gl; G3.parts = program(VERTEX, FRAGMENT); G3.floor = program(GROUND_V, GROUND_F); G3.sky = program(SKY_V, SKY_F); G3.field = program(LAND_V, LAND_F);
  const [corners, forms] = makeForms(); G3.forms = forms; G3.vao = gl.createVertexArray(); gl.bindVertexArray(G3.vao);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, corners, gl.STATIC_DRAW);
  for (const i of [0, 1]) { gl.enableVertexAttribArray(i); gl.vertexAttribPointer(i, 3, gl.FLOAT, false, 24, i * 12); }
  for (const i of [2, 3]) { gl.enableVertexAttribArray(i); gl.vertexAttribDivisor(i, 1); }
  G3.floorVao = gl.createVertexArray(); gl.bindVertexArray(G3.floorVao); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
  G3.still = gl.createBuffer(); G3.lively = gl.createBuffer(); G3.picture = null; G3.target = null; G3.shade = null; G3.heights = null; startLand(gl); startModels(gl, program); startNature(gl, program);
  // different kinds of samplers may never share a place, not even when they are not used
  for (const o of [G3.parts, G3.floor, G3.sky, G3.field]) { gl.useProgram(o.p); [['picture', 0], ['shade', 1], ['land', 2], ['water', 3], ['slopes', 7], ['ground', 8], ['kinds', 9]].forEach(([n, i]) => o.u[n] && gl.uniform1i(o.u[n], i)); }
  gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, null); gl.activeTexture(gl.TEXTURE0);
  gl.enable(gl.DEPTH_TEST);
  if (G3.block) sendBlock();
  return true;
}
function sendBlock() { const gl = G3.gl; gl.bindBuffer(gl.ARRAY_BUFFER, G3.still); gl.bufferData(gl.ARRAY_BUFFER, G3.block, gl.STATIC_DRAW);
  for (const {p, u} of [G3.parts, G3.solid]) { gl.useProgram(p); gl.uniform3fv(u['paints[0]'], G3.dyes); }
}

async function loadScene() {
  if (G3.loading || !M.data || G3.stamp === M.data.stamp) return;
  G3.loading = true;
  try {
    const r = await fetch('api/scene?stamp=' + G3.stamp, {credentials: 'same-origin'});
    if (r.status === 204) return;
    if (!r.ok) throw new Error(t('d3_fail'));
    const b = await r.arrayBuffer(), size = new DataView(b).getUint32(0, true), head = JSON.parse(new TextDecoder().decode(new Uint8Array(b, 4, size)));
    const many = head.groups.reduce((n, g) => n + g.n, 0); G3.block = new Uint8Array(b, 4 + size, many * 24); G3.values = new Float32Array(b, 4 + size, many * 6); G3.paint = new Uint8Array(b, 4 + size + many * 24); G3.dyes = new Float32Array(head.paints.flat()); G3.stamp = head.stamp; G3.phase = head.phase; G3.pick = null;
    let from = 0; G3.groups = head.groups.map((g) => { const head = /_(Top|Bottom)(Start|End)?$/.test(g.c), o = {cls: head ? g.c.replace(/_[A-Za-z]+$/, '_C') : g.c, look: g.c, head, kind: g.k, plan: g.l ? (/Conveyor/.test(g.c) ? 3 : 0) : g.k === 'floor' ? 1 : g.k === 'wall' ? 2 : 0, count: g.n, from, shape: shapeOf(g.c, g.l), way: !!g.l}; from += g.n; return o; }); G3.count = from;
    findGround(); if (!G3.placed) placeCamera();
    if (G3.gl) sendBlock();
  } finally { G3.loading = false; ask3D(); }
}
/** The save has no terrain. The ground is drawn just below the lowest parts of the factory. */
function findGround() {
  const z = []; for (const g of G3.groups) if (!g.way && !/^(BP_|Char_)/.test(g.cls)) for (let i = 0; i < g.count; i += 1 + (G3.count >> 15)) z.push(G3.values[(g.from + i) * 6 + 2]);
  z.sort((a, b) => a - b); G3.ground = z.length ? z[Math.floor(z.length * 0.02)] - 1.2 : 0;
}
/** Starts where most of the factory is, seen from above and from a side. */
function placeCamera() {
  const l = [[], [], []]; for (const g of G3.groups) if (!g.way && !/^(BP_|Char_)/.test(g.cls)) for (let i = 0; i < g.count; i += 1 + (G3.count >> 15)) for (const k of [0, 1, 2]) l[k].push(G3.values[(g.from + i) * 6 + k]);
  if (!l[0].length) return;
  // the busiest square of 200 m, the middle of a scattered world may be empty
  const cell = new Map(); let best = null, most = 0; l[0].forEach((x, i) => { const k = Math.floor(x / 200) + '|' + Math.floor(l[1][i] / 200), n = (cell.get(k) || 0) + 1; cell.set(k, n); if (n > most) { most = n; best = k; } });
  const inside = l[0].map((x, i) => i).filter((i) => Math.floor(l[0][i] / 200) + '|' + Math.floor(l[1][i] / 200) === best), mid = (k) => inside.map((i) => l[k][i]).sort((a, b) => a - b)[inside.length >> 1];
  G3.at = [mid(0), mid(1), mid(2)]; G3.far = 260; G3.placed = true;
}

/* ---- camera ---- */

function camera() {
  const W = G3.cv.width, H = G3.cv.height, cp = Math.cos(G3.pitch), front = [Math.cos(G3.yaw) * cp, Math.sin(G3.yaw) * cp, -Math.sin(G3.pitch)];
  const right = [-Math.sin(G3.yaw), Math.cos(G3.yaw), 0], up = cross3(front, right); // the axes of the game are left-handed
  G3.eye = sub3(G3.at, front.map((x) => x * G3.far));
  const land = landShown() ? landHeight(G3.eye[0], G3.eye[1]) : null; if (land !== null && G3.eye[2] < land + 1.5 && G3.at[2] > land - 3) G3.eye[2] = land + 1.5; // not under the ground
  const f = 1 / Math.tan(0.42), a = H / W, near = Math.max(0.2, G3.far * 0.02), end = 60000;
  const r = right.map((x) => x * f * a), u = up.map((x) => x * f), A = (end + near) / (end - near), B = -2 * end * near / (end - near);
  G3.front = front; G3.right = right; G3.up = up;
  G3.view = new Float32Array([r[0], u[0], front[0] * A, front[0], r[1], u[1], front[1] * A, front[1], r[2], u[2], front[2] * A, front[2], 0, 0, B, 0]);
}
/** Place on the screen of a place in the world, or null behind the camera. */
function onScreen(p) {
  const d = sub3(p, G3.eye), v = G3.view, w = dot3(d, G3.front); if (w < 0.3) return null;
  return [(1 + (v[0] * d[0] + v[4] * d[1] + v[8] * d[2]) / w) * G3.cv.width / 2, (1 - (v[1] * d[0] + v[5] * d[1] + v[9] * d[2]) / w) * G3.cv.height / 2, w];
}

/* ---- drawing ---- */

const ask3D = () => { if (G3.on && G3.gl && !G3.asked) G3.asked = requestAnimationFrame(frame3D); };

/** Where trains, vehicles, drones and players are now. They glide between two answers of the game. */
function movingThings(now) {
  const list = mapThings().filter((o) => o.live || o.client), seen = new Set(); let glide = false;
  for (const o of list) {
    const key = o.client ? playerKey(o.client) : o.kind + (o.raw.ID || o.raw.Name || o.n), to = [o.x / 100, o.y / 100, (o.z || 0) / 100, (o.r || 0) * Math.PI / 180, (o.tilt || 0) * Math.PI / 180]; seen.add(key);
    let m = G3.moving.get(key); if (!m) G3.moving.set(key, m = {from: to, to, at: now, now: to});
    m.thing = o; const train = o.kind === 'train', moved = to.some((x, i) => Math.abs(x - m.to[i]) > 0.001);
    if (train && (moved || m.railed !== G3.stamp)) { const far = gap3(to, m.now) > 400; railTrain(m, to, m.rail && !far ? trainSpot(m, now) : null, now); if (!moved) m.at = now; }
    if (moved) { m.from = Math.hypot(to[0] - m.now[0], to[1] - m.now[1]) > 400 ? to : m.now; m.to = to; m.at = now; }
    const k = Math.min(1, (now - m.at) / 4200); if (k < 1) glide = true;
    const turn = ((m.to[3] - m.from[3] + 3 * Math.PI) % (2 * Math.PI) + 2 * Math.PI) % (2 * Math.PI) - Math.PI;
    m.now = [0, 1, 2].map((i) => m.from[i] + (m.to[i] - m.from[i]) * k).concat(m.from[3] + turn * k, to[4]); if (train) trainNow(m, now);
  }
  for (const k of G3.moving.keys()) if (!seen.has(k)) G3.moving.delete(k);
  return glide;
}

/** Everything that moves, a train as all its cars. */
const livelyThings = () => [...G3.moving.values()].flatMap((m) => m.cars && m.thing.kind === 'train' ? m.cars.map((c) => ({thing: m.thing, ...c})) : [m]);

function frame3D(now) {
  G3.asked = 0; const gl = G3.gl, cv = G3.cv; if (!G3.on || !gl || !cv.width || gl.isContextLost() || !mapVisible()) { G3.last = 0; return; }
  const dt = Math.min(0.1, G3.last ? (now - G3.last) / 1000 : 0.016); G3.last = now;
  const flying = fly(dt), glide = movingThings(now);
  if (G3.follow) { const m = G3.moving.get(G3.follow); if (m) G3.at = [m.now[0], m.now[1], m.now[2] + 1]; else G3.follow = null; }
  camera(); chooseParts(flying ? dt : 0); chooseThings(); makeShade();
  gl.bindFramebuffer(gl.FRAMEBUFFER, null); gl.viewport(0, 0, cv.width, cv.height); gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
  drawSky(); drawGround(); drawLand(false); drawThings(0); drawParts(0); drawLand(true); drawBeams(); drawLabels();
  if (flying || glide) ask3D(); else G3.last = 0;
}
/** What every program needs for the light. */
function giveLight({u}) {
  const gl = G3.gl; if (u.view) gl.uniformMatrix4fv(u.view, false, G3.view); gl.uniform3fv(u.eye, G3.eye); gl.uniform1f(u.fog, fogNow()); gl.uniform1i(u.shaded, G3.shadeOn ? 1 : 0); if (G3.sunView) gl.uniformMatrix4fv(u.sunView, false, G3.sunView);
}
function drawSky() {
  const gl = G3.gl, {p, u} = G3.sky; gl.useProgram(p); giveLight(G3.sky); gl.bindVertexArray(G3.floorVao); gl.disable(gl.DEPTH_TEST); const f = Math.tan(0.42);
  gl.uniform1i(u.abyss, WILD.on && landShown() ? 1 : 0); gl.uniform3fv(u.front, G3.front); gl.uniform3fv(u.right, G3.right); gl.uniform3fv(u.up, G3.up); gl.uniform2f(u.wide, f * G3.cv.width / G3.cv.height, f); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); gl.enable(gl.DEPTH_TEST);
}
/** The factory as the sun sees it, around the place that is looked at. What is behind something there is in a shadow. */
function makeShade() {
  const gl = G3.gl; G3.shadeOn = !M.off.has('shadows') && G3.far < 900 && G3.count > 0; if (!G3.shadeOn) return;
  const N = 2048;
  if (!G3.shade) {
    const c = gl.createTexture(), f = gl.createFramebuffer(); gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, c); gl.texStorage2D(gl.TEXTURE_2D, 1, gl.DEPTH_COMPONENT24, N, N);
    for (const [k, v] of [[gl.TEXTURE_COMPARE_MODE, gl.COMPARE_REF_TO_TEXTURE], [gl.TEXTURE_COMPARE_FUNC, gl.LEQUAL], [gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]]) gl.texParameteri(gl.TEXTURE_2D, k, v);
    gl.bindFramebuffer(gl.FRAMEBUFFER, f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.TEXTURE_2D, c, 0); gl.drawBuffers([gl.NONE]); gl.readBuffer(gl.NONE); G3.shade = {c, f}; gl.activeTexture(gl.TEXTURE0);
  }
  const sun = unit3([-0.5, -0.62, 0.72]), x = unit3(cross3([0, 0, 1], sun)), y = cross3(sun, x), wide = Math.max(40, G3.far * 1.15), deep = 1500, cell = 2 * wide / N;
  // the middle keeps to whole points of the picture, or shadows would shiver while the camera moves
  const ax = Math.round(dot3(G3.at, x) / cell) * cell, ay = Math.round(dot3(G3.at, y) / cell) * cell, az = dot3(G3.at, sun);
  const ox = (dot3(G3.eye, x) - ax) / wide, oy = (dot3(G3.eye, y) - ay) / wide, oz = -(dot3(G3.eye, sun) - az) / deep;
  G3.sunView = new Float32Array([x[0] / wide, y[0] / wide, -sun[0] / deep, 0, x[1] / wide, y[1] / wide, -sun[1] / deep, 0, x[2] / wide, y[2] / wide, -sun[2] / deep, 0, ox, oy, oz, 1]);
  gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, null); gl.activeTexture(gl.TEXTURE0); // it cannot be read while it is made
  gl.bindFramebuffer(gl.FRAMEBUFFER, G3.shade.f); gl.viewport(0, 0, N, N); gl.clear(gl.DEPTH_BUFFER_BIT); gl.enable(gl.POLYGON_OFFSET_FILL); gl.polygonOffset(1.5, 3);
  const old = G3.view, on = G3.shadeOn; G3.view = G3.sunView; G3.shadeOn = false; drawParts(3); drawThings(3); drawLand(false, true); G3.view = old; G3.shadeOn = on; gl.disable(gl.POLYGON_OFFSET_FILL);
  gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, G3.shade.c); gl.activeTexture(gl.TEXTURE0);
}
const fogNow = () => 0.35 / Math.max(2500, G3.far * 3);
function drawGround() {
  if (WILD.on && landShown()) { drawSea(); return; }
  const gl = G3.gl, {p, u} = G3.floor;
  if (M.picture && G3.picture !== M.picture) {
    if (G3.texture) gl.deleteTexture(G3.texture);
    const most = Math.min(4096, gl.getParameter(gl.MAX_TEXTURE_SIZE)), c = document.createElement('canvas'), k = Math.min(1, most / Math.max(M.picture.width, M.picture.height)); c.width = Math.max(1, M.picture.width * k); c.height = Math.max(1, M.picture.height * k); c.getContext('2d').drawImage(M.picture, 0, 0, c.width, c.height);
    G3.texture = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, G3.texture); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, c); gl.generateMipmap(gl.TEXTURE_2D); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    G3.picture = M.picture;
  }
  gl.useProgram(p); giveLight(G3.floor); gl.bindVertexArray(G3.floorVao); gl.uniform1f(u.height, G3.ground); gl.uniform1i(u.lines, M.off.has('grid3') ? 0 : 1); sendLand(); gl.uniform1i(u.known, landShown() ? 1 : 0); gl.uniform4f(u.field, LAND.x, LAND.y, LAND.step, LAND.side);
  gl.uniform4f(u.box, WORLD.x0, WORLD.y0, WORLD.x1, WORLD.y1); gl.uniform1i(u.there, M.picture && !M.off.has('picture') ? 1 : 0); if (M.picture) gl.bindTexture(gl.TEXTURE_2D, G3.texture);
  gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
}
/** A thin light above every player, so that they are found from far away. */
function drawBeams() {
  const l = [...G3.moving.values()].filter((m) => m.thing.client); if (!l.length || M.off.has('player')) return;
  const gl = G3.gl, {p, u} = G3.parts, b = new ArrayBuffer(l.length * 24), v = new DataView(b), wide = Math.max(0.25, G3.far * 0.004); gl.useProgram(p); giveLight(G3.parts); gl.bindVertexArray(G3.vao);
  l.forEach((m, i) => { [m.now[0], m.now[1], m.now[2] + 2, 0].forEach((n, k) => v.setFloat32(i * 24 + k * 4, n, true)); v.setInt16(i * 24 + 22, 32767, true); });
  gl.bindBuffer(gl.ARRAY_BUFFER, G3.lively); gl.bufferData(gl.ARRAY_BUFFER, b, gl.DYNAMIC_DRAW); gl.vertexAttribPointer(2, 4, gl.FLOAT, false, 24, 0); gl.vertexAttribPointer(3, 4, gl.SHORT, true, 24, 16);
  gl.uniform1i(u.mode, 2); gl.uniform1i(u.along, 0); gl.uniform1f(u.whole, 1); gl.uniform1f(u.grow, 0); gl.uniform3f(u.off, 0, 0, 0); gl.uniform3f(u.size, wide, wide, Math.max(20, G3.far * 0.35)); gl.uniform3f(u.colour, 1, 0.55, 0.2); gl.uniform1f(u.alpha, 0.5);
  gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false); gl.drawArraysInstanced(gl.TRIANGLES, ...G3.forms[CYL], l.length); gl.depthMask(true); gl.disable(gl.BLEND);
}
/** mode 0 is the picture, 1 writes numbers of the parts instead of colours, to know what is under the mouse, 3 only depths for the shadows. */
function drawParts(mode) {
  const gl = G3.gl, {p, u} = G3.parts; gl.useProgram(p); gl.bindVertexArray(G3.vao);
  giveLight(G3.parts); gl.uniform1i(u.mode, mode); gl.uniform1f(u.grow, 0); gl.uniform1f(u.alpha, 1);
  const lively = livelyThings(), hide = new Set(M.off); if (lively.some((m) => m.thing.live)) hide.add('vehicle'); if (lively.some((m) => m.thing.client)) hide.add('player');
  const draw = (shape, from, count, base, plan, stride = 24, tone = null) => {
    gl.uniform1i(u.plan, plan || 0); gl.uniform1i(u.toned, tone ? 1 : 0); if (tone) gl.uniform3fv(u['tones[0]'], tone);
    gl.vertexAttribPointer(2, 4, gl.FLOAT, false, stride, from * stride); gl.vertexAttribPointer(3, 4, gl.SHORT, true, stride, from * stride + 16); if (stride === 28) gl.vertexAttribIPointer(4, 1, gl.UNSIGNED_INT, stride, from * stride + 24);
    gl.uniform1i(u.along, shape.along); gl.uniform1f(u.whole, shape.whole || 1); gl.uniform1i(u.base, base);
    for (const s of shape.pieces) {
      gl.uniform3f(u.off, s[1], s[2], s[3]); gl.uniform3f(u.size, s[4], s[5], s[6]); if (mode === 0) { const c = s[8] || (s[8] = rgb(s[7])); gl.uniform3fv(u.colour, c); } gl.uniform1f(u.edges, s[0] === BOX || s[0] === RAMP ? 1 : 0);
      gl.drawArraysInstanced(gl.TRIANGLES, ...G3.forms[s[0]], count);
    }
  };
  gl.bindBuffer(gl.ARRAY_BUFFER, G3.still);
  const hidden = (g) => hide.has(g.kind) || hide.has(g.cls) || mode === 3 && /PowerLine/.test(g.cls), real = MODELS.choice; gl.vertexAttribI4ui(4, 0, 0, 0, 0);
  for (const g of G3.groups) if (!hidden(g) && !(real && g.model)) draw(g.shape, g.from, g.count, g.from + 1, g.plan);
  if (real) { // the farthest ones of those that have a real shape
    gl.bindBuffer(gl.ARRAY_BUFFER, MODELS.buffer); gl.enableVertexAttribArray(4); gl.vertexAttribDivisor(4, 1);
    for (const g of G3.groups) if (!hidden(g) && g.model && g.model.n[2]) draw(g.shape, g.model.from[2], g.model.n[2], -1, g.plan, 28, mode ? null : toneOf(g.model.s));
    gl.disableVertexAttribArray(4); gl.vertexAttribI4ui(4, 0, 0, 0, 0);
  }
  G3.alive = [];
  if (lively.length) {
    const b = new ArrayBuffer(lively.length * 24), v = new DataView(b);
    lively.forEach((m, i) => { const [x, y, z, r, up = 0] = m.now, turn = [Math.sin(r / 2) * Math.sin(up / 2), -Math.cos(r / 2) * Math.sin(up / 2), Math.sin(r / 2) * Math.cos(up / 2), Math.cos(r / 2) * Math.cos(up / 2)]; [x, y, z, 0].forEach((n, k) => v.setFloat32(i * 24 + k * 4, n, true)); turn.forEach((n, k) => v.setInt16(i * 24 + 16 + k * 2, n * 32767, true)); });
    gl.bindBuffer(gl.ARRAY_BUFFER, G3.lively); gl.bufferData(gl.ARRAY_BUFFER, b, gl.DYNAMIC_DRAW);
    lively.forEach((m, i) => {
      const own = (m.cls || m.thing.c || '').replace(/_C$/, ''), cls = MACHINES[own] || MODELS.classes && MODELS.classes[own] ? own + '_C' : m.thing.kind === 'train' ? 'BP_Locomotive_C' : m.thing.kind === 'drone' ? 'BP_DroneTransport_C' : 'BP_Truck_C', id = (G3.count || 0) + 1 + i, s = modelsOn() && !m.thing.client ? modelOf(cls) : null;
      if (s && !s.lods) askShape(s); if (s && s.lods && s.lods.length) G3.alive.push([s, i, id]); else draw(shapeOf(cls), i, 1, id);
    });
  }
  if (real || G3.alive.length) { drawModels(mode, hidden); gl.useProgram(p); gl.bindVertexArray(G3.vao); }
  if (!mode && G3.pick) { // the chosen part shines through the others
    const i = G3.pick, g = G3.groups.find((x) => i >= x.from && i < x.from + x.count);
    if (g && real && g.model) {
      const o = G3.solid.u; gl.useProgram(G3.solid.p); giveLight(G3.solid); gl.uniform1i(o.mode, 2); gl.uniform1f(o.grow, 0.05); gl.uniform1f(o.alpha, 0.38); gl.uniform3f(o.colour, 1, 0.86, 0.35); gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.disable(gl.DEPTH_TEST);
      drawShape(g.model.s, 1, g.shape.along, g.shape.whole, G3.still, 24, i, 1, 2, false); gl.enable(gl.DEPTH_TEST); gl.disable(gl.BLEND); gl.bindVertexArray(null);
    } else if (g) { gl.bindBuffer(gl.ARRAY_BUFFER, G3.still); gl.uniform1i(u.mode, 2); gl.uniform1f(u.grow, 0.12); gl.uniform1f(u.alpha, 0.38); gl.uniform3f(u.colour, 1, 0.86, 0.35); gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA); gl.disable(gl.DEPTH_TEST); const s = g.shape; mode = 2; draw(s, i, 1, 0); gl.enable(gl.DEPTH_TEST); gl.disable(gl.BLEND); }
  }
}
function drawLabels() {
  const cv = G3.over, k = devicePixelRatio || 1, ctx = cv.getContext('2d'); if (cv.width !== G3.cv.width || cv.height !== G3.cv.height) { cv.width = G3.cv.width; cv.height = G3.cv.height; }
  ctx.clearRect(0, 0, cv.width, cv.height); ctx.textBaseline = 'middle';
  const glide = new Map([...G3.moving.values()].map((m) => [m.thing.client || m.thing, m.now])), q = M.find ? plainText(M.find) : '', list = [], taken = [];
  if (M.names || q) for (const o of mapThings()) {
    const text = thingName(o), hit = q && plainText(text).includes(q), named = o.k === 'player' || o.k === 'station' || o.k === 'hub' || o.n; if (!hit && (!named || !M.names)) continue;
    const n = glide.get(o.client || o), p = n ? n.slice(0, 3) : [o.x / 100, o.y / 100, (o.z || 0) / 100], high = o.k === 'player' ? 1.6 : o.k === 'station' ? 14 : o.k === 'vehicle' ? 6 : 5, s = onScreen([p[0], p[1], p[2] + high]);
    if (s && (hit || s[2] < (o.k === 'player' ? 1e5 : o.k === 'station' ? 1500 : 450))) list.push([s, text, o, hit]);
  }
  list.sort((a, b) => (b[3] || 0) - (a[3] || 0) || (b[2].k === 'player') - (a[2].k === 'player') || a[0][2] - b[0][2]);
  for (const [s, text, o, hit] of list.slice(0, 250)) {
    ctx.font = `${o.k === 'player' ? 'bold ' : ''}${12 * k}px "Segoe UI",system-ui,sans-serif`; const w = ctx.measureText(text).width + 8 * k, b = [s[0] - w / 2, s[1] - 9 * k, w, 18 * k];
    if (b[0] > cv.width || b[0] + w < 0 || b[1] > cv.height || b[1] < 0 || taken.some((c) => b[0] < c[0] + c[2] && c[0] < b[0] + b[2] && b[1] < c[1] + c[3] && c[1] < b[1] + b[3])) continue;
    taken.push(b); ctx.fillStyle = hit ? 'rgba(120,70,10,.9)' : 'rgba(17,22,27,.8)'; ctx.fillRect(...b); ctx.fillStyle = o.k === 'player' ? '#ffb27a' : '#e9eef2'; ctx.fillText(text, b[0] + 4 * k, s[1]);
  }
}

/* ---- choosing ---- */

/** What is under a place of the canvas: {thing, at, index} or null. */
function pick3D(px, py) {
  const gl = G3.gl, W = G3.cv.width, H = G3.cv.height; if (!gl || gl.isContextLost()) return null;
  if (!G3.target || G3.target.W !== W || G3.target.H !== H) {
    if (G3.target) { gl.deleteFramebuffer(G3.target.f); gl.deleteTexture(G3.target.c); gl.deleteRenderbuffer(G3.target.d); }
    const f = gl.createFramebuffer(), c = gl.createTexture(), d = gl.createRenderbuffer(); G3.target = {f, c, d, W, H};
    gl.bindTexture(gl.TEXTURE_2D, c); gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, W, H); gl.bindRenderbuffer(gl.RENDERBUFFER, d); gl.renderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, W, H);
    gl.bindFramebuffer(gl.FRAMEBUFFER, f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, c, 0); gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, d);
  }
  const x = Math.round(px), y = Math.round(H - py), R = 3, box = [Math.max(0, x - R), Math.max(0, y - R), 2 * R + 1, 2 * R + 1], b = new Uint8Array(box[2] * box[3] * 4);
  camera(); gl.bindFramebuffer(gl.FRAMEBUFFER, G3.target.f); gl.viewport(0, 0, W, H); gl.enable(gl.SCISSOR_TEST); gl.scissor(...box); gl.clearColor(0, 0, 0, 0); gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
  drawLand(false, true); drawThings(3); drawParts(1); gl.readPixels(...box, gl.RGBA, gl.UNSIGNED_BYTE, b); gl.disable(gl.SCISSOR_TEST); gl.bindFramebuffer(gl.FRAMEBUFFER, null);
  let id = 0, far = 99; for (let i = 0; i < b.length; i += 4) { const n = b[i] | b[i + 1] << 8 | b[i + 2] << 16, d = Math.hypot(i / 4 % box[2] - R, Math.floor(i / 4 / box[2]) - R); if (n && d < far) { id = n; far = d; } }
  if (!id) return null;
  if (id > G3.count) { const m = livelyThings()[id - G3.count - 1]; return m && {thing: m.thing, at: m.now, index: null}; }
  const i = id - 1, g = G3.groups.find((o) => i >= o.from && i < o.from + o.count), at = [...G3.values.subarray(i * 6, i * 6 + 3)];
  const known = !g.way && (M.data.named || []).find((o) => o.c === g.cls && Math.abs(o.x / 100 - at[0]) < 0.03 && Math.abs(o.y / 100 - at[1]) < 0.03 && Math.abs(o.z / 100 - at[2]) < 0.03);
  return {thing: known || {k: g.kind, c: g.cls, x: at[0] * 100, y: at[1] * 100, z: at[2] * 100}, at, index: i};
}
/** The place on the ground under the mouse. */
function groundAt(px, py) {
  camera(); const f = Math.tan(0.42), x = (px / G3.cv.width * 2 - 1) * f * G3.cv.width / G3.cv.height, y = (1 - py / G3.cv.height * 2) * f, d = unit3([0, 1, 2].map((i) => G3.front[i] + G3.right[i] * x + G3.up[i] * y)), at = (k) => G3.eye.map((e, i) => e + d[i] * k);
  if (landShown()) for (let k = 0, last = 0; k < 9000; last = k, k += Math.max(1, k * 0.01)) {
    const p = at(k), z = landHeight(p[0], p[1]); if (z === null || p[2] > z) continue;
    let a = last, b = k; for (let i = 0; i < 12; i++) { const m = (a + b) / 2, q = at(m), h = landHeight(q[0], q[1]); if (h !== null && q[2] < h) b = m; else a = m; }
    return at(b);
  }
  const k = (G3.ground - G3.eye[2]) / d[2]; return k > 0 && k < 9000 ? at(k) : null;
}

/* ---- moving around ---- */

function moveBy(side, forward, up) {
  G3.follow = M.follow = null; const c = Math.cos(G3.yaw), s = Math.sin(G3.yaw);
  G3.at = [Math.max(WORLD.x0, Math.min(WORLD.x1, G3.at[0] + c * forward - s * side)), Math.max(WORLD.y0, Math.min(WORLD.y1, G3.at[1] + s * forward + c * side)), Math.max(-2000, Math.min(4000, G3.at[2] + up))];
}
function fly(dt) {
  if (!G3.keys.size) return false;
  const on = (...l) => l.some((k) => G3.keys.has(k)) ? 1 : 0, v = Math.max(8, G3.far * 0.9) * (on('ShiftLeft', 'ShiftRight') ? 3 : 1) * dt, side = on('KeyD') - on('KeyA'), way = on('KeyW', 'ArrowUp') - on('KeyS', 'ArrowDown'), up = on('KeyE') - on('KeyQ'), turn = on('ArrowRight') - on('ArrowLeft');
  G3.yaw += turn * dt * 1.4; if (side || way || up) moveBy(side * v, way * v, up * v); return true;
}
function zoom3D(f) { G3.far = Math.max(3, Math.min(6000, G3.far / f)); ask3D(); }
function look3D(x, y, z) { G3.follow = M.follow = null; G3.at = [x, y, z === undefined ? G3.at[2] : z]; G3.far = Math.min(G3.far, 90); G3.placed = true; ask3D(); }

function set3D(on) {
  G3.on = on; try { localStorage.setItem('map-3d', on ? '1' : '0'); } catch (e) { /* optional */ }
  if (on && G3.cv && !G3.gl) {
    let ok = false; try { ok = startGL(); } catch (e) { console.error(e); }
    if (!ok) { G3.on = on = false; G3.gl = null; toast(t('d3_none'), true); }
  }
  if (M.box) M.box.classList.toggle('three', on);
  if (G3.cv && $('live-bar') && $('live-bar').contains(document.activeElement)) (on ? G3.cv : M.cv).focus({preventScroll: true}); // or the bar would not be drawn again
  mapInfo(null); drawLiveBar(); if (on) { if (M.follow) G3.follow = M.follow; loadScene().catch(report); if (!MODELS.classes) loadModels().catch(report); if (!WILD.on) loadNature().catch(report); } ask3D(); repaintMap();
}
function mount3D(box) {
  const cv = G3.cv = h('canvas', {class: 'gl', tabindex: '0', 'aria-label': t('d3')}), over = G3.over = h('canvas', {class: 'gl names', 'aria-hidden': 'true'});
  box.prepend(cv, over);
  const point = (e) => { const r = cv.getBoundingClientRect(), k = cv.width / r.width; return [(e.clientX - r.left) * k, (e.clientY - r.top) * k]; };
  const ptr = new Map(); let moved = 0, gap = 0, mid = null, slide = false;
  cv.addEventListener('pointerdown', (e) => { cv.focus({preventScroll: true}); cv.setPointerCapture(e.pointerId); if (!ptr.size) { moved = 0; slide = e.button !== 0 || e.shiftKey; } ptr.set(e.pointerId, point(e)); box.classList.add('drag'); });
  cv.addEventListener('pointermove', (e) => {
    const old = ptr.get(e.pointerId); if (!old) return; const p = point(e), dx = p[0] - old[0], dy = p[1] - old[1], step = 1.1 * G3.far / cv.height; ptr.set(e.pointerId, p); moved += Math.abs(dx) + Math.abs(dy);
    if (ptr.size === 2) { const [a, b] = [...ptr.values()], d = Math.hypot(a[0] - b[0], a[1] - b[1]), m = [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2]; if (gap) { zoom3D(d / gap); moveBy(-(m[0] - mid[0]) * step, (m[1] - mid[1]) * step, 0); } gap = d; mid = m; }
    else if (slide) moveBy(-dx * step, dy * step / Math.max(0.35, Math.sin(Math.abs(G3.pitch))), 0);
    else { const k = 0.0045 / (devicePixelRatio || 1); G3.yaw += dx * k; G3.pitch = Math.max(-0.5, Math.min(1.55, G3.pitch + dy * k)); }
    ask3D();
  });
  const choose = (p) => { const o = pick3D(...p); G3.pick = o ? o.index : null; mapInfo(o ? o.thing : null); ask3D(); return o; };
  const up = (e) => { const had = ptr.delete(e.pointerId); gap = 0; if (ptr.size) return; box.classList.remove('drag'); if (had && e.type === 'pointerup' && moved < 6) { const p = point(e), o = choose(p); if (e.button === 2) menu(e, p, o); } };
  const menu = (e, p, o) => {
    const at = o ? o.at : groundAt(...p); if (!at) return; const m = o && o.index === null && [...G3.moving].find(([, x]) => x.thing === o.thing), items = mapItems(o && o.thing, at[0], at[1]);
    popup({clientX: e.clientX, clientY: e.clientY}, [items[0], [t('d3_look'), () => look3D(...at)], m ? [t('d3_follow'), () => o.thing.client ? watchPlayer(o.thing.client, true) : (G3.follow = m[0], G3.far = Math.min(G3.far, 25), ask3D())] : false, ...items.slice(1)]);
  };
  cv.addEventListener('pointerup', up); cv.addEventListener('pointercancel', up); cv.addEventListener('contextmenu', (e) => { if (!e.shiftKey) e.preventDefault(); });
  cv.addEventListener('dblclick', (e) => { const p = point(e), o = pick3D(...p), at = o ? o.at : groundAt(...p); if (at) look3D(...at); });
  cv.addEventListener('wheel', (e) => { e.preventDefault(); zoom3D(Math.exp(-Math.max(-200, Math.min(200, e.deltaY * (e.deltaMode ? 40 : 1))) / 450)); }, {passive: false});
  const KEYS = ['KeyW', 'KeyA', 'KeyS', 'KeyD', 'KeyQ', 'KeyE', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'ShiftLeft', 'ShiftRight'];
  cv.addEventListener('keydown', (e) => { if (e.ctrlKey || e.metaKey || e.altKey) return; if (KEYS.includes(e.code)) { e.preventDefault(); G3.keys.add(e.code); ask3D(); } else if (e.key === '+' || e.key === '=') zoom3D(1.4); else if (e.key === '-') zoom3D(1 / 1.4); else if (e.key === 'Escape') { G3.pick = null; G3.follow = M.follow = null; mapInfo(null); ask3D(); } });
  cv.addEventListener('keyup', (e) => G3.keys.delete(e.code)); cv.addEventListener('blur', () => G3.keys.clear());
  cv.addEventListener('webglcontextlost', (e) => { e.preventDefault(); G3.texture = G3.shade = G3.heights = null; });
  cv.addEventListener('webglcontextrestored', () => { try { startGL(); } catch (e) { console.error(e); } ask3D(); });
  if (G3.on) set3D(true);
}
