// hogosuru v2 - browser side of the bridge. Keep in sync with package core.
//
// A ref is an int: 22 bits of index, 9 bits of generation. Go allocates them,
// this file only stores the values. 0 is null/undefined.
const MASK = (1 << 22) - 1;

export function createBridge(go) {
  const doc = globalThis.document;
  const H = [null, globalThis, doc]; // values, by index
  const G = [0, 1, 2]; // live ref, by index
  const N = [""]; // interned names
  const C = new Map(); // live callbacks: id -> cleanup function or null
  const P = new Map(); // callback arguments waiting to be claimed by Go
  const dec = new TextDecoder("utf-8", { ignoreBOM: true });
  const enc = new TextEncoder();
  let X, M, U8, U32, F64, statusPtr, big, err, token = 0, resuming = false;

  // Views must be refreshed whenever Go may have grown its memory.
  const mem = () => {
    if (!U8 || U8.buffer !== M.buffer) {
      U8 = new Uint8Array(M.buffer);
      U32 = new Uint32Array(M.buffer);
      F64 = new Float64Array(M.buffer);
    }
  };
  const str = (p, n) => {
    if (n === 0) return "";
    mem();
    p >>>= 0;
    return dec.decode(U8.subarray(p, p + n));
  };
  const val = (h) => {
    if (h === 0) return null;
    const i = h & MASK;
    if (G[i] !== h) throw new ReferenceError("use of a released or unknown ref");
    return H[i];
  };
  const put = (h, v) => {
    const i = h & MASK;
    H[i] = v;
    G[i] = h;
  };
  const drop = (h) => {
    const i = h & MASK;
    // The index may already belong to a newer ref.
    if (G[i] === h) H[i] = G[i] = 0;
  };
  // Stores v under out, or reports null/undefined as 0.
  const store = (out, v) => (v === null || v === undefined ? 0 : (put(out, v), 1));
  const fail = (e) => {
    err = e;
    mem();
    U32[statusPtr >>> 2] = 1;
    return 0;
  };
  // Every import that may throw goes through here: errors never unwind Go.
  const safe = (f) => (...a) => {
    try {
      return f(...a);
    } catch (e) {
      return fail(e);
    }
  };
  // Property n of h, or h itself.
  const prop = (h, n) => (n === 0 ? val(h) : val(h)[N[n]]);
  // core.Arg, 24 bytes: kind u32, n u32, num f64, ptr.
  const args = (p, n) => {
    const a = new Array(n);
    if (n) mem();
    p >>>= 0;
    for (let i = 0; i < n; i++, p += 24) {
      const k = U32[p >>> 2], x = U32[(p + 4) >>> 2];
      switch (k) {
        case 1: a[i] = null; break;
        case 2: a[i] = val(x); break;
        case 3: a[i] = x !== 0; break;
        case 4: a[i] = F64[(p + 8) >>> 3]; break;
        case 5: a[i] = str(U32[(p + 16) >>> 2], x); break;
        case 6: { const q = U32[(p + 16) >>> 2]; a[i] = U8.slice(q, q + x); break; }
        case 7: a[i] = args(U32[(p + 16) >>> 2], x); break;
        case 8: a[i] = N[x]; break;
        case 10: { const q = U32[(p + 16) >>> 2]; a[i] = new Float32Array(M.buffer.slice(q, q + 4 * x)); break; }
        case 9: {
          const o = (a[i] = {}), kv = args(U32[(p + 16) >>> 2], 2 * x);
          for (let j = 0; j < kv.length; j += 2) o[kv[j]] = kv[j + 1];
          break;
        }
      }
    }
    return a;
  };
  const call = (h, n, p, c) => {
    const o = val(h), a = args(p, c);
    if (n === 0) return o(...a);
    const f = o[N[n]];
    if (typeof f !== "function") throw new TypeError(`${N[n]} is not a function`);
    return Reflect.apply(f, o, a);
  };
  // null and undefined are not a failure, Go makes them ErrNull.
  const num = (v, bool) => {
    if (v === null || v === undefined) {
      mem();
      U32[statusPtr >>> 2] = 2;
      return 0;
    }
    const want = bool ? "boolean" : "number";
    if (typeof v !== want) throw new TypeError(`expected a ${want}, got ${typeof v}`);
    return +v;
  };
  // Returns the byte length, or -1 for null/undefined. When the text does not
  // fit in buf, Go claims it with take().
  const out = (v, buf, cap) => {
    if (v === null || v === undefined) return -1;
    if (typeof v !== "string") throw new TypeError(`expected a string, got ${typeof v}`);
    if (v.length <= cap) {
      mem();
      buf >>>= 0;
      const r = enc.encodeInto(v, U8.subarray(buf, buf + cap));
      if (r.read === v.length) return r.written;
    }
    big = enc.encode(v);
    return big.length;
  };
  // A callback running inside go:wasmexport may ready goroutines while Go is
  // idle, and nothing would schedule them. A microtask only runs once the JS
  // stack is empty, hence never in the middle of a Go -> JS call.
  const resume = () => {
    if (resuming || !X.resume) return;
    resuming = true;
    queueMicrotask(() => {
      resuming = false;
      if (!go.exited) go._resume();
    });
  };
  // Returns what Go gives with result().
  let ret;
  const fire = (cb, v, rejected) => {
    if (go.exited || !C.has(cb)) return;
    const t = (token = (token + 1) | 0), outer = ret;
    ret = undefined;
    P.set(t, v);
    X.hogosuru_call(cb, t, rejected);
    const r = ret;
    ret = outer;
    resume();
    return r;
  };

  const template = (o, p, n) => {
    const t = doc.createElement("template");
    t.innerHTML = str(p, n).trim();
    const root = t.content.firstChild;
    if (!root || root.nodeType !== 1 || root.nextSibling) throw new SyntaxError("a template needs exactly one root element");
    const paths = [];
    const walk = (e, path) => {
      if (e.hasAttribute("$")) {
        e.removeAttribute("$");
        paths.push(path);
      }
      [...e.childNodes].forEach((c, i) => {
        if (c.nodeType === 1) walk(c, [...path, i]);
        else if (c.nodeType === 8 && c.data === "$") {
          c.replaceWith(doc.createTextNode(""));
          paths.push([...path, i]);
        }
      });
    };
    walk(root, []);
    put(o, { root, paths });
    return paths.length;
  };

  const flush = (op, nops, sp, ns) => {
    const text = str(sp, ns);
    mem();
    // Copied: an op may call back into Go, which may move or reuse the buffer.
    const w = U32.slice(op >>> 2, (op >>> 2) + nops);
    let i = 0, q = 0, count = 0, code = 0, slots = [];
    const take = () => text.slice(q, (q += w[i++]));
    const slot = () => {
      const s = slots[w[i++]];
      if (!s) throw new RangeError("no such template slot");
      return s;
    };
    const find = (c, path) => {
      for (let b = 0; b < path.length; b++) {
        c = c.firstChild;
        for (let k = path[b]; k > 0; k--) c = c.nextSibling;
      }
      return c;
    };
    const clone = (h) => {
      const t = val(h), r = doc.importNode(t.root, true), ps = t.paths;
      slots = new Array(ps.length);
      for (let a = 0; a < ps.length; a++) slots[a] = find(r, ps[a]);
      return r;
    };
    try {
      while (i < w.length) {
        count++;
        switch ((code = w[i++])) {
          case 1: { const r = clone(w[i++]); put(w[i++], r); break; }
          case 2: { const r = clone(w[i++]); val(w[i++]).appendChild(r); break; }
          case 3: slot().textContent = take(); break;
          case 4: { const s = slot(); put(w[i++], s); break; }
          case 5: slot().setAttribute(N[w[i++]], take()); break;
          case 6: val(w[i++]).textContent = take(); break;
          case 7: val(w[i++]).setAttribute(N[w[i++]], take()); break;
          case 8: val(w[i++]).removeAttribute(N[w[i++]]); break;
          case 9: val(w[i++]).appendChild(val(w[i++])); break;
          case 10: val(w[i++]).insertBefore(val(w[i++]), val(w[i++])); break;
          case 11: val(w[i++]).remove(); break;
          case 12: drop(w[i++]); break;
          case 13: { const h = w[i++]; put(h, doc.createElement(N[w[i++]])); break; }
          case 14: { const h = w[i++]; put(h, doc.createTextNode(take())); break; }
          case 15: val(w[i++])[N[w[i++]]] = take(); break;
          case 16: val(w[i++])[N[w[i++]]] = w[i++] !== 0; break;
          case 17: { const t = val(w[i++]), r = val(w[i++]), n = w[i++]; put(w[i++], find(r, t.paths[n])); break; }
          default: throw new RangeError("unknown opcode, hogosuru.js and Go code differ in version");
        }
      }
    } catch (e) {
      fail({ name: e?.name, message: `batch op #${count} (opcode ${code}): ${e?.message ?? e}` });
    }
  };

  const hogosuru = {
    setup: (p) => { statusPtr = p >>> 0; },
    name: (id, p, n) => { N[id] = str(p, n); },
    release: drop,
    dup: safe((o, h) => store(o, val(h))),
    get_ref: safe((o, h, n) => store(o, val(h)[N[n]])),
    // 2 when the value is the one prev already designates.
    get_owned: safe((o, h, n, prev) => {
      const v = val(h)[N[n]];
      if (prev !== 0 && G[prev & MASK] === prev && H[prev & MASK] === v) return 2;
      return store(o, v);
    }),
    is_a: safe((h, n) => {
      const c = globalThis[N[n]], v = val(h);
      return typeof c === "function" && v instanceof c ? 1 : 0;
    }),
    get_num: safe((h, n, b) => num(prop(h, n), b)),
    get_str: safe((h, n, p, c) => out(prop(h, n), p, c)),
    at: safe((o, h, i) => store(o, val(h)[i])),
    set: safe((h, n, p) => { val(h)[N[n]] = args(p, 1)[0]; }),
    set_str: safe((h, n, p, c) => { val(h)[N[n]] = str(p, c); }),
    call: safe((h, n, p, c) => { call(h, n, p, c); }),
    call_ref: safe((o, h, n, p, c) => store(o, call(h, n, p, c))),
    call_num: safe((h, n, p, c, b) => num(call(h, n, p, c), b)),
    call_str: safe((h, n, p, c, buf, cap) => out(call(h, n, p, c), buf, cap)),
    construct: safe((o, h, p, c) => store(o, Reflect.construct(val(h), args(p, c)))),
    instance_of: safe((h, c) => (val(h) instanceof val(c) ? 1 : 0)),
    take: (p) => { mem(); U8.set(big, p >>> 0); big = undefined; },
    bytes: safe((h) => {
      const v = val(h);
      // instanceof would refuse the ones of another frame.
      if (/^\[object (Shared)?ArrayBuffer\]$/.test(Object.prototype.toString.call(v))) big = new Uint8Array(v);
      else if (ArrayBuffer.isView(v)) big = new Uint8Array(v.buffer, v.byteOffset, v.byteLength);
      else throw new TypeError("expected an ArrayBuffer or a view");
      return big.length;
    }),
    set_err: safe((h) => { err = val(h); }),
    err_str: (message, p, c) => {
      let s = "";
      try {
        s = err !== null && typeof err === "object" ? String((message ? err.message : err.name) ?? "") : message ? String(err) : "";
      } catch {}
      if (message) err = undefined;
      return out(s, p, c);
    },
    listen: safe((h, n, cb, flags) => {
      const t = val(h), type = N[n], f = (e) => fire(cb, e, 0);
      const o = { capture: (flags & 1) !== 0, once: (flags & 2) !== 0, passive: (flags & 4) !== 0 };
      t.addEventListener(type, f, o);
      C.set(cb, () => t.removeEventListener(type, f, o));
    }),
    func: (o, cb) => {
      C.set(cb, null);
      put(o, (...a) => fire(cb, a, 0));
    },
    result: safe((p) => { ret = args(p, 1)[0]; }),
    // Custom element: cb receives [event, element, attribute, value].
    define: safe((p, n, attrs, cb) => {
      C.set(cb, null);
      const observed = args(attrs, 1)[0];
      customElements.define(str(p, n), class extends HTMLElement {
        static observedAttributes = observed;
        connectedCallback() { fire(cb, ["connected", this], 0); }
        disconnectedCallback() { fire(cb, ["disconnected", this], 0); }
        attributeChangedCallback(name, _, value) { fire(cb, ["attribute", this, name, value], 0); }
      });
    }),
    then: safe((h, cb) => {
      const v = val(h);
      C.set(cb, null);
      Promise.resolve(v).then((r) => fire(cb, r, 0), (e) => fire(cb, e, 1));
    }),
    unlisten: (cb) => {
      C.get(cb)?.();
      C.delete(cb);
    },
    arg: (o, t) => {
      const v = P.get(t);
      P.delete(t);
      return store(o, v);
    },
    template: safe(template),
    flush,
  };
  const bind = (instance) => {
    X = instance.exports;
    M = X.mem ?? X.memory;
  };
  return { imports: { hogosuru }, bind };
}

