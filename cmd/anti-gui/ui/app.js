(() => {
  "use strict";

  const state = {
    info: null,
    commands: [],
    detailsCache: new Map(),
    accounts: [],
    activeCommand: null,
    activeDetail: null,
    activeJobId: null,
    eventSource: null,
    searchQuery: "",
    pathAlertDismissed: false,
  };

  const els = {
    versionBadge: document.getElementById("versionBadge"),
    portableBadge: document.getElementById("portableBadge"),
    dataDirLabel: document.getElementById("dataDirLabel"),
    btnOpenFolder: document.getElementById("btnOpenFolder"),
    btnRefreshCmds: document.getElementById("btnRefreshCmds"),
    btnShutdown: document.getElementById("btnShutdown"),
    bannerAlert: document.getElementById("bannerAlert"),
    pathAlert: document.getElementById("pathAlert"),
    pathAlertDir: document.getElementById("pathAlertDir"),
    btnInstallPath: document.getElementById("btnInstallPath"),
    btnDismissPathAlert: document.getElementById("btnDismissPathAlert"),
    pathStatusBadge: document.getElementById("pathStatusBadge"),
    btnInstallPathCard: document.getElementById("btnInstallPathCard"),
    btnUninstallPathCard: document.getElementById("btnUninstallPathCard"),
    cmdSearch: document.getElementById("cmdSearch"),
    commandsContainer: document.getElementById("commandsContainer"),
    inlineFormContainer: document.getElementById("inlineFormContainer"),
    portableRootBadge: document.getElementById("portableRootBadge"),
    metaPortableRoot: document.getElementById("metaPortableRoot"),
    metaDataDir: document.getElementById("metaDataDir"),
    portableFilesBody: document.getElementById("portableFilesBody"),
    portableConfigForm: document.getElementById("portableConfigForm"),
    cfgPortable: document.getElementById("cfgPortable"),
    cfgMarker: document.getElementById("cfgMarker"),
    cfgDataDir: document.getElementById("cfgDataDir"),
    btnSaveConfig: document.getElementById("btnSaveConfig"),
    jobStatusBadge: document.getElementById("jobStatusBadge"),
    btnStopJob: document.getElementById("btnStopJob"),
    btnCopyOutput: document.getElementById("btnCopyOutput"),
    btnClearOutput: document.getElementById("btnClearOutput"),
    cmdPreview: document.getElementById("cmdPreview"),
    terminalOutput: document.getElementById("terminalOutput"),
    btnRefreshAccounts: document.getElementById("btnRefreshAccounts"),
    accountsContainer: document.getElementById("accountsContainer"),
    accountsDatalist: document.getElementById("accountsDatalist"),
  };

  const PRIMARY_CATEGORY_ORDER = [
    "Hesaplar",
    "Geçiş & Kota",
    "Yedek & Takma Ad",
    "Sistem & Kurulum",
    "Diğer Komutlar",
  ];
  const SECONDARY_CATEGORY = "Yardım / Araçlar";

  async function apiJSON(url, options = {}) {
    const res = await fetch(url, options);
    const text = await res.text();
    let data = {};
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = { error: text };
      }
    }
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  function showBanner(msg, isInfo = false) {
    if (!msg) {
      els.bannerAlert.classList.add("hidden");
      els.bannerAlert.textContent = "";
      return;
    }
    els.bannerAlert.textContent = msg;
    els.bannerAlert.classList.toggle("info", isInfo);
    els.bannerAlert.classList.remove("hidden");
  }

  function formatBytes(bytes) {
    if (!bytes) return "0 B";
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  function formatDate(iso) {
    if (!iso) return "-";
    try {
      return new Date(iso).toLocaleString("tr-TR");
    } catch {
      return iso;
    }
  }

  function renderInfo(info) {
    state.info = info;

    const cliVer = info.cli_version ? info.cli_version.replace(/^anti\s+(?:version\s+)?/i, "") : "bulunamadı";
    els.versionBadge.textContent = `GUI ${info.gui_version} • CLI ${cliVer}`;

    if (info.portable) {
      els.portableBadge.textContent = "Taşınabilir Mod";
      els.portableBadge.className = "badge badge-portable";
      els.portableRootBadge.textContent = "Taşınabilir";
      els.portableRootBadge.className = "badge badge-portable";
    } else {
      els.portableBadge.textContent = "Standart Mod";
      els.portableBadge.className = "badge badge-standard";
      els.portableRootBadge.textContent = "Standart";
      els.portableRootBadge.className = "badge badge-standard";
    }

    els.dataDirLabel.textContent = info.data_dir || "-";
    els.dataDirLabel.title = info.data_dir || "";
    els.metaPortableRoot.textContent = info.portable_root || "-";
    els.metaDataDir.textContent = info.data_dir || "-";

    if (!info.anti_found) {
      showBanner(info.anti_error || "anti çalıştırılabilir dosyası bulunamadı (--anti-path ile belirtebilirsiniz).");
    } else {
      showBanner("");
    }

    renderPathStatus(info);

    // Config inputs
    const cfg = info.config || {};
    els.cfgPortable.checked = cfg.portable !== undefined ? Boolean(cfg.portable) : Boolean(info.portable);
    els.cfgDataDir.value = cfg.data_dir || "data";

    const markerFile = (info.files || []).find((f) => f.name === "anti.portable");
    els.cfgMarker.checked = Boolean(markerFile && markerFile.exists);

    renderPortableFiles(info.files || []);
  }

  function renderPathStatus(info) {
    if (!info.path_supported) {
      els.pathAlert.classList.add("hidden");
      els.btnInstallPathCard.classList.add("hidden");
      els.btnUninstallPathCard.classList.add("hidden");
      els.pathStatusBadge.textContent = info.path_installed ? "PATH'te mevcut" : "Manuel (Unix)";
      els.pathStatusBadge.className = info.path_installed ? "badge badge-portable" : "badge badge-muted";
      return;
    }

    if (info.path_installed) {
      els.pathAlert.classList.add("hidden");
      els.btnInstallPathCard.classList.add("hidden");
      els.btnUninstallPathCard.classList.remove("hidden");
      els.pathStatusBadge.textContent = "Kurulu (PATH aktif)";
      els.pathStatusBadge.className = "badge badge-portable";
      return;
    }

    els.pathStatusBadge.textContent = "Kurulu Değil";
    els.pathStatusBadge.className = "badge badge-standard";
    els.btnInstallPathCard.classList.remove("hidden");
    els.btnUninstallPathCard.classList.add("hidden");

    if (info.anti_found && !state.pathAlertDismissed) {
      els.pathAlertDir.textContent = info.path_target_dir || info.portable_root || "-";
      els.pathAlert.classList.remove("hidden");
    } else {
      els.pathAlert.classList.add("hidden");
    }
  }

  async function installPathEnv() {
    els.btnInstallPath.disabled = true;
    els.btnInstallPathCard.disabled = true;
    els.btnUninstallPathCard.disabled = true;
    const prevText = els.btnInstallPath.textContent;
    els.btnInstallPath.textContent = "Kuruluyor…";
    try {
      const res = await apiJSON("/api/install-path", { method: "POST" });
      state.pathAlertDismissed = false;
      await loadInfo();
      showBanner(res.message || "PATH ortam değişkeni güncellendi.", true);
      setTimeout(() => showBanner(""), 5000);
    } catch (err) {
      showBanner(`PATH kurulumu başarısız: ${err.message}`);
    } finally {
      els.btnInstallPath.textContent = prevText;
      els.btnInstallPath.disabled = false;
      els.btnInstallPathCard.disabled = false;
      els.btnUninstallPathCard.disabled = false;
    }
  }

  async function uninstallPathEnv() {
    els.btnInstallPath.disabled = true;
    els.btnInstallPathCard.disabled = true;
    els.btnUninstallPathCard.disabled = true;
    const prevText = els.btnUninstallPathCard.textContent;
    els.btnUninstallPathCard.textContent = "Kaldırılıyor…";
    try {
      const res = await apiJSON("/api/uninstall-path", { method: "POST" });
      state.pathAlertDismissed = false;
      await loadInfo();
      showBanner(res.message || "PATH ortam değişkeninden kaldırıldı.", true);
      setTimeout(() => showBanner(""), 5000);
    } catch (err) {
      showBanner(`PATH kaldırma başarısız: ${err.message}`);
    } finally {
      els.btnUninstallPathCard.textContent = prevText;
      els.btnInstallPath.disabled = false;
      els.btnInstallPathCard.disabled = false;
      els.btnUninstallPathCard.disabled = false;
    }
  }

  function renderPortableFiles(files) {
    els.portableFilesBody.innerHTML = "";
    if (!files.length) {
      const tr = document.createElement("tr");
      tr.innerHTML = '<td colspan="4" class="muted">Dosya bilgisi yok.</td>';
      els.portableFilesBody.appendChild(tr);
      return;
    }

    for (const f of files) {
      const tr = document.createElement("tr");

      const tdName = document.createElement("td");
      const code = document.createElement("code");
      code.textContent = f.name;
      code.title = f.path || f.name;
      tdName.appendChild(code);

      const tdStatus = document.createElement("td");
      const badge = document.createElement("span");
      badge.className = f.exists ? "badge badge-portable" : "badge badge-muted";
      badge.textContent = f.exists ? "Mevcut" : "Yok";
      tdStatus.appendChild(badge);

      const tdSize = document.createElement("td");
      tdSize.textContent = f.exists ? (f.is_dir ? "Klasör" : formatBytes(f.size)) : "-";

      const tdMod = document.createElement("td");
      tdMod.className = "muted";
      tdMod.textContent = f.exists ? formatDate(f.modified) : "-";

      tr.append(tdName, tdStatus, tdSize, tdMod);
      els.portableFilesBody.appendChild(tr);
    }
  }

  function renderAccounts(accounts, errMsg) {
    state.accounts = accounts || [];
    els.accountsDatalist.innerHTML = "";
    els.accountsContainer.innerHTML = "";

    for (const acc of state.accounts) {
      const opt = document.createElement("option");
      opt.value = acc.email;
      els.accountsDatalist.appendChild(opt);
    }

    if (errMsg && !state.accounts.length) {
      const div = document.createElement("div");
      div.className = "muted";
      div.textContent = errMsg;
      els.accountsContainer.appendChild(div);
      return;
    }

    if (!state.accounts.length) {
      const div = document.createElement("div");
      div.className = "muted";
      div.textContent = "Henüz kayıtlı hesap yok (login veya import-ide çalıştırabilirsiniz).";
      els.accountsContainer.appendChild(div);
      return;
    }

    for (const acc of state.accounts) {
      const row = document.createElement("div");
      row.className = "account-row";

      const left = document.createElement("div");
      const emailSpan = document.createElement("span");
      emailSpan.className = "account-email";
      emailSpan.textContent = acc.email;
      left.appendChild(emailSpan);
      if (acc.status) {
        const st = document.createElement("span");
        st.className = "badge badge-standard";
        st.style.marginLeft = "6px";
        st.textContent = acc.status;
        left.appendChild(st);
      }

      const right = document.createElement("div");
      right.className = "account-quotas";
      right.textContent = `Pro: ${acc.gem_pro || "-"} • Flash: ${acc.gem_flash || "-"} • Claude: ${acc.claude || "-"}`;

      row.append(left, right);
      els.accountsContainer.appendChild(row);
    }
  }

  function renderCommands() {
    const q = state.searchQuery.trim().toLowerCase();
    const filtered = state.commands.filter((c) => {
      if (!q) return true;
      return (
        c.name.toLowerCase().includes(q) ||
        (c.description && c.description.toLowerCase().includes(q)) ||
        (c.category && c.category.toLowerCase().includes(q))
      );
    });

    els.commandsContainer.innerHTML = "";
    if (!filtered.length) {
      const div = document.createElement("div");
      div.className = "empty-state";
      div.textContent = state.commands.length ? "Aramaya uygun komut bulunamadı." : "Komut bulunamadı.";
      els.commandsContainer.appendChild(div);
      return;
    }

    const grouped = new Map();
    for (const c of filtered) {
      const cat = c.category || "Diğer Komutlar";
      if (!grouped.has(cat)) grouped.set(cat, []);
      grouped.get(cat).push(c);
    }

    const orderedCats = [];
    for (const cat of PRIMARY_CATEGORY_ORDER) {
      if (grouped.has(cat)) orderedCats.push(cat);
    }
    for (const cat of grouped.keys()) {
      if (!PRIMARY_CATEGORY_ORDER.includes(cat) && cat !== SECONDARY_CATEGORY) {
        orderedCats.push(cat);
      }
    }
    if (grouped.has(SECONDARY_CATEGORY)) {
      orderedCats.push(SECONDARY_CATEGORY);
    }

    for (const cat of orderedCats) {
      const groupEl = document.createElement("div");
      groupEl.className = "cmd-group" + (cat === SECONDARY_CATEGORY ? " secondary" : "");

      const titleEl = document.createElement("div");
      titleEl.className = "cmd-group-title";
      titleEl.textContent = cat;
      groupEl.appendChild(titleEl);

      const grid = document.createElement("div");
      grid.className = "cmd-grid";

      for (const cmd of grouped.get(cat)) {
        grid.appendChild(buildCommandButton(cmd));
      }

      groupEl.appendChild(grid);
      els.commandsContainer.appendChild(groupEl);
    }
  }

  function buildCommandButton(cmd) {
    const wrap = document.createElement("div");
    wrap.className = "cmd-btn-wrap";
    if (cmd.dangerous) wrap.classList.add("dangerous");
    if (state.activeCommand === cmd.name) wrap.classList.add("active");

    const mainBtn = document.createElement("button");
    mainBtn.type = "button";
    mainBtn.className = "cmd-main-btn";
    mainBtn.title = `${cmd.name} — ${cmd.description}`;

    const top = document.createElement("div");
    top.className = "cmd-top";

    const nameSpan = document.createElement("span");
    nameSpan.className = "cmd-name";
    nameSpan.textContent = cmd.name;

    const tags = document.createElement("span");
    tags.className = "cmd-tags";
    if (cmd.long_running) {
      const t = document.createElement("span");
      t.className = "cmd-tag live";
      t.textContent = "canlı";
      tags.appendChild(t);
    }
    if (cmd.dangerous) {
      const t = document.createElement("span");
      t.className = "cmd-tag warn";
      t.textContent = "onay";
      tags.appendChild(t);
    }
    if (cmd.needs_args) {
      const t = document.createElement("span");
      t.className = "cmd-tag";
      t.textContent = "…";
      tags.appendChild(t);
    }

    top.append(nameSpan, tags);

    const desc = document.createElement("div");
    desc.className = "cmd-desc";
    desc.textContent = cmd.description || "";

    mainBtn.append(top, desc);
    mainBtn.addEventListener("click", () => {
      if (!cmd.needs_args && !cmd.dangerous) {
        runCommand(cmd.name, [], {}, false);
      } else {
        openInlineForm(cmd.name);
      }
    });

    const gearBtn = document.createElement("button");
    gearBtn.type = "button";
    gearBtn.className = "cmd-gear-btn";
    gearBtn.title = `${cmd.name} bayrak ve parametrelerini aç`;
    gearBtn.textContent = "⚙";
    gearBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      openInlineForm(cmd.name);
    });

    wrap.append(mainBtn, gearBtn);
    return wrap;
  }

  async function openInlineForm(cmdName) {
    state.activeCommand = cmdName;
    renderCommands();

    els.inlineFormContainer.classList.remove("hidden");
    els.inlineFormContainer.innerHTML = `<div class="muted"><code>${cmdName} --help</code> yükleniyor…</div>`;

    try {
      let detail = state.detailsCache.get(cmdName);
      if (!detail) {
        detail = await apiJSON(`/api/commands/${encodeURIComponent(cmdName)}`);
        state.detailsCache.set(cmdName, detail);
      }
      state.activeDetail = detail;
      renderInlineForm(detail);
    } catch (err) {
      els.inlineFormContainer.innerHTML = `<div class="banner-alert">Komut detayları yüklenemedi: ${err.message}</div>`;
    }
  }

  function closeInlineForm() {
    state.activeCommand = null;
    state.activeDetail = null;
    els.inlineFormContainer.classList.add("hidden");
    els.inlineFormContainer.innerHTML = "";
    renderCommands();
  }

  function renderInlineForm(detail) {
    els.inlineFormContainer.innerHTML = "";

    const header = document.createElement("div");
    header.className = "inline-form-header";

    const titleWrap = document.createElement("div");
    titleWrap.className = "inline-form-title";
    const h3 = document.createElement("h3");
    h3.textContent = `anti ${detail.name}`;
    titleWrap.appendChild(h3);

    if (detail.aliases && detail.aliases.length) {
      for (const al of detail.aliases) {
        const b = document.createElement("span");
        b.className = "badge badge-muted";
        b.textContent = `takma ad: ${al}`;
        titleWrap.appendChild(b);
      }
    }

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "btn btn-secondary btn-sm";
    closeBtn.textContent = "Kapat";
    closeBtn.addEventListener("click", closeInlineForm);

    header.append(titleWrap, closeBtn);
    els.inlineFormContainer.appendChild(header);

    if (detail.description) {
      const p = document.createElement("div");
      p.className = "muted";
      p.textContent = detail.description;
      els.inlineFormContainer.appendChild(p);
    }

    if (detail.usage) {
      const usageEl = document.createElement("div");
      usageEl.className = "inline-usage";
      usageEl.textContent = detail.usage;
      els.inlineFormContainer.appendChild(usageEl);
    }

    const form = document.createElement("form");
    form.style.display = "flex";
    form.style.flexDirection = "column";
    form.style.gap = "12px";

    const argInputs = [];
    if (detail.args && detail.args.length) {
      const sec = document.createElement("div");
      const secTitle = document.createElement("div");
      secTitle.className = "form-section-title";
      secTitle.textContent = "Konumsal Argümanlar";
      sec.appendChild(secTitle);

      const grid = document.createElement("div");
      grid.className = "form-fields-grid";

      detail.args.forEach((arg, idx) => {
        const fg = document.createElement("label");
        fg.className = "field-group";

        const lbl = document.createElement("span");
        lbl.textContent = `${arg.raw} ${arg.required ? "(Zorunlu)" : "(İsteğe bağlı)"}`;

        const input = document.createElement("input");
        input.type = "text";
        input.required = Boolean(arg.required);
        input.placeholder = arg.name;

        const lowerArg = arg.name.toLowerCase();
        if (lowerArg.includes("email") || lowerArg.includes("alias")) {
          input.setAttribute("list", "accountsDatalist");
        }

        fg.append(lbl, input);

        // Quick-pick chips for accounts or subcommands
        if ((lowerArg.includes("email") || lowerArg.includes("alias")) && state.accounts.length) {
          const chips = document.createElement("div");
          chips.className = "quick-chips";
          for (const acc of state.accounts.slice(0, 6)) {
            const cb = document.createElement("button");
            cb.type = "button";
            cb.className = "chip-btn";
            cb.textContent = acc.email;
            cb.addEventListener("click", () => {
              input.value = acc.email;
              input.focus();
            });
            chips.appendChild(cb);
          }
          fg.appendChild(chips);
        } else if (lowerArg === "command" && detail.subcommands && detail.subcommands.length) {
          const chips = document.createElement("div");
          chips.className = "quick-chips";
          for (const sub of detail.subcommands) {
            const cb = document.createElement("button");
            cb.type = "button";
            cb.className = "chip-btn";
            cb.textContent = sub.name;
            cb.addEventListener("click", () => {
              input.value = sub.name;
              input.focus();
            });
            chips.appendChild(cb);
          }
          fg.appendChild(chips);
        }

        argInputs.push({ spec: arg, input, idx });
        grid.appendChild(fg);
      });

      sec.appendChild(grid);
      form.appendChild(sec);
    }

    const editableFlags = (detail.flags || []).filter((f) => f.name !== "help" && f.name !== "version");
    const localFlags = editableFlags.filter((f) => !f.global);
    const globalFlags = editableFlags.filter((f) => f.global);
    const flagInputs = [];

    const renderFlagGroup = (flagsList) => {
      const grid = document.createElement("div");
      grid.className = "form-fields-grid";

      for (const f of flagsList) {
        const fg = document.createElement("label");
        fg.className = "field-group";

        const labelText = f.shorthand ? `-${f.shorthand}, --${f.name}` : `--${f.name}`;

        if (f.type === "bool") {
          const toggle = document.createElement("span");
          toggle.className = "toggle-label";
          const cb = document.createElement("input");
          cb.type = "checkbox";
          cb.checked = f.default === "true";
          const txt = document.createElement("span");
          txt.innerHTML = `<code>${labelText}</code>`;
          toggle.append(cb, txt);
          fg.appendChild(toggle);
          if (f.description) {
            const help = document.createElement("span");
            help.className = "flag-help";
            help.textContent = f.description;
            fg.appendChild(help);
          }
          flagInputs.push({ spec: f, el: cb, isBool: true });
        } else if (f.options && f.options.length) {
          const lbl = document.createElement("span");
          lbl.innerHTML = `<code>${labelText}</code>`;
          const sel = document.createElement("select");
          if (!f.default) {
            const emptyOpt = document.createElement("option");
            emptyOpt.value = "";
            emptyOpt.textContent = "(varsayılan / boş)";
            sel.appendChild(emptyOpt);
          }
          for (const optVal of f.options) {
            const o = document.createElement("option");
            o.value = optVal;
            o.textContent = optVal;
            if (f.default && f.default === optVal) {
              o.selected = true;
            }
            sel.appendChild(o);
          }
          fg.append(lbl, sel);
          if (f.description) {
            const help = document.createElement("span");
            help.className = "flag-help";
            help.textContent = f.description;
            fg.appendChild(help);
          }
          flagInputs.push({ spec: f, el: sel, isBool: false });
        } else {
          const lbl = document.createElement("span");
          lbl.innerHTML = `<code>${labelText}</code> (${f.type})`;
          const inp = document.createElement("input");
          inp.type = f.type === "int" || f.type === "int64" || f.type === "uint" ? "number" : "text";
          inp.placeholder = f.default ? `varsayılan: ${f.default}` : f.type;
          fg.append(lbl, inp);
          if (f.description) {
            const help = document.createElement("span");
            help.className = "flag-help";
            help.textContent = f.description;
            fg.appendChild(help);
          }
          flagInputs.push({ spec: f, el: inp, isBool: false });
        }

        grid.appendChild(fg);
      }
      return grid;
    };

    if (localFlags.length) {
      const sec = document.createElement("div");
      const secTitle = document.createElement("div");
      secTitle.className = "form-section-title";
      secTitle.textContent = "Bayraklar (Flags)";
      sec.appendChild(secTitle);
      sec.appendChild(renderFlagGroup(localFlags));
      form.appendChild(sec);
    }

    if (globalFlags.length) {
      const details = document.createElement("details");
      details.className = "global-flags";
      const sum = document.createElement("summary");
      sum.textContent = "Genel Bayraklar (Global Flags)";
      details.appendChild(sum);
      details.appendChild(renderFlagGroup(globalFlags));
      form.appendChild(details);
    }

    let confirmCheckbox = null;
    if (detail.dangerous) {
      const warnBox = document.createElement("div");
      warnBox.className = "danger-confirm-box";

      const warnText = document.createElement("span");
      warnText.textContent = "Bu komut değişiklik/silme yapar. Devam etmek için onaylayın:";

      const lbl = document.createElement("label");
      lbl.className = "toggle-label";
      confirmCheckbox = document.createElement("input");
      confirmCheckbox.type = "checkbox";
      const hasYesFlag = editableFlags.some((f) => f.name === "yes");
      const span = document.createElement("span");
      span.textContent = hasYesFlag ? "Onayla ve -y/--yes ile çalıştır" : "Onayla (y)";
      lbl.append(confirmCheckbox, span);

      warnBox.append(warnText, lbl);
      form.appendChild(warnBox);
    }

    const footer = document.createElement("div");
    footer.className = "inline-form-footer";

    const runBtn = document.createElement("button");
    runBtn.type = "submit";
    runBtn.className = detail.dangerous ? "btn btn-danger" : "btn btn-primary";
    runBtn.textContent = "Komutu Çalıştır";

    footer.appendChild(runBtn);
    form.appendChild(footer);

    form.addEventListener("submit", (e) => {
      e.preventDefault();

      if (detail.dangerous && confirmCheckbox && !confirmCheckbox.checked) {
        showBanner("Lütfen çalıştırmadan önce onay kutusunu işaretleyin.");
        return;
      }
      showBanner("");

      const args = argInputs.map((a) => a.input.value.trim());
      const flags = {};
      for (const fi of flagInputs) {
        if (fi.isBool) {
          if (fi.el.checked || fi.spec.default === "true") {
            flags[fi.spec.name] = Boolean(fi.el.checked);
          }
        } else {
          const val = fi.el.value.trim();
          if (val !== "" && val !== fi.spec.default) {
            flags[fi.spec.name] = val;
          }
        }
      }

      const confirmed = Boolean(confirmCheckbox && confirmCheckbox.checked);
      runCommand(detail.name, args, flags, confirmed);
    });

    els.inlineFormContainer.appendChild(form);
  }

  function setJobStatus(label, badgeClass, running) {
    els.jobStatusBadge.textContent = label;
    els.jobStatusBadge.className = `badge ${badgeClass}`;
    els.btnStopJob.disabled = !running;
  }

  function closeActiveStream() {
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
  }

  async function runCommand(command, args, flags, confirm) {
    closeActiveStream();
    els.terminalOutput.textContent = "";
    els.cmdPreview.textContent = `anti ${command} ...`;
    setJobStatus("Başlatılıyor…", "badge-running", false);

    try {
      const res = await apiJSON("/api/run", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ command, args, flags, confirm }),
      });

      state.activeJobId = res.job_id;
      els.cmdPreview.textContent = res.command_line || `anti ${command}`;
      setJobStatus("Çalışıyor", "badge-running", true);

      const es = new EventSource(`/api/jobs/${encodeURIComponent(res.job_id)}/stream`);
      state.eventSource = es;

      es.addEventListener("clear", () => {
        els.terminalOutput.textContent = "";
      });

      es.addEventListener("output", (ev) => {
        try {
          const payload = JSON.parse(ev.data);
          if (payload.text) {
            els.terminalOutput.textContent += payload.text;
            els.terminalOutput.scrollTop = els.terminalOutput.scrollHeight;
          }
        } catch {
          // ignore malformed event chunk
        }
      });

      es.addEventListener("done", (ev) => {
        closeActiveStream();
        state.activeJobId = null;
        let info = { exit_code: 0, error: "" };
        try {
          info = JSON.parse(ev.data);
        } catch {
          // ignore
        }
        if (info.error === "stopped") {
          setJobStatus("Durduruldu", "badge-muted", false);
        } else if (info.exit_code === 0) {
          setJobStatus("Tamamlandı (0)", "badge-portable", false);
        } else {
          setJobStatus(`Hata (${info.exit_code})`, "badge-error", false);
        }

        // Refresh accounts/files after mutating commands
        if (["login", "import-ide", "import-cli", "import-backup", "remove", "switch", "auto-switch", "refresh", "refresh-all", "init", "alias", "unalias"].includes(command)) {
          loadAccounts();
          loadInfo();
        }
      });

      es.onerror = () => {
        if (state.eventSource === es && es.readyState === EventSource.CLOSED) {
          setJobStatus("Bağlantı kesildi", "badge-muted", false);
          state.activeJobId = null;
          state.eventSource = null;
        }
      };
    } catch (err) {
      setJobStatus("Başlatılamadı", "badge-error", false);
      els.terminalOutput.textContent = `Hata: ${err.message}\n`;
    }
  }

  async function loadInfo() {
    try {
      const info = await apiJSON("/api/info");
      renderInfo(info);
    } catch (err) {
      showBanner(`Bilgi alınamadı: ${err.message}`);
    }
  }

  async function loadCommands(refresh = false) {
    try {
      const suffix = refresh ? "?refresh=1" : "";
      const data = await apiJSON(`/api/commands${suffix}`);
      state.commands = data.commands || [];
      if (refresh) {
        state.detailsCache.clear();
      }
      renderCommands();
    } catch (err) {
      els.commandsContainer.innerHTML = `<div class="banner-alert">Komutlar yüklenemedi: ${err.message}</div>`;
    }
  }

  async function loadAccounts() {
    try {
      const data = await apiJSON("/api/accounts");
      renderAccounts(data.accounts || [], data.error || "");
    } catch (err) {
      renderAccounts([], err.message);
    }
  }

  // Event bindings
  els.cmdSearch.addEventListener("input", (e) => {
    state.searchQuery = e.target.value || "";
    renderCommands();
  });

  els.btnRefreshCmds.addEventListener("click", async () => {
    els.btnRefreshCmds.disabled = true;
    await Promise.all([loadInfo(), loadCommands(true), loadAccounts()]);
    els.btnRefreshCmds.disabled = false;
  });

  els.btnRefreshAccounts.addEventListener("click", loadAccounts);

  els.btnInstallPath.addEventListener("click", installPathEnv);
  els.btnInstallPathCard.addEventListener("click", installPathEnv);
  els.btnUninstallPathCard.addEventListener("click", uninstallPathEnv);
  els.btnDismissPathAlert.addEventListener("click", () => {
    state.pathAlertDismissed = true;
    els.pathAlert.classList.add("hidden");
  });

  els.btnOpenFolder.addEventListener("click", async () => {
    try {
      await apiJSON("/api/open-folder", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ target: "data" }),
      });
    } catch (err) {
      showBanner(`Klasör açılamadı: ${err.message}`);
    }
  });

  els.portableConfigForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    els.btnSaveConfig.disabled = true;
    try {
      await apiJSON("/api/config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          portable: els.cfgPortable.checked,
          data_dir: els.cfgDataDir.value.trim() || "data",
          create_marker: els.cfgMarker.checked,
        }),
      });
      await Promise.all([loadInfo(), loadAccounts()]);
      showBanner("Taşınabilir klasör yapılandırması kaydedildi.", true);
      setTimeout(() => showBanner(""), 3000);
    } catch (err) {
      showBanner(`Yapılandırma kaydedilemedi: ${err.message}`);
    } finally {
      els.btnSaveConfig.disabled = false;
    }
  });

  els.btnStopJob.addEventListener("click", async () => {
    if (!state.activeJobId) return;
    try {
      await apiJSON(`/api/jobs/${encodeURIComponent(state.activeJobId)}/stop`, { method: "POST" });
    } catch {
      // ignore
    }
  });

  els.btnClearOutput.addEventListener("click", () => {
    els.terminalOutput.textContent = "";
  });

  els.btnCopyOutput.addEventListener("click", async () => {
    const txt = els.terminalOutput.textContent || "";
    try {
      await navigator.clipboard.writeText(txt);
      const prev = els.btnCopyOutput.textContent;
      els.btnCopyOutput.textContent = "Kopyalandı";
      setTimeout(() => {
        els.btnCopyOutput.textContent = prev;
      }, 1500);
    } catch {
      showBanner("Panoya kopyalanamadı.");
    }
  });

  els.btnShutdown.addEventListener("click", async () => {
    els.btnShutdown.disabled = true;
    closeActiveStream();
    try {
      await apiJSON("/api/shutdown", { method: "POST" });
    } catch {
      // ignore if server already closed
    }
    showBanner("anti-gui kapatıldı. Bu pencereyi kapatabilirsiniz.", true);
    setJobStatus("Kapatıldı", "badge-muted", false);
  });

  // Initial load
  Promise.all([loadInfo(), loadCommands(false), loadAccounts()]);
})();
