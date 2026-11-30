const PRODUCTS = {
  memo: { name: "密笺（cripta）", mark: "笺" },
  lumen: { name: "墨见（Mojian）", mark: "墨" },
  ime: { name: "YC 输入法", mark: "输" },
};

const ORDER_STATUS = {
  pending_payment: "待支付",
  created: "已创建",
  paid: "已支付",
  fulfilled: "已完成",
};

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[ch]));
}

function safeUrl(value) {
  const url = String(value || "");
  if (url.startsWith("/") || url.startsWith("https://") || url.startsWith("http://")) return url;
  return "#";
}

function formatMoney(cents, currency) {
  const amount = (Number(cents) / 100).toFixed(2);
  if (!currency || currency === "CNY") return "¥" + amount;
  return amount + " " + currency;
}

function money(cents, currency) {
  return formatMoney(cents, currency);
}

async function fetchJSON(url, opts) {
  const response = await fetch(url, opts);
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || response.statusText || "请求失败");
  return data;
}

function navKey(code) {
  const path = location.pathname.replace(/\/+$/, "") || "/";
  if (code === "hub") return path === "/" ? "home" : "";
  if (path === "/" + code) return "home";
  const prefix = "/" + code + "/";
  if (path.startsWith(prefix)) return path.slice(prefix.length).split("/")[0];
  return "";
}

function renderHeader(code, key) {
  if (code === "hub") {
    return `<div class="inner">
      <a class="brand" href="/"><span class="mark">品</span>产品中心</a>
      <nav class="nav-links" aria-label="产品">
        <a href="/memo">密笺</a>
        <a href="/lumen">墨见</a>
        <a href="/ime">输入法</a>
        <a href="/terms">购买协议</a>
      </nav>
      <a class="btn header-cta" href="/memo/buy">购买许可</a>
    </div>`;
  }
  const product = PRODUCTS[code];
  const links = [
    ["首页", "/" + code, "home"],
    ["下载", "/" + code + "/download", "download"],
    ["购买", "/" + code + "/buy", "buy"],
    ["支持", "/" + code + "/support", "support"],
  ].map(([label, href, id]) => `<a href="${href}"${id === key ? ' aria-current="page"' : ""}>${label}</a>`).join("");
  return `<div class="inner">
    <a class="brand" href="/${code}"><span class="mark">${product.mark}</span>${escapeHtml(product.name)}</a>
    <nav class="nav-links" aria-label="本产品">${links}</nav>
    <a class="btn header-cta" href="/${code}/buy">购买许可</a>
  </div>`;
}

function renderFooter(code) {
  const products = `<a href="/memo">密笺（cripta）</a><a href="/lumen">墨见（Mojian）</a><a href="/ime">YC 输入法</a>`;
  const legal = code === "hub"
    ? `<a href="/privacy">隐私说明</a><a href="/terms">购买与网站协议</a>`
    : `<a href="/${code}/privacy">本产品隐私</a><a href="/${code}/terms">授权协议</a><a href="/terms">购买与网站协议</a><a href="/privacy">网站隐私</a>`;
  const support = code === "hub"
    ? `<a href="/memo/support">密笺支持</a><a href="/lumen/support">墨见支持</a><a href="/ime/support">输入法支持</a><a href="/memo/download">下载</a>`
    : `<a href="/${code}/support">支持与常见问题</a><a href="/${code}/download">下载与校验</a><a href="/${code}/buy">购买许可</a><a href="/">全部产品</a>`;
  const name = code === "hub" ? "产品中心" : PRODUCTS[code].name;
  return `<div class="inner">
    <div class="foot-grid">
      <div>
        <strong>${escapeHtml(name)}</strong>
        <p class="muted">本机优先。先下载使用，需要商业能力时再购买记名授权。</p>
      </div>
      <div><p class="foot-label">产品</p>${products}</div>
      <div><p class="foot-label">使用</p>${support}</div>
      <div><p class="foot-label">协议</p>${legal}</div>
    </div>
    <p class="legal-note">© 2026 产品发行方 · 授权按订单签发 · 本站未展示营业执照与备案号</p>
  </div>`;
}

