"use strict";

const byId = id => document.getElementById(id);
const machinesPath = "/delivery/machines";
const transfersPath = "/delivery/transfers";
const versionPath = (program, version) => `/programs/${program.id}/versions/${version.version_no}`;
const statusNames = { draft: "Черновик", checked: "Проверена", approved: "Допущена к производству" };
const actions = {
  draft: { path: "check", label: "Отметить проверенной", result: "отмечена как проверенная" },
  checked: { path: "approve", label: "Допустить", result: "допущена к производству" },
};

function element(tag, text = "", className = "") {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}

function button(label, run) {
  const node = element("button", label);
  node.type = "button";
  node.onclick = run;
  return node;
}

function appendRow(table, ...values) {
  const row = table.insertRow();
  for (const value of values) row.insertCell().append(value ?? "—");
  return row;
}

function errorText(error) {
  if (error instanceof SyntaxError) return "Сервер вернул некорректный ответ. Обновите страницу.";
  if (error instanceof TypeError) return "Не удалось получить данные. Проверьте подключение к серверу.";
  if (error.name === "TimeoutError") return "Сервер не ответил вовремя. Проверьте результат операции.";
  return error.message;
}

function setError(id, message = "") {
  byId(id).textContent = message;
  byId(id).hidden = !message;
}

// По умолчанию API возвращает JSON. Отдельно читаем текст WinNC и байты УП.
async function request(path, options = {}, format = "json") {
  const timeout = AbortSignal.timeout(path === transfersPath || options.method === "PATCH" ? 30000 : 10000);
  const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
  const response = await fetch(path, { ...options, signal });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error || "Не удалось выполнить запрос. Повторите попытку позже.");
  }
  if (response.status === 204) return null;
  return response[format]();
}

// Новый запрос для той же области отменяет старый, даже если пользователь быстро переключает программы.
const pending = new Map();
async function load(area, read, render, messageId) {
  pending.get(area)?.abort();
  const controller = new AbortController();
  pending.set(area, controller);
  const { signal } = controller;
  setError(area + "-error");
  try {
    const data = await read(signal);
    if (!signal.aborted) render(data);
  } catch (error) {
    if (signal.aborted) return;
    if (messageId) byId(messageId).textContent = "";
    setError(area + "-error", errorText(error));
  } finally {
    if (pending.get(area) === controller) pending.delete(area);
  }
}

function bindForm(name, errorId, submit) {
  const dialog = byId(name + "-dialog");
  const save = byId("save-" + name);
  const cancel = byId("cancel-" + name);
  cancel.onclick = () => dialog.close();
  dialog.oncancel = event => { if (save.disabled) event.preventDefault(); };
  byId(name + "-form").onsubmit = async event => {
    event.preventDefault();
    if (save.disabled) return;
    setError(errorId);
    save.disabled = cancel.disabled = true;
    try {
      await submit();
    } catch (error) {
      setError(errorId, errorText(error));
    } finally {
      save.disabled = cancel.disabled = false;
    }
  };
}

// Станки
let editingId;
function openMachine(machine) {
  editingId = machine?.id;
  byId("machine-form").reset();
  byId("machine-title").textContent = machine ? "Изменить станок" : "Новый станок";
  byId("save-machine").textContent = machine ? "Сохранить" : "Создать";
  if (machine) {
    for (const key of ["name", "host", "port"]) byId("machine-" + key).value = machine[key];
  }
  setError("machine-form-error");
  byId("machine-dialog").showModal();
}

