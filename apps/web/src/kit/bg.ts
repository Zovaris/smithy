// What stands behind the home and the chat: the glow of the bot you are writing to, in the same dots the
// paintings are printed with (features/chat/homepaint), lines that flow, and the forge that burns while someone works.
import { isDark } from "../features/chat/homepaint";
import { beat } from "./beat";
const hex = (c: string) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16));
const B = [
  0, 32, 8, 40, 2, 34, 10, 42, 48, 16, 56, 24, 50, 18, 58, 26, 12, 44, 4, 36, 14, 46, 6, 38, 60, 28, 52, 20, 62, 30, 54,
  22, 3, 35, 11, 43, 1, 33, 9, 41, 51, 19, 59, 27, 49, 17, 57, 25, 15, 47, 7, 39, 13, 45, 5, 37, 63, 31, 55, 23, 61, 29,
  53, 21,
].map((v) => (v + 0.5) / 64);
export function drawGlow(cv: HTMLCanvasElement, cols: string[]) {
  const r = cv.getBoundingClientRect();
  if (!r.width) return;
  const dpr = Math.min(2, devicePixelRatio || 1),
    W = (cv.width = Math.round(r.width * dpr)),
    H = (cv.height = Math.round(r.height * dpr)),
    ctx = cv.getContext("2d")!;
  const c = cols.map(hex),
    dark = isDark(),
    cell = 3,
    gw = Math.ceil(r.width / cell),
    gh = Math.ceil(r.height / cell),
    a = r.width / r.height,
    ds = Math.round(1.9 * dpr),
    out = ctx.createImageData(W, H),
    o = out.data;
  // Four lights, as the four washes of a face: a soft colour first, then a few of its dots.
  const L = [
      [0, 0.5, 0.62],
      [1, 0.98, 0.66],
      [0.1, 1.06, 0.6],
      [1, 0.3, 0.5],
    ],
    R0 = Math.max(W, H);
  for (let y = 0; y < gh; y++)
    for (let x = 0; x < gw; x++) {
      const u = x / gw,
        v = y / gh;
      let s = 0,
        R = 0,
        G = 0,
        Bl = 0;
      for (let i = 0; i < 4; i++) {
        const d = Math.hypot((u - L[i][0]) * Math.min(a, 1.7), v - L[i][1]) / L[i][2],
          k = Math.max(0, 1 - d) ** 2;
        s += k;
        R += c[i][0] * k;
        G += c[i][1] * k;
        Bl += c[i][2] * k;
      }
      if (B[(y & 7) * 8 + (x & 7)] > s * 0.46) continue;
      const px = Math.round(x * cell * dpr),
        py = Math.round(y * cell * dpr),
        m = dark ? 1 : 0.8;
      for (let yy = py; yy < Math.min(H, py + ds); yy++)
        for (let xx = px; xx < Math.min(W, px + ds); xx++) {
          const j = (yy * W + xx) * 4;
          o[j] = (R / s) * m;
          o[j + 1] = (G / s) * m;
          o[j + 2] = (Bl / s) * m;
          o[j + 3] = dark ? 120 : 150;
        }
    }
  ctx.putImageData(out, 0, 0);
  ctx.globalCompositeOperation = "destination-over";
  L.forEach(([x, y, r2], i) => {
    const g = ctx.createRadialGradient(x * W, y * H, 0, x * W, y * H, r2 * R0 * 0.62),
      k = c[i].join(",");
    g.addColorStop(0, `rgba(${k},${dark ? 0.24 : 0.34})`);
    g.addColorStop(0.45, `rgba(${k},${dark ? 0.09 : 0.14})`);
    g.addColorStop(1, `rgba(${k},0)`);
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, W, H);
  });
}
const S = 256,
  N = (() => {
    const a = new Float32Array(S * S),
      g = Array.from({ length: 64 * 64 }, () => Math.random());
    const at = (x: number, y: number, p: number) => g[(((y % p) + p) % p) * 64 + (((x % p) + p) % p)];
    for (let y = 0; y < S; y++)
      for (let x = 0; x < S; x++) {
        let v = 0;
        for (const [p, k] of [
          [8, 0.6],
          [16, 0.3],
          [32, 0.1],
        ]) {
          const X = (x / S) * p,
            Y = (y / S) * p,
            i = Math.floor(X),
            j = Math.floor(Y);
          let f = X - i,
            h = Y - j;
          f = f * f * (3 - 2 * f);
          h = h * h * (3 - 2 * h);
          v +=
            k *
            (at(i, j, p) * (1 - f) * (1 - h) +
              at(i + 1, j, p) * f * (1 - h) +
              at(i, j + 1, p) * (1 - f) * h +
              at(i + 1, j + 1, p) * f * h);
        }
        a[y * S + x] = v;
      }
    return a;
  })();
