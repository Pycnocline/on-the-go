const mobileText = document.querySelector("#mobileText");
const sendTextBtn = document.querySelector("#sendTextBtn");
const mobileState = document.querySelector("#mobileState");
const toast = document.querySelector("#toast");
let toastTimer = 0;

function showToast(message) {
  toast.textContent = message;
  toast.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("show"), 2200);
}

async function sendText() {
  sendTextBtn.disabled = true;
  mobileState.textContent = "正在发送";
  try {
    const response = await fetch("/api/transfer/text", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: mobileText.value }),
    });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(data.error || `请求失败：${response.status}`);
    }
    mobileState.textContent = "已发送";
    showToast("已发送到掌机");
  } catch (error) {
    mobileState.textContent = error.message;
    showToast(error.message);
  } finally {
    sendTextBtn.disabled = false;
  }
}

sendTextBtn.addEventListener("click", sendText);
