'use strict';
(function () {
const wrap = document.getElementById('hero3d');
if (!wrap) return;
const CDN = 'https://cdn.jsdelivr.net/npm/three@0.160.0/build/three.module.js';
const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
function fallback() { wrap.classList.add('scene-off'); }
let webgl = false;
try {
const c = document.createElement('canvas');
webgl = !!(window.WebGLRenderingContext && (c.getContext('webgl') || c.getContext('experimental-webgl')));
} catch (e) { webgl = false; }
if (!webgl) { fallback(); return; }
import(CDN).then(function (THREE) { boot(THREE); }).catch(fallback);
function boot(THREE) {
let renderer;
try { renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true }); }
catch (e) { fallback(); return; }
renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
wrap.appendChild(renderer.domElement);
const scene = new THREE.Scene();
const camera = new THREE.PerspectiveCamera(38, 1, 0.1, 120);
scene.add(new THREE.AmbientLight(0xffffff, 0.5));
const key = new THREE.DirectionalLight(0xffffff, 1.2); key.position.set(5, 7, 6); scene.add(key);
const rim = new THREE.DirectionalLight(0xffffff, 0.55); rim.position.set(-6, 3, -5); scene.add(rim);
const fill = new THREE.DirectionalLight(0xffffff, 0.22); fill.position.set(0, -4, 4); scene.add(fill);
const matBody = new THREE.MeshStandardMaterial({ color: 0x0d0d0f, roughness: 0.5, metalness: 0.35 });
const matDark = new THREE.MeshStandardMaterial({ color: 0x050505, roughness: 0.7, metalness: 0.2 });
const matKey = new THREE.MeshStandardMaterial({ color: 0x141417, roughness: 0.6, metalness: 0.25 });
const matWhite = new THREE.MeshStandardMaterial({ color: 0xffffff, roughness: 0.3, metalness: 0.1 });
const matGloss = new THREE.MeshStandardMaterial({ color: 0xffffff, roughness: 0.12, metalness: 0.55 });
const matSteel = new THREE.MeshStandardMaterial({ color: 0xffffff, roughness: 0.3, metalness: 0.4 });
const edgeMat = new THREE.LineBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.5 });
const ventMat = new THREE.MeshBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.3 });
const glowMat = new THREE.MeshBasicMaterial({ color: 0xffffff });
const rimLight = new THREE.MeshBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.4 });
function roundedShape(w, h, r) {
const s = new THREE.Shape();
const x = -w / 2, y = -h / 2;
r = Math.max(0.001, Math.min(r, w / 2 - 0.001, h / 2 - 0.001));
s.moveTo(x + r, y);
s.lineTo(x + w - r, y);
s.absarc(x + w - r, y + r, r, -Math.PI / 2, 0, false);
s.lineTo(x + w, y + h - r);
s.absarc(x + w - r, y + h - r, r, 0, Math.PI / 2, false);
s.lineTo(x + r, y + h);
s.absarc(x + r, y + h - r, r, Math.PI / 2, Math.PI, false);
s.lineTo(x, y + r);
s.absarc(x + r, y + r, r, Math.PI, Math.PI * 1.5, false);
return s;
}
function extrudeGeo(w, h, d, r, bevel) {
const b = Math.min(bevel, d * 0.45);
const geo = new THREE.ExtrudeGeometry(roundedShape(w, h, r), {
depth: Math.max(0.001, d - b * 2),
bevelEnabled: b > 0.0005,
bevelThickness: b,
bevelSize: b * 0.9,
bevelOffset: 0,
bevelSegments: 3,
curveSegments: 10
});
geo.center();
return geo;
}
function part(geo, mat) {
const g = new THREE.Group();
g.add(new THREE.Mesh(geo, mat));
g.add(new THREE.LineSegments(new THREE.EdgesGeometry(geo, 22), edgeMat));
return g;
}
function slab(w, h, d, r, mat, bevel) {
return part(extrudeGeo(w, h, d, r, bevel === undefined ? 0.01 : bevel), mat);
}
function flat(w, h, d, r, mat, bevel) {
const g = slab(w, h, d, r, mat, bevel);
g.rotation.x = -Math.PI / 2;
return g;
}
function cyl(rT, rB, h, seg, mat) {
return part(new THREE.CylinderGeometry(rT, rB, h, seg), mat);
}
function torus(r, t, mat) {
return part(new THREE.TorusGeometry(r, t, 20, 36), mat);
}
function slot(w, h, mat) {
return slab(w, h, 0.014, Math.min(h * 0.45, 0.016), mat, 0.003);
}
function screenTexture(w, h, title, lines) {
const cv = document.createElement('canvas'); cv.width = w; cv.height = h;
const g = cv.getContext('2d');
g.fillStyle = '#0a0a0c'; g.fillRect(0, 0, w, h);
g.fillStyle = 'rgba(255,255,255,0.08)'; g.fillRect(0, 0, w, Math.round(h * 0.09));
g.fillStyle = '#ffffff';
const r = Math.max(2, h * 0.012);
[0.035, 0.075, 0.115].forEach(function (x) {
g.beginPath(); g.arc(w * x, h * 0.045, r, 0, 7); g.fill();
});
const fs = Math.round(h * 0.05);
g.font = '600 ' + fs + 'px ui-monospace, Consolas, monospace';
g.fillStyle = '#d6d6da'; g.fillText(title, w * 0.17, h * 0.062);
g.font = fs + 'px ui-monospace, Consolas, monospace';
lines.forEach(function (ln, i) {
g.fillStyle = ln.charAt(0) === '$' || ln.charAt(0) === '~' ? '#ffffff' : '#8e8e93';
g.fillText(ln, w * 0.05, h * (0.19 + i * 0.09));
});
const tex = new THREE.CanvasTexture(cv);
tex.anisotropy = 4; tex.colorSpace = THREE.SRGBColorSpace;
return tex;
}
function screenMat(tex) {
return new THREE.MeshStandardMaterial({
map: tex, emissive: 0xffffff, emissiveMap: tex, emissiveIntensity: 0.6,
roughness: 0.35, metalness: 0.1
});
}
function roundedScreen(w, h, r, tex) {
const geo = new THREE.ShapeGeometry(roundedShape(w, h, r), 12);
const pos = geo.attributes.position;
const uv = geo.attributes.uv;
for (let i = 0; i < uv.count; i++) {
uv.setXY(i, (pos.getX(i) + w / 2) / w, (pos.getY(i) + h / 2) / h);
}
uv.needsUpdate = true;
return new THREE.Mesh(geo, screenMat(tex));
}
const logoMat = new THREE.MeshStandardMaterial({
color: 0xffffff, roughness: 0.35, metalness: 0.1, transparent: true, alphaTest: 0.05
});
const logoMarks = [];
function logoMark(size) {
const g = new THREE.Group();
const mark = new THREE.Mesh(new THREE.PlaneGeometry(size, size), logoMat);
mark.position.z = 0.001;
g.add(mark); logoMarks.push(mark);
return g;
}
new THREE.TextureLoader().load('image/logo/jocray.png', function (tex) {
const img = tex.image || {};
const iw = img.naturalWidth || img.width || 1, ih = img.naturalHeight || img.height || 1;
let whiteTex = tex;
try {
const cv = document.createElement('canvas');
cv.width = iw; cv.height = ih;
const g = cv.getContext('2d');
g.drawImage(img, 0, 0, iw, ih);
const data = g.getImageData(0, 0, iw, ih);
const px = data.data;
for (let i = 0; i < px.length; i += 4) {
if (px[i + 3] > 0) { px[i] = 255; px[i + 1] = 255; px[i + 2] = 255; }
}
g.putImageData(data, 0, 0);
whiteTex = new THREE.CanvasTexture(cv);
} catch (e) { whiteTex = tex; }
whiteTex.colorSpace = THREE.SRGBColorSpace;
whiteTex.anisotropy = 4;
logoMat.map = whiteTex;
logoMat.needsUpdate = true;
const a = iw / ih;
logoMarks.forEach(function (m) { m.scale.set(a >= 1 ? 1 : a, a >= 1 ? 1 / a : 1, 1); });
if (reduce) renderer.render(scene, camera);
}, undefined, function () {
logoMarks.forEach(function (m) { m.visible = false; });
if (reduce) renderer.render(scene, camera);
});
const m4 = new THREE.Matrix4();
const laptop = new THREE.Group();
laptop.add(flat(2.0, 1.4, 0.1, 0.09, matBody, 0.016));
const well = flat(1.78, 0.8, 0.014, 0.05, matDark, 0.004);
well.position.set(0, 0.052, -0.13); laptop.add(well);
const keyGeo = extrudeGeo(0.122, 0.122, 0.02, 0.022, 0.004); keyGeo.rotateX(-Math.PI / 2);
const keyRimGeo = extrudeGeo(0.14, 0.14, 0.006, 0.028, 0.002); keyRimGeo.rotateX(-Math.PI / 2);
const keys = new THREE.InstancedMesh(keyGeo, matKey, 54);
const keyRims = new THREE.InstancedMesh(keyRimGeo, rimLight, 54);
let ki = 0;
for (let row = 0; row < 4; row++) {
for (let col = 0; col < 12; col++) {
const kx = -0.792 + col * 0.144, kz = -0.42 + row * 0.15;
m4.setPosition(kx, 0.066, kz); keys.setMatrixAt(ki, m4);
m4.setPosition(kx, 0.059, kz); keyRims.setMatrixAt(ki, m4);
ki++;
}
}
[-0.792, -0.648, -0.504, 0.504, 0.648, 0.792].forEach(function (x) {
m4.setPosition(x, 0.066, 0.18); keys.setMatrixAt(ki, m4);
m4.setPosition(x, 0.059, 0.18); keyRims.setMatrixAt(ki, m4);
ki++;
});
keys.instanceMatrix.needsUpdate = true;
keyRims.instanceMatrix.needsUpdate = true;
laptop.add(keyRims); laptop.add(keys);
const spaceRim = flat(0.68, 0.14, 0.006, 0.028, rimLight, 0.002);
spaceRim.position.set(0, 0.059, 0.18); laptop.add(spaceRim);
const space = flat(0.66, 0.122, 0.02, 0.022, matKey, 0.004);
space.position.set(0, 0.066, 0.18); laptop.add(space);
const padFrame = flat(0.56, 0.36, 0.008, 0.04, matDark, 0.002);
padFrame.position.set(0, 0.053, 0.45); laptop.add(padFrame);
const pad = flat(0.52, 0.32, 0.01, 0.035, matWhite, 0.003);
pad.position.set(0, 0.056, 0.45); laptop.add(pad);
const padGlass = flat(0.48, 0.28, 0.004, 0.03, matGloss, 0.001);
padGlass.position.set(0, 0.062, 0.45); laptop.add(padGlass);
const notch = part(new THREE.CylinderGeometry(0.09, 0.09, 0.3, 20, 1, false, Math.PI, Math.PI), matDark);
notch.rotation.z = Math.PI / 2;
notch.scale.set(1, 1, 0.4);
notch.position.set(0, 0.05, 0.685); laptop.add(notch);
[[-0.8, -0.52], [0.8, -0.52], [-0.8, 0.52], [0.8, 0.52]].forEach(function (p) {
const foot = cyl(0.05, 0.055, 0.016, 20, matDark);
foot.position.set(p[0], -0.056, p[1]); laptop.add(foot);
});
const usbL1 = slot(0.1, 0.034, matDark); usbL1.rotation.y = -Math.PI / 2; usbL1.position.set(-1.0, 0.005, -0.3); laptop.add(usbL1);
const usbL2 = slot(0.1, 0.034, matDark); usbL2.rotation.y = -Math.PI / 2; usbL2.position.set(-1.0, 0.005, -0.08); laptop.add(usbL2);
const hdmi = slot(0.17, 0.05, matDark); hdmi.rotation.y = Math.PI / 2; hdmi.position.set(1.0, 0.005, -0.28); laptop.add(hdmi);
const usbR = slot(0.1, 0.034, matDark); usbR.rotation.y = Math.PI / 2; usbR.position.set(1.0, 0.005, -0.02); laptop.add(usbR);
const jack = cyl(0.017, 0.017, 0.014, 20, matDark); jack.rotation.z = Math.PI / 2; jack.position.set(1.0, 0.005, 0.18); laptop.add(jack);
const dots = new THREE.InstancedMesh(new THREE.CylinderGeometry(0.0065, 0.0065, 0.004, 10), ventMat, 56);
let di = 0;
for (let s = 0; s < 2; s++) {
const sx = s === 0 ? -1 : 1;
for (let col = 0; col < 2; col++) {
for (let row = 0; row < 14; row++) {
m4.setPosition(sx * (0.915 + col * 0.035), 0.051, -0.47 + row * 0.048);
dots.setMatrixAt(di++, m4);
}
}
}
dots.instanceMatrix.needsUpdate = true; laptop.add(dots);
const hinge = cyl(0.034, 0.034, 1.86, 20, matDark);
hinge.rotation.z = Math.PI / 2; hinge.position.set(0, 0.05, -0.68); laptop.add(hinge);
[-0.82, 0.82].forEach(function (x) {
const cap = cyl(0.046, 0.046, 0.09, 20, matKey);
cap.rotation.z = Math.PI / 2; cap.position.set(x, 0.05, -0.68); laptop.add(cap);
});
const lid = new THREE.Group();
const lidShell = slab(2.0, 1.3, 0.055, 0.09, matBody, 0.012);
lidShell.position.y = 0.65; lid.add(lidShell);
const bezel = slab(1.9, 1.2, 0.012, 0.06, matDark, 0.003);
bezel.position.set(0, 0.65, 0.032); lid.add(bezel);
const scr = roundedScreen(1.78, 1.06, 0.045, screenTexture(640, 400, 'sil-cloud — console', [
'$ sil-cloud serve --token ****',
'SIL Cloud 0.1.2 — JOCRAY',
'console: http://127.0.0.1:8080/',
'locations: 3 running / 4 total',
'watchdog 2s · cluster 5s · bot on',
'$ _'
]));
scr.position.set(0, 0.65, 0.041); lid.add(scr);
const camRing = torus(0.014, 0.0035, matWhite); camRing.position.set(0, 1.222, 0.04); lid.add(camRing);
const camLens = cyl(0.01, 0.01, 0.008, 20, matGloss); camLens.rotation.x = Math.PI / 2; camLens.position.set(0, 1.222, 0.04); lid.add(camLens);
const camLed = new THREE.Mesh(new THREE.CircleGeometry(0.0045, 12), glowMat);
camLed.position.set(0.05, 1.222, 0.04); lid.add(camLed);
const logo = logoMark(0.2);
logo.position.set(0, 0.65, -0.041); logo.rotation.y = Math.PI; lid.add(logo);
lid.position.set(0, 0.05, -0.7); lid.rotation.x = -0.32; laptop.add(lid);
const phone = new THREE.Group();
phone.add(slab(0.735, 1.515, 0.05, 0.13, matSteel, 0.008));
phone.add(slab(0.72, 1.5, 0.085, 0.12, matBody, 0.012));
const ps = roundedScreen(0.64, 1.4, 0.09, screenTexture(320, 640, 'Termux', [
'~ $ sil-cloud serve',
'console: 127.0.0.1:8080',
'termux · arm64',
'bot: online',
'locations: 2/2 running',
'~ $ _'
]));
ps.position.z = 0.046; phone.add(ps);
const island = slab(0.2, 0.055, 0.008, 0.026, matDark, 0.002);
island.position.set(0, 0.6, 0.049); phone.add(island);
const islLens = cyl(0.011, 0.011, 0.006, 20, matGloss);
islLens.rotation.x = Math.PI / 2; islLens.position.set(0.055, 0.6, 0.052); phone.add(islLens);
const earpiece = slab(0.16, 0.014, 0.006, 0.006, matKey, 0.0015);
earpiece.position.set(0, 0.722, 0.043); phone.add(earpiece);
const pwrBtn = slab(0.03, 0.17, 0.02, 0.012, matWhite, 0.004);
pwrBtn.rotation.y = Math.PI / 2; pwrBtn.position.set(0.372, 0.18, 0); phone.add(pwrBtn);
const volBtn = slab(0.03, 0.24, 0.02, 0.012, matWhite, 0.004);
volBtn.rotation.y = -Math.PI / 2; volBtn.position.set(-0.372, 0.32, 0); phone.add(volBtn);
const usbPhone = slot(0.14, 0.032, matDark);
usbPhone.rotation.x = Math.PI / 2; usbPhone.position.set(0, -0.752, 0); phone.add(usbPhone);
const pHoles = new THREE.InstancedMesh(new THREE.CylinderGeometry(0.008, 0.008, 0.01, 10), matKey, 7);
for (let i = 0; i < 6; i++) { m4.setPosition(0.12 + i * 0.032, -0.75, 0); pHoles.setMatrixAt(i, m4); }
m4.setPosition(-0.18, -0.75, 0); pHoles.setMatrixAt(6, m4);
pHoles.instanceMatrix.needsUpdate = true; phone.add(pHoles);
const rearGlass = slab(0.68, 1.46, 0.008, 0.11, matDark, 0.002);
rearGlass.position.z = -0.044; phone.add(rearGlass);
const camBlock = slab(0.3, 0.32, 0.024, 0.075, matKey, 0.005);
camBlock.position.set(-0.15, 0.5, -0.055); phone.add(camBlock);
[[-0.07, 0.075], [-0.07, -0.075], [0.07, 0]].forEach(function (p) {
const lx = -0.15 + p[0], ly = 0.5 + p[1];
const lensRing = torus(0.05, 0.007, matWhite); lensRing.position.set(lx, ly, -0.069); phone.add(lensRing);
const lens = cyl(0.042, 0.042, 0.014, 24, matDark); lens.rotation.x = Math.PI / 2; lens.position.set(lx, ly, -0.068); phone.add(lens);
const pupil = cyl(0.018, 0.018, 0.016, 20, matGloss); pupil.rotation.x = Math.PI / 2; pupil.position.set(lx, ly, -0.069); phone.add(pupil);
});
const flash = new THREE.Mesh(new THREE.CircleGeometry(0.02, 16), matWhite);
flash.rotation.y = Math.PI; flash.position.set(-0.08, 0.62, -0.068); phone.add(flash);
const phoneLogo = logoMark(0.28);
phoneLogo.position.set(0, -0.1, -0.049); phoneLogo.rotation.y = Math.PI; phone.add(phoneLogo);
const mini = new THREE.Group();
mini.add(flat(1.7, 1.1, 0.5, 0.12, matBody, 0.02));
const mTop = flat(1.5, 0.6, 0.014, 0.08, matGloss, 0.004);
mTop.position.set(0, 0.252, 0.18); mini.add(mTop);
const miniLogo = logoMark(0.34);
miniLogo.rotation.x = -Math.PI / 2; miniLogo.position.set(0, 0.262, 0.18); mini.add(miniLogo);
for (let i = 0; i < 6; i++) {
const vent = new THREE.Mesh(new THREE.PlaneGeometry(1.2, 0.02), ventMat);
vent.rotation.x = -Math.PI / 2; vent.position.set(0, 0.2515, -0.45 + i * 0.05); mini.add(vent);
}
for (let s = 0; s < 2; s++) {
for (let i = 0; i < 8; i++) {
const v = new THREE.Mesh(new THREE.PlaneGeometry(0.02, 0.3), ventMat);
v.rotation.y = s === 0 ? -Math.PI / 2 : Math.PI / 2;
v.position.set(s === 0 ? -0.852 : 0.852, 0, -0.36 + i * 0.1); mini.add(v);
}
}
for (let i = 0; i < 5; i++) {
const v = new THREE.Mesh(new THREE.PlaneGeometry(1.2, 0.022), ventMat);
v.rotation.y = Math.PI; v.position.set(0, -0.12 + i * 0.07, -0.552); mini.add(v);
}
[[-0.7, -0.42], [0.7, -0.42], [-0.7, 0.42], [0.7, 0.42]].forEach(function (p) {
const f = cyl(0.06, 0.065, 0.02, 20, matDark);
f.position.set(p[0], -0.258, p[1]); mini.add(f);
});
const usbA1 = slot(0.16, 0.06, matDark); usbA1.position.set(-0.62, -0.06, 0.551); mini.add(usbA1);
const usbA2 = slot(0.16, 0.06, matDark); usbA2.position.set(-0.42, -0.06, 0.551); mini.add(usbA2);
const tongue1 = new THREE.Mesh(new THREE.PlaneGeometry(0.11, 0.016), matWhite);
tongue1.position.set(-0.62, -0.06, 0.559); mini.add(tongue1);
const tongue2 = new THREE.Mesh(new THREE.PlaneGeometry(0.11, 0.016), matWhite);
tongue2.position.set(-0.42, -0.06, 0.559); mini.add(tongue2);
const usbC = slot(0.1, 0.036, matDark); usbC.position.set(-0.22, -0.06, 0.551); mini.add(usbC);
const eth = slot(0.17, 0.13, matDark); eth.position.set(0.04, -0.02, 0.551); mini.add(eth);
const ethPins = new THREE.Mesh(new THREE.PlaneGeometry(0.1, 0.03), ventMat);
ethPins.position.set(0.04, 0.005, 0.559); mini.add(ethPins);
const ethLed1 = new THREE.Mesh(new THREE.CircleGeometry(0.008, 10), glowMat);
ethLed1.position.set(-0.025, 0.055, 0.559); mini.add(ethLed1);
const ethLed2 = new THREE.Mesh(new THREE.CircleGeometry(0.008, 10), glowMat);
ethLed2.position.set(0.105, 0.055, 0.559); mini.add(ethLed2);
const pwrRing = torus(0.05, 0.007, glowMat); pwrRing.position.set(0.35, 0.08, 0.553); mini.add(pwrRing);
const pwrCap = cyl(0.042, 0.042, 0.012, 24, matKey); pwrCap.rotation.x = Math.PI / 2; pwrCap.position.set(0.35, 0.08, 0.551); mini.add(pwrCap);
const pwrGlyph = new THREE.Mesh(new THREE.RingGeometry(0.016, 0.023, 20), glowMat);
pwrGlyph.position.set(0.35, 0.08, 0.559); mini.add(pwrGlyph);
const led = new THREE.Mesh(new THREE.CircleGeometry(0.012, 16), glowMat);
led.position.set(0.62, 0.08, 0.552); mini.add(led);
const gp = new THREE.Group();
const gpShape = new THREE.Shape();
gpShape.moveTo(-0.23, 0.1);
gpShape.bezierCurveTo(-0.33, 0.12, -0.4, 0.03, -0.38, -0.08);
gpShape.bezierCurveTo(-0.36, -0.2, -0.3, -0.26, -0.23, -0.22);
gpShape.bezierCurveTo(-0.17, -0.185, -0.13, -0.13, -0.07, -0.12);
gpShape.lineTo(0.07, -0.12);
gpShape.bezierCurveTo(0.13, -0.13, 0.17, -0.185, 0.23, -0.22);
gpShape.bezierCurveTo(0.3, -0.26, 0.36, -0.2, 0.38, -0.08);
gpShape.bezierCurveTo(0.4, 0.03, 0.33, 0.12, 0.23, 0.1);
gpShape.bezierCurveTo(0.1, 0.125, -0.1, 0.125, -0.23, 0.1);
const gpGeo = new THREE.ExtrudeGeometry(gpShape, {
depth: 0.05, bevelEnabled: true, bevelThickness: 0.02, bevelSize: 0.02,
bevelSegments: 4, curveSegments: 18
});
gpGeo.center(); gpGeo.rotateX(-Math.PI / 2);
gp.add(part(gpGeo, matBody));
function stick(x, z) {
const g = new THREE.Group();
const stem = cyl(0.02, 0.024, 0.035, 20, matDark); stem.position.y = 0.055; g.add(stem);
const cap = cyl(0.046, 0.05, 0.018, 24, matKey); cap.position.y = 0.078; g.add(cap);
const rimT = torus(0.04, 0.007, matWhite); rimT.rotation.x = -Math.PI / 2; rimT.position.y = 0.088; g.add(rimT);
const dish = new THREE.Mesh(new THREE.CircleGeometry(0.034, 20), matDark);
dish.rotation.x = -Math.PI / 2; dish.position.y = 0.0855; g.add(dish);
g.position.set(x, 0, z);
return g;
}
gp.add(stick(-0.17, -0.03));
gp.add(stick(0.08, 0.07));
const dpH = flat(0.1, 0.034, 0.016, 0.012, matKey, 0.004); dpH.position.set(-0.07, 0.052, 0.075); gp.add(dpH);
const dpV = flat(0.034, 0.1, 0.016, 0.012, matKey, 0.004); dpV.position.set(-0.07, 0.052, 0.075); gp.add(dpV);
[[0, -0.048], [0.048, 0], [0, 0.048], [-0.048, 0]].forEach(function (p) {
const b = cyl(0.022, 0.024, 0.016, 20, matWhite);
b.position.set(0.17 + p[0], 0.052, -0.03 + p[1]); gp.add(b);
});
const pillL = flat(0.045, 0.018, 0.01, 0.008, matWhite, 0.002); pillL.position.set(-0.035, 0.05, -0.07); gp.add(pillL);
const pillR = flat(0.045, 0.018, 0.01, 0.008, matWhite, 0.002); pillR.position.set(0.035, 0.05, -0.07); gp.add(pillR);
const home = torus(0.018, 0.005, matWhite); home.rotation.x = -Math.PI / 2; home.position.set(0, 0.052, -0.02); gp.add(home);
function bumper(x, yaw) {
const b = flat(0.16, 0.045, 0.028, 0.02, matKey, 0.006);
const w = new THREE.Group(); w.add(b);
w.position.set(x, 0.04, -0.125); w.rotation.y = yaw;
return w;
}
gp.add(bumper(-0.21, -0.15));
gp.add(bumper(0.21, 0.15));
gp.position.set(0.1, -0.42, 1.0); gp.rotation.y = 0.35; mini.add(gp);
const cableCurve = new THREE.CatmullRomCurve3([
new THREE.Vector3(0.05, -0.4, 0.86),
new THREE.Vector3(-0.04, -0.46, 0.78),
new THREE.Vector3(-0.2, -0.42, 0.68),
new THREE.Vector3(-0.27, -0.24, 0.62),
new THREE.Vector3(-0.22, -0.06, 0.565)
]);
mini.add(new THREE.Mesh(new THREE.TubeGeometry(cableCurve, 40, 0.011, 8), matWhite));
const plug = slab(0.05, 0.026, 0.06, 0.012, matWhite, 0.004);
plug.position.set(0.05, -0.4, 0.88); mini.add(plug);
const group = new THREE.Group();
group.add(laptop); group.add(phone); group.add(mini); scene.add(group);
const ring = new THREE.Mesh(new THREE.RingGeometry(3.2, 3.3, 72),
new THREE.MeshBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.12, side: THREE.DoubleSide }));
ring.rotation.x = -Math.PI / 2; scene.add(ring);
const ring2 = new THREE.Mesh(new THREE.RingGeometry(2.2, 2.24, 72),
new THREE.MeshBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.06, side: THREE.DoubleSide }));
ring2.rotation.x = -Math.PI / 2; scene.add(ring2);
let portrait = null;
function layout(aspect) {
const p = aspect < 0.85;
if (p === portrait) return;
portrait = p;
if (p) {
laptop.position.set(-0.15, 0.85, -0.55); laptop.rotation.y = 0.4; laptop.scale.setScalar(0.92);
phone.position.set(-0.62, -0.5, 0.55); phone.rotation.y = -0.12; phone.scale.setScalar(1);
mini.position.set(0.78, -0.62, -0.3); mini.rotation.y = -0.45; mini.scale.setScalar(0.92);
ring.scale.setScalar(0.52); ring2.scale.setScalar(0.52);
ring.position.y = ring2.position.y = -1.05;
} else {
laptop.position.set(-1.95, -0.1, -0.55); laptop.rotation.y = 0.55; laptop.scale.setScalar(1.06);
phone.position.set(0.12, 0.05, 0.85); phone.rotation.y = -0.22; phone.scale.setScalar(1.04);
mini.position.set(1.95, -0.22, -0.45); mini.rotation.y = -0.55; mini.scale.setScalar(1.06);
ring.scale.setScalar(1); ring2.scale.setScalar(1);
ring.position.y = ring2.position.y = -0.62;
}
}
const fitBox = new THREE.Box3(); const fitSphere = new THREE.Sphere();
function measure() {
group.updateMatrixWorld(true);
const c = new THREE.Vector3();
fitBox.setFromObject(group); fitBox.getCenter(c);
let R = 0, H = 0;
group.children.forEach(function (child) {
fitBox.setFromObject(child); fitBox.getBoundingSphere(fitSphere);
R = Math.max(R, Math.hypot(fitSphere.center.x - c.x, fitSphere.center.z - c.z) + fitSphere.radius);
H = Math.max(H, Math.abs(fitSphere.center.y - c.y) + fitSphere.radius);
});
return { c: c, R: R, H: H };
}
function fit() {
const w = wrap.clientWidth || 300, h = wrap.clientHeight || 240;
renderer.setSize(w, h, false);
camera.aspect = w / h; camera.updateProjectionMatrix();
layout(camera.aspect);
const m = measure();
const vt = Math.tan(THREE.MathUtils.degToRad(camera.fov) / 2);
const ht = vt * camera.aspect;
const shiftX = portrait ? 0 : m.R * 0.3;
const shiftY = portrait ? m.H * 0.34 : m.H * 0.05;
const dist = Math.max((m.H + shiftY) * 1.1 / vt, (m.R + shiftX) * 1.1 / ht) + m.R * 0.18;
camera.position.set(m.c.x, m.c.y + m.H * 0.55, m.c.z + dist);
camera.lookAt(m.c.x - shiftX, m.c.y + shiftY, m.c.z);
renderer.render(scene, camera);
}
let resizeQueued = false;
function queueFit() {
if (resizeQueued) return;
resizeQueued = true;
requestAnimationFrame(function () { resizeQueued = false; fit(); });
}
window.addEventListener('resize', queueFit);
if ('ResizeObserver' in window) new ResizeObserver(queueFit).observe(wrap);
fit();
let px = 0, py = 0, tx = 0, ty = 0;
let dragY = 0, dragX = 0;
let dragging = false, activePointer = null, lastX = 0, lastY = 0;
wrap.style.touchAction = 'none';
wrap.style.cursor = 'grab';
function onPointer(cx, cy) {
const r = wrap.getBoundingClientRect();
px = ((cx - r.left) / r.width) - 0.5; py = ((cy - r.top) / r.height) - 0.5;
}
wrap.addEventListener('pointerdown', function (e) {
if (dragging) return;
if (e.pointerType === 'mouse' && e.button !== 0) return;
dragging = true; activePointer = e.pointerId;
lastX = e.clientX; lastY = e.clientY;
wrap.style.cursor = 'grabbing';
try { wrap.setPointerCapture(e.pointerId); } catch (err) {}
e.preventDefault();
});
wrap.addEventListener('pointermove', function (e) {
if (dragging && e.pointerId === activePointer) {
const dx = e.clientX - lastX, dy = e.clientY - lastY;
lastX = e.clientX; lastY = e.clientY;
dragY += dx * 0.0055;
dragX = Math.max(-0.85, Math.min(0.85, dragX + dy * 0.0045));
if (reduce) {
group.rotation.y = dragY;
group.rotation.x = dragX;
renderer.render(scene, camera);
}
return;
}
if (!reduce && !dragging) onPointer(e.clientX, e.clientY);
});
function endDrag(e) {
if (!dragging) return;
if (e && activePointer !== null && e.pointerId !== activePointer) return;
dragging = false; activePointer = null;
wrap.style.cursor = 'grab';
if (e && wrap.releasePointerCapture) {
try { wrap.releasePointerCapture(e.pointerId); } catch (err) {}
}
}
wrap.addEventListener('pointerup', endDrag);
wrap.addEventListener('pointercancel', endDrag);
wrap.addEventListener('pointerleave', function () {
if (!dragging) { px = 0; py = 0; }
});
let visible = true;
let rafId = 0;
let elapsed = 0;
const clock = new THREE.Clock();
function frame() {
rafId = 0;
if (!visible || document.hidden) return;
elapsed += Math.min(clock.getDelta(), 0.1);
const sway = Math.sin(elapsed * 0.55) * 0.22;
tx += (px * 0.7 - tx) * 0.06; ty += (py * 0.35 - ty) * 0.06;
group.rotation.y = dragY + sway + tx;
group.rotation.x = dragX + ty;
group.position.y = Math.sin(elapsed * 0.8) * 0.04;
renderer.render(scene, camera);
rafId = requestAnimationFrame(frame);
}
function play() {
if (reduce || rafId || !visible || document.hidden) return;
clock.getDelta();
rafId = requestAnimationFrame(frame);
}
function pause() {
if (!rafId) return;
cancelAnimationFrame(rafId);
rafId = 0;
}
function syncLoop() {
if (!visible || document.hidden) pause(); else play();
}
if ('IntersectionObserver' in window) {
new IntersectionObserver(function (es) {
visible = es[0].isIntersecting;
syncLoop();
}, { threshold: 0.02 }).observe(wrap);
}
document.addEventListener('visibilitychange', syncLoop);
wrap.classList.add('scene-on');
if (reduce) { renderer.render(scene, camera); } else { play(); }
}
})();