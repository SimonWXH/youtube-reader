// One click on the toolbar button posts the active tab to YouTube Reader's
// local receiver. The receiver answers with the saved item; every failure
// becomes a notification so the click never fails silently.
const DEFAULT_ENDPOINT = "http://127.0.0.1:17832/read-later";

function isChinese() {
  return typeof navigator !== "undefined" && /^zh/i.test(navigator.language || "");
}

async function endpoint() {
  const stored = await browser.storage.local.get("endpoint");
  const value = (stored.endpoint || "").trim();
  return value || DEFAULT_ENDPOINT;
}

function notify(title, message) {
  return browser.notifications.create({
    type: "basic",
    iconUrl: browser.runtime.getURL("icons/icon-96.png"),
    title,
    message: message || "",
  });
}

async function save(tab) {
  const url = (tab && tab.url) || "";
  if (!/^https?:\/\//i.test(url)) {
    await notify(
      isChinese() ? "无法保存此页面" : "Can't save this page",
      isChinese() ? "只能保存 http 或 https 网页。" : "Only http and https pages can be saved."
    );
    return;
  }
  const title = ((tab && tab.title) || "").trim();
  const response = await fetch(await endpoint(), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url, title }),
  });
  let data = {};
  try {
    data = await response.json();
  } catch (_) {
    data = {};
  }
  if (!response.ok || !data.ok) {
    throw new Error(data.error || `YouTube Reader answered ${response.status}`);
  }
  await notify(
    isChinese() ? "已存入稍后读" : "Saved to Read Later",
    data.title || title || url
  );
}

browser.browserAction.onClicked.addListener((tab) => {
  save(tab).catch((err) => {
    notify(
      isChinese() ? "保存失败" : "Couldn't save this page",
      (isChinese() ? "请确认 YouTube Reader 已打开。" : "Make sure YouTube Reader is open.") +
        ` (${err.message})`
    );
  });
});