function mountChrome(code) {
  const header = document.getElementById("site-header");
  const footer = document.getElementById("site-footer");
  if (header) {
    header.className = "site-header";
    header.innerHTML = renderHeader(code, navKey(code));
  }
  if (footer) {
    footer.className = "site-footer";
    footer.innerHTML = renderFooter(code);
  }
}

async function setupBuy(product) {
  const skuSel = document.getElementById("sku");
  const form = document.getElementById("buy-form");
  const msg = document.getElementById("msg");
  if (!skuSel || !form) return;
  const price = document.getElementById("price-now");
  const meta = document.getElementById("price-meta");
  const submit = form.querySelector("[type=submit]");
  let skus = [];

  function selected() {
    return skus.find((item) => item.id === skuSel.value);
  }

  function renderPrice() {
    const sku = selected();
    if (!sku) return;
    if (price) price.textContent = formatMoney(sku.price_cents, sku.currency);
    if (meta) {
      const term = sku.duration_days ? "有效 " + sku.duration_days + " 天" : "永久授权，一次买断";
      meta.textContent = sku.title + " · " + term;
    }
  }

  skuSel.innerHTML = `<option value="">正在读取套餐…</option>`;
  if (submit) submit.disabled = true;
  try {
    skus = await fetchJSON("/api/v1/products/" + encodeURIComponent(product) + "/skus");
  } catch (err) {
    skuSel.innerHTML = `<option value="">暂时无法加载</option>`;
    if (msg) {
      msg.textContent = "无法读取套餐：" + err.message;
      msg.className = "error";
    }
    return;
  }
  if (!Array.isArray(skus) || skus.length === 0) {
    skuSel.innerHTML = `<option value="">暂无可售套餐</option>`;
    if (msg) msg.textContent = "当前没有在售套餐。";
    return;
  }
  skuSel.innerHTML = skus.map((sku) =>
    `<option value="${escapeHtml(sku.id)}">${escapeHtml(sku.title)} — ${escapeHtml(formatMoney(sku.price_cents, sku.currency))}</option>`
  ).join("");
  if (submit) submit.disabled = false;
  renderPrice();
  skuSel.onchange = renderPrice;
  form.onsubmit = async (event) => {
    event.preventDefault();
    const licensee = document.getElementById("licensee").value.trim();
    const email = document.getElementById("email").value.trim();
    if (!skuSel.value || !licensee || !email || !email.includes("@")) {
      msg.textContent = "请选择套餐，并填写被授权人与有效邮箱。";
      msg.className = "error";
      return;
    }
    if (submit) submit.disabled = true;
    msg.className = "muted";
    msg.textContent = "正在创建订单…";
    try {
      const order = await fetchJSON("/api/v1/orders", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          product_code: product,
          sku_id: skuSel.value,
          licensee,
          email,
        }),
      });
      location.href = order.pay_url;
    } catch (err) {
      msg.textContent = err.message;
      msg.className = "error";
      if (submit) submit.disabled = false;
    }
  };
}

async function setupSuccess(product) {
  const box = document.getElementById("result");
  if (!box) return;
  const orderId = new URLSearchParams(location.search).get("order_id");
  if (!orderId) {
    box.innerHTML = `<p class="error">缺少订单号。请从支付完成页进入，或保留下单后的链接。</p>`;
    return;
  }
  try {
    const result = await fetchJSON("/api/v1/orders/" + encodeURIComponent(orderId) + "/result");
    const order = result.order || {};
    const status = ORDER_STATUS[order.status] || order.status || "未知";
    let mail = "";
    if (order.email_status === "sent") {
      mail = result.mail_driver === "log"
        ? `<p class="ok">授权已签发。当前未接 SMTP，邮件副本写在服务器 data/mail-out，收件人记为 ${escapeHtml(order.email)}。请在本页下载。</p>`
        : `<p class="ok">授权文件已发送至 ${escapeHtml(order.email)}。若没收到，先看垃圾箱，也可以在本页下载。</p>`;
    } else if (order.email_status === "failed") {
      mail = `<p class="error">邮件没有发出：${escapeHtml(order.email_error || "未知原因")}。授权文件仍可在本页下载。</p>`;
    } else if (order.status === "pending_payment") {
      mail = `<p>这笔订单还没支付。</p>`;
    }
    const download = result.download_url
      ? `<p><a class="btn" href="${escapeHtml(safeUrl(result.download_url))}">下载 license.json</a></p>`
      : `<p class="muted">授权文件还没生成。若刚支付完，请刷新一次。</p>`;
    box.innerHTML = `
      <p class="kicker">订单 ${escapeHtml(order.id || orderId)}</p>
      <p>状态：<strong>${escapeHtml(status)}</strong></p>
      <p class="muted">被授权人 ${escapeHtml(order.licensee || "—")} · ${escapeHtml(order.email || "")}</p>
      ${mail}
      ${download}
      <p class="muted">请保管这个页面链接。授权文件与订单号是售后时需要提供的凭证。</p>`;
  } catch (err) {
    box.innerHTML = `<p class="error">${escapeHtml(err.message)}</p>`;
  }
}