// Brotli. Browsers accept Content-Encoding: br only over https, so a program
// may be served compressed, as app.wasm.br: it is decompressed here, by the
// browser if it can, or else by hogosuru-brotli.wasm, next to this file and
// loaded only then.
const brotliURL = new URL("hogosuru-brotli.wasm", import.meta.url);
let brotliModule;

// Returns a TransformStream decoding brotli with hogosuru-brotli.wasm.
async function brotliWasm() {
  brotliModule ??= (async () => {
    const r = await fetch(brotliURL);
    if (!r.ok) throw new Error(`hogosuru: cannot load ${r.url}: HTTP ${r.status}`);
    return WebAssembly.compile(await r.arrayBuffer());
  })();
  let module;
  try {
    module = await brotliModule;
  } catch (e) {
    brotliModule = undefined; // try again next time
    throw e;
  }
  // One instance by stream: its memory is freed with it.
  const x = (await WebAssembly.instantiate(module, {})).exports;
  x._initialize?.();
  // The memory may grow at each call: take a view after it.
  const at = (p, n) => new Uint8Array(x.memory.buffer, p >>> 0, n);
  const fail = () => new Error(new TextDecoder().decode(at(x.message(), x.message_length())));
  const drain = (ctrl) => {
    for (let n; (n = x.read()) !== 0; ) {
      if (n < 0) throw fail();
      ctrl.enqueue(at(x.output(), n).slice());
    }
  };
  const PIECE = 1 << 16; // the input buffer of the decoder stays small
  return new TransformStream({
    transform(chunk, ctrl) {
      const b = ArrayBuffer.isView(chunk) ? new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength) : new Uint8Array(chunk);
      for (let i = 0; i < b.length; i += PIECE) {
        const piece = b.subarray(i, i + PIECE);
        at(x.input(piece.length), piece.length).set(piece);
        if (x.push(piece.length) < 0) throw fail();
        drain(ctrl);
      }
    },
    flush(ctrl) {
      x.finish();
      drain(ctrl);
    },
  });
}

