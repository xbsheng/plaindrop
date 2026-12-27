"use strict";

const frame = document.querySelector(".desktop-frame");
const appIcon = document.querySelector("#app-icon");
const menu = document.querySelector("#app-menu");
const settings = document.querySelector("#demo-settings");
const source = document.querySelector("#sample");
const result = document.querySelector("#paste-result");
const placeholder = result.firstElementChild.cloneNode(true);
const status = document.querySelector("#demo-status");
const ready = status.textContent;
const format = document.querySelector("#format-result");
const copyButton = document.querySelector("#copy-sample");
const pasteButton = document.querySelector("#paste-sample");
const reopen = document.querySelector("#reopen-demo");
const sample = [...source.children].map(element => element.textContent).join("\n");
const trackingLink = source.querySelector(".sample-link").textContent;
const cleanedLink = new URL(trackingLink);
cleanedLink.searchParams.delete("utm_source");

const messages = document.documentElement.lang === "en" ? {
  rich: "Rich text",
  plain: "Plain text",
  copiedRich: "Copied with formatting.",
  copiedPlain: "Copied and cleaned. Paste to see the result.",
  skipped: "Skipped this copy. Formatting was kept.",
  pasted: "Pasted.",
  cleaned: "Sample cleaned. Paste again to see the result.",
  copyFirst: "Copy the sample first.",
  quit: "PlainDrop is off. Copies keep their formatting.",
  opened: "PlainDrop is running.",
} : {
  rich: "富文本",
  plain: "纯文本",
  copiedRich: "已复制，保留原格式。",
  copiedPlain: "已复制并清理，粘贴可查看结果。",
  skipped: "已跳过本次复制，保留原格式。",
  pasted: "已粘贴。",
  cleaned: "示例已清理，再粘贴一次可查看结果。",
  copyFirst: "请先复制示例。",
  quit: "PlainDrop 已退出，复制时会保留原格式。",
  opened: "PlainDrop 正在运行。",
};

const defaults = { auto: true, skip: false, tracking: false };
let preferences = { ...defaults };
let running = true;
let clipboard = null;

function syncControls() {
  for (const button of menu.querySelectorAll("[data-toggle]")) {
    button.setAttribute("aria-pressed", preferences[button.dataset.toggle]);
  }
  for (const input of settings.querySelectorAll("[data-setting]")) {
    input.checked = preferences[input.dataset.setting];
  }
  appIcon.hidden = !running;
  reopen.hidden = running;
  pasteButton.disabled = clipboard === null;
}

function setMenu(open, focus = false) {
  menu.hidden = !open;
  appIcon.setAttribute("aria-expanded", open);
  if (focus) {
    (open ? menu.querySelector("button") : appIcon).focus();
  }
}

function cleanSample() {
  return {
    rich: false,
    text: preferences.tracking ? sample.replace(trackingLink, cleanedLink.href) : sample,
  };
}

copyButton.addEventListener("click", () => {
  const automatic = running && preferences.auto;
  const skipped = automatic && preferences.skip;
  clipboard = automatic && !skipped ? cleanSample() : { rich: true, text: sample };
  if (skipped) preferences.skip = false;
  status.textContent = skipped ? messages.skipped : clipboard.rich ? messages.copiedRich : messages.copiedPlain;
  syncControls();
});

pasteButton.addEventListener("click", () => {
  if (!clipboard) return;
  result.classList.toggle("rich-sample", clipboard.rich);
  if (clipboard.rich) {
    result.replaceChildren(...[...source.children].map(element => element.cloneNode(true)));
  } else {
    result.textContent = clipboard.text;
  }
  format.textContent = clipboard.rich ? messages.rich : messages.plain;
  status.textContent = messages.pasted + " " + format.textContent;
});

appIcon.addEventListener("click", () => setMenu(menu.hidden, true));
document.addEventListener("click", event => {
  if (!menu.hidden && !menu.contains(event.target) && !appIcon.contains(event.target)) setMenu(false);
});
document.addEventListener("keydown", event => {
  if (menu.hidden) return;
  if (event.key === "Escape") {
    event.preventDefault();
    setMenu(false, true);
  }
  const items = [...menu.querySelectorAll("button")];
  const index = items.indexOf(document.activeElement);
  if (index === -1) return;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    const direction = event.key === "ArrowDown" ? 1 : -1;
    items[(index + direction + items.length) % items.length].focus();
  }
});
menu.addEventListener("focusout", event => {
  if (event.relatedTarget && !menu.contains(event.relatedTarget) && event.relatedTarget !== appIcon) {
    setMenu(false);
  }
});

for (const button of menu.querySelectorAll("[data-toggle]")) {
  button.addEventListener("click", () => {
    const key = button.dataset.toggle;
    preferences[key] = !preferences[key];
    syncControls();
  });
}

document.querySelector("#clean-now").addEventListener("click", () => {
  if (clipboard) clipboard = cleanSample();
  status.textContent = clipboard ? messages.cleaned : messages.copyFirst;
  setMenu(false, true);
});

document.querySelector("#open-settings").addEventListener("click", () => {
  setMenu(false, true);
  settings.showModal();
});
document.querySelector("#close-settings").addEventListener("click", () => settings.close());
settings.addEventListener("close", () => appIcon.focus());
for (const input of settings.querySelectorAll("[data-setting]")) {
  input.addEventListener("change", () => {
    preferences[input.dataset.setting] = input.checked;
    syncControls();
  });
}
document.querySelector("#reset-settings").addEventListener("click", () => {
  preferences = { ...defaults };
  syncControls();
});

document.querySelector("#quit-demo").addEventListener("click", () => {
  setMenu(false);
  running = false;
  status.textContent = messages.quit;
  syncControls();
  reopen.focus();
});
reopen.addEventListener("click", () => {
  running = true;
  status.textContent = messages.opened;
  syncControls();
  appIcon.focus();
});

const windows = [...document.querySelectorAll(".desk-window")];
for (const control of frame.querySelectorAll("[data-window-action]")) {
  control.addEventListener("click", () => {
    const window = control.closest(".desk-window");
    if (control.dataset.windowAction === "zoom") {
      const zoomed = window.classList.toggle("zoomed");
      control.setAttribute("aria-pressed", zoomed);
      return;
    }
    window.hidden = true;
    frame.querySelector(`[data-restore="${window.id}"]`).focus();
  });
}
for (const button of frame.querySelectorAll("[data-restore]")) {
  button.addEventListener("click", () => {
    const window = document.getElementById(button.dataset.restore);
    window.hidden = false;
    window.querySelector("button").focus();
  });
}

document.querySelector("#reset-demo").addEventListener("click", () => {
  preferences = { ...defaults };
  running = true;
  clipboard = null;
  result.classList.remove("rich-sample");
  result.replaceChildren(placeholder.cloneNode(true));
  format.textContent = "—";
  status.textContent = ready;
  for (const window of windows) {
    window.hidden = false;
    window.classList.remove("zoomed");
    window.querySelector(".zoom").setAttribute("aria-pressed", false);
  }
  setMenu(false);
  syncControls();
  copyButton.focus();
});

const url = new URL(location.href);
if (url.searchParams.has("theme")) {
  url.searchParams.delete("theme");
  history.replaceState(history.state, "", url);
}

syncControls();
frame.hidden = false;