const PLATFORM_ORDER = [
  { key: "windows", label: "Windows" },
  { key: "macos", label: "macOS" },
  { key: "linux", label: "Linux" },
];

async function setupDownload() {
  const box = document.getElementById("latest");
  const product = document.body.dataset.product;
  if (!box || !product) return;
  try {
    const release = await fetchJSON("/api/v1/products/" + encodeURIComponent(product) + "/latest.json");
    const byOs = {};
    (release.platforms || []).forEach((p) => { if (p && p.os) byOs[p.os] = p; });
    if (!release.platforms && release.download_url) {
      byOs[release.os || "windows"] = release;
    }
    const cards = PLATFORM_ORDER.map(({ key, label }) => {
      const p = byOs[key];
      if (!p) {
        return `<article class="card"><h3>${label}</h3><p class="muted">暂无发布包。</p></article>`;
      }
      const shaId = "sha-" + key;
      const copyId = "copy-sha-" + key;
      const sum = p.sha256
        ? `<div class="checksum"><span class="muted">SHA256</span><code id="${shaId}">${escapeHtml(p.sha256)}</code></div>`
        : `<p class="muted">没有 SHA256，不要当作正式包。</p>`;
      return `<article class="card" data-os="${key}">
        <h3>${label}</h3>
        <p class="version">${escapeHtml(p.version || "未知版本")}</p>
        <p class="notes">${escapeHtml(p.notes || "这个版本没有附带更新说明。")}</p>
        <div class="cta">
          <a class="btn" href="${escapeHtml(safeUrl(p.download_url))}">下载</a>
          ${p.sha256 ? `<button type="button" class="btn secondary" id="${copyId}" data-sha="${escapeHtml(p.sha256)}">复制 SHA256</button>` : ""}
        </div>
        ${sum}
      </article>`;
    }).join("");
    box.innerHTML = `
      <p class="kicker">当前发布</p>
      <p class="muted">按系统下载对应安装包，并先核对 SHA256。</p>
      <div class="grid-3">${cards}</div>`;
    box.querySelectorAll("[id^='copy-sha-']").forEach((btn) => {
      btn.onclick = async () => {
        try {
          await navigator.clipboard.writeText(btn.dataset.sha || "");
          btn.textContent = "已复制";
        } catch {
          btn.textContent = "请手动选择上方校验值";
        }
      };
    });
  } catch {
    box.innerHTML = `
      <p class="kicker">当前发布</p>
      <h2>还没有可下载的安装包</h2>
      <p class="muted">发布后，这里会显示 Windows、macOS、Linux 的版本号、更新说明和 SHA256。在此之前，不要从第三方页面下载同名程序。</p>`;
  }
}

async function setupFeedback() {
  const form = document.getElementById("feedback-form");
  const msg = document.getElementById("feedback-msg");
  const product = document.body.dataset.product;
  if (!form || !product) return;
  form.onsubmit = async (e) => {
    e.preventDefault();
    msg.textContent = "";
    msg.className = "muted";
    try {
      await fetchJSON("/api/v1/feedback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          product,
          kind: (document.getElementById("fb-kind") && document.getElementById("fb-kind").value) || "other",
          os: document.getElementById("fb-os").value,
          contact: document.getElementById("fb-contact").value.trim(),
          body: document.getElementById("fb-body").value.trim(),
        }),
      });
      form.reset();
      msg.textContent = "已提交，我们会按联系方式跟进。";
      msg.className = "ok";
    } catch (err) {
      msg.textContent = err.message;
      msg.className = "error";
    }
  };
}
