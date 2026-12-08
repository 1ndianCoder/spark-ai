// Spark AI side panel. Talks to the Spark AI app on this Mac through the "com.sparkai.bridge"
// helper (native messaging), so chats use Spark's own models, memories and tools.
const $ = (id) => document.getElementById(id);
const log = $("log"), input = $("input"), send = $("send"), statusEl = $("status"), modelSel = $("model");

// ---------- talking to Spark ----------
let port = null, nextId = 1;
const waiting = new Map(); // id -> { onLine, resolve, reject }

function connect() {
  if (port) return port;
  port = chrome.runtime.connectNative("com.sparkai.bridge");
  port.onMessage.addListener((m) => {
    const w = waiting.get(m.id);
    if (!w) return;
    if (m.line !== undefined) w.onLine?.(m.line);
    if (m.done) {
      waiting.delete(m.id);
      if (m.status >= 200 && m.status < 300) w.resolve(m);
      else w.reject(new Error(m.error || `Spark AI replied with ${m.status}`));
    }
  });
  port.onDisconnect.addListener(() => {
    const err = chrome.runtime.lastError?.message || "lost connection";
    for (const w of waiting.values()) w.reject(new Error(helpText(err)));
    waiting.clear();
    port = null;
  });
  return port;
}

function helpText(err) {
  if (/not found|forbidden/i.test(err)) return "The Spark helper isn't installed for this browser. Open Spark AI once, then reload the extension.";
  return err;
}

function call(method, path, body, onLine) {
  return new Promise((resolve, reject) => {
    const id = nextId++;
    waiting.set(id, { onLine, resolve, reject });
    try {
      connect().postMessage({ id, method, path, body });
    } catch (e) {
      waiting.delete(id);
      reject(e);
    }
  });
}

async function getJSON(path) {
  let text = "";
  await call("GET", path, undefined, (l) => (text += l));
  return JSON.parse(text);
}

// ---------- models ----------
async function loadModels() {
  try {
    const models = await getJSON("/api/v1/spark/models");
    const saved = (await chrome.storage.local.get("model")).model;
    modelSel.innerHTML = "";
    for (const m of models) modelSel.add(new Option(m, m));
    modelSel.value = models.includes(saved) ? saved : models.find((m) => m.startsWith("gemma4")) || models[0];
    setStatus("");
  } catch (e) {
    setStatus("Open the Spark AI app to start chatting. " + e.message, true);
  }
}
modelSel.onchange = () => chrome.storage.local.set({ model: modelSel.value });

