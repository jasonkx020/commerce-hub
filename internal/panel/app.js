const $ = (id) => document.getElementById(id);
const OS_LABEL = { windows: "Windows", macos: "macOS", linux: "Linux" };
function esc(v) {
  return String(v ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}
async function api(url, opts) {
  const r = await fetch(url, Object.assign({ credentials: "same-origin" }, opts || {}));
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}
$("login-btn").onclick = async () => {
  try {
    await api("api/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ password: $("password").value }),
    });
    $("login").style.display = "none";
    $("app").style.display = "block";
    document.querySelector('[data-tab="orders"]').classList.add("is-on");
    loadOrders();
  } catch (e) {
    $("login-msg").textContent = e.message;
  }
};
document.querySelectorAll("[data-tab]").forEach((btn) => {
  btn.onclick = () => {
    document.querySelectorAll("[data-tab]").forEach((item) => item.classList.toggle("is-on", item === btn));
    document.querySelectorAll(".tab").forEach((t) => (t.style.display = "none"));
    $("tab-" + btn.dataset.tab).style.display = "block";
    if (btn.dataset.tab === "orders") loadOrders();
    if (btn.dataset.tab === "licenses") loadLicenses();
    if (btn.dataset.tab === "releases") loadReleases();
    if (btn.dataset.tab === "feedback") loadFeedback();
    if (btn.dataset.tab === "products") loadProducts();
  };
});
async function loadOrders() {
  const list = await api("api/orders");
  $("orders").innerHTML = "<table><tr><th>ID</th><th>产品</th><th>状态</th><th>邮件</th><th></th></tr>" +
    list.map((o) => `<tr><td>${esc(o.id)}</td><td>${esc(o.product_code)}</td><td>${esc(o.status)}</td><td>${esc(o.email_status)}</td>
      <td><button onclick="resend('${esc(o.id)}')">重发</button>
      <button onclick="fulfill('${esc(o.id)}')">补签</button></td></tr>`).join("") + "</table>";
}
window.resend = async (id) => { await api("api/orders/" + id + "/resend-email", { method: "POST" }); loadOrders(); };
window.fulfill = async (id) => { await api("api/orders/" + id + "/fulfill", { method: "POST" }); loadOrders(); };
async function loadLicenses() {
  const list = await api("api/licenses");
  $("licenses").innerHTML = "<table><tr><th>ID</th><th>产品</th><th>人</th><th>状态</th><th></th></tr>" +
    list.map((l) => `<tr><td>${esc(l.id)}</td><td>${esc(l.product_code)}</td><td>${esc(l.licensee)}</td><td>${esc(l.status)}</td>
      <td><button onclick="revoke('${esc(l.id)}')">吊销</button>
      <a href="/api/v1/licenses/download/${esc(l.download_token)}">下载</a></td></tr>`).join("") + "</table>";
}
window.revoke = async (id) => { await api("api/licenses/" + id + "/revoke", { method: "POST" }); loadLicenses(); };
async function loadReleases() {
  const p = $("rel-product").value;
  const list = await api("api/releases?product=" + encodeURIComponent(p));
  if (!list.length) {
    $("rel-list").innerHTML = "<p class=\"muted\">还没有发布记录。</p>";
    return;
  }
  $("rel-list").innerHTML = "<table><tr><th>时间</th><th>版本</th><th>系统</th><th>文件</th><th>SHA256</th><th>说明</th><th></th></tr>" +
    list.map((r) => `<tr>
      <td>${esc(r.published_at)}</td>
      <td>${esc(r.version)}</td>
      <td>${esc(OS_LABEL[r.os] || r.os || "—")}</td>
      <td>${esc(r.filename || "—")}</td>
      <td><code>${esc(r.sha256 || "—")}</code></td>
      <td>${esc(r.changelog || "")}</td>
      <td>${r.is_latest ? "最新 " : ""}<button type="button" onclick="deleteRelease(${Number(r.id)})">删除</button></td>
    </tr>`).join("") + "</table>";
}
window.deleteRelease = async (id) => {
  if (!confirm("删除该版本？若删的是最新版，会自动把同系统的上一版标为最新。")) return;
  await api("api/releases/" + id + "/delete", { method: "POST" });
  loadReleases();
};
$("rel-product").onchange = loadReleases;
$("rel-form").onsubmit = async (e) => {
  e.preventDefault();
  const fd = new FormData();
  fd.append("product_code", $("rel-product").value);
  fd.append("os", $("rel-os").value);
  fd.append("version", $("rel-version").value);
  fd.append("changelog", $("rel-notes").value);
  if ($("rel-file").files[0]) fd.append("file", $("rel-file").files[0]);
  await api("api/releases", { method: "POST", body: fd });
  $("rel-version").value = "";
  $("rel-notes").value = "";
  $("rel-file").value = "";
  loadReleases();
};
const KIND_LABEL = { bug: "Bug", idea: "意见", other: "其他" };
async function loadFeedback() {
  const product = ($("fb-filter-product") && $("fb-filter-product").value) || "all";
  const q = product && product !== "all" ? ("?product=" + encodeURIComponent(product)) : "";
  const list = await api("api/feedback" + q);
  if (!list.length) {
    $("feedback").innerHTML = "<p class=\"muted\">还没有反馈。</p>";
    return;
  }
  $("feedback").innerHTML = "<table><tr><th>时间</th><th>产品</th><th>类型</th><th>版本</th><th>系统</th><th>联系</th><th>内容</th><th>状态</th><th></th></tr>" +
    list.map((f) => `<tr>
      <td>${esc(f.created_at)}</td>
      <td>${esc(f.product)}</td>
      <td>${esc(KIND_LABEL[f.kind] || f.kind || "其他")}</td>
      <td>${esc(f.app_version || "—")}</td>
      <td>${esc(OS_LABEL[f.os] || f.os || "—")}</td>
      <td>${esc(f.contact || "—")}</td>
      <td>${esc(f.body)}</td>
      <td>${esc(f.status)}</td>
      <td>${f.status === "new" ? `<button onclick="markFeedbackDone(${Number(f.id)})">已处理</button>` : ""}</td>
    </tr>`).join("") + "</table>";
}
if ($("fb-filter-product")) {
  $("fb-filter-product").onchange = () => loadFeedback();
}
window.markFeedbackDone = async (id) => {
  await api("api/feedback/" + id + "/done", { method: "POST" });
  loadFeedback();
};
$("gift-btn").onclick = async () => {
  try {
    const j = await api("api/gift", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        product_code: $("gift-product").value,
        sku_id: $("gift-sku").value,
        licensee: $("gift-licensee").value,
        email: $("gift-email").value,
      }),
    });
    $("gift-msg").textContent = "ok " + j.order_id;
    $("gift-msg").className = "ok";
  } catch (e) {
    $("gift-msg").textContent = e.message;
    $("gift-msg").className = "error";
  }
};
$("gift-product").onchange = () => { $("gift-sku").value = $("gift-product").value + "-pro-perm"; };
async function loadProducts() {
  const list = await api("api/products");
  $("products").innerHTML = list.map((p) => `
    <div class="card"><strong>${esc(p.code)}</strong>
      <input data-code="${esc(p.code)}" data-f="name" value="${esc(p.name)}" />
      <input data-code="${esc(p.code)}" data-f="tagline" value="${esc(p.tagline)}" />
      <textarea data-code="${esc(p.code)}" data-f="buy_blurb">${esc(p.buy_blurb)}</textarea>
      <button class="btn secondary" onclick="saveProduct('${esc(p.code)}')">保存</button></div>`).join("");
}
window.saveProduct = async (code) => {
  const body = { code };
  document.querySelectorAll(`[data-code="${code}"]`).forEach((el) => { body[el.dataset.f] = el.value; });
  await api("api/products", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  alert("saved");
};