bindForm("machine", "machine-form-error", async () => {
  const name = byId("machine-name").value.trim();
  const host = byId("machine-host").value.trim();
  const port = byId("machine-port").valueAsNumber;
  if (!name || !host || /[\s/?#]/.test(host)) throw new Error("Укажите название и адрес хоста без протокола и пути.");
  const path = editingId ? machinesPath + "/" + editingId : machinesPath;
  const query = new URLSearchParams({ name, host, port });
  const saved = await request(path + "?" + query, { method: editingId ? "PATCH" : "POST" });
  byId("machine-dialog").close();
  byId("machine-notice").textContent = `Станок «${saved.name}» ${editingId ? "обновлён" : "добавлен"}.`;
  loadMachines();
});

function addMachineRow(machine) {
  const path = machinesPath + "/" + machine.id;
  const controls = element("div", "", "page-actions");
  const result = element("span", machine.enabled ? "Не проверялась" : "Отключён в настройках");
  result.setAttribute("role", "status");
  appendRow(byId("machine-list"), machine.id, machine.name, machine.host, machine.port, result, controls);

  function action(label, run) {
    const node = button(label, async () => {
      controls.inert = true;
      result.dataset.state = "";
      try {
        await run();
      } catch (error) {
        result.dataset.state = "error";
        result.textContent = errorText(error);
      } finally {
        controls.inert = false;
      }
    });
    controls.append(node);
    return node;
  }

  action("Проверить WinNC", async () => {
    result.textContent = "Проверяем соединение…";
    const dir = await request(path + "/rootDir", {}, "text");
    result.textContent = "На связи · " + dir.trim().replace(/^Dir:\s*/, "");
  }).disabled = !machine.enabled;
  action("Изменить", () => openMachine(machine));
  action("Удалить", async () => {
    if (!confirm(`Удалить станок «${machine.name}» из списка?`)) return;
    await request(path, { method: "DELETE" });
    byId("machine-notice").textContent = "Станок удалён из списка.";
    loadMachines();
  });
}

const getMachines = signal => request(machinesPath, { signal });
function loadMachines() {
  byId("machine-table").hidden = true;
  byId("machine-message").textContent = "Загрузка списка станков…";
  load("machine", getMachines, machines => {
    byId("machine-list").replaceChildren();
    machines.forEach(addMachineRow);
    byId("machine-table").hidden = !machines.length;
    byId("machine-message").textContent = machines.length ? "" : "Список станков пуст.";
  }, "machine-message");
}

// Каталог и версии
const search = byId("search");
const notice = byId("notice");
const pendingVersions = new Set();
const plural = new Intl.PluralRules("ru-RU");
const versionForms = { one: "версия", few: "версии", many: "версий", other: "версии" };
let programs = [];
let currentProgram;

function renderCatalog() {
  const query = search.value.trim().toLowerCase();
  const list = byId("program-list");
  list.replaceChildren();
  for (const program of programs) {
    const note = [program.code, "#" + program.id].filter(Boolean).join(" · ");
    if (!`${program.name} ${note}`.toLowerCase().includes(query)) continue;
    const item = element("li");
    const select = button(program.name, () => {
      list.querySelector('[aria-current="true"]')?.removeAttribute("aria-current");
      select.setAttribute("aria-current", "true");
      notice.textContent = "";
      loadProgram(program);
    });
    select.className = "program-button";
    select.append(element("span", note, "program-note"));
    if (program === currentProgram) select.setAttribute("aria-current", "true");
    item.append(select);
    list.append(item);
  }
  byId("catalog-message").textContent = list.childElementCount ? "" :
    programs.length ? "По вашему запросу ничего не найдено." : "В каталоге пока нет программ.";
}

async function loadPrograms(preferredId) {
  byId("refresh").disabled = byId("new-program").disabled = true;
  byId("catalog-message").textContent = "Загрузка программ…";
  await load("catalog", signal => request("/programs", { signal }), list => {
    programs = list.toReversed();
    const id = preferredId ?? currentProgram?.id;
    loadProgram(programs.find(program => program.id === id) ?? programs[0]);
    renderCatalog();
    search.disabled = byId("new-program").disabled = false;
  }, "catalog-message");
  if (!pending.has("catalog")) byId("refresh").disabled = false;
}

function loadProgram(program) {
  currentProgram = program;
  byId("program-details").hidden = !program;
  if (!program) return pending.get("versions")?.abort();
  byId("program-title").textContent = program.name;
  byId("program-code").textContent = `${program.code}.nc · #${program.id}`;
  byId("version-count").textContent = "";
  byId("version-table").hidden = byId("delete-hint").hidden = true;
  byId("new-version").disabled = byId("rename-program").disabled = byId("delete-program").disabled = true;
  byId("versions-message").textContent = "Загрузка версий…";
  load("versions", signal => request(`/programs/${program.id}/versions`, { signal }), versions => {
    const count = versions.length;
    byId("new-version").disabled = byId("rename-program").disabled = false;
    byId("delete-program").disabled = count > 0;
    byId("delete-hint").hidden = !count;
    byId("version-count").textContent = `${count} ${versionForms[plural.select(count)]}`;
    byId("versions-message").textContent = count ? "" : "У программы пока нет версий.";
    byId("version-table").hidden = !count;
    byId("version-list").replaceChildren();
    for (const version of versions.toReversed()) addVersionRow(program, version);
  }, "versions-message");
}

function addVersionRow(program, version) {
  const { version_no: no, storage_key, status } = version;
  const controls = element("div", "", "version-actions");
  function add(label, run) {
    const node = button(label, run);
    node.setAttribute("aria-label", `${label} · v${no}`);
    controls.append(node);
    return node;
  }
  add("Сведения", () => showVersion(program, version));
  add("Код УП", () => showCode(program, version));
  if (status === "approved") add("Отправить", () => openTransfer(program, version));
  const action = actions[status];
  if (action) {
    const path = versionPath(program, version);
    const node = add(action.label, () => changeStatus(program, version, action));
    node.dataset.versionPath = path;
    node.disabled = pendingVersions.has(path);
  }
  appendRow(byId("version-list"), "v" + no, element("code", storage_key),
    element("span", statusNames[status] ?? status, status), controls);
}

async function changeStatus(program, version, action) {
  const path = versionPath(program, version);
  if (pendingVersions.has(path)) return;
  const selector = `button[data-version-path="${path}"]`;
  pendingVersions.add(path);
  document.querySelector(selector).disabled = true;
  notice.textContent = "";
  setError("versions-error");
  try {
    await request(path + "/" + action.path, { method: "POST" });
    notice.textContent = `Версия v${version.version_no} программы «${program.name}» ${action.result}.`;
    if (currentProgram?.id === program.id) loadProgram(currentProgram);
  } catch (error) {
    setError(currentProgram?.id === program.id ? "versions-error" : "catalog-error", errorText(error));
  } finally {
    pendingVersions.delete(path);
    const node = document.querySelector(selector);
    if (node) node.disabled = false;
  }
}

// Сведения, просмотр файла и отправка
function versionLabel(program, version) {
  return `${program.name} · #${program.id} · v${version.version_no} · ${program.code}.nc`;
}

function showVersion(program, version) {
  byId("version-details-title").textContent = "Версия v" + version.version_no;
  byId("version-details-message").textContent = "Загрузка сведений…";
  byId("version-fields").hidden = true;
  byId("version-dialog").showModal();
  load("version-details", signal => request(versionPath(program, version), { signal }), data => {
    byId("detail-program").textContent = `${program.name} · #${data.program_id}`;
    byId("detail-id").textContent = data.id;
    byId("detail-status").textContent = statusNames[data.status] ?? data.status;
    byId("detail-file").textContent = data.storage_key;
    byId("version-fields").hidden = false;
    byId("version-details-message").textContent = "";
  }, "version-details-message");
}

function showCode(program, version) {
  const view = byId("code-view");
  byId("code-context").textContent = versionLabel(program, version);
  byId("code-info").textContent = "Загрузка файла…";
  view.hidden = true;
  byId("code-dialog").showModal();
  const path = versionPath(program, version) + "/content";
  load("code", signal => request(path, { signal }, "arrayBuffer"), bytes => {
    let text, encoding = "UTF-8";
    try {
      text = new TextDecoder(encoding, { fatal: true }).decode(bytes);
    } catch {
      encoding = "Windows-1251";
      text = new TextDecoder(encoding).decode(bytes);
    }
    const lines = text ? text.split(/\r\n|\r|\n/).length - Number(/[\r\n]$/.test(text)) : 0;
    byId("code-text").textContent = text;
    byId("line-numbers").textContent = Array.from({ length: lines }, (_, i) => i + 1).join("\n");
    byId("code-info").textContent = bytes.byteLength ? `${lines} стр. · ${bytes.byteLength} Б · ${encoding}` : "Файл пуст.";
    view.hidden = !bytes.byteLength;
    view.scrollTo(0, 0);
  }, "code-info");
}

const transferDialog = byId("transfer-dialog");
const targets = byId("targets");
const selectAll = byId("all-targets");
const send = byId("send-transfer");
const summary = byId("transfer-summary");
let choices = [];

function updateSelection() {
  const count = choices.filter(item => item.checkbox.checked).length;
  selectAll.disabled = !choices.length;
  selectAll.checked = count > 0 && count === choices.length;
  selectAll.indeterminate = count > 0 && count < choices.length;
  byId("target-count").textContent = `Выбрано ${count} из ${choices.length}`;
  send.disabled = !count;
}

selectAll.onchange = () => {
  for (const { checkbox } of choices) checkbox.checked = selectAll.checked;
  updateSelection();
};
targets.onchange = updateSelection;
byId("close-transfer").onclick = () => transferDialog.close();
transferDialog.oncancel = event => { if (byId("close-transfer").disabled) event.preventDefault(); };
byId("open-log").onclick = () => {
  transferDialog.close();
  byId("log-search").value = byId("log-status").value = "";
  location.hash = "transfers";
};

function openTransfer(program, version) {
  byId("transfer-context").textContent = versionLabel(program, version);
  targets.replaceChildren();
  choices = [];
  summary.textContent = "Загрузка станков…";
  send.hidden = false;
  send.onclick = () => sendTransfers(program.id, version.version_no);
  byId("open-log").hidden = true;
  updateSelection();
  transferDialog.showModal();
  load("transfer", getMachines, machines => {
    for (const machine of machines) {
      const row = element("label");
      const checkbox = element("input");
      checkbox.type = "checkbox";
      checkbox.disabled = !machine.enabled;
      const label = element("span", machine.name);
      label.append(element("small", `#${machine.id} · ${machine.host}:${machine.port}`));
      const result = element("span", machine.enabled ? "" : "Отключён");
      row.append(checkbox, label, result);
      targets.append(row);
      if (machine.enabled) choices.push({ machine_id: machine.id, checkbox, result });
    }
    updateSelection();
    summary.textContent = choices.length ? "" : "Нет доступных станков. Проверьте раздел «Станки».";
  }, "transfer-summary");
}

async function sendTransfers(program_id, version_no) {
  const selected = choices.filter(item => item.checkbox.checked);
  if (!selected.length || send.disabled) return;
  send.disabled = byId("close-transfer").disabled = selectAll.disabled = true;
  for (const { checkbox } of choices) checkbox.disabled = true;
  let completed = 0, delivered = 0;
  summary.textContent = "Выполняется отправка…";
  await Promise.all(selected.map(async ({ machine_id, result }) => {
    result.textContent = "Отправка…";
    try {
      const receipt = await request(transfersPath, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ program_id, version_no, machine_id }),
      });
      if (receipt?.status !== "success" || !receipt.id || receipt.machine_id !== machine_id ||
          receipt.program_id !== program_id || receipt.version_no !== version_no) {
        throw new Error("Сервис доставки не подтвердил передачу. Проверьте журнал передач.");
      }
      result.dataset.state = "success";
      result.textContent = `${receipt.unchanged ? "Без изменений" : "Доставлено"} · #${receipt.id} · ${duration(receipt)}`;
      delivered++;
    } catch (error) {
      result.dataset.state = "error";
      result.textContent = errorText(error);
    }
    summary.textContent = `Завершено ${++completed} из ${selected.length}`;
  }));
  summary.textContent = `Подтверждено передач: ${delivered} из ${selected.length}.`;
  byId("close-transfer").disabled = false;
  send.hidden = true;
  byId("open-log").hidden = false;
}

