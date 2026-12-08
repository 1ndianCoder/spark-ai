// Spark AI extension (background).
// 1. The toolbar button and ⌘⌃P open the Spark side panel.
// 2. Direct contact app → browser: keeps asking the Spark app for browser jobs (open pages in
//    the Spark tab group, read the current tab), does them, and sends the results back.
chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(() => {});

chrome.commands.onCommand.addListener((command, tab) => {
  if (command === "open-spark" && tab) chrome.sidePanel.open({ windowId: tab.windowId });
});

// ---------- talking to Spark (through the com.sparkai.bridge helper) ----------
let port = null, nextId = 1;
const waiting = new Map();

function connect() {
  if (port) return port;
  port = chrome.runtime.connectNative("com.sparkai.bridge");
  port.onMessage.addListener((m) => {
    const w = waiting.get(m.id);
    if (!w) return;
    if (m.line !== undefined) w.text += m.line;
    if (m.done) {
      waiting.delete(m.id);
      m.status >= 200 && m.status < 300 ? w.resolve(w.text) : w.reject(new Error(m.error || "status " + m.status));
    }
  });
  port.onDisconnect.addListener(() => {
    for (const w of waiting.values()) w.reject(new Error("helper disconnected"));
    waiting.clear();
    port = null;
  });
  return port;
}

function call(method, path, body) {
  return new Promise((resolve, reject) => {
    const id = nextId++;
    waiting.set(id, { text: "", resolve, reject });
    try { connect().postMessage({ id, method, path, body }); } catch (e) { waiting.delete(id); reject(e); }
  });
}

// ---------- doing jobs in the browser ----------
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
    const tab = await chrome.tabs.get(tabId).catch(() => ({}));
    return { title: tab.title || "", url: tab.url || "", error: "this page can't be read" };
  }
}

async function lastWindow() {
  const w = await chrome.windows.getLastFocused({ windowTypes: ["normal"] }).catch(() => null);
  return w || (await chrome.windows.create({}));
}

const jobs = {
  async open({ urls = [], read = true }) {
    urls = urls.filter((u) => /^https?:\/\//.test(u)).slice(0, 6);
    const win = await lastWindow();
    const tabs = [];
    for (const url of urls) tabs.push(await chrome.tabs.create({ url, active: tabs.length === 0, windowId: win.id }));
    if (tabs.length) await sparkGroup(win.id, tabs.map((t) => t.id));
    if (!read) return tabs.map((t, i) => ({ url: urls[i], title: "" }));
    await Promise.all(tabs.map((t) => loaded(t.id)));
    return Promise.all(tabs.map((t) => pageText(t.id, 5000)));
  },
  async read_tab() {
    const win = await lastWindow();
    const [tab] = await chrome.tabs.query({ active: true, windowId: win.id });
    return tab ? [await pageText(tab.id, 8000)] : [];
  },
};

// ---------- the job loop ----------
let looping = false;
async function loop() {
  if (looping) return;
  looping = true;
  while (true) {
    try {
      const job = JSON.parse((await call("GET", "/api/v1/browser/next")) || "{}");
      if (job.id && jobs[job.kind]) {
        let result;
        try { result = await jobs[job.kind](job.args || {}); } catch (e) { result = [{ error: String(e.message || e) }]; }
        await call("POST", `/api/v1/browser/result/${job.id}`, result);
      }
    } catch {
      await new Promise((r) => setTimeout(r, 5000)); // Spark AI closed: try again soon
    }
  }
}

loop();
chrome.runtime.onStartup.addListener(loop);
chrome.runtime.onInstalled.addListener(loop);
// wake up now and then in case the browser put the background to sleep
chrome.alarms.create("spark-keepalive", { periodInMinutes: 0.5 });
chrome.alarms.onAlarm.addListener(() => loop());