// ---------- research in a Spark tab group ----------
const wantsSearch = /\b(search( for| up| the web| online)?|look (it |this |that )?up|research|find out|google|on the (web|internet)|latest|newest|news|today'?s|this week|right now|current(ly)?|price of|how much (is|does|are)|cost of|weather|forecast|who won|release date|reviews?|ratings?|best .{1,40} (in|near|around) |near me|open now|restaurants?|cafes?|hotels?|where (can|do) i (buy|get|find))\b/i;
const wantsPage = /\b(this|the current|my) (page|tab|site|website|article|video)\b|\bsummari[sz]e (this|it)\b|\bon (this|the) page\b/i;

function searchWords(q) {
  return q.replace(/\b(can you|could you|please|search( for| up| the web| online)?|look up|research|find out( about)?|google|for me|tell me)\b/gi, " ").replace(/\s+/g, " ").trim() || q;
}

async function webResults(q, n = 4) {
  const r = await fetch("https://html.duckduckgo.com/html/?q=" + encodeURIComponent(q));
  const doc = new DOMParser().parseFromString(await r.text(), "text/html");
  const out = [];
  for (const a of doc.querySelectorAll("a.result__a")) {
    let href = a.getAttribute("href") || "";
    const u = href.match(/[?&]uddg=([^&]+)/);
    if (u) href = decodeURIComponent(u[1]);
    if (!/^https?:/.test(href) || /duckduckgo\.com\/y\.js|bing\.com\/aclick/.test(href)) continue; // skip ads
    if (out.some((o) => new URL(o.url).host === new URL(href).host)) continue; // one page per site
    out.push({ url: href, title: a.textContent.trim() });
    if (out.length === n) break;
  }
  return out;
}

async function sparkGroup(windowId, tabIds) {
  const groups = await chrome.tabGroups.query({ windowId, title: "Spark" });
  const groupId = await chrome.tabs.group(groups.length ? { groupId: groups[0].id, tabIds } : { tabIds, createProperties: { windowId } });
  await chrome.tabGroups.update(groupId, { title: "Spark", color: "purple", collapsed: false });
}

function loaded(tabId, ms = 15000) {
  return new Promise((resolve) => {
    const done = () => { chrome.tabs.onUpdated.removeListener(on); clearTimeout(t); resolve(); };
    const on = (id, info) => { if (id === tabId && info.status === "complete") done(); };
    const t = setTimeout(done, ms);
    chrome.tabs.onUpdated.addListener(on);
    chrome.tabs.get(tabId).then((tab) => tab.status === "complete" && done()).catch(done);
  });
}

async function pageText(tabId, max = 5000) {
  try {
    const [r] = await chrome.scripting.executeScript({
      target: { tabId },
      func: (max) => {
        const main = document.querySelector("article, main, [role=main]") || document.body;
        return { title: document.title, url: location.href, text: (main?.innerText || "").replace(/\n{3,}/g, "\n\n").slice(0, max) };
      },
      args: [max],
    });
    return r.result;
  } catch {
    return null; // pages like chrome:// can't be read
  }
}

// "near me": the browser's location, rounded to about 1 km, turned into a suburb name
const nearMe = /\b(near|around|close to) me\b|\bnearby\b|\baround here\b/i;
async function whereAmI() {
  try {
    const pos = await new Promise((ok, no) => navigator.geolocation.getCurrentPosition(ok, no, { timeout: 10000, maximumAge: 600000 }));
    const lat = pos.coords.latitude.toFixed(2), lon = pos.coords.longitude.toFixed(2);
    const r = await fetch(`https://nominatim.openstreetmap.org/reverse?format=jsonv2&zoom=14&lat=${lat}&lon=${lon}`);
    const a = (await r.json()).address || {};
    const place = a.suburb || a.town || a.village || a.city_district || a.city;
    return [place, a.state].filter(Boolean).join(", ");
  } catch {
    return "";
  }
}

// open the pages Spark used in the purple "Spark" tab group, in the background
async function openInGroup(urls, show = false) {
  if (!urls.length) return [];
  const win = await chrome.windows.getCurrent();
  const tabs = [];
  for (const url of urls) tabs.push(await chrome.tabs.create({ url, active: show && tabs.length === 0, windowId: win.id }));
  await sparkGroup(win.id, tabs.map((t) => t.id));
  return urls.map((url) => ({ url, title: new URL(url).host.replace(/^www\./, "") }));
}

async function research(question) {
  const q = searchWords(question);
  setStatus(`Searching for "${q}"`, false, true);
  const results = await webResults(q);
  if (!results.length) return { context: "", sources: [] };
  const win = await chrome.windows.getCurrent();
  const tabs = [];
  for (const r of results) tabs.push(await chrome.tabs.create({ url: r.url, active: false, windowId: win.id }));
  await sparkGroup(win.id, tabs.map((t) => t.id));
  setStatus(`Reading ${tabs.length} pages in the Spark tab group`, false, true);
  await Promise.all(tabs.map((t) => loaded(t.id)));
  const pages = (await Promise.all(tabs.map((t) => pageText(t.id, 3500)))).filter((p) => p && p.text.trim());
  const context = pages.map((p, i) => `[${i + 1}] ${p.title}\n${p.url}\n${p.text}`).join("\n\n---\n\n");
  return { context, sources: pages.map((p) => ({ url: p.url, title: p.title })) };
}

// ---------- chat ----------
let chatId = "new", busy = false;

async function ask(text) {
  if (busy || !text.trim()) return;
  busy = true; send.disabled = true;
  log.querySelector(".hello")?.remove();
  addUser(text);
  const bot = addBot();
  let prompt = text, sources = [];
  try {
    if (wantsPage.test(text)) {
      const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
      const p = tab && (await pageText(tab.id, 8000));
      if (p) {
        prompt = `${text}\n\nThe page I'm looking at:\nTitle: ${p.title}\nURL: ${p.url}\n\n${p.text}`;
        sources = [{ url: p.url, title: p.title }];
      }
    }
    const searching = sources.length === 0 && wantsSearch.test(text);
    if (searching && nearMe.test(prompt)) {
      setStatus("Finding where you are", false, true);
      const area = await whereAmI();
      if (area) prompt = prompt.replace(nearMe, `near ${area}`);
      // no location from the browser: Spark uses the home area saved in the app
    }
    const found = []; // links Spark's own web search turned up
    setStatus("Thinking", false, true);
    let answer = "", failed = "";
    await call("POST", `/api/v1/chat/${chatId}`, { model: modelSel.value, prompt, web_search: searching, no_auto_search: !searching }, (line) => {
      if (!line.trim()) return;
      if (searching && /"eventName":"(tool|tool_result|tool_call)"/.test(line)) {
        for (const u of line.match(/https?:\/\/[^\s"'\\<>)\]]+/g) || []) if (!found.includes(u) && !/duckduckgo|bing\.com|google\.com\/search|openstreetmap|maps\.apple\.com|nominatim|photon|overpass|arcgis|tile/i.test(u)) found.push(u);
      }
      let e;
      try { e = JSON.parse(line); } catch { return; }
      if (e.eventName === "chat_created" && e.chatId) chatId = e.chatId;
      if (e.eventName === "chat" && e.content) { answer += e.content; render(bot, answer); setStatus(""); }
      if (e.eventName === "tool_call" && e.toolCall?.function?.name) setStatus("Using " + e.toolCall.function.name.replace(/_/g, " "), false, true);
      if (e.eventName === "error" || e.error) failed = e.error || "Spark AI had a problem";
    });
    if (failed) throw new Error(failed);
    if (!answer) render(bot, "_(no answer)_");
    if (searching) {
      for (const m of answer.matchAll(/\]\((https?:[^)\s]+)\)/g)) if (!found.includes(m[1])) found.unshift(m[1]);
      if (!found.length) found.push("https://www.google.com/search?q=" + encodeURIComponent(searchWords(text)));
      sources = await openInGroup(found.slice(0, 4), !found.slice(0, 4).some((u) => !/google\.com\/search/.test(u)));
    }
    if (sources.length) addSources(bot, sources);
    setStatus("");
  } catch (e) {
    bot.innerHTML = `<p class="error">${esc(e.message)}</p>`;
    setStatus("");
  } finally {
    busy = false; send.disabled = false; input.focus();
  }
}

$("form").onsubmit = (e) => { e.preventDefault(); const t = input.value; input.value = ""; grow(); ask(t); };
input.onkeydown = (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); $("form").requestSubmit(); } };
input.oninput = grow;
function grow() { input.style.height = "auto"; input.style.height = Math.min(input.scrollHeight, 160) + "px"; }
$("new").onclick = () => {
  chatId = "new";
  log.innerHTML = `<div class="hello"><img src="icon128.png" alt=""><h1>New chat</h1><p>What do you want to know?</p></div>`;
  input.focus();
};

