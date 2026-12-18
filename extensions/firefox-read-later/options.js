// Options page: point the extension at another local receiver address and
// test that YouTube Reader is listening. Text follows the browser language.
const DEFAULT_ENDPOINT = "http://127.0.0.1:17832/read-later";
const zh = /^zh/i.test(navigator.language || "");

const copy = zh
  ? {
      title: "稍后读扩展",
      hint: "点击工具栏按钮，把当前网页存入这台 Mac 上打开的 YouTube Reader。",
      endpointLabel: "接收地址",
      save: "保存",
      test: "测试连接",
      saved: "已保存",
      ok: "连接成功：YouTube Reader 正在运行。",
      fail: "连接失败：请确认 YouTube Reader 已打开，并检查接收地址。",
      invalid: "请输入有效的 http://127.0.0.1 地址。",
    }
  : {
      title: "Read Later extension",
      hint: "Click the toolbar button to save the current page into YouTube Reader running on this Mac.",
      endpointLabel: "Receiver address",
      save: "Save",
      test: "Test connection",
      saved: "Saved",
      ok: "Connected: YouTube Reader is listening.",
      fail: "Could not connect. Make sure YouTube Reader is open and check the address.",
      invalid: "Enter a valid http://127.0.0.1 address.",
    };

const titleEl = document.getElementById("title");
const hintEl = document.getElementById("hint");
const endpointLabelEl = document.getElementById("endpoint-label");
const endpointEl = document.getElementById("endpoint");
const saveEl = document.getElementById("save");
const testEl = document.getElementById("test");
const statusEl = document.getElementById("status");

titleEl.textContent = copy.title;
hintEl.textContent = copy.hint;
endpointLabelEl.textContent = copy.endpointLabel;
saveEl.textContent = copy.save;
testEl.textContent = copy.test;

function setStatus(text, kind) {
  statusEl.textContent = text;
  statusEl.className = kind || "";
}

function validEndpoint(value) {
  try {
    const url = new URL(value);
    return url.protocol === "http:" && url.hostname === "127.0.0.1" ? url : null;
  } catch (_) {
    return null;
  }
}

function healthURL(endpoint) {
  const url = validEndpoint(endpoint);
  if (!url) return null;
  url.pathname = "/health";
  url.search = "";
  return url.toString();
}

async function endpoint() {
  const stored = await browser.storage.local.get("endpoint");
  return (stored.endpoint || "").trim() || DEFAULT_ENDPOINT;
}

async function load() {
  endpointEl.value = await endpoint();
}

saveEl.addEventListener("click", async () => {
  const value = endpointEl.value.trim();
  if (!validEndpoint(value)) {
    setStatus(copy.invalid, "error");
    return;
  }
  await browser.storage.local.set({ endpoint: value });
  setStatus(copy.saved, "ok");
});

testEl.addEventListener("click", async () => {
  const value = endpointEl.value.trim();
  const target = healthURL(value);
  if (!target) {
    setStatus(copy.invalid, "error");
    return;
  }
  try {
    const response = await fetch(target, { method: "GET" });
    if (!response.ok) throw new Error(String(response.status));
    setStatus(copy.ok, "ok");
  } catch (_) {
    setStatus(copy.fail, "error");
  }
});

load();