// Создание, изменение и удаление программ
const designation = byId("program-designation");
const programName = byId("program-name");
const programFile = byId("program-file");
const uploadDialog = byId("upload-dialog");
let formMode, formProgram;

function previewFilename() {
  const code = designation.value.trim().toUpperCase();
  byId("file-preview").textContent = code ? `/NC/GoDNC/${code}.nc` : "Имя файла определится после создания";
}

function openUpload(mode) {
  formMode = mode;
  formProgram = currentProgram;
  const isVersion = mode === "version";
  byId("upload-form").reset();
  setError("upload-error");
  byId("name-field").hidden = programName.disabled = isVersion;
  byId("file-field").hidden = programFile.disabled = !isVersion;
  byId("code-field").hidden = designation.disabled = mode !== "create";
  byId("upload-context").hidden = !isVersion;
  if (isVersion) byId("upload-context").textContent = `${formProgram.name} · #${formProgram.id}`;
  const titles = { create: "Новая программа", rename: "Изменить название", version: "Добавить версию" };
  byId("upload-title").textContent = titles[mode];
  byId("save-upload").textContent = mode === "create" ? "Создать программу" : isVersion ? "Добавить версию" : "Сохранить";
  if (mode === "rename") programName.value = formProgram.name;
  previewFilename();
  uploadDialog.showModal();
  (isVersion ? programFile : programName).focus();
}

