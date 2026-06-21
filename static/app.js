const $ = (selector) => document.querySelector(selector);

const dom = {
  statusLine: $("#statusLine"),
  systemPill: $("#systemPill"),
  statusList: $("#statusList"),
  diskLabel: $("#diskLabel"),
  rootPath: $("#rootPath"),
  diskState: $("#diskState"),
  adminPassword: $("#adminPassword"),
  repoOwner: $("#repoOwner"),
  repoName: $("#repoName"),
  updateState: $("#updateState"),
  logOutput: $("#logOutput"),
  toast: $("#toast"),
  scanDiskBtn: $("#scanDiskBtn"),
  repairBtn: $("#repairBtn"),
  installToolboxBtn: $("#installToolboxBtn"),
  uninstallToolboxBtn: $("#uninstallToolboxBtn"),
  installBootShortcutBtn: $("#installBootShortcutBtn"),
  bootShortcutState: $("#bootShortcutState"),
  checkUpdateBtn: $("#checkUpdateBtn"),
  installUpdateBtn: $("#installUpdateBtn"),
  transferQr: $("#transferQr"),
  transferUrl: $("#transferUrl"),
  transferText: $("#transferText"),
  copyTransferTextBtn: $("#copyTransferTextBtn"),
  refreshTransferBtn: $("#refreshTransferBtn"),
  saveConfigBtn: $("#saveConfigBtn"),
  clearLogBtn: $("#clearLogBtn"),
};

let toastTimer = 0;
let lastUpdateCheck = null;
let transferSeq = 0;
let transferTimer = 0;

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.error || `请求失败：${response.status}`);
  }
  return data;
}

function payload(value) {
  return {
    method: "POST",
    body: JSON.stringify(value),
  };
}

function adminPassword() {
  return dom.adminPassword.value;
}

function showToast(message) {
  dom.toast.textContent = message;
  dom.toast.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => dom.toast.classList.remove("show"), 2600);
}

function setBusy(button, busy) {
  button.disabled = busy;
  button.dataset.busy = busy ? "1" : "0";
}

function renderStatus(status) {
  const repo =
    status.repo && status.repo.owner && status.repo.name
      ? `${status.repo.owner}/${status.repo.name}`
      : "未配置";
  dom.statusLine.textContent = `版本 ${status.version} · ${status.goos}/${status.goarch}`;
  dom.systemPill.textContent = status.goos === "linux" ? "Linux" : status.goos;
  dom.systemPill.className = `status-pill ${status.goos === "linux" ? "ok" : "warn"}`;

  const commandItems = Object.entries(status.commands || {})
    .map(([name, ok]) => `${name}:${ok ? "有" : "无"}`)
    .join("  ");
  dom.statusList.innerHTML = "";
  const rows = [
    ["权限", status.isRoot ? "root" : `uid ${status.euid}`],
    ["仓库", repo],
    ["命令", commandItems || "未读取"],
  ];
  for (const [key, value] of rows) {
    const dt = document.createElement("dt");
    const dd = document.createElement("dd");
    dt.textContent = key;
    dd.textContent = value;
    dom.statusList.append(dt, dd);
  }
}

function renderLogs(title, result) {
  const lines = [];
  if (title) {
    lines.push(`# ${title}`);
  }
  if (result.message) {
    lines.push(result.message, "");
  }
  if (result.logs && result.logs.length) {
    for (const log of result.logs) {
      lines.push(`${log.ok ? "[OK]" : "[ERR]"} ${log.title}`);
      if (log.command) {
        lines.push(`$ ${log.command}`);
      }
      if (log.output) {
        lines.push(log.output);
      }
      lines.push("");
    }
  } else if (result.error) {
    lines.push(`[ERR] ${result.error}`);
  }
  dom.logOutput.textContent = lines.join("\n").trim() || "暂无日志";
  dom.logOutput.scrollTop = dom.logOutput.scrollHeight;
}

async function refreshStatus() {
  const status = await api("/api/status");
  renderStatus(status);
}

async function loadConfig() {
  const cfg = await api("/api/config");
  dom.repoOwner.value = cfg.repoOwner || "";
  dom.repoName.value = cfg.repoName || "";
}

async function scanDisk() {
  const label = dom.diskLabel.value.trim() || "Game";
  setBusy(dom.scanDiskBtn, true);
  dom.diskState.textContent = "正在扫描";
  try {
    const result = await api(`/api/disks?label=${encodeURIComponent(label)}`);
    if (result.match) {
      dom.diskState.textContent = `${result.match.path} · UUID ${result.match.uuid || "无"}`;
      showToast("找到目标分区");
    } else {
      dom.diskState.textContent = `没有找到 ${label}`;
      showToast("未找到目标分区");
    }
  } catch (error) {
    dom.diskState.textContent = error.message;
    showToast(error.message);
  } finally {
    setBusy(dom.scanDiskBtn, false);
  }
}