const token = (cv: Element, n: string) => {
  const x = document.createElement("canvas").getContext("2d")!;
  x.fillStyle = getComputedStyle(cv).getPropertyValue(n).trim();
  x.fillRect(0, 0, 1, 1);
  return x.getImageData(0, 0, 1, 1).data;
};
export const CELL = 4;
/** covered says that something stands over the whole fire: it is not drawn. */
export type Heat = { left: number[][]; right: number[][]; level: number; steps: number; covered?: () => boolean };
export const rgb = hex;
type Loop = { stop: () => void };
// The graphics card draws the moving dots: one shader for the page, nothing laid out or masked
// again, and the script only says what time it is.
const VS = "attribute vec2 p;void main(){gl_Position=vec4(p,0.,1.);}";
const FS = `precision highp float;uniform vec2 S;uniform float D,T,M,V,A,G;uniform vec3 L[4],R[4],I,H;uniform sampler2D N;
float n(vec2 p){return texture2D(N,p/256.).r;}
vec3 ramp(vec3 a,vec3 b,vec3 c,vec3 d,float f){f*=3.;return f<1.?mix(a,b,f):f<2.?mix(b,c,f-1.):mix(c,d,f-2.);}
void main(){vec2 px=vec2(gl_FragCoord.x,S.y*D-gl_FragCoord.y)/D,c=floor(px/4.),W=ceil(S/4.);float dot_=1.-smoothstep(1.05,1.5,length(px-c*4.-2.));if(dot_<=0.){gl_FragColor=vec4(0.);return;}
vec3 o;float a=0.;
if(M<.5){vec2 q=c/W.y;float z=n(vec2(q.x*70.+40.,q.y*70.+90.))*46.,d=length(vec2((c.x/W.x-.5)*W.x/W.y*.78,(c.y/W.y-.46)*.95)),m=smoothstep(.24,.64,d),b=.5+.5*sin(z-T*.55),v=b*b*b*b;bool hot=z>29.&&v>.5;o=hot?H:I;a=m*(.05+v*(hot?.75:G));}
else{bool all=M>1.5;float half_=W.x/2.,clear=all?0.:100.,room=max(1.,half_-clear),side=c.x<half_?0.:1.,dx=side>.5?W.x-1.-c.x:c.x,up=1.-c.y/W.y,top=.3+.42*V;if(dx<=room&&up<top){float u=all?min(1.,dx/room)*.55:dx/room,g=pow(1.-up/top,1.5)*pow(1.-u,all?.5:1.25),k=n(vec2(c.x*1.5+(all?0.:side*90.),c.y*1.5+T*20.))*.65+n(vec2(c.x*3.4,c.y*3.1+T*39.))*.35;
a=min(1.,max(0.,g*(.35+k*1.5)-.13)*(.32+.68*V)*1.5)*A;float f=clamp(k*1.25-.1+up*.5,0.,.999),mx=all?smoothstep(.3,.7,c.x/W.x):side;o=mix(ramp(L[0],L[1],L[2],L[3],f),ramp(R[0],R[1],R[2],R[3],f),mx);}}
a*=dot_;gl_FragColor=vec4(o*a,a);}`;
const PV =
    "attribute vec4 q;uniform vec2 S;uniform float D;varying vec2 v;void main(){vec2 c=floor(q.xy)*4.+2.;gl_Position=vec4(c.x/S.x*2.-1.,1.-c.y/S.y*2.,0.,1.);gl_PointSize=4.*D;v=q.zw;}",
  PF =
    "precision mediump float;uniform vec3 C,E;varying vec2 v;void main(){float a=(1.-smoothstep(.26,.4,length(gl_PointCoord-.5)))*v.x;gl_FragColor=vec4(mix(C,E,v.y)*a,a);}";