bindForm("upload", "upload-error", async () => {
  if (formMode === "version") {
    const file = programFile.files[0];
    if (!file?.size || !/\.nc$/i.test(file.name) || file.size > 1024 * 1024) {
      throw new Error("Выберите непустой файл .nc до 1 МиБ.");
    }
    await request(`/programs/${formProgram.id}/versions`, { method: "POST", body: file });
    uploadDialog.close();
    notice.textContent = "Новая версия сохранена.";
    if (formProgram.id === currentProgram?.id) loadProgram(currentProgram);
    return;
  }
  const name = programName.value.trim();
  if (!name) throw new Error("Введите название программы.");
  const create = formMode === "create";
  const query = new URLSearchParams({ name });
  if (create) query.set("code", designation.value.trim().toUpperCase());
  const path = create ? "/programs" : "/programs/" + formProgram.id;
  const saved = await request(path + "?" + query, { method: create ? "POST" : "PATCH" });
  uploadDialog.close();
  search.value = "";
  notice.textContent = `Программа «${saved.name}» ${create ? "создана" : "сохранена"}.`;
  loadPrograms(saved.id);
});

async function deleteProgram() {
  const program = currentProgram;
  if (!program || !confirm(`Удалить программу «${program.name}» (#${program.id})?`)) return;
  byId("delete-program").disabled = true;
  notice.textContent = "";
  setError("catalog-error");
  try {
    await request("/programs/" + program.id, { method: "DELETE" });
    notice.textContent = "Программа удалена из списка.";
    loadPrograms();
  } catch (error) {
    if (currentProgram === program) byId("delete-program").disabled = false;
    setError("catalog-error", errorText(error));
  }
}