async function runRepair() {
  setBusy(dom.repairBtn, true);
  renderLogs("掉盘修复", { message: "正在执行" });
  try {
    const result = await api(
      "/api/repair",
      payload({
        label: dom.diskLabel.value.trim() || "Game",
        rootPath: dom.rootPath.value.trim() || "/",
        adminPassword: adminPassword(),
      }),
    );
    renderLogs("掉盘修复", result);
    showToast(result.ok ? "修复完成" : "修复未完成");
  } catch (error) {
    renderLogs("掉盘修复", { error: error.message });
    showToast(error.message);
  } finally {
    setBusy(dom.repairBtn, false);
    refreshStatus().catch(() => {});
  }
}

async function runToolbox(action) {
  const button = action === "install" ? dom.installToolboxBtn : dom.uninstallToolboxBtn;
  const title = action === "install" ? "安装 SteamOS 工具箱" : "卸载 SteamOS 工具箱";
  setBusy(button, true);
  renderLogs(title, { message: "正在执行" });
  try {
    const result = await api(`/api/toolbox/${action}`, payload({}));
    renderLogs(title, result);
    showToast(result.ok ? "操作完成" : "操作未完成");
  } catch (error) {
    renderLogs(title, { error: error.message });
    showToast(error.message);
  } finally {
    setBusy(button, false);
  }
}

async function installBootShortcut() {
  setBusy(dom.installBootShortcutBtn, true);
  dom.bootShortcutState.textContent = "正在下载";
  renderLogs("Boot to Windows", { message: "正在执行" });
  try {
    const result = await api("/api/boot-shortcut/install", payload({}));
    dom.bootShortcutState.textContent = result.ok ? "已下载安装到桌面" : "安装未完成";
    renderLogs("Boot to Windows", result);
    showToast(result.ok ? "快捷方式已安装" : "快捷方式未安装");
  } catch (error) {
    dom.bootShortcutState.textContent = error.message;
    renderLogs("Boot to Windows", { error: error.message });
    showToast(error.message);
  } finally {
    setBusy(dom.installBootShortcutBtn, false);
  }
}

async function saveConfig() {
  setBusy(dom.saveConfigBtn, true);
  try {
    const cfg = await api(
      "/api/config",
      payload({
        repoOwner: dom.repoOwner.value.trim(),
        repoName: dom.repoName.value.trim(),
      }),
    );
    dom.repoOwner.value = cfg.repoOwner || "";
    dom.repoName.value = cfg.repoName || "";
    showToast("设置已保存");
    await refreshStatus();
  } catch (error) {
    showToast(error.message);
  } finally {
    setBusy(dom.saveConfigBtn, false);
  }
}

async function checkUpdate() {
  setBusy(dom.checkUpdateBtn, true);
  dom.updateState.textContent = "正在检查";
  try {
    const result = await api("/api/update/check", payload({}));
    lastUpdateCheck = result;
    dom.updateState.textContent = result.message || "检查完成";
    renderLogs("软件更新", {
      message: [
        result.message,
        result.latestVersion ? `最新版本：${result.latestVersion}` : "",
        result.asset ? `匹配资产：${result.asset.name}` : "",
      ]
        .filter(Boolean)
        .join("\n"),
    });
    showToast(result.updateAvailable ? "发现更新" : "没有可安装更新");
  } catch (error) {
    dom.updateState.textContent = error.message;
    showToast(error.message);
  } finally {
    setBusy(dom.checkUpdateBtn, false);
  }
}

async function installUpdate() {
  setBusy(dom.installUpdateBtn, true);
  renderLogs("安装更新", { message: "正在执行" });
  try {
    const result = await api("/api/update/install", payload({ adminPassword: adminPassword() }));
    lastUpdateCheck = result.check;
    renderLogs("安装更新", result);
    dom.updateState.textContent = result.message || result.check.message || "更新流程结束";
    showToast(result.ok ? "更新已安装" : "更新未安装");
  } catch (error) {
    renderLogs("安装更新", { error: error.message });
    showToast(error.message);
  } finally {
    setBusy(dom.installUpdateBtn, false);
  }
}

async function initTransfer() {
  try {
    const info = await api("/api/transfer/info");
    dom.transferUrl.textContent = info.primaryUrl || "暂无可用地址";
    dom.transferQr.src = `${info.qrUrl}?t=${Date.now()}`;
    await refreshTransferText(true);
    clearInterval(transferTimer);
    transferTimer = setInterval(() => refreshTransferText(false), 1500);
  } catch (error) {
    dom.transferUrl.textContent = error.message;
    showToast(error.message);
  }
}

async function refreshTransferText(force) {
  try {
    const result = await api(`/api/transfer/text?since=${force ? 0 : transferSeq}`);
    transferSeq = result.seq || 0;
    if (force || result.changed) {
      dom.transferText.value = result.content || "";
      if (result.updatedAt) {
        dom.transferUrl.dataset.updatedAt = result.updatedAt;
      }
    }
  } catch {
    clearInterval(transferTimer);
  }
}