// ---------- display ----------
function setStatus(t, error = false, spin = false) {
  statusEl.innerHTML = t ? (spin ? '<span class="spark"></span>' : "") + esc(t) : "";
  statusEl.className = error ? "error" : "";
}
function addUser(t) { const d = document.createElement("div"); d.className = "msg user"; d.textContent = t; log.append(d); scroll(); }
function addBot() { const d = document.createElement("div"); d.className = "msg bot"; d.innerHTML = '<!-- From Uiverse.io by alexruix - https://uiverse.io/alexruix/big-octopus-60 | MIT License, Copyright (c) alexruix (Alex Ruiz) --><div class="uv-loader"><span class="uv-loader-text">thinking</span><span class="uv-load"></span></div>'; log.append(d); scroll(); return d; }
function addSources(bot, sources) {
  const s = document.createElement("div"); s.className = "sources";
  sources.forEach((x, i) => { const a = document.createElement("a"); a.href = x.url; a.target = "_blank"; a.title = x.url; a.textContent = `[${i + 1}] ${x.title || new URL(x.url).host}`; s.append(a); });
  bot.append(s); scroll();
}
function render(el, md) { el.innerHTML = markdown(md); scroll(); }
function scroll() { log.scrollTop = log.scrollHeight; }
function esc(s) { return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]); }

// a small, safe Markdown renderer (everything is escaped first)
function markdown(src) {
  const blocks = [];
  src = src.replace(/```(\w*)\n?([\s\S]*?)(```|$)/g, (_, lang, code) => { blocks.push(`<pre><code>${esc(code.replace(/\n$/, ""))}</code></pre>`); return `\u0000${blocks.length - 1}\u0000`; });
  const inline = (t) => esc(t)
    .replace(/`([^`]+)`/g, "<code>$1</code>")
    .replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>")
    .replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1<i>$2</i>")
    .replace(/\[([^\]]+)\]\((https?:[^)\s]+)\)/g, '<a href="$2" target="_blank">$1</a>');
  const lines = src.split("\n"), out = [];
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    if (/^\u0000\d+\u0000$/.test(l.trim())) { out.push(blocks[+l.trim().slice(1, -1)]); continue; }
    const h = l.match(/^(#{1,4})\s+(.*)/);
    if (h) { out.push(`<h${Math.min(h[1].length + 1, 4)}>${inline(h[2])}</h${Math.min(h[1].length + 1, 4)}>`); continue; }
    if (/^\s*\|.*\|\s*$/.test(l) && /^\s*\|?[\s:-]+\|/.test(lines[i + 1] || "")) {
      const row = (r) => r.trim().replace(/^\||\|$/g, "").split("|").map((c) => c.trim());
      let html = "<table><tr>" + row(l).map((c) => `<th>${inline(c)}</th>`).join("") + "</tr>";
      i += 2;
      while (i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i])) { html += "<tr>" + row(lines[i]).map((c) => `<td>${inline(c)}</td>`).join("") + "</tr>"; i++; }
      i--; out.push(html + "</table>"); continue;
    }
    const li = l.match(/^\s*(?:[-*]|(\d+)\.)\s+(.*)/);
    if (li) {
      const tag = li[1] ? "ol" : "ul", items = [];
      while (i < lines.length) {
        const m = lines[i].match(/^\s*(?:[-*]|\d+\.)\s+(.*)/);
        if (!m) break;
        items.push(`<li>${inline(m[1])}</li>`); i++;
      }
      i--; out.push(`<${tag}>${items.join("")}</${tag}>`); continue;
    }
    if (l.trim() === "---") { out.push("<hr>"); continue; }
    if (l.trim()) out.push(`<p>${inline(l)}</p>`);
  }
  return out.join("");
}

loadModels();
input.focus();
