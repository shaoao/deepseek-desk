package transport

// bridgeHelperJS installs window.__deepmac in the logged-in DeepSeek page.
// Business requests are issued by the page itself (fetch with credentials:
// "include"), so cookies and browser context never enter Go. Every function
// returns a JSON string; raw response bodies, cookies and headers are never
// returned except the parsed API payload the caller needs.
const bridgeHelperJS = `(function () {
  if (window.__deepmac && window.__deepmac.v === 5) return "ok";
  const dm = { v: 5, streams: {}, seq: 0 };

  function jstr(x) { return JSON.stringify(x); }

  // DeepSeek's web client keeps its short-lived bearer token in localStorage
  // ("userToken", a small JSON wrapper). Read it in-page for each request so
  // the token never crosses into Go or any log; cookie-only requests get 40002.
  function authToken() {
    try {
      const raw = localStorage.getItem("userToken");
      if (!raw) return "";
      let t = raw;
      try {
        const j = JSON.parse(raw);
        if (j && typeof j === "object") {
          if (typeof j.value === "string") t = j.value;
          else if (typeof j.token === "string") t = j.token;
        }
      } catch (e) {}
      return typeof t === "string" ? t.trim() : "";
    } catch (e) { return ""; }
  }

  function withAuth(extra) {
    const h = Object.assign({ Accept: "application/json" }, extra || {});
    const tok = authToken();
    if (tok) h["Authorization"] = "Bearer " + tok;
    return h;
  }

  async function getJSON(method, path, body, headers) {
    const opt = { method: method, credentials: "include", headers: withAuth(headers) };
    if (body !== undefined && body !== null) {
      opt.headers["Content-Type"] = "application/json";
      opt.body = JSON.stringify(body);
    }
    try {
      const r = await fetch(path, opt);
      const text = await r.text();
      let json = null;
      try { json = JSON.parse(text); } catch (e) {}
      return { status: r.status, ok: r.ok, ct: (r.headers.get("content-type") || "").split(";")[0], json: json, len: text.length };
    } catch (e) {
      return { status: 0, ok: false, net: true, netName: (e && e.name) || "Error" };
    }
  }

  // bizOf normalizes DeepSeek's two envelope shapes:
  //   {code: 40002, msg, data: null}                     (top-level code)
  //   {code: 0, msg, data: {biz_code: 0, biz_data: {...}}} (wrapped biz envelope)
  // and plain {code: 0, data: {...}} payloads. Raw messages/bodies are never
  // returned — only the numeric code and the parsed payload.
  function bizOf(res) {
    const out = { status: res.status, net: !!res.net, code: -1 };
    const j = res.json;
    if (j && typeof j === "object") {
      if (typeof j.code === "number") out.code = j.code;
      const inner = j.data;
      if (inner && typeof inner === "object") {
        if (typeof inner.biz_code === "number") out.code = inner.biz_code;
        if ("biz_data" in inner) out.data = inner.biz_data;
        else out.data = inner;
      }
    }
    return out;
  }

  dm.current = async function () {
    const res = await getJSON("GET", "/api/v0/users/current", null, { "x-client-locale": "zh_CN" });
    const b = bizOf(res);
    const out = { status: b.status, net: b.net, code: b.code, id: "", name: "", picture: "" };
    if (b.data && typeof b.data === "object") {
      const d = b.data;
      const prof = d.id_profile && typeof d.id_profile === "object" ? d.id_profile : {};
      out.id = d.id === undefined || d.id === null ? "" : String(d.id);
      out.name = String(prof.name || d.name || "").slice(0, 120);
      out.picture = String(prof.picture || d.avatar_url || d.avatar || "");
    }
    return jstr(out);
  };

  // Fetch an avatar (or any small image) through the page's network stack.
  // Returns base64 only for known image/* responses; never returns headers.
  dm.image = async function (url) {
    try {
      const r = await fetch(url, { credentials: "include", headers: { Accept: "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8" } });
      if (!r.ok) return jstr({ ok: false, status: r.status });
      const ct = (r.headers.get("content-type") || "").toLowerCase();
      if (ct && ct.indexOf("image/") !== 0) return jstr({ ok: false, status: r.status, ct: ct });
      const buf = await r.arrayBuffer();
      if (buf.byteLength > 2097152) return jstr({ ok: false, status: r.status, big: true });
      const bytes = new Uint8Array(buf);
      let bin = "";
      for (let i = 0; i < bytes.length; i += 0x8000) {
        bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
      }
      return jstr({ ok: true, status: r.status, b64: btoa(bin) });
    } catch (e) {
      return jstr({ ok: false, net: true });
    }
  };

  dm.sessions = async function (query) {
    return jstr(bizOf(await getJSON("GET", "/api/v0/chat_session/fetch_page?" + query, null, { "x-client-locale": "zh_CN" })));
  };

  dm.history = async function (id) {
    return jstr(bizOf(await getJSON("GET", "/api/v0/chat/history_messages?chat_session_id=" + encodeURIComponent(id), null, { "x-client-locale": "zh_CN" })));
  };

  dm.createSession = async function () {
    return jstr(bizOf(await getJSON("POST", "/api/v0/chat_session/create", {})));
  };

  dm.deleteSession = async function (id) {
    return jstr(bizOf(await getJSON("POST", "/api/v0/chat_session/delete", { chat_session_id: id })));
  };

  dm.renameSession = async function (id, title) {
    return jstr(bizOf(await getJSON("POST", "/api/v0/chat_session/update_title", { chat_session_id: id, title: title })));
  };

  dm.logout = async function () {
    return jstr(bizOf(await getJSON("POST", "/api/v0/users/logout", {})));
  };

  // Generic POST used for follow-up endpoints such as /chat/stop_stream.
  dm.postJSON = async function (path, body) {
    return jstr(bizOf(await getJSON("POST", path, body)));
  };

  dm.powChallenge = async function (target) {
    const b = bizOf(await getJSON("POST", "/api/v0/chat/create_pow_challenge", { target_path: target }));
    const out = { status: b.status, net: b.net, code: b.code };
    if (b.data && b.data.challenge) out.challenge = b.data.challenge;
    return jstr(out);
  };

  // ---- completion streaming -------------------------------------------------
  // SSE events are parsed here; Go polls small semantic events through
  // dm.pollStream. The completion fetch itself runs in the logged-in page.
  // Fragment objects keep their rich fields (elapsed_secs, queries, results,
  // result, status) so the native UI can draw the full thinking process:
  // reasoning paragraphs, "searched N pages", "opened N pages" and links.

  function push(st, ev) { st.queue.push(ev); }

  function toResult(r) {
    if (!r || typeof r !== "object") return null;
    return {
      url: String(r.url || ""),
      title: String(r.title || ""),
      site_name: String(r.site_name || ""),
      site_icon: String(r.site_icon || ""),
      snippet: String(r.snippet || "").slice(0, 300)
    };
  }

  function normFrag(f, defType) {
    const out = { type: String((f && f.type) || defType || "RESPONSE"), content: "" };
    if (f && typeof f === "object") {
      if (typeof f.content === "string") out.content = f.content;
      if (typeof f.status === "string" && f.status) out.status = f.status;
      if (typeof f.elapsed_secs === "number" && isFinite(f.elapsed_secs)) out.elapsed_secs = f.elapsed_secs;
      if (Array.isArray(f.queries) && f.queries.length) {
        out.queries = f.queries.slice(0, 12).map(function (q) { return { query: String((q && q.query) || "") }; }).filter(function (q) { return q.query !== ""; });
      }
      if (Array.isArray(f.results) && f.results.length) {
        out.results = f.results.slice(0, 24).map(toResult).filter(Boolean);
      }
      if (f.result && typeof f.result === "object") {
        const r = toResult(f.result);
        if (r) out.result = r;
      }
    }
    return out;
  }

  function ensureMsg(st) {
    if (!st.msg) st.msg = { id: "", parent_id: "", thinking_enabled: false, fragments: [] };
    return st.msg;
  }

  function inferFragType(st, idx) {
    const msg = ensureMsg(st);
    if (msg.thinking_enabled) {
      const hasThink = msg.fragments.some(function (f) { return f && f.type === "THINK"; });
      const hasResp = msg.fragments.some(function (f) { return f && (f.type === "RESPONSE" || f.type === "TEMPLATE_RESPONSE"); });
      if (!hasThink && !hasResp) return "THINK";
    }
    return "RESPONSE";
  }

  function ensureFrag(st, idx) {
    const msg = ensureMsg(st);
    while (msg.fragments.length <= idx) {
      msg.fragments.push({ type: inferFragType(st, msg.fragments.length), content: "" });
    }
    return msg.fragments[idx];
  }

  function resolveIdx(st, raw) {
    const msg = ensureMsg(st);
    let idx = Number(raw);
    if (!isFinite(idx)) return -1;
    idx = Math.trunc(idx);
    if (idx < 0) idx = msg.fragments.length + idx;
    return idx;
  }

  function pushMeta(st) {
    const msg = ensureMsg(st);
    const sig = JSON.stringify([msg.id || "", msg.parent_id || "", msg.fragments]);
    if (st.metaSig === sig) return;
    st.metaSig = sig;
    push(st, { t: "meta", id: msg.id || "", parent_id: msg.parent_id || "", fragments: msg.fragments.slice() });
  }

  function pushFragMeta(st, idx) {
    const msg = ensureMsg(st);
    if (idx < 0 || idx >= msg.fragments.length) return;
    st.fragSig = st.fragSig || {};
    const sig = JSON.stringify(msg.fragments[idx]);
    if (st.fragSig[idx] === sig) return;
    st.fragSig[idx] = sig;
    push(st, { t: "fragmeta", i: idx, f: msg.fragments[idx] });
  }

  function initResponse(st, resp) {
    if (!resp || typeof resp !== "object") return;
    const frags = Array.isArray(resp.fragments) ? resp.fragments : [];
    st.msg = {
      id: String(resp.message_id === undefined || resp.message_id === null ? "" : resp.message_id),
      parent_id: String(resp.parent_id === undefined || resp.parent_id === null ? "" : resp.parent_id),
      thinking_enabled: !!resp.thinking_enabled,
      fragments: frags.map(function (f) { return normFrag(f); })
    };
    st.metaSig = "";
    st.fragSig = {};
    pushMeta(st);
  }

  function emitFrag(st, idx, op, value) {
    const msg = ensureMsg(st);
    if (idx < 0) idx = msg.fragments.length + idx;
    if (idx < 0) idx = 0;
    if (idx > msg.fragments.length + 1) return;
    let frag = ensureFrag(st, idx);
    if (op === "APPEND") {
      frag.content = (frag.content || "") + value;
      push(st, { t: "frag", i: idx, typ: frag.type, op: "append", v: value });
    } else {
      frag.content = value;
      push(st, { t: "frag", i: idx, typ: frag.type, op: "set", v: value });
    }
    if (st.fragSig) delete st.fragSig[idx];
  }

  function setFragField(st, rawIdx, field, op, value) {
    const msg = ensureMsg(st);
    let idx = resolveIdx(st, rawIdx);
    if (idx < 0) return;
    const frag = ensureFrag(st, idx);
    switch (field) {
      case "content":
        if (typeof value === "string") emitFrag(st, idx, op === "APPEND" ? "APPEND" : "SET", value);
        return;
      case "status":
        if (typeof value === "string" && value) frag.status = value;
        pushFragMeta(st, idx);
        return;
      case "elapsed_secs":
        if (typeof value === "number" && isFinite(value)) frag.elapsed_secs = value;
        pushFragMeta(st, idx);
        return;
      case "queries":
        if (Array.isArray(value)) {
          frag.queries = value.slice(0, 12).map(function (q) { return { query: String((q && q.query) || "") }; }).filter(function (q) { return q.query !== ""; });
          pushFragMeta(st, idx);
        }
        return;
      case "results":
        if (Array.isArray(value)) {
          frag.results = value.slice(0, 24).map(toResult).filter(Boolean);
          pushFragMeta(st, idx);
        }
        return;
      case "result":
        if (value && typeof value === "object") {
          const r = toResult(value);
          if (r) frag.result = r;
          pushFragMeta(st, idx);
        }
        return;
      default:
        // Fragment metadata the UI does not render (references, stage ids).
        return;
    }
  }

  function setFragments(st, op, value) {
    if (!Array.isArray(value)) return;
    const msg = ensureMsg(st);
    if (op === "APPEND") {
      for (const f of value) msg.fragments.push(normFrag(f));
    } else {
      msg.fragments = value.map(function (f) { return normFrag(f); });
    }
    st.metaSig = "";
    st.fragSig = {};
    pushMeta(st);
  }

  function applyOp(st, path, op, value) {
    path = String(path || "").replace(/^\/+/, "");
    const seg = path ? path.split("/") : [];

    // First delta is a SET of the whole response object.
    if ((path === "" || path === "response") && op === "SET" && value && typeof value === "object" && value.response) {
      initResponse(st, value.response);
      return;
    }
    if ((path === "response" || path === "") && op === "SET" && value && typeof value === "object" && ("message_id" in value || "fragments" in value)) {
      initResponse(st, value);
      return;
    }
    if (seg[0] !== "response") return;
    if (seg[1] === "status" || path === "response/status") {
      push(st, { t: "status", v: String(value === undefined ? "" : value) });
      return;
    }
    if (seg[1] === "fragments") {
      const rest = seg.slice(2);
      if (rest.length === 0) {
        setFragments(st, op, value);
        return;
      }
      const rawIdx = rest[0];
      if (rest.length === 1) {
        // A single fragment replaced as a whole.
        if (op === "APPEND" && value && typeof value === "object" && !Array.isArray(value)) {
          const msg = ensureMsg(st);
          msg.fragments.push(normFrag(value));
          st.metaSig = "";
          st.fragSig = {};
          pushMeta(st);
        }
        return;
      }
      const field = rest[1] || "content";
      setFragField(st, rawIdx, field, op, value);
      return;
    }
    // Legacy path variants: response/content or response/thinking_content.
    if (path === "response/content" && typeof value === "string") {
      emitFrag(st, 0, op, value);
      return;
    }
    if (path === "response/thinking_content" && typeof value === "string") {
      const msg = ensureMsg(st);
      msg.thinking_enabled = true;
      let idx = msg.fragments.findIndex(function (f) { return f.type === "THINK"; });
      if (idx < 0) {
        idx = msg.fragments.length;
        msg.fragments.push({ type: "THINK", content: "" });
      }
      emitFrag(st, idx, op, value);
      return;
    }
  }

  function applyDelta(st, d) {
    if (!d || typeof d !== "object") return;
    if (d.data && typeof d.data === "object" && d.v === undefined && d.p === undefined && d.o === undefined) d = d.data;
    // A bare delta object for the common case {"v":"text"}.
    const local = { op: st.lastOp || "SET", path: st.lastPath || "" };
    applyItem(st, d, local, "");
    st.lastOp = local.op;
    st.lastPath = local.path;
  }

  function applyItem(st, item, local, prefix) {
    if (!item || typeof item !== "object") return;
    let op = item.o !== undefined ? item.o : local.op;
    let path;
    if (item.p !== undefined) {
      path = prefix ? prefix + "/" + item.p : String(item.p);
    } else {
      path = prefix ? prefix : local.path;
    }
    op = op || "SET";
    path = path || "";
    local.op = op;
    local.path = path;
    // The server often sends a BATCH as a plain array of {p,v} items with
    // no "o":"BATCH" marker (e.g. {"p":"response/fragments/-3","v":[...]}).
    const looksBatch = op === "BATCH" || (Array.isArray(item.v) && item.v.length > 0 &&
      item.v.every(function (x) { return x && typeof x === "object" && "p" in x; }));
    if (looksBatch) {
      const child = { op: "SET", path: "" };
      const items = Array.isArray(item.v) ? item.v : [];
      for (const sub of items) applyItem(st, sub, child, path);
      return;
    }
    applyOp(st, path, op, item.v);
  }

  function handleEvent(st, eventName, obj) {
    if (!obj || typeof obj !== "object") return;
    switch (eventName) {
      case "ready":
        st.ready = true;
        push(st, {
          t: "ready",
          response_id: String(obj.response_message_id === undefined || obj.response_message_id === null ? "" : obj.response_message_id),
          request_id: String(obj.request_message_id === undefined || obj.request_message_id === null ? "" : obj.request_message_id),
          model_type: obj.model_type ? String(obj.model_type) : ""
        });
        return;
      case "close":
        st.closed = true;
        push(st, { t: "close", click: obj.click_behavior ? String(obj.click_behavior) : "" });
        return;
      case "finish":
        push(st, { t: "finish", reason: String(obj.finish_reason || obj.reason || "") });
        return;
      case "title": {
        const c = obj.content !== undefined ? obj.content : obj.title;
        if (c) push(st, { t: "title", v: String(c) });
        return;
      }
      case "toast": {
        if (obj.content) push(st, { t: "hint", v: String(obj.content), typ: String(obj.type || "warning"), fin: String(obj.finish_reason || "") });
        return;
      }
      case "hint": {
        if (obj.content) push(st, { t: "hint", v: String(obj.content), typ: String(obj.type || "warning"), fin: String(obj.finish_reason || ""), clear: !!obj.clear_response });
        return;
      }
      case "update_session":
      case "update_chat_status":
      case "update_file":
        return;
      case "update_parent_message":
        return;
      case "":
      case "message":
      case "delta":
        applyDelta(st, obj);
        return;
      default:
        applyDelta(st, obj);
        return;
    }
  }

  function processBlock(st, block) {
    let ev = "";
    const data = [];
    for (const rawLine of block.split("\n")) {
      const line = rawLine.endsWith("\r") ? rawLine.slice(0, -1) : rawLine;
      if (!line || line.startsWith(":")) continue;
      if (line.startsWith("event:")) ev = line.slice(6).trim();
      else if (line.startsWith("data:")) {
        let v = line.slice(5);
        if (v.startsWith(" ")) v = v.slice(1);
        data.push(v);
      }
    }
    if (!data.length) return;
    const payload = data.join("\n").trim();
    if (!payload || payload === "[DONE]") return;
    let obj;
    try { obj = JSON.parse(payload); } catch (e) { return; }
    handleEvent(st, ev, obj);
  }

  function failFromHTTP(st, status, text) {
    let code = -1;
    try {
      const j = JSON.parse(text);
      if (j && j.data && typeof j.data.biz_code === "number") code = j.data.biz_code;
    } catch (e) {}
    push(st, { t: "error", status: status, code: code });
  }

  dm.startCompletion = async function (body, powHeader) {
    const id = String(++dm.seq);
    const ac = new AbortController();
    const st = { queue: [], done: false, ac: ac, msg: null, lastOp: "SET", lastPath: "", closed: false, aborted: false };
    dm.streams[id] = st;
    (async function () {
      try {
        const headers = withAuth({ "Content-Type": "application/json", Accept: "text/event-stream", "x-client-locale": "zh_CN" });
        if (powHeader) headers["X-DS-PoW-Response"] = powHeader;
        const r = await fetch("/api/v0/chat/completion", {
          method: "POST",
          credentials: "include",
          headers: headers,
          body: JSON.stringify(body),
          signal: ac.signal
        });
        if (!r.ok) {
          let text = "";
          try { text = await r.text(); } catch (e) {}
          failFromHTTP(st, r.status, text);
          return;
        }
        const ct = (r.headers.get("content-type") || "").toLowerCase();
        if (ct.indexOf("text/event-stream") < 0) {
          let text = "";
          try { text = await r.text(); } catch (e) {}
          // Usually a JSON envelope with biz_code/biz_msg when the server
          // declines to stream (auth, rate limit, validation).
          failFromHTTP(st, r.status, text);
          return;
        }
        const reader = r.body.getReader();
        const dec = new TextDecoder("utf-8");
        let buf = "";
        for (;;) {
          const chunk = await reader.read();
          if (chunk.done) break;
          buf += dec.decode(chunk.value, { stream: true });
          buf = buf.replace(/\r\n/g, "\n");
          let idx;
          while ((idx = buf.indexOf("\n\n")) >= 0) {
            processBlock(st, buf.slice(0, idx));
            buf = buf.slice(idx + 2);
          }
        }
        buf += dec.decode();
        buf = buf.replace(/\r\n/g, "\n");
        if (buf.trim()) processBlock(st, buf);
      } catch (e) {
        if (e && e.name === "AbortError") {
          st.aborted = true;
        } else {
          push(st, { t: "error", status: 0, code: -1, net: true });
        }
      } finally {
        st.done = true;
      }
    })();
    return id;
  };

  dm.pollStream = async function (id) {
    const st = dm.streams[id];
    if (!st) return jstr({ events: [], done: true, missing: true });
    const events = st.queue.splice(0);
    const done = st.done && events.length === 0;
    if (done) delete dm.streams[id];
    return jstr({ events: events, done: st.done });
  };

  dm.stopStream = async function (id) {
    const st = dm.streams[id];
    if (!st) return "0";
    try { st.ac.abort(); } catch (e) {}
    return "1";
  };

  // Drop any leftover stream state when the helper is re-injected.
  dm.resetStreams = function () {
    for (const k of Object.keys(dm.streams)) {
      try { dm.streams[k].ac.abort(); } catch (e) {}
    }
    dm.streams = {};
    return "ok";
  };

  window.__deepmac = dm;
  return "ok";
})()`