async function copyTransferText() {
  const text = dom.transferText.value;
  if (!text) {
    showToast("没有可复制的内容");
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    showToast("已复制");
  } catch {
    dom.transferText.focus();
    dom.transferText.select();
    document.execCommand("copy");
    showToast("已复制");
  }
}

function focusables() {
  return [...document.querySelectorAll("[data-nav], button, input, textarea")].filter(
    (el) => !el.disabled && el.offsetParent !== null,
  );
}

function moveFocus(direction) {
  const items = focusables();
  if (!items.length) return;
  const current = document.activeElement && items.includes(document.activeElement) ? document.activeElement : items[0];
  if (document.activeElement !== current) {
    current.focus();
    return;
  }
  const rect = current.getBoundingClientRect();
  const center = { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
  let best = null;
  let bestScore = Number.POSITIVE_INFINITY;
  for (const item of items) {
    if (item === current) continue;
    const itemRect = item.getBoundingClientRect();
    const itemCenter = {
      x: itemRect.left + itemRect.width / 2,
      y: itemRect.top + itemRect.height / 2,
    };
    const dx = itemCenter.x - center.x;
    const dy = itemCenter.y - center.y;
    if ((direction === "left" && dx >= -4) || (direction === "right" && dx <= 4)) continue;
    if ((direction === "up" && dy >= -4) || (direction === "down" && dy <= 4)) continue;
    const primary = direction === "left" || direction === "right" ? Math.abs(dx) : Math.abs(dy);
    const secondary = direction === "left" || direction === "right" ? Math.abs(dy) : Math.abs(dx);
    const score = primary * 1.4 + secondary;
    if (score < bestScore) {
      bestScore = score;
      best = item;
    }
  }
  if (best) best.focus();
}

function activateFocused() {
  const current = document.activeElement;
  if (!current) return;
  if (current.tagName === "BUTTON") {
    current.click();
  } else if (current.tagName === "INPUT") {
    current.focus();
  }
}

function setupKeyboardNavigation() {
  document.addEventListener("keydown", (event) => {
    if (event.target && ["INPUT", "TEXTAREA"].includes(event.target.tagName)) return;
    if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(event.key)) {
      event.preventDefault();
      moveFocus(event.key.replace("Arrow", "").toLowerCase());
    }
    if (event.key === "Enter") {
      activateFocused();
    }
  });
}

function setupGamepadNavigation() {
  const state = { lastMove: 0, lastActivate: 0 };
  const delay = 180;
  const axisThreshold = 0.55;
  function tick(now) {
    const pads = navigator.getGamepads ? navigator.getGamepads() : [];
    const pad = [...pads].find(Boolean);
    if (pad) {
      const horizontal = pad.axes[0] || 0;
      const vertical = pad.axes[1] || 0;
      const buttons = pad.buttons || [];
      const left = buttons[14]?.pressed || horizontal < -axisThreshold;
      const right = buttons[15]?.pressed || horizontal > axisThreshold;
      const up = buttons[12]?.pressed || vertical < -axisThreshold;
      const down = buttons[13]?.pressed || vertical > axisThreshold;
      if (now - state.lastMove > delay) {
        if (left) {
          moveFocus("left");
          state.lastMove = now;
        } else if (right) {
          moveFocus("right");
          state.lastMove = now;
        } else if (up) {
          moveFocus("up");
          state.lastMove = now;
        } else if (down) {
          moveFocus("down");
          state.lastMove = now;
        }
      }
      if ((buttons[0]?.pressed || buttons[7]?.pressed) && now - state.lastActivate > 260) {
        activateFocused();
        state.lastActivate = now;
      }
    }
    requestAnimationFrame(tick);
  }
  requestAnimationFrame(tick);
}

function bindEvents() {
  dom.scanDiskBtn.addEventListener("click", scanDisk);
  dom.repairBtn.addEventListener("click", runRepair);
  dom.installToolboxBtn.addEventListener("click", () => runToolbox("install"));
  dom.uninstallToolboxBtn.addEventListener("click", () => runToolbox("uninstall"));
  dom.installBootShortcutBtn.addEventListener("click", installBootShortcut);
  dom.saveConfigBtn.addEventListener("click", saveConfig);
  dom.checkUpdateBtn.addEventListener("click", checkUpdate);
  dom.installUpdateBtn.addEventListener("click", installUpdate);
  dom.copyTransferTextBtn.addEventListener("click", copyTransferText);
  dom.refreshTransferBtn.addEventListener("click", () => refreshTransferText(true));
  dom.clearLogBtn.addEventListener("click", () => {
    dom.logOutput.textContent = "暂无日志";
  });
}

async function boot() {
  bindEvents();
  setupKeyboardNavigation();
  setupGamepadNavigation();
  await Promise.allSettled([refreshStatus(), loadConfig(), initTransfer()]);
  const first = focusables()[0];
  if (first) first.focus();
}

boot().catch((error) => {
  showToast(error.message);
});
