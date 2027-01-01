package transport

// bridgeHelperJS installs window.__deepmac in the logged-in DeepSeek page.
// Business requests are issued by the page itself (fetch with credentials:
// "include"), so cookies and browser context never enter Go. Every function
// returns a JSON string; raw response bodies, cookies and headers are never
// returned except the parsed API payload the caller needs.
const bridgeHelperJS = `(function () {
  if (window.__deepmac && window.__deepmac.v === 14) return "ok";
  const dm = { v: 14, streams: {}, seq: 0, challengeResponse: "" };

  function jstr(x) { return JSON.stringify(x); }

  // Risk-control pages and rejection messages mention verification. Only a
  // boolean is reported; the raw response text never leaves the page.
  const VERIFY_RE = /captcha|hcaptcha|geetest|verify|verification|challenge|robot|human[\s_-]?check|risk[\s_-]?control|\u4eba\u673a\u9a8c\u8bc1|\u5b89\u5168\u9a8c\u8bc1|\u9ed1\u6ed1\u5757\u9a8c\u8bc1|\u8bf7\u5b8c\u6210\u9a8c\u8bc1|\u9700\u8981\u9a8c\u8bc1|\u9a8c\u8bc1\u7801/i;
  function looksLikeVerify(text) {
    try { return VERIFY_RE.test(String(text || "")); } catch (e) { return false; }
  }

  // extractChallenge pulls the captcha challenge out of a 40303-style refusal.
  // DeepSeek wraps it either as {code, data:{challenge_id,…}} or inside
  // {data:{biz_code, biz_data:{challenge_id,…}}}; accept both shapes and keep
  // only the identifiers the widget needs.
  function extractChallenge(j) {
    if (!j || typeof j !== "object") return null;
    const cands = [];
    if (j.data && typeof j.data === "object") {
      if (j.data.biz_data && typeof j.data.biz_data === "object") cands.push(j.data.biz_data);
      cands.push(j.data);
    }
    if (j.biz_data && typeof j.biz_data === "object") cands.push(j.biz_data);
    cands.push(j);
    for (let i = 0; i < cands.length; i++) {
      const d = cands[i];
      if (!d || typeof d !== "object") continue;
      if (typeof d.challenge_id !== "string" || !d.challenge_id) continue;
      const provider = String(d.provider || "shumei").toLowerCase();
      const ex = d.extras && typeof d.extras === "object" ? d.extras : {};
      const out = { provider: provider, challenge_id: d.challenge_id.slice(0, 256) };
      if (provider === "shumei") {
        const modes = ["slide", "select", "icon_select", "seq_select", "spatial_select"];
        const m = String(ex.expected_mode || "");
        out.expected_mode = modes.indexOf(m) >= 0 ? m : "spatial_select";
      } else if (provider === "hcaptcha" && typeof ex.rqdata === "string") {
        out.rqdata = ex.rqdata.slice(0, 2048);
      }
      const tid = j.trace_id || j.traceId || j.log_id || j.logId || d.trace_id || d.traceId || d.log_id || d.logId || "";
      if (typeof tid === "string" && tid) out.trace_id = tid.slice(0, 128);
      return out;
    }
    return null;
  }

  // wafKind recognises edge WAF captcha/challenge responses the web client
  // treats as verification prompts.
  function wafKind(status, headers) {
    try {
      const h = headers || {};
      const aw = String(h["x-amzn-waf-action"] || "").toLowerCase();
      if (status === 405 && aw === "captcha") return "captcha";
      if (status === 202 && aw === "challenge") return "challenge";
      const cf = String(h["cf-mitigated"] || "").toLowerCase();
      if ((status === 403 || status === 429) && cf === "challenge") return "challenge";
    } catch (e) {}
    return "";
  }

  function headerOf(r, name) {
    try { return r && r.headers ? String(r.headers.get(name) || "") : ""; } catch (e) { return ""; }
  }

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
    // Mirror the web client's identifying headers. The server uses them to
    // pick feature payloads (e.g. usage_breakdown and full-text search).
    const h = Object.assign({
      Accept: "application/json",
      "x-client-bundle-id": "com.deepseek.chat",
      "x-client-platform": "web",
      "x-client-version": "2.10.2",
      "x-client-locale": "zh_CN",
      "x-client-timezone-offset": String(-new Date().getTimezoneOffset() * 60)
    }, extra || {});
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
      const out = { status: r.status, ok: r.ok, ct: (r.headers.get("content-type") || "").split(";")[0], json: json, len: text.length };
      if (looksLikeVerify(text)) out.verify = true;
      const waf = wafKind(r.status, { "x-amzn-waf-action": headerOf(r, "x-amzn-waf-action"), "cf-mitigated": headerOf(r, "cf-mitigated") });
      if (waf) { out.waf = waf; out.verify = true; }
      const tid = headerOf(r, "x-ds-trace-id");
      if (tid) out.trace_id = tid.slice(0, 128);
      return out;
    } catch (e) {
      return { status: 0, ok: false, net: true, netName: (e && e.name) || "Error" };
    }
  }

  // bizOf normalizes DeepSeek's two envelope shapes:
  //   {code: 40002, msg, data: null}                     (top-level code)
  //   {code: 0, msg, data: {biz_code: 0, biz_data: {...}}} (wrapped biz envelope)
  // and plain {code: 0, data: {...}} payloads. Raw messages/bodies are never
  // returned — only the numeric code and the parsed payload.
  function msgOf(j) {
    if (!j || typeof j !== "object") return "";
    const pick = function (o) {
      if (!o || typeof o !== "object") return "";
      const v = o.biz_msg || o.msg || o.message || o.error_msg || "";
      return typeof v === "string" ? v : "";
    };
    let m = pick(j);
    if (!m) m = pick(j.data);
    if (!m && j.error && typeof j.error === "object") m = pick(j.error);
    return String(m || "").slice(0, 200);
  }

  function bizOf(res) {
    const out = { status: res.status, net: !!res.net, code: -1 };
    const j = res.json;
    if (j && typeof j === "object") {
      if (typeof j.code === "number") out.code = j.code;
      const msg = msgOf(j);
      if (msg) out.msg = msg;
      const inner = j.data;
      if (inner && typeof inner === "object") {
        if (typeof inner.biz_code === "number") out.code = inner.biz_code;
        if ("biz_data" in inner) out.data = inner.biz_data;
        else out.data = inner;
      }
    }
    const ch = extractChallenge(j);
    if (ch) { out.verify_challenge = ch; out.verify = true; }
    if (out.code === 40303 || out.code === 40304) out.verify = true;
    if (res.waf) { out.waf = res.waf; out.verify = true; }
    if (res.trace_id) {
      if (ch) { if (!ch.trace_id) ch.trace_id = res.trace_id; }
      else out.trace_id = res.trace_id;
    }
    if (res.verify && (out.code !== 0 || res.status === 429 || res.status === 403 || res.status >= 400)) out.verify = true;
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

  // Fetch an avatar or a chat image through the page's network stack.
  // Returns base64 only for known image/* responses; never returns headers.
  // Large photos are downscaled on a canvas to a crisp preview size so the
  // bridge payload stays small and history images load quickly after restart.
  dm.image = async function (url) {
    try {
      const r = await fetch(url, { credentials: "include", headers: { Accept: "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8" } });
      if (!r.ok) return jstr({ ok: false, status: r.status });
      const ct = (r.headers.get("content-type") || "").toLowerCase();
      if (ct && ct.indexOf("image/") !== 0) return jstr({ ok: false, status: r.status, ct: ct });
      let buf = await r.arrayBuffer();
      if (buf.byteLength > 1048576) {
        try {
          const bmp = await createImageBitmap(new Blob([buf], { type: ct || "image/jpeg" }));
          const maxSide = 1600;
          const sc = Math.min(1, maxSide / Math.max(bmp.width || 1, bmp.height || 1));
          const cw = Math.max(1, Math.round((bmp.width || 1) * sc));
          const ch = Math.max(1, Math.round((bmp.height || 1) * sc));
          const cv = document.createElement("canvas");
          cv.width = cw; cv.height = ch;
          const ctx = cv.getContext("2d");
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, cw, ch);
          ctx.drawImage(bmp, 0, 0, cw, ch);
          const out = await new Promise(function (res) { cv.toBlob(res, "image/jpeg", 0.9); });
          if (out) {
            const ob = await out.arrayBuffer();
            if (ob.byteLength > 0 && ob.byteLength < buf.byteLength) buf = ob;
          }
        } catch (e) {}
      }
      if (buf.byteLength > 4194304) return jstr({ ok: false, status: r.status, big: true });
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

  // Build the signed file-service URL the same way the official web client
  // does: relative signed_path values live under https://files.deepseeksvc.com/api,
  // with ty=p for image previews and ty=r for raw downloads.
  function filesURL(signedPath, ty) {
    let p = String(signedPath || "").trim();
    if (!p) return "";
    let u = "";
    if (/^https?:\/\//i.test(p)) {
      u = p;
    } else {
      if (p.charAt(0) !== "/") p = "/" + p;
      u = "https://files.deepseeksvc.com/api" + p;
    }
    if (!/[?&]ty=/.test(u)) u += (u.indexOf("?") >= 0 ? "&" : "?") + "ty=" + (ty || "r");
    return u;
  }

  // Fetch fresh signed paths for files. The signed_path stored in cached
  // history expires; asking the account's file API first always yields a
  // current ticket, so opening an old conversation works at any time.
  async function refreshFileSigned(fid, fallback) {
    let sp = String(fallback || "");
    let code = 0;
    let auth = false;
    if (fid) {
      try {
        const res = await getJSON("GET", "/api/v0/file/fetch_files?file_ids=" + encodeURIComponent(fid), null, { "x-client-locale": "zh_CN" });
        const b = bizOf(res);
        if (typeof b.code === "number") code = b.code;
        if (b.data && Array.isArray(b.data.files)) {
          for (let i = 0; i < b.data.files.length; i++) {
            const f = b.data.files[i];
            if (f && String(f.id) === String(fid)) {
              if (typeof f.signed_path === "string" && f.signed_path) sp = f.signed_path;
              break;
            }
          }
        }
        if (code === 40002 || code === 40003) auth = true;
      } catch (e) {}
    }
    return { sp: sp, code: code, auth: auth };
  }

  dm.fileURL = async function (fid, signedPath) {
    try {
      const r = await refreshFileSigned(fid, signedPath);
      if (!r.sp) return jstr({ ok: false, code: r.code, auth: r.auth });
      return jstr({ ok: true, url: filesURL(r.sp, "r") });
    } catch (e) {
      return jstr({ ok: false });
    }
  };

  // Fetch an attachment from the signed-in account. Images are previewed
  // through the file service's ty=p endpoint and downscaled if large; other
  // files use the raw endpoint and are capped so a huge binary never crosses
  // the bridge. Only bytes and content type cross back, never headers.
  dm.file = async function (fid, signedPath, kind) {
    try {
      const r0 = await refreshFileSigned(fid, signedPath);
      if (!r0.sp) return jstr({ ok: false, code: r0.code, auth: r0.auth });
      const isImage = kind === "image";
      let r = null;
      try {
        r = await fetch(filesURL(r0.sp, isImage ? "p" : "r"), {
          credentials: "omit",
          headers: { Accept: isImage ? "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8" : "*/*" }
        });
      } catch (e) {
        return jstr({ ok: false, net: true });
      }
      if (!r.ok) return jstr({ ok: false, status: r.status, code: r0.code });
      const ct = (r.headers.get("content-type") || "").toLowerCase();
      if (ct.indexOf("text/html") === 0) return jstr({ ok: false, status: r.status, html: true, code: r0.code });
      if (isImage && ct && ct.indexOf("image/") !== 0) return jstr({ ok: false, status: r.status, ct: ct });
      let buf = await r.arrayBuffer();
      if (isImage && buf.byteLength > 1048576) {
        try {
          const bmp = await createImageBitmap(new Blob([buf], { type: ct || "image/jpeg" }));
          const maxSide = 1600;
          const sc = Math.min(1, maxSide / Math.max(bmp.width || 1, bmp.height || 1));
          const cw = Math.max(1, Math.round((bmp.width || 1) * sc));
          const ch = Math.max(1, Math.round((bmp.height || 1) * sc));
          const cv = document.createElement("canvas");
          cv.width = cw; cv.height = ch;
          const ctx = cv.getContext("2d");
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, cw, ch);
          ctx.drawImage(bmp, 0, 0, cw, ch);
          const out = await new Promise(function (res) { cv.toBlob(res, "image/jpeg", 0.9); });
          if (out) {
            const ob = await out.arrayBuffer();
            if (ob.byteLength > 0 && ob.byteLength < buf.byteLength) buf = ob;
          }
        } catch (e) {}
      }
      if (isImage && buf.byteLength > 4194304) return jstr({ ok: false, status: r.status, big: true });
      if (!isImage && buf.byteLength > 2097152) return jstr({ ok: false, status: r.status, big: true, len: buf.byteLength });
      const bytes = new Uint8Array(buf);
      let bin = "";
      for (let i = 0; i < bytes.length; i += 0x8000) {
        bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
      }
      return jstr({ ok: true, status: r.status, ct: ct, b64: btoa(bin) });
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

  dm.pinSession = async function (id, pinned) {
    return jstr(bizOf(await getJSON("POST", "/api/v0/chat_session/batch_update_pinned", { chat_session_ids: [id], pinned: !!pinned })));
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

  // Coalesce adjacent events of the same kind before they wait for the next
  // poll. Fewer JS objects and a smaller JSON envelope mean much less garbage
  // for WebKit's JSC collector while an answer streams.
  function push(st, ev) {
    const q = st.queue;
    const last = q.length ? q[q.length - 1] : null;
    if (last) {
      if (ev.t === "frag" && last.t === "frag" && last.i === ev.i && last.op === "append" &&
          ev.op === "append" && last.typ === ev.typ && typeof last.v === "string" && typeof ev.v === "string") {
        last.v += ev.v;
        return;
      }
      if (ev.t === "tokens" && last.t === "tokens") { last.v = ev.v; return; }
      if (ev.t === "usage" && last.t === "usage") { last.v = ev.v; return; }
      if (ev.t === "status" && last.t === "status") { last.v = ev.v; return; }
      if (ev.t === "fragmeta" && last.t === "fragmeta" && last.i === ev.i) { last.f = ev.f; return; }
    }
    q.push(ev);
  }

  function numOrNull(v) {
    if (typeof v === "number" && isFinite(v)) return v;
    if (typeof v === "string" && v !== "" && isFinite(Number(v))) return Number(v);
    return null;
  }

  function toResult(r) {
    if (!r || typeof r !== "object") return null;
    const out = {
      url: String(r.url || ""),
      title: String(r.title || ""),
      site_name: String(r.site_name || ""),
      site_icon: String(r.site_icon || ""),
      snippet: String(r.snippet || "").slice(0, 300)
    };
    const pa = numOrNull(r.published_at);
    if (pa !== null) out.published_at = pa;
    const ci = numOrNull(r.cite_index);
    if (ci !== null) out.cite_index = ci;
    if (typeof r.provider === "string" && r.provider) out.provider = r.provider.slice(0, 40);
    if (Array.isArray(r.query_indexes) && r.query_indexes.length) {
      out.query_indexes = r.query_indexes.slice(0, 12).map(function (x) { return Number(x); }).filter(function (x) { return isFinite(x); });
    }
    return out;
  }

  function normRefs(list) {
    if (!Array.isArray(list) || !list.length) return undefined;
    return list.slice(0, 160).map(function (r) {
      if (!r || typeof r !== "object") return null;
      const id = r.id === undefined || r.id === null ? "" : String(r.id);
      const urls = Array.isArray(r.urls) ? r.urls.slice(0, 8).map(function (u) { return String(u); }).filter(function (u) { return u !== ""; }) : [];
      return { id: id, type: String(r.type || ""), urls: urls };
    }).filter(Boolean);
  }

  function normFiles(list) {
    if (!Array.isArray(list) || !list.length) return undefined;
    return list.slice(0, 50).map(function (f) {
      if (!f || typeof f !== "object") return null;
      const out = {
        id: f.id === undefined || f.id === null ? "" : String(f.id),
        status: String(f.status || ""),
        file_name: String(f.file_name || ""),
        file_size: Number(f.file_size) || 0,
        is_image: !!f.is_image
      };
      if (f.from_share) out.from_share = true;
      if (typeof f.model_kind === "string" && f.model_kind) out.model_kind = f.model_kind;
      if (typeof f.token_usage === "number" && isFinite(f.token_usage)) out.token_usage = f.token_usage;
      if (typeof f.error_code === "number" && f.error_code) out.error_code = f.error_code;
      if (typeof f.mime_type === "string" && f.mime_type) out.mime_type = f.mime_type;
      const ia = numOrNull(f.inserted_at); if (ia !== null) out.inserted_at = ia;
      const ua = numOrNull(f.updated_at); if (ua !== null) out.updated_at = ua;
      if (typeof f.signed_path === "string" && f.signed_path) out.signed_path = f.signed_path;
      if (typeof f.width === "number") out.width = f.width;
      if (typeof f.height === "number") out.height = f.height;
      return out;
    }).filter(Boolean);
  }

  function normFrag(f, defType) {
    const out = { type: String((f && f.type) || defType || "RESPONSE"), content: "" };
    if (f && typeof f === "object") {
      if (f.id !== undefined && f.id !== null && f.id !== "") out.id = String(f.id);
      if (typeof f.content === "string") out.content = f.content;
      if (typeof f.status === "string" && f.status) out.status = f.status;
      if (typeof f.elapsed_secs === "number" && isFinite(f.elapsed_secs)) out.elapsed_secs = f.elapsed_secs;
      if (typeof f.stage_id === "string" && f.stage_id) out.stage_id = f.stage_id;
      if (Array.isArray(f.queries) && f.queries.length) {
        out.queries = f.queries.slice(0, 12).map(function (q) { return { query: String((q && q.query) || "") }; }).filter(function (q) { return q.query !== ""; });
      }
      if (Array.isArray(f.results) && f.results.length) {
        out.results = f.results.slice(0, 24).map(toResult).filter(Boolean);
      }
      if (f.result && typeof f.result === "object") {
        // TOOL_OPEN.result is normally a search result; some payloads send a
        // reference pointer {id,type,urls} instead - keep only real results.
        if (typeof f.result.url === "string" || typeof f.result.title === "string") {
          const r = toResult(f.result);
          if (r) out.result = r;
        }
      }
      const refs = normRefs(f.references);
      if (refs) out.references = refs;
      const files = normFiles(f.files);
      if (files) out.files = files;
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

  function metaFrag(f) {
    // Metadata updates never carry the growing answer text: Go already owns
    // the accumulated content from the append events, and copying it on every
    // status/timer update was quadratic in answer length.
    const out = Object.assign({}, f || {});
    delete out.content;
    return out;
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
    const f = metaFrag(msg.fragments[idx]);
    const sig = JSON.stringify(f);
    if (st.fragSig[idx] === sig) return;
    st.fragSig[idx] = sig;
    push(st, { t: "fragmeta", i: idx, f: f });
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
    if (typeof resp.accumulated_token_usage === "number" && isFinite(resp.accumulated_token_usage)) {
      st.msg.accumulated_token_usage = resp.accumulated_token_usage;
      push(st, { t: "tokens", v: resp.accumulated_token_usage });
    }
    if (resp.usage_breakdown && typeof resp.usage_breakdown === "object") {
      st.msg.usage_breakdown = resp.usage_breakdown;
      push(st, { t: "usage", v: resp.usage_breakdown });
    }
    pushMeta(st);
  }

  function emitFrag(st, idx, op, value) {
    const msg = ensureMsg(st);
    if (idx < 0) idx = msg.fragments.length + idx;
    if (idx < 0) idx = 0;
    if (idx > msg.fragments.length + 1) return;
    const frag = ensureFrag(st, idx);
    // Do not keep a second full copy of the answer in the page: Go applies
    // these deltas to its own model, and only lightweight metadata stays here.
    if (op === "APPEND") {
      push(st, { t: "frag", i: idx, typ: frag.type, op: "append", v: value });
    } else {
      push(st, { t: "frag", i: idx, typ: frag.type, op: "set", v: value });
    }
    if (st.fragSig) delete st.fragSig[idx];
  }

  // applyArrayPatch mirrors the server's JSON-patch semantics for list fields:
  // SET replaces, APPEND appends (an array value contributes all its items),
  // and a trailing index (or "-") addresses one position. DeepSeek streams
  // each citation with APPEND on response/fragments/N/references; replacing
  // the list kept only the last reference, which broke numbering and previews.
  function applyArrayPatch(frag, field, op, items, sub) {
    const cur = Array.isArray(frag[field]) ? frag[field] : [];
    if (sub && sub.length > 0 && (sub[0] === "-" || /^\d+$/.test(sub[0]))) {
      const pos = sub[0] === "-" ? cur.length : Number(sub[0]);
      if (!isFinite(pos) || pos < 0) return false;
      if (op === "APPEND") {
        if (pos >= cur.length) cur.push.apply(cur, items);
        else cur.splice.apply(cur, [pos, 0].concat(items));
      } else if (pos >= cur.length) {
        cur.push.apply(cur, items);
      } else {
        cur.splice.apply(cur, [pos, Math.max(1, items.length)].concat(items));
      }
    } else if (op === "APPEND") {
      cur.push.apply(cur, items);
    } else {
      frag[field] = items.slice();
      return true;
    }
    frag[field] = cur;
    return true;
  }

  function setFragField(st, rawIdx, field, op, value, sub) {
    sub = sub || [];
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
      case "queries": {
        const arr = Array.isArray(value) ? value : (value && typeof value === "object" ? [value] : []);
        const items = arr.map(function (q) { return { query: String((q && q.query) || "") }; }).filter(function (q) { return q.query !== ""; });
        if ((op === "APPEND" && arr.length) || (Array.isArray(value) && op !== "APPEND") || (sub.length && arr.length)) {
          if (applyArrayPatch(frag, "queries", op, items, sub)) {
            frag.queries = (frag.queries || []).slice(0, 12);
            pushFragMeta(st, idx);
          }
        }
        return;
      }
      case "results": {
        const arr = Array.isArray(value) ? value : (value && typeof value === "object" ? [value] : []);
        const items = arr.map(toResult).filter(Boolean);
        if ((op === "APPEND" && arr.length) || (Array.isArray(value) && op !== "APPEND") || (sub.length && arr.length)) {
          if (applyArrayPatch(frag, "results", op, items, sub)) {
            frag.results = (frag.results || []).slice(0, 24);
            pushFragMeta(st, idx);
          }
        }
        return;
      }
      case "result":
        if (value && typeof value === "object") {
          if (typeof value.url === "string" || typeof value.title === "string") {
            const r = toResult(value);
            if (r) frag.result = r;
          }
          pushFragMeta(st, idx);
        }
        return;
      case "references": {
        const arr = Array.isArray(value) ? value : (value && typeof value === "object" ? [value] : []);
        const items = normRefs(arr) || [];
        if ((op === "APPEND" && arr.length) || (Array.isArray(value) && op !== "APPEND") || (sub.length && arr.length)) {
          if (applyArrayPatch(frag, "references", op, items, sub)) {
            frag.references = (frag.references || []).slice(0, 64);
            pushFragMeta(st, idx);
          }
        }
        return;
      }
      case "files": {
        const arr = Array.isArray(value) ? value : (value && typeof value === "object" ? [value] : []);
        const items = normFiles(arr) || [];
        if ((op === "APPEND" && arr.length) || (Array.isArray(value) && op !== "APPEND") || (sub.length && arr.length)) {
          if (applyArrayPatch(frag, "files", op, items, sub)) {
            frag.files = (frag.files || []).slice(0, 32);
            pushFragMeta(st, idx);
          }
        }
        return;
      }
      case "id":
        if (value !== undefined && value !== null && value !== "") frag.id = String(value);
        pushFragMeta(st, idx);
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

  function deepSet(obj, keys, value) {
    let cur = obj;
    for (let i = 0; i < keys.length; i++) {
      const k = keys[i];
      if (i === keys.length - 1) { cur[k] = value; return; }
      const nk = keys[i + 1];
      if (cur[k] === undefined || cur[k] === null || typeof cur[k] !== "object") {
        cur[k] = /^\d+$/.test(nk) ? [] : {};
      }
      cur = cur[k];
    }
  }

  function applyOp(st, path, op, value) {
    path = String(path || "").replace(/^\/+/, "");
    const seg = path ? path.split("/") : [];

    // Accumulated token count arrives as response/accumulated_token_usage.
    if (seg[0] === "response" && seg[1] === "accumulated_token_usage") {
      const n = Number(value);
      if (isFinite(n)) {
        const msg = ensureMsg(st);
        msg.accumulated_token_usage = n;
        push(st, { t: "tokens", v: n });
      }
      return;
    }

    // Usage breakdown arrives as response/usage_breakdown (whole object or
    // a nested patch). Keep the accumulated object and forward it.
    if (seg[0] === "response" && seg[1] === "usage_breakdown") {
      const msg = ensureMsg(st);
      const keys = seg.slice(2);
      const base = msg.usage_breakdown && typeof msg.usage_breakdown === "object" ? msg.usage_breakdown : {};
      if (keys.length === 0) {
        msg.usage_breakdown = value && typeof value === "object" ? value : {};
      } else {
        deepSet(base, keys, value);
        msg.usage_breakdown = base;
      }
      push(st, { t: "usage", v: msg.usage_breakdown });
      return;
    }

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
      setFragField(st, rawIdx, field, op, value, rest.slice(2));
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

  function failFromHTTP(st, status, text, headers) {
    let code = -1;
    let ch = null;
    let traceID = "";
    let msg = "";
    try {
      const j = JSON.parse(text);
      if (j && j.data && typeof j.data.biz_code === "number") code = j.data.biz_code;
      else if (j && typeof j.code === "number") code = j.code;
      ch = extractChallenge(j);
      msg = msgOf(j);
      if (j && typeof j === "object") {
        traceID = String(j.trace_id || j.traceId || j.log_id || j.logId || "");
      }
    } catch (e) {}
    const h = headers || {};
    if (!traceID) traceID = String(h["x-ds-trace-id"] || "");
    const waf = wafKind(status, h);
    if (ch && !ch.trace_id && traceID) ch.trace_id = traceID.slice(0, 128);
    const verify = !!(waf || status === 429 || status === 403 || code === 40303 || code === 40304 || ch || looksLikeVerify(text));
    const ev = { t: "error", status: status, code: code, verify: verify };
    if (msg) ev.msg = msg;
    if (ch) ev.verify_challenge = ch;
    if (waf) ev.waf = waf;
    push(st, ev);
  }

  function respHeaders(r) {
    return {
      "x-amzn-waf-action": headerOf(r, "x-amzn-waf-action"),
      "cf-mitigated": headerOf(r, "cf-mitigated"),
      "x-ds-trace-id": headerOf(r, "x-ds-trace-id")
    };
  }

  dm.startStream = async function (path, body, powHeader) {
    const id = String(++dm.seq);
    const ac = new AbortController();
    const st = { queue: [], done: false, ac: ac, msg: null, lastOp: "SET", lastPath: "", closed: false, aborted: false };
    dm.streams[id] = st;
    (async function () {
      try {
        const headers = withAuth({ "Content-Type": "application/json", Accept: "text/event-stream", "x-client-locale": "zh_CN" });
        if (powHeader) headers["X-DS-PoW-Response"] = powHeader;
        if (dm.challengeResponse) {
          headers["x-ds-challenge-response"] = dm.challengeResponse;
          dm.challengeResponse = "";
        }
        const r = await fetch(path, {
          method: "POST",
          credentials: "include",
          headers: headers,
          body: JSON.stringify(body),
          signal: ac.signal
        });
        if (!r.ok) {
          let text = "";
          try { text = await r.text(); } catch (e) {}
          failFromHTTP(st, r.status, text, respHeaders(r));
          return;
        }
        const ct = (r.headers.get("content-type") || "").toLowerCase();
        if (ct.indexOf("text/event-stream") < 0) {
          let text = "";
          try { text = await r.text(); } catch (e) {}
          // Usually a JSON envelope with biz_code/biz_msg when the server
          // declines to stream (auth, rate limit, validation, challenge).
          failFromHTTP(st, r.status, text, respHeaders(r));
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

  dm.startCompletion = async function (body, powHeader) {
    return await dm.startStream("/api/v0/chat/completion", body, powHeader);
  };

  // Store the encoded x-ds-challenge-response for the next stream request.
  // Consumed once by dm.startStream so a stale token never leaks to a later
  // unrelated request.
  dm.setChallengeResponse = function (token) {
    dm.challengeResponse = String(token || "");
    return "ok";
  };

  // Upload one file (base64 from Go) through the page as multipart/form-data
  // with the PoW header. Returns the biz envelope (data holds the file id).
  dm.uploadFile = async function (b64, name, mime, powHeader) {
    try {
      const bin = atob(b64);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const fd = new FormData();
      fd.append("file", new Blob([bytes], { type: mime || "application/octet-stream" }), name || "file");
      const headers = withAuth({});
      if (powHeader) headers["X-DS-PoW-Response"] = powHeader;
      const r = await fetch("/api/v0/file/upload_file", { method: "POST", credentials: "include", headers: headers, body: fd });
      let json = null;
      let text = "";
      try { text = await r.text(); json = JSON.parse(text); } catch (e) {}
      return jstr(bizOf({ status: r.status, ok: r.ok, json: json }));
    } catch (e) {
      return jstr({ status: 0, net: true, code: -1 });
    }
  };

  dm.getJSON = async function (path) {
    return jstr(bizOf(await getJSON("GET", path, null, { "x-client-locale": "zh_CN" })));
  };

  // Full-text conversation search. The web client prepares an index then
  // POSTs /api/v0/index/query and reads an SSE stream of item /
  // chat_session_title_item / status / close events. We collect the hits here
  // and return them as one compact JSON payload.
  function searchParts(p) {
    const parts = [];
    if (p && Array.isArray(p.parts)) {
      for (const x of p.parts) {
        if (!x || typeof x !== "object") continue;
        parts.push({ text: String(x.text || "").slice(0, 600), highlight: !!x.highlight });
      }
    }
    return { parts: parts, is_begin: !!(p && p.is_begin), is_end: !!(p && p.is_end) };
  }

  dm.search = async function (query, beforeSeq) {
    const q = String(query || "").trim();
    if (!q) return jstr({ status: 200, code: 0, items: [], next: "", reason: "success" });
    try {
      try {
        await fetch("/api/v0/index/prepare", { credentials: "include", headers: withAuth({ "x-client-locale": "zh_CN" }) });
      } catch (e) {}
      const headers = withAuth({
        "Content-Type": "application/json",
        Accept: "text/event-stream",
        "x-client-locale": "zh_CN"
      });
      const r = await fetch("/api/v0/index/query", {
        method: "POST",
        credentials: "include",
        headers: headers,
        body: JSON.stringify(beforeSeq ? { query: q, before_seq_id: String(beforeSeq) } : { query: q })
      });
      if (!r.ok) {
        let code = -1;
        try {
          const j = await r.json();
          if (j && j.data && typeof j.data.biz_code === "number") code = j.data.biz_code;
          else if (j && typeof j.code === "number") code = j.code;
        } catch (e) {}
        return jstr({ status: r.status, code: code, items: [], next: "", reason: r.status === 429 ? "rate_limit" : "error" });
      }
      const ct = (r.headers.get("content-type") || "").toLowerCase();
      if (ct.indexOf("text/event-stream") < 0) {
        let text = "";
        try { text = await r.text(); } catch (e) {}
        let code = -1;
        try {
          const j = JSON.parse(text);
          if (j && j.data && typeof j.data.biz_code === "number") code = j.data.biz_code;
        } catch (e) {}
        return jstr({ status: r.status, code: code, items: [], next: "", reason: "error" });
      }
      const items = [];
      let next = "";
      let reason = "";
      const reader = r.body.getReader();
      const dec = new TextDecoder("utf-8");
      let buf = "";
      let evName = "";
      let dataLines = [];
      const handleBlock = function (block) {
        evName = "";
        dataLines = [];
        for (const raw of block.split("\n")) {
          const line = raw.endsWith("\r") ? raw.slice(0, -1) : raw;
          if (!line || line.startsWith(":")) continue;
          if (line.startsWith("event:")) evName = line.slice(6).trim();
          else if (line.startsWith("data:")) {
            let v = line.slice(5);
            if (v.startsWith(" ")) v = v.slice(1);
            dataLines.push(v);
          }
        }
        if (!dataLines.length) return;
        let n = null;
        try { n = JSON.parse(dataLines.join("\n")); } catch (e) { return; }
        if (!n || typeof n !== "object") return;
        if (evName === "item") {
          if (items.length >= 80) return;
          if (n.chat_session_id !== undefined) {
            items.push({
              type: "message",
              id: String(n.chat_session_id || "") + "-" + String(n.message_id === undefined || n.message_id === null ? "" : n.message_id),
              sessionId: String(n.chat_session_id || ""),
              messageId: String(n.message_id === undefined || n.message_id === null ? "" : n.message_id),
              messageRole: String(n.message_role || ""),
              parentMessageId: String(n.parent_message_id === undefined || n.parent_message_id === null ? "" : n.parent_message_id),
              timestamp: Number(n.timestamp) || 0,
              seqId: String(n.seq_id === undefined || n.seq_id === null ? "" : n.seq_id),
              sessionTitle: searchParts(n.chat_session_title),
              content: searchParts(n.content),
              isThink: !!n.is_think,
              files: Array.isArray(n.files) ? n.files.slice(0, 12).map(function (f) {
                return { id: String((f && f.id) || ""), fileName: searchParts(f && f.file_name) };
              }) : [],
              branchIndex: Number(n.branch_index) || 0,
              totalBranches: Number(n.total_branches) || 0
            });
          }
        } else if (evName === "chat_session_title_item") {
          if (items.length >= 80) return;
          items.push({
            type: "sessionTitle",
            id: "session-title-" + String(n.id || ""),
            sessionId: String(n.id || ""),
            messageId: "",
            timestamp: Number(n.timestamp) || 0,
            seqId: String(n.seq_id === undefined || n.seq_id === null ? "" : n.seq_id),
            sessionTitle: searchParts(n.title),
            content: { parts: [], is_begin: true, is_end: true },
            files: []
          });
        } else if (evName === "status") {
          next = String(n.queried_seq_id === undefined || n.queried_seq_id === null ? "" : n.queried_seq_id);
        } else if (evName === "close") {
          reason = String(n.close_reason || "");
        }
      };
      for (;;) {
        const chunk = await reader.read();
        if (chunk.done) break;
        buf += dec.decode(chunk.value, { stream: true });
        buf = buf.replace(/\r\n/g, "\n");
        let idx;
        while ((idx = buf.indexOf("\n\n")) >= 0) {
          handleBlock(buf.slice(0, idx));
          buf = buf.slice(idx + 2);
        }
      }
      buf += dec.decode();
      buf = buf.replace(/\r\n/g, "\n");
      if (buf.trim()) handleBlock(buf);
      if (reason === "timeout" || reason === "error") {
        return jstr({ status: 200, code: -1, items: items, next: next, reason: reason });
      }
      return jstr({ status: 200, code: 0, items: items, next: next === "0" ? "" : next, reason: reason || "success" });
    } catch (e) {
      return jstr({ status: 0, net: true, code: -1, items: [], next: "", reason: "error" });
    }
  };

  // Chunked upload so large files never cross the JS bridge as one giant
  // string: begin -> chunk(base64 pieces) -> finish returns the biz envelope.
  const ups = {};
  dm.uploadBegin = function (name, mime, powHeader) {
    const id = String(++dm.seq);
    ups[id] = { name: name || "file", mime: mime || "application/octet-stream", powHeader: powHeader || "", parts: [] };
    return id;
  };
  dm.uploadChunk = function (id, b64) {
    const u = ups[id];
    if (!u) return "0";
    u.parts.push(String(b64 || ""));
    return "1";
  };
  dm.uploadFinish = async function (id) {
    const u = ups[id];
    if (!u) return jstr({ status: 0, net: true, code: -1 });
    delete ups[id];
    try {
      let bin = "";
      for (const part of u.parts) bin += atob(part);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const fd = new FormData();
      fd.append("file", new Blob([bytes], { type: u.mime }), u.name);
      const headers = withAuth({});
      if (u.powHeader) headers["X-DS-PoW-Response"] = u.powHeader;
      const r = await fetch("/api/v0/file/upload_file", { method: "POST", credentials: "include", headers: headers, body: fd });
      let json = null;
      let text = "";
      try { text = await r.text(); json = JSON.parse(text); } catch (e) {}
      return jstr(bizOf({ status: r.status, ok: r.ok, json: json }));
    } catch (e) {
      return jstr({ status: 0, net: true, code: -1 });
    }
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

  // ---- server read-aloud (TTS) ---------------------------------------------
  // Only a short-lived TTS ticket is fetched in-page. The PCM WebSocket is
  // opened natively by Go so long read-aloud sessions never build up large JS
  // heaps (JSC could crash while collecting thousands of base64 frame strings).
  dm.ttsTicket = async function () {
    try {
      const b = bizOf(await getJSON("POST", "/api/v0/auth/ticket", { scope: "tts" }));
      if (b.net || b.status < 200 || b.status >= 300 || b.code !== 0 || !b.data || !b.data.ticket) {
        return jstr({ ok: false, status: b.status, code: b.code, net: b.net });
      }
      return jstr({ ok: true, status: b.status, ticket: String(b.data.ticket) });
    } catch (e) {
      return jstr({ ok: false, status: 0, code: -1, net: true });
    }
  };

  window.__deepmac = dm;
  return "ok";
})()`