const off = { stop() {} };
function run(cv: HTMLCanvasElement, still: boolean, mode: number, heat?: Heat): Loop {
  const box = cv.parentElement!,
    gl = cv.getContext("webgl", { alpha: true, antialias: false, depth: false, powerPreference: "low-power" });
  if (!gl) return off;
  const prog = (v: string, f: string) => {
    const p = gl.createProgram()!;
    for (const [k, s] of [
      [gl.VERTEX_SHADER, v],
      [gl.FRAGMENT_SHADER, f],
    ] as const) {
      const x = gl.createShader(k)!;
      gl.shaderSource(x, s);
      gl.compileShader(x);
      if (!gl.getShaderParameter(x, gl.COMPILE_STATUS)) console.error(gl.getShaderInfoLog(x));
      gl.attachShader(p, x);
    }
    gl.linkProgram(p);
    return p;
  };
  const p = prog(VS, FS),
    u = (k: string) => gl.getUniformLocation(p, k),
    quad = gl.createBuffer(),
    dark = isDark(),
    n3 = (l: number[][]) => new Float32Array(l.flatMap((c) => [c[0] / 255, c[1] / 255, c[2] / 255])),
    col = (k: string) => n3([[...token(cv, k)]]);
  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  gl.bindBuffer(gl.ARRAY_BUFFER, quad);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
  gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
  gl.texImage2D(
    gl.TEXTURE_2D,
    0,
    gl.LUMINANCE,
    S,
    S,
    0,
    gl.LUMINANCE,
    gl.UNSIGNED_BYTE,
    Uint8Array.from(N, (v) => v * 255),
  );
  for (const [k, v] of [
    [gl.TEXTURE_MIN_FILTER, gl.LINEAR],
    [gl.TEXTURE_MAG_FILTER, gl.LINEAR],
  ])
    gl.texParameteri(gl.TEXTURE_2D, k, v);
  gl.useProgram(p);
  gl.uniform1f(u("M"), mode);
  gl.uniform1f(u("A"), dark ? 0.82 : 0.66);
  gl.uniform1f(u("G"), dark ? 0.36 : 0.42);
  gl.uniform3fv(u("I"), col("--t-text"));
  gl.uniform3fv(u("H"), col("--t-ember"));
  const uT = u("T"),
    uV = u("V"),
    uL = u("L"),
    uR = u("R"),
    sp: number[][] = [];
  let lv = heat?.level ?? 0,
    seen = heat?.steps,
    W = 0,
    Hh = 0,
    room = 1;
  const q = heat && prog(PV, PF),
    qb = gl.createBuffer(),
    spark = (side: number, k: number) => {
      const x = Math.random() ** 1.5 * room * 0.9;
      sp.push([
        side ? W - 2 - x : 1 + x,
        Hh - 2 - Math.random() * Hh * 0.12,
        (Math.random() - 0.5) * 5,
        -(14 + Math.random() * 34) * k - 6,
        1,
        side,
        0.28 + Math.random() * 0.4,
      ]);
    };
  // The window can be dragged to any size: the same card draws on, only the sheet changes.
  const fit = () => {
    const w = box.clientWidth,
      h = box.clientHeight,
      D = Math.min(2, devicePixelRatio || 1);
    if (cv.width === Math.round(w * D) && cv.height === Math.round(h * D)) return false;
    cv.style.width = w + "px";
    cv.style.height = h + "px";
    cv.width = Math.round(w * D);
    cv.height = Math.round(h * D);
    W = w / CELL;
    Hh = h / CELL;
    room = Math.max(1, W / 2 - (mode > 1 ? 0 : 400 / CELL));
    gl.viewport(0, 0, cv.width, cv.height);
    for (const x of q ? [p, q] : [p]) {
      gl.useProgram(x);
      gl.uniform2f(gl.getUniformLocation(x, "S"), w, h);
      gl.uniform1f(gl.getUniformLocation(x, "D"), D);
    }
    return true;
  };
  const draw = (t: number, dt: number) => {
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.useProgram(p);
    gl.uniform1f(uT, t);
    if (heat) {
      lv += (heat.level - lv) * Math.min(1, dt * 1.6);
      gl.uniform1f(uV, lv);
      gl.uniform3fv(uL, n3(heat.left));
      gl.uniform3fv(uR, n3(heat.right));
    }
    gl.bindBuffer(gl.ARRAY_BUFFER, quad);
    const a = gl.getAttribLocation(p, "p");
    gl.enableVertexAttribArray(a);
    gl.vertexAttribPointer(a, 2, gl.FLOAT, false, 0, 0);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    if (!q || !heat || still) return;
    if (seen !== heat.steps) {
      seen = heat.steps;
      for (let i = 0; i < 26; i++) spark(i % 2, 1);
    }
    if (lv > 0.4 && Math.random() < dt * (3 + 15 * lv)) spark(Math.random() < 0.5 ? 0 : 1, 0.6);
    for (let i = sp.length - 1; i >= 0; i--) {
      const s = sp[i];
      s[4] -= dt * s[6];
      s[0] += (s[2] + Math.sin(t * 3 + i) * 3) * dt;
      s[1] += s[3] * dt;
      if (s[4] <= 0 || s[1] < 0) sp.splice(i, 1);
    }
    if (!sp.length) return;
    gl.useProgram(q);
    const hot = (c: number[]) => [c[0] / 255, c[1] / 255, c[2] / 255] as const;
    // Pale sparks vanish on a light page: there they take the colour of the coals.
    const at = dark ? 3 : 1;
    gl.uniform3f(gl.getUniformLocation(q, "C"), ...hot(heat.left[at]));
    gl.uniform3f(gl.getUniformLocation(q, "E"), ...hot(heat.right[at]));
    gl.bindBuffer(gl.ARRAY_BUFFER, qb);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(sp.flatMap((s) => [s[0], s[1], s[4], s[5]])), gl.DYNAMIC_DRAW);
    const b = gl.getAttribLocation(q, "q");
    gl.enableVertexAttribArray(b);
    gl.vertexAttribPointer(b, 4, gl.FLOAT, false, 0, 0);
    gl.drawArrays(gl.POINTS, 0, sp.length);
  };
  let last = 0;
  fit();
  draw(0, 0);
  const o = new ResizeObserver(() => fit() && draw(last / 1000, 0));
  o.observe(box);
  const rest = still
    ? () => {}
    : beat((t) => {
        if (heat?.covered?.()) return;
        draw(t / 1000, Math.min(0.12, (t - last) / 1000));
        last = t;
      });
  return {
    stop: () => {
      rest();
      o.disconnect();
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}
// Lines: contour lines that flow, as a slow tide on a map. Quiet in the middle, where you write.
export const lines = (cv: HTMLCanvasElement, still: boolean) => run(cv, still, 0);
// The forge: the light of whoever is working, at both sides of the chat. It rises while they work,
// throws sparks at each step, and goes down to embers when nobody does.
export const forge = (cv: HTMLCanvasElement, heat: Heat, still: boolean, all = false) =>
  run(cv, still, all ? 2 : 1, heat);