// Журнал передач
const logSearch = byId("log-search");
const logStatus = byId("log-status");
const logLabels = new Map(Array.from(logStatus.options, option => [option.value, option.text]));
const dateFormat = new Intl.DateTimeFormat("ru-RU", { dateStyle: "short", timeStyle: "medium" });
let logEntries = [];

function duration(entry) {
  const ms = Date.parse(entry.finished_at) - Date.parse(entry.started_at);
  if (!Number.isFinite(ms) || ms < 0) return "—";
  return ms < 1000 ? ms + " мс" : (ms / 1000).toLocaleString("ru-RU") + " с";
}

function renderLog() {
  const query = logSearch.value.trim().toLowerCase();
  const filtered = logEntries.filter(item =>
    (!logStatus.value || item.status === logStatus.value) && item.search.includes(query)
  );
  const rows = byId("log-rows");
  rows.replaceChildren();
  byId("log-count").textContent = `Показано ${filtered.length} из ${logEntries.length}`;
  byId("log-message").textContent = filtered.length ? "" : logEntries.length ? "Нет совпадений." : "Передач пока нет.";
  byId("log-table").hidden = !filtered.length;
  for (const item of filtered) {
    const status = element("span", logLabels.get(item.status) ?? item.status, item.status);
    const row = appendRow(rows, "#" + item.id, dateFormat.format(new Date(item.started_at)),
      item.program, item.machine, status, duration(item));
    const cell = row.insertCell();
    cell.textContent = item.error_message || item.remote_path || "—";
    if (item.error_message) cell.className = "error";
    if (item.checksum) {
      const details = element("details");
      details.append(element("summary", "SHA-256"), element("code", item.checksum));
      cell.append(details);
    }
  }
}

