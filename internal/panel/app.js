const $ = (id) => document.getElementById(id);
const OS_LABEL = { windows: "Windows", macos: "macOS", linux: "Linux" };
function esc(v) {
  return String(v ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}
/** Format RFC3339/ISO UTC (or parseable) timestamps in the browser's local timezone. */
function fmtLocalTime(v) {
  if (v == null || v === "") return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return String(v);
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
async function api(url, opts) {
  const r = await fetch(url, Object.assign({ credentials: "same-origin" }, opts || {}));
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}
const PAGE_SIZE = 50;
const pageState = { orders: 1, licenses: 1, feedback: 1, visits: 1, downloads: 1 };
function pageQuery(page, extra) {
  const params = new URLSearchParams(extra || {});
  params.set("page", String(page || 1));
  params.set("page_size", String(PAGE_SIZE));
  return "?" + params.toString();
}
function pageItems(resp) {
  if (Array.isArray(resp)) return resp;
  return Array.isArray(resp && resp.items) ? resp.items : [];
}
function renderPager(kind, page, pageSize, total) {
  const size = pageSize || PAGE_SIZE;
  const pages = Math.max(1, Math.ceil((Number(total) || 0) / size));
  const cur = Math.min(Math.max(1, Number(page) || 1), pages);
  pageState[kind] = cur;
  if ((Number(total) || 0) <= size) {
    return `<p class="pager muted">共 ${Number(total) || 0} 条</p>`;
  }
  return `<div class="pager">
    <button type="button" class="btn secondary" ${cur <= 1 ? "disabled" : ""} onclick="goPage('${kind}',${cur - 1})">上一页</button>
    <span class="muted">第 ${cur}/${pages} 页 · 共 ${Number(total) || 0} 条</span>
    <button type="button" class="btn secondary" ${cur >= pages ? "disabled" : ""} onclick="goPage('${kind}',${cur + 1})">下一页</button>
  </div>`;
}
window.goPage = (kind, page) => {
  pageState[kind] = Math.max(1, Number(page) || 1);
  if (kind === "orders") return loadOrders();
  if (kind === "licenses") return loadLicenses();
  if (kind === "feedback") return loadFeedback();
  if (kind === "visits" || kind === "downloads") return loadStats(kind);
};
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
    if (btn.dataset.tab === "stats") loadStats();
    if (btn.dataset.tab === "products") loadProducts();
  };
});
async function loadOrders() {
  const resp = await api("api/orders" + pageQuery(pageState.orders));
  const list = pageItems(resp);
  $("orders").innerHTML = (list.length
    ? "<table><tr><th>ID</th><th>产品</th><th>状态</th><th>邮件</th><th></th></tr>" +
      list.map((o) => `<tr><td>${esc(o.id)}</td><td>${esc(o.product_code)}</td><td>${esc(o.status)}</td><td>${esc(o.email_status)}</td>
      <td><button onclick="resend('${esc(o.id)}')">重发</button>
      <button onclick="fulfill('${esc(o.id)}')">补签</button></td></tr>`).join("") + "</table>"
    : "<p class=\"muted\">暂无订单。</p>") +
    renderPager("orders", resp.page || pageState.orders, resp.page_size || PAGE_SIZE, resp.total || list.length);
}
window.resend = async (id) => { await api("api/orders/" + id + "/resend-email", { method: "POST" }); loadOrders(); };
window.fulfill = async (id) => { await api("api/orders/" + id + "/fulfill", { method: "POST" }); loadOrders(); };
async function loadLicenses() {
  const resp = await api("api/licenses" + pageQuery(pageState.licenses));
  const list = pageItems(resp);
  $("licenses").innerHTML = (list.length
    ? "<table><tr><th>ID</th><th>产品</th><th>人</th><th>状态</th><th></th></tr>" +
      list.map((l) => `<tr><td>${esc(l.id)}</td><td>${esc(l.product_code)}</td><td>${esc(l.licensee)}</td><td>${esc(l.status)}</td>
      <td><button onclick="revoke('${esc(l.id)}')">吊销</button>
      <a href="/api/v1/licenses/download/${esc(l.download_token)}">下载</a></td></tr>`).join("") + "</table>"
    : "<p class=\"muted\">暂无授权。</p>") +
    renderPager("licenses", resp.page || pageState.licenses, resp.page_size || PAGE_SIZE, resp.total || list.length);
}
window.revoke = async (id) => { await api("api/licenses/" + id + "/revoke", { method: "POST" }); loadLicenses(); };
async function loadReleases() {
  const box = $("rel-list");
  if (!box) return;
  const p = ($("rel-product") && $("rel-product").value) || "memo";
  try {
    const list = await api("api/releases?product=" + encodeURIComponent(p));
    const rows = Array.isArray(list) ? list : [];
    if (!rows.length) {
      box.innerHTML = "<p class=\"muted\">还没有发布记录。</p>";
      return;
    }
    box.innerHTML = "<table><tr><th>时间</th><th>版本</th><th>系统</th><th>文件</th><th>SHA256</th><th>说明</th><th></th></tr>" +
      rows.map((r) => `<tr>
      <td>${esc(fmtLocalTime(r.published_at))}</td>
      <td>${esc(r.version)}</td>
      <td>${esc(OS_LABEL[r.os] || r.os || "—")}</td>
      <td>${esc(r.filename || "—")}</td>
      <td><code>${esc(r.sha256 || "—")}</code></td>
      <td>${esc(r.changelog || "")}</td>
      <td>${r.is_latest ? "最新 " : ""}<button type="button" onclick="deleteRelease(${Number(r.id)})">删除</button></td>
    </tr>`).join("") + "</table>";
  } catch (err) {
    box.innerHTML = `<p class="error">${esc(err.message || err)}</p>`;
  }
}
window.deleteRelease = async (id) => {
  if (!confirm("删除该版本？若删的是最新版，会自动把同系统的上一版标为最新。")) return;
  await api("api/releases/" + id + "/delete", { method: "POST" });
  loadReleases();
};
if ($("rel-product")) {
  $("rel-product").addEventListener("change", () => { loadReleases(); });
}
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
const FB_ACTION_LABEL = { created: "提交", status_changed: "状态变更" };
const FB_ACTOR_LABEL = { public: "用户", admin: "管理员" };
async function loadFeedback() {
  const box = $("feedback");
  if (!box) return;
  const product = ($("fb-filter-product") && $("fb-filter-product").value) || "all";
  const extra = product && product !== "all" ? { product } : undefined;
  try {
    const resp = await api("api/feedback" + pageQuery(pageState.feedback, extra));
    const rows = pageItems(resp);
    if (!rows.length) {
      box.innerHTML = "<p class=\"muted\">还没有反馈。</p>" +
        renderPager("feedback", resp.page || pageState.feedback, resp.page_size || PAGE_SIZE, resp.total || 0);
      return;
    }
    box.innerHTML = "<table><tr><th>时间</th><th>更新</th><th>产品</th><th>类型</th><th>版本</th><th>系统</th><th>联系</th><th>内容</th><th>状态</th><th></th></tr>" +
      rows.map((f) => {
        const id = Number(f.id);
        return `<tr>
      <td>${esc(fmtLocalTime(f.created_at))}</td>
      <td>${esc(fmtLocalTime(f.updated_at))}</td>
      <td>${esc(f.product)}</td>
      <td>${esc(KIND_LABEL[f.kind] || f.kind || "其他")}</td>
      <td>${esc(f.app_version || "—")}</td>
      <td>${esc(OS_LABEL[f.os] || f.os || "—")}</td>
      <td>${esc(f.contact || "—")}</td>
      <td>${esc(f.body)}</td>
      <td>${esc(f.status)}</td>
      <td>
        <button type="button" onclick="toggleFeedbackHistory(${id})">历史</button>
        ${f.status === "new" ? `<button type="button" onclick="markFeedbackDone(${id})">已处理</button>` : ""}
      </td>
    </tr>
    <tr id="fb-hist-${id}" style="display:none"><td colspan="10"><div class="muted">加载中…</div></td></tr>`;
      }).join("") + "</table>" +
      renderPager("feedback", resp.page || pageState.feedback, resp.page_size || PAGE_SIZE, resp.total || rows.length);
  } catch (err) {
    box.innerHTML = `<p class="error">${esc(err.message || err)}</p>`;
  }
}
if ($("fb-filter-product")) {
  $("fb-filter-product").addEventListener("change", () => { pageState.feedback = 1; loadFeedback(); });
}
window.markFeedbackDone = async (id) => {
  const noteRaw = window.prompt("处理备注（可选，将写入审计记录）", "");
  if (noteRaw === null) return;
  await api("api/feedback/" + id + "/done", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ note: String(noteRaw).trim() }),
  });
  loadFeedback();
};
window.toggleFeedbackHistory = async (id) => {
  const row = $("fb-hist-" + id);
  if (!row) return;
  if (row.style.display !== "none") {
    row.style.display = "none";
    return;
  }
  row.style.display = "";
  const cell = row.querySelector("td");
  try {
    const events = await api("api/feedback/" + id + "/history");
    if (!events.length) {
      cell.innerHTML = "<p class=\"muted\">暂无处理记录。</p>";
      return;
    }
    cell.innerHTML = "<ol style=\"margin:8px 0;padding-left:1.2rem\">" + events.map((e) => {
      const action = FB_ACTION_LABEL[e.action] || e.action;
      const actor = FB_ACTOR_LABEL[e.actor] || e.actor || "—";
      let detail = action;
      if (e.action === "status_changed") {
        detail += `：${esc(e.from_status || "—")} → ${esc(e.to_status || "—")}`;
      } else if (e.to_status) {
        detail += `（${esc(e.to_status)}）`;
      }
      const note = e.note ? `<br><span class="muted">备注：${esc(e.note)}</span>` : "";
      return `<li><strong>${esc(fmtLocalTime(e.created_at))}</strong> · ${esc(actor)} · ${detail}${note}</li>`;
    }).join("") + "</ol>";
  } catch (err) {
    cell.innerHTML = `<p class="error">${esc(err.message || err)}</p>`;
  }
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
async function loadStats(only) {
  const product = ($("stats-filter-product") && $("stats-filter-product").value) || "all";
  const extra = product && product !== "all" ? { product } : undefined;
  const visitsBox = $("stats-visits");
  const downloadsBox = $("stats-downloads");
  try {
    const loadVisits = !only || only === "visits";
    const loadDownloads = !only || only === "downloads";
    const [visits, downloads] = await Promise.all([
      loadVisits ? api("api/stats/visits" + pageQuery(pageState.visits, extra)) : null,
      loadDownloads ? api("api/stats/downloads" + pageQuery(pageState.downloads, extra)) : null,
    ]);
    if (visitsBox && visits) {
      const visitRows = pageItems(visits);
      visitsBox.innerHTML = (!visitRows.length
        ? "<p class=\"muted\">暂无浏览记录。</p>"
        : "<table><tr><th>时间</th><th>IP</th><th>产品</th><th>路径</th><th>UA</th></tr>" +
          visitRows.map((v) => `<tr>
            <td>${esc(fmtLocalTime(v.created_at))}</td>
            <td>${esc(v.ip || "—")}</td>
            <td>${esc(v.product || "—")}</td>
            <td>${esc(v.path || "—")}</td>
            <td>${esc(v.user_agent || "—")}</td>
          </tr>`).join("") + "</table>") +
        renderPager("visits", visits.page || pageState.visits, visits.page_size || PAGE_SIZE, visits.total || visitRows.length);
    }
    if (downloadsBox && downloads) {
      const downloadRows = pageItems(downloads);
      downloadsBox.innerHTML = (!downloadRows.length
        ? "<p class=\"muted\">暂无下载记录。</p>"
        : "<table><tr><th>时间</th><th>IP</th><th>产品</th><th>系统</th><th>版本</th><th>文件</th><th>UA</th></tr>" +
          downloadRows.map((d) => `<tr>
            <td>${esc(fmtLocalTime(d.created_at))}</td>
            <td>${esc(d.ip || "—")}</td>
            <td>${esc(d.product || "—")}</td>
            <td>${esc(OS_LABEL[d.os] || d.os || "—")}</td>
            <td>${esc(d.version || "—")}</td>
            <td>${esc(d.filename || "—")}</td>
            <td>${esc(d.user_agent || "—")}</td>
          </tr>`).join("") + "</table>") +
        renderPager("downloads", downloads.page || pageState.downloads, downloads.page_size || PAGE_SIZE, downloads.total || downloadRows.length);
    }
  } catch (err) {
    const msg = `<p class="error">${esc(err.message || err)}</p>`;
    if ((!only || only === "visits") && visitsBox) visitsBox.innerHTML = msg;
    if ((!only || only === "downloads") && downloadsBox) downloadsBox.innerHTML = msg;
  }
}
if ($("stats-filter-product")) {
  $("stats-filter-product").addEventListener("change", () => {
    pageState.visits = 1;
    pageState.downloads = 1;
    loadStats();
  });
}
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