// The first bytes of a wasm module.
const WASM = [0x00, 0x61, 0x73, 0x6d];

// Returns the content of body, a ReadableStream of brotli, decompressed. With
// brotli "wasm", hogosuru-brotli.wasm is used even if the browser can do it. A
// body already decompressed, by a server sending Content-Encoding: br, is
// returned as it is. Decoding errors make the stream fail.
export async function unbrotli(body, { brotli = true } = {}) {
  const reader = body.getReader();
  let head = new Uint8Array(0), done = false;
  while (head.length < WASM.length && !done) {
    const r = await reader.read();
    done = r.done;
    if (!done) {
      const b = new Uint8Array(head.length + r.value.byteLength);
      b.set(head);
      b.set(new Uint8Array(r.value.buffer, r.value.byteOffset, r.value.byteLength), head.length);
      head = b;
    }
  }
  const rest = new ReadableStream({
    start(ctrl) {
      if (head.length) ctrl.enqueue(head);
      if (done) ctrl.close();
    },
    async pull(ctrl) {
      const r = await reader.read();
      if (r.done) ctrl.close();
      else ctrl.enqueue(r.value);
    },
    cancel: (why) => reader.cancel(why),
  });
  if (WASM.every((b, i) => head[i] === b)) return rest;
  let decoder;
  if (brotli !== "wasm") {
    try {
      decoder = new DecompressionStream("brotli");
    } catch {} // not known by this browser
  }
  return rest.pipeThrough(decoder ?? (await brotliWasm()));
}