async function readLog(signal) {
  async function names(path) {
    const list = await request(path, { signal }).catch(() => []); // При недоступном справочнике остаются ID.
    return new Map(list.map(item => [item.id, item.name]));
  }
  const [entries, programs, machines] = await Promise.all([
    request(transfersPath, { signal }), names("/programs"), names(machinesPath),
  ]);
  return entries.map(item => {
    const program = `${programs.get(item.program_id) ?? "УП"} #${item.program_id} · v${item.version_no}`;
    const machine = `${machines.get(item.machine_id) ?? "Станок"} #${item.machine_id}`;
    const search = ["#" + item.id, program, machine, item.remote_path, item.error_message, item.checksum].join(" ").toLowerCase();
    const status = item.status === "success" && item.unchanged ? "unchanged" : item.status;
    return { ...item, status, program, machine, search };
  });
}

function loadLog() {
  byId("log-message").textContent = "Загрузка журнала…";
  byId("log-count").textContent = "";
  byId("log-table").hidden = logSearch.disabled = logStatus.disabled = true;
  load("log", readLog, entries => {
    logEntries = entries;
    renderLog();
    logSearch.disabled = logStatus.disabled = false;
  }, "log-message");
}

// Навигация
async function checkHealth() {
  const connection = byId("connection");
  connection.title = connection.dataset.state = "";
  connection.textContent = "Подключение к серверу…";
  try {
    await request("/health", {}, "text");
    connection.dataset.state = "online";
    connection.textContent = "Сервер на связи";
  } catch (error) {
    connection.dataset.state = "error";
    connection.textContent = "Нет связи с сервером";
    connection.title = errorText(error);
  }
}

function showSection() {
  const sections = ["programs", "machines", "transfers"];
  const hash = location.hash.slice(1);
  const active = sections.includes(hash) ? hash : "programs";
  for (const section of sections) {
    byId(section).hidden = active !== section;
    byId(section + "-link").setAttribute("aria-current", active === section ? "page" : "false");
  }
  document.title = "GoDNC · " + byId(active).querySelector("h1").textContent;
  checkHealth();
  if (active === "transfers") return loadLog();
  if (active === "machines") {
    byId("machine-notice").textContent = "";
    return loadMachines();
  }
  notice.textContent = "";
  loadPrograms();
}

function startInterface() {
  for (const id of ["refresh", "refresh-machines", "refresh-log"]) byId(id).onclick = showSection;
  for (const area of ["code", "transfer", "version-details"]) {
    const dialog = byId(area === "version-details" ? "version-dialog" : area + "-dialog");
    dialog.onclose = () => { if (!dialog.open) pending.get(area)?.abort(); };
  }
  byId("new-machine").onclick = () => openMachine();
  byId("new-program").onclick = () => openUpload("create");
  byId("new-version").onclick = () => openUpload("version");
  byId("rename-program").onclick = () => openUpload("rename");
  byId("delete-program").onclick = deleteProgram;
  designation.oninput = previewFilename;
  search.oninput = renderCatalog;
  logSearch.oninput = logStatus.onchange = renderLog;
  if (location.protocol === "file:") {
    byId("connection").textContent = "Интерфейс не запущен";
    setError("catalog-error", "Запустите docker compose up -d --build и откройте http://127.0.0.1:8080 в браузере.");
    return;
  }
  window.onhashchange = showSection;
  showSection();
}

startInterface();