// Returns s, and gives to report the first error that makes it fail.
function watch(s, report) {
  const reader = s.getReader();
  return new ReadableStream({
    async pull(ctrl) {
      try {
        const r = await reader.read();
        if (r.done) ctrl.close();
        else ctrl.enqueue(r.value);
      } catch (e) {
        report(e);
        throw e;
      }
    },
    cancel: (why) => reader.cancel(why),
  });
}

// Loads and starts a program. src is a URL, a Response, a promise of one, or
// bytes; it may be compressed with gzip. It may be compressed with brotli: if
// its address ends with .br, or with the option brotli true (or "wasm", see
// unbrotli); brotli false turns this off. wasm_exec.js, from the toolchain that
// built src, must be loaded. Resolves once the program waits for events, to an
// object whose exited is a promise of its end.
export async function start(src, { go = new globalThis.Go(), imports = {}, brotli } = {}) {
  const bridge = createBridge(go);
  const all = { ...go.importObject, ...imports, ...bridge.imports };
  let s = await src;
  if (typeof s === "string" || s instanceof URL) s = await fetch(s);
  if (brotli && !(s instanceof Response)) s = new Response(s);
  let result;
  if (s instanceof Response) {
    if (!s.ok) throw new Error(`hogosuru: cannot load ${s.url}: HTTP ${s.status}`);
    if (brotli ?? s.url.split(/[?#]/)[0].endsWith(".br")) {
      if (!s.body) throw new Error(`hogosuru: ${s.url || "the program"} is empty`);
      let failure;
      const body = watch(await unbrotli(s.body, { brotli: brotli ?? true }), (e) => (failure ??= e));
      try {
        result = await WebAssembly.instantiateStreaming(new Response(body, { headers: { "Content-Type": "application/wasm" } }), all);
      } catch (e) {
        // The error of the stream is clearer than the one of instantiate.
        if (!failure) throw e;
        throw new Error(`hogosuru: cannot decompress ${s.url || "the program"}: ${failure.message}`, { cause: failure });
      }
    } else if (s.headers.get("Content-Type") === "application/wasm") result = await WebAssembly.instantiateStreaming(s, all);
    else s = await s.arrayBuffer();
  }
  if (!result) {
    const head = ArrayBuffer.isView(s) ? s : new Uint8Array(s);
    if (head[0] === 0x1f && head[1] === 0x8b) {
      s = await new Response(new Blob([s]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
    }
    result = await WebAssembly.instantiate(s, all);
  }
  bridge.bind(result.instance);
  return { exited: go.run(result.instance) };
}

// Same as start, but resolves when the program exits.
export async function run(src, options) {
  return (await start(src, options)).exited;
}

// For package module.
globalThis.hogosuru = { start, unbrotli };
