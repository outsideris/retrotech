// RetroTech episode editor — front-end. Talks to the Go sidecar over its local
// HTTP API (no Electron IPC); the same page works in a plain browser during
// development. The author edits structured fields and never sees markdown.
//
// "New episode" creates a *draft* (content/drafts, auto-saved, invisible to the
// site) rather than a published episode. Drafts are listed in their own sidebar
// section above the published episodes; publishing a draft writes
// content/episodes/<id>.md and removes the draft.

const API = "/_write/api";

const $ = (id) => document.getElementById(id);
const els = {
  list: $("episode-list"),
  draftList: $("draft-list"),
  draftsSection: $("drafts-section"),
  filter: $("filter"),
  empty: $("empty-state"),
  form: $("form"),
  formTitle: $("form-title"),
  status: $("status"),
  autosave: $("autosave"),
  btnSave: $("btn-save"),
  btnPublish: $("btn-publish"),
  id: $("f-id"),
  audio: $("f-audio"),
  audioHelp: $("audio-help"),
  audioDropzone: $("audio-dropzone"),
  audioUpload: $("btn-audio-upload"),
  audioUploadStatus: $("audio-upload-status"),
  refs: $("refs"),
  refTemplate: $("ref-template"),
  preview: $("preview-panel"),
  frame: $("preview-frame"),
  assistTier: $("assist-tier"),
  assistTierHint: $("assist-tier-hint"),
  assistTuning: $("assist-tuning"),
  assistModel: $("assist-model"),
  assistEffort: $("assist-effort"),
  assistEffortKnob: $("assist-effort-knob"),
  assistDebug: $("assist-debug-toggle"),
  assistChat: $("assist-chat"),
  assistPrompt: $("assist-prompt"),
  assistRun: $("btn-assist-run"),
  assistStatus: $("assist-status"),
  assistOutput: $("assist-output"),
  assistTraces: $("assist-traces"),
  assistScript: $("assist-script"),
  assistDropzone: $("assist-dropzone"),
  assistImportStatus: $("assist-import-status"),
};

// mode: 'episode' (editing a published episode) | 'draft' (editing a draft) |
// null (nothing open). current is the episode id or the draft slug.
const state = { mode: null, current: null, episodes: [], drafts: [] };

// ---------- HTTP ----------

async function request(method, path, body) {
  const doFetch = () =>
    fetch(API + path, {
      method,
      headers: body ? { "Content-Type": "application/json" } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    });
  let res;
  try {
    res = await doFetch();
  } catch (err) {
    // A network-level failure usually means the sidecar is mid-restart
    // (Electron respawns it if it dies). GETs are side-effect free, so retry
    // once after a beat; writes must not risk running twice.
    if (method !== "GET") throw err;
    await new Promise((r) => setTimeout(r, 500));
    res = await doFetch();
  }
  const text = await res.text();
  if (!res.ok) {
    let message = `요청 실패 (${res.status})`;
    try {
      const parsed = JSON.parse(text);
      if (parsed && parsed.error) message = parsed.error;
    } catch {
      if (text) message = text;
    }
    throw new Error(message);
  }
  return text;
}

async function apiJSON(method, path, body) {
  const text = await request(method, path, body);
  return text ? JSON.parse(text) : null;
}

// ---------- Lists ----------

async function loadAll() {
  await Promise.all([loadDrafts(), loadEpisodes()]);
}

async function loadEpisodes() {
  state.episodes = (await apiJSON("GET", "/episodes")) || [];
  renderEpisodes();
}

async function loadDrafts() {
  state.drafts = (await apiJSON("GET", "/drafts")) || [];
  renderDrafts();
}

// listItem builds a sidebar row: the title/meta, plus a small delete button
// that appears on hover at the right (the form no longer carries a delete
// button). onDelete runs without selecting the row.
function listItem(title, meta, onDelete) {
  const li = document.createElement("li");
  const main = document.createElement("div");
  main.className = "ep-main";
  const t = document.createElement("span");
  t.className = "ep-title";
  t.textContent = title;
  const m = document.createElement("span");
  m.className = "ep-meta";
  m.textContent = meta;
  main.append(t, m);

  const del = document.createElement("button");
  del.type = "button";
  del.className = "ep-del";
  del.title = "삭제";
  del.setAttribute("aria-label", "삭제");
  del.textContent = "×";
  del.addEventListener("click", (e) => {
    e.stopPropagation();
    onDelete();
  });

  li.append(main, del);
  return li;
}

function renderEpisodes() {
  const q = els.filter.value.trim().toLowerCase();
  els.list.replaceChildren();
  for (const ep of state.episodes) {
    if (q && !`${ep.id} ${ep.title}`.toLowerCase().includes(q)) continue;
    const li = listItem(
      ep.title || ep.id,
      `${ep.id} · ${ep.date}${ep.duration ? " · " + ep.duration : ""}`,
      () => deleteEpisode(ep.id),
    );
    li.dataset.id = ep.id;
    if (state.mode === "episode" && ep.id === state.current) li.classList.add("active");
    li.addEventListener("click", () => selectEpisode(ep.id));
    els.list.appendChild(li);
  }
}

function renderDrafts() {
  els.draftList.replaceChildren();
  els.draftsSection.hidden = state.drafts.length === 0;
  for (const d of state.drafts) {
    const li = listItem(d.title || "(제목 없음)", "초안 · " + (d.id ? d.id : "ID 미정"), () =>
      deleteDraft(d.slug),
    );
    li.dataset.slug = d.slug;
    if (state.mode === "draft" && d.slug === state.current) li.classList.add("active");
    li.addEventListener("click", () => selectDraft(d.slug));
    els.draftList.appendChild(li);
  }
}

function setActive() {
  for (const li of els.list.children) {
    li.classList.toggle("active", state.mode === "episode" && li.dataset.id === state.current);
  }
  for (const li of els.draftList.children) {
    li.classList.toggle("active", state.mode === "draft" && li.dataset.slug === state.current);
  }
}

// ---------- Form ----------

function get(id) {
  return $(id).value;
}
function set(id, v) {
  $(id).value = v == null ? "" : v;
}
function clean(s) {
  return (s || "").replace(/\r\n/g, "\n");
}

// ---- description2 / 배경음악 composition ----
// The frontmatter description2 and the body "## 배경음악" section are both
// derived from one "배경음악 라이센스" field plus the episode slug, so the author
// edits the music credit once. To keep existing episodes byte-identical, the
// hidden f-description2 / f-extra keep their loaded values and are only
// recomposed when the music field or id actually changes.

const REF_HOME_PREFIX = "레퍼런스는 홈페이지 참고:";

function slugURL(id) {
  return id ? `https://retrotech.outsider.dev/episodes/${id}` : "";
}

// musicFromForm pulls the background-music credit out of an episode for display:
// the body "## 배경음악" section if present, else the part of description2 after
// the references line.
function musicFromForm(f) {
  const sec = (f.extra || "").match(/^##\s*배경음악\s*\n([\s\S]*)$/);
  if (sec) return sec[1].trim();
  const d2 = f.description2 || "";
  if (d2.startsWith(REF_HOME_PREFIX)) {
    const i = d2.indexOf("\n\n");
    if (i >= 0) return d2.slice(i + 2).trim();
  }
  return "";
}

// musicBodyForm is the credit as the body's "## 배경음악" section writes it: the
// license code sits in its own paragraph, one blank line below the track and
// its link, so the section renders as two paragraphs on the site (the house
// style — description2 keeps the compact one-line-per-entry form instead).
function musicBodyForm(music) {
  return music.replace(/\n+(License code:)/gi, "\n\n$1");
}

// recomposeBody rebuilds the hidden f-description2 and f-extra from the current
// id + music field. Only called on a user edit, so an untouched episode keeps
// its original bytes.
function recomposeBody() {
  const id = get("f-id").trim();
  const music = clean(get("f-music")).trim();
  set("f-extra", music ? `## 배경음악\n${musicBodyForm(music)}` : "");
  let d2 = "";
  if (id || music) {
    const url = slugURL(id);
    d2 = REF_HOME_PREFIX + (url ? `\n${url}` : "");
    if (music) d2 += "\n\n" + music.replace(/\n{2,}/g, "\n"); // description2 is the compact form
  }
  set("f-description2", d2);
}

function showForm() {
  els.empty.hidden = true;
  els.form.hidden = false;
}

function showEmpty() {
  els.form.hidden = true;
  els.empty.hidden = false;
  els.preview.hidden = true;
  state.mode = null;
  state.current = null;
  setActive();
}

function setStatus(message, kind) {
  els.status.textContent = message || "";
  els.status.className = "status" + (kind ? " " + kind : "");
}

function setAutosave(message, kind) {
  els.autosave.textContent = message || "";
  els.autosave.className = "autosave" + (kind ? " " + kind : "");
}

function toggleBody(structured) {
  $("structured-body").hidden = !structured;
  $("raw-body").hidden = structured;
  // A structured episode's description is server-derived from the intro, so the
  // field is only editable alongside the raw markdown body.
  $("description-field").hidden = structured;
}

// applyMode toggles the bits of the form that differ between a draft and a
// published episode: a draft's id is editable and it publishes/auto-saves,
// while a published episode's id is locked (it's the RSS guid) and it saves.
function applyMode() {
  const draft = state.mode === "draft";
  els.id.readOnly = !draft;
  $("id-help").hidden = false;
  $("id-help").textContent = draft
    ? "발행하면 이 ID 로 에피소드(content/episodes/<ID>.md)가 만들어집니다."
    : "저장 후에는 변경할 수 없습니다 (RSS guid 보호).";
  els.btnSave.hidden = draft;
  els.btnPublish.hidden = !draft;
  els.autosave.hidden = !draft;
  if (!draft) setAutosave("");
}

function fillForm(f) {
  set("f-id", f.id);
  set("f-title", f.title);
  set("f-date", f.date);
  set("f-description", f.description);
  set("f-description2", f.description2);
  set("f-enclosure-url", f.enclosureUrl);
  set("f-enclosure-size", f.enclosureSize || "");
  set("f-duration", f.duration);
  const b = f.badges || {};
  set("f-apple", b.Apple);
  set("f-youtube", b.YouTube);
  set("f-spotify", b.Spotify);
  set("f-google", b.Google);
  set("f-rss", b.RSS);

  const structured = f.structured !== false;
  toggleBody(structured);
  state.structured = structured;
  if (structured) {
    set("f-intro", f.intro);
    set("f-extra", f.extra);
    renderRefs(f.references || []);
  } else {
    set("f-rawbody", f.rawBody);
  }
  set("f-music", musicFromForm(f));
  // A draft is new content with no published bytes to preserve, so it is
  // normalised to the current house style on load (the license-code paragraph
  // break) instead of waiting for the author to touch the music field. A
  // published episode is left exactly as it is on disk.
  if (state.mode === "draft") recomposeBody();
  resetAudioUpload();
}

function readForm() {
  return {
    id: get("f-id").trim(),
    title: clean(get("f-title")),
    date: get("f-date").trim(),
    description: clean(get("f-description")),
    description2: clean(get("f-description2")),
    enclosureUrl: get("f-enclosure-url").trim(),
    enclosureSize: Number(get("f-enclosure-size")) || 0,
    duration: get("f-duration").trim(),
    badges: {
      Apple: get("f-apple").trim(),
      YouTube: get("f-youtube").trim(),
      Spotify: get("f-spotify").trim(),
      Google: get("f-google").trim(),
      RSS: get("f-rss").trim(),
    },
    structured: state.structured,
    intro: clean(get("f-intro")),
    references: readRefs(),
    extra: clean(get("f-extra")),
    rawBody: clean(get("f-rawbody")),
  };
}

async function selectEpisode(id) {
  try {
    const f = await apiJSON("GET", `/episodes/${encodeURIComponent(id)}`);
    state.mode = "episode";
    state.current = id;
    fillForm(f);
    applyMode();
    els.formTitle.textContent = (f.title || "").trim() || id;
    showForm();
    setActive();
    setStatus("");
  } catch (err) {
    setStatus(err.message, "err");
  }
}

async function selectDraft(slug, prefetched) {
  try {
    const f = prefetched || (await apiJSON("GET", `/drafts/${encodeURIComponent(slug)}`));
    state.mode = "draft";
    state.current = slug;
    fillForm(f);
    applyMode();
    els.formTitle.textContent = (f.title || "").trim() || "새 초안";
    showForm();
    setActive();
    setStatus("");
    setAutosave("저장됨", "ok");
  } catch (err) {
    setStatus(err.message, "err");
  }
}

// newDraft creates a draft and opens it. "New episode" no longer writes a
// published episode directly — everything starts as a draft. With an episodeID
// the server reuses an existing draft for that id instead of creating another
// (find-or-create), so re-importing the same script doesn't pile up drafts.
async function newDraft(episodeID) {
  try {
    const res = await apiJSON("POST", "/drafts", episodeID ? { id: episodeID } : null);
    await loadDrafts();
    await selectDraft(res.slug, res.form);
    els.id.focus();
  } catch (err) {
    setStatus(err.message, "err");
  }
}

// ---------- Auto-save (drafts only) ----------

let saveTimer = null;

function markDirty() {
  if (state.mode !== "draft") return;
  setAutosave("편집 중…");
  clearTimeout(saveTimer);
  saveTimer = setTimeout(flushDraftSave, 700);
}

async function flushDraftSave() {
  clearTimeout(saveTimer);
  if (state.mode !== "draft" || state.current == null) return;
  setAutosave("저장 중…");
  try {
    await apiJSON("PUT", `/drafts/${encodeURIComponent(state.current)}`, readForm());
    setAutosave("저장됨", "ok");
    // Update the draft's sidebar entry in place (title/id may have changed)
    // without re-sorting the list, so the cursor doesn't jump while typing.
    const li = [...els.draftList.children].find((x) => x.dataset.slug === state.current);
    if (li) {
      li.querySelector(".ep-title").textContent = get("f-title").trim() || "(제목 없음)";
      li.querySelector(".ep-meta").textContent = "초안 · " + (get("f-id").trim() || "ID 미정");
    }
  } catch (err) {
    setAutosave("저장 실패", "err");
    setStatus(err.message, "err");
  }
}

// ---------- Save / publish / delete ----------

async function save(event) {
  event.preventDefault();
  if (state.mode === "draft") {
    flushDraftSave();
    return;
  }
  if (state.mode !== "episode" || state.current == null) return;
  const f = readForm();
  try {
    await apiJSON("PUT", `/episodes/${encodeURIComponent(state.current)}`, f);
    els.formTitle.textContent = f.title.trim() || f.id;
    setStatus("저장했습니다.", "ok");
    await loadEpisodes();
    setActive();
  } catch (err) {
    setStatus(err.message, "err");
  }
}

async function publishDraft() {
  if (state.mode !== "draft" || state.current == null) return;
  if (!get("f-id").trim()) {
    setStatus("발행하려면 ID 를 입력하세요.", "err");
    els.id.focus();
    return;
  }
  try {
    await flushDraftSave(); // persist the latest form (incl. id) before publishing
    if (!(await confirmEnclosure())) return;
    const res = await apiJSON("POST", `/drafts/${encodeURIComponent(state.current)}/publish`);
    await loadAll();
    await selectEpisode(res.id);
    setStatus("발행되었습니다.", "ok");
  } catch (err) {
    setStatus(err.message, "err");
  }
}

// confirmEnclosure gates publishing on the enclosure mp3 actually being
// downloadable (and the right size) at its public URL — a feed must never ship
// a dead or half-uploaded file. On failure the author sees the reason and can
// still force-publish via the confirm dialog.
async function confirmEnclosure() {
  const url = get("f-enclosure-url").trim();
  const size = Number(get("f-enclosure-size")) || 0;
  if (!url) {
    return confirm("오디오 URL(enclosure)이 비어 있습니다. mp3 없이 발행할까요?");
  }
  setStatus(`오디오 파일 확인 중… (${url})`);
  let res;
  try {
    res = await apiJSON("POST", "/audio/check", { url, size });
  } catch (err) {
    res = { ok: false, error: err.message };
  }
  if (res.ok) {
    setStatus("");
    return true;
  }
  const detail = res.error || "다운로드에 실패했습니다.";
  const proceed = confirm(`⚠️ 오디오 파일 확인 실패\n${url}\n${detail}\n\n그래도 발행할까요?`);
  if (!proceed) setStatus(`발행 취소 — 오디오 확인 실패: ${detail}`, "err");
  return proceed;
}

async function deleteEpisode(id) {
  if (!confirm(`'${id}' 에피소드를 삭제할까요?`)) return;
  try {
    await request("DELETE", `/episodes/${encodeURIComponent(id)}`);
    if (state.mode === "episode" && state.current === id) showEmpty();
    await loadEpisodes();
  } catch (err) {
    setStatus(err.message, "err");
  }
}

async function deleteDraft(slug) {
  if (!confirm("이 초안을 삭제할까요?")) return;
  try {
    await request("DELETE", `/drafts/${encodeURIComponent(slug)}`);
    if (state.mode === "draft" && state.current === slug) showEmpty();
    await loadDrafts();
  } catch (err) {
    setStatus(err.message, "err");
  }
}

async function preview() {
  try {
    const html = await request("POST", "/preview", readForm());
    els.frame.srcdoc = html;
    els.preview.hidden = false;
  } catch (err) {
    setStatus(err.message, "err");
  }
}

// ---------- References ----------

function renderRefs(refs) {
  els.refs.replaceChildren();
  for (const r of refs) addRefRow(r);
}

function addRefRow(r) {
  r = r || { text: "", url: "", indent: 0 };
  const row = els.refTemplate.content.firstElementChild.cloneNode(true);
  row.querySelector(".ref-text").value = r.text || "";
  row.querySelector(".ref-url").value = r.url || "";
  const indent = row.querySelector(".ref-indent");
  indent.checked = (r.indent || 0) > 0;
  row.classList.toggle("nested", indent.checked);
  indent.addEventListener("change", () => row.classList.toggle("nested", indent.checked));
  row.querySelector(".ref-remove").addEventListener("click", () => {
    row.remove();
    markDirty();
  });
  enableDrag(row);
  els.refs.appendChild(row);
  return row;
}

function readRefs() {
  return [...els.refs.querySelectorAll(".ref-row")]
    .map((row) => ({
      text: clean(row.querySelector(".ref-text").value),
      url: row.querySelector(".ref-url").value.trim(),
      indent: row.querySelector(".ref-indent").checked ? 1 : 0,
    }))
    .filter((r) => r.text !== "" || r.url !== "");
}

function enableDrag(row) {
  const handle = row.querySelector(".ref-handle");
  handle.addEventListener("mousedown", () => (row.draggable = true));
  row.addEventListener("dragstart", (e) => {
    row.classList.add("dragging");
    e.dataTransfer.effectAllowed = "move";
  });
  row.addEventListener("dragend", () => {
    row.classList.remove("dragging");
    row.draggable = false;
    markDirty();
  });
}

els.refs.addEventListener("dragover", (e) => {
  e.preventDefault();
  const dragging = els.refs.querySelector(".dragging");
  if (!dragging) return;
  const after = dragAfter(e.clientY);
  if (after == null) els.refs.appendChild(dragging);
  else els.refs.insertBefore(dragging, after);
});

function dragAfter(y) {
  const rows = [...els.refs.querySelectorAll(".ref-row:not(.dragging)")];
  let closest = { offset: -Infinity, element: null };
  for (const row of rows) {
    const box = row.getBoundingClientRect();
    const offset = y - box.top - box.height / 2;
    if (offset < 0 && offset > closest.offset) closest = { offset, element: row };
  }
  return closest.element;
}

// ---------- Audio ----------

// Dropping (or picking) a local mp3 fills the byte size (from the File) and the
// duration (from the decoded metadata, formatted MM:SS). Once that analysis is
// done the file is kept in memory and the "R2 에 업로드" button activates, which
// sends it to the sidecar → wrangler → the retrotech R2 bucket as <ID>.mp3.

function setAudioUploadStatus(message, kind) {
  els.audioUploadStatus.textContent = message || "";
  els.audioUploadStatus.className = "assist-status" + (kind ? " " + kind : "");
}

// resetAudioUpload clears the analyzed file when another episode/draft loads,
// so the upload button can never push a stale file under a new id.
function resetAudioUpload() {
  state.audioFile = null;
  els.audio.value = "";
  els.audioUpload.disabled = true;
  els.audioHelp.textContent = "";
  setAudioUploadStatus("");
}

function analyzeAudio(file) {
  if (!file) return;
  if (!/\.mp3$/i.test(file.name) && file.type !== "audio/mpeg") {
    setAudioUploadStatus("mp3 파일만 사용할 수 있습니다.", "err");
    return;
  }
  state.audioFile = file;
  els.audioUpload.disabled = true; // 분석이 끝난 뒤에 활성화
  set("f-enclosure-size", file.size);
  els.audioHelp.textContent = `${file.name} · ${file.size.toLocaleString()} bytes`;
  setAudioUploadStatus("분석 중…");
  markDirty();

  const url = URL.createObjectURL(file);
  const audio = new Audio();
  audio.preload = "metadata";
  const finish = (message, kind) => {
    URL.revokeObjectURL(url);
    // Another file may have been dropped while this one decoded.
    if (state.audioFile !== file) return;
    els.audioUpload.disabled = false;
    setAudioUploadStatus(message, kind);
  };
  audio.addEventListener("loadedmetadata", () => {
    if (Number.isFinite(audio.duration)) {
      set("f-duration", formatDuration(audio.duration));
      markDirty();
    }
    finish("분석 완료 — R2 에 업로드할 수 있습니다.", "ok");
  });
  audio.addEventListener("error", () =>
    finish("길이를 읽지 못했습니다 — 크기만 채웠습니다. 업로드는 가능합니다.", "err"),
  );
  audio.src = url;
}

function formatBytes(n) {
  if (n >= 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`;
  if (n >= 1024) return `${Math.round(n / 1024)} KB`;
  return `${n} bytes`;
}

// postAudioUpload sends the multipart body over XHR (fetch exposes no upload
// progress) and reports transferred bytes via onProgress.
function postAudioUpload(fd, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${API}/audio/upload`);
    xhr.upload.addEventListener("progress", (e) => {
      if (e.lengthComputable) onProgress(e.loaded, e.total);
    });
    xhr.addEventListener("load", () => resolve({ status: xhr.status, text: xhr.responseText }));
    xhr.addEventListener("error", () => reject(new Error("업로드 요청이 실패했습니다.")));
    xhr.send(fd);
  });
}

// uploadAudio sends the analyzed mp3 to the sidecar, which puts it into the R2
// bucket as <ID>.mp3 (the same path the derived enclosure URL points at).
async function uploadAudio() {
  const file = state.audioFile;
  if (!file || state.audioUploading) return;
  const id = get("f-id").trim();
  if (!id) {
    setAudioUploadStatus("먼저 ID 를 입력하세요 — 업로드 파일명(<ID>.mp3)에 필요합니다.", "err");
    els.id.focus();
    return;
  }
  const key = `${id}.mp3`;
  state.audioUploading = true;
  els.audioUpload.disabled = true;
  // Two visible stages: bytes leaving the browser (XHR progress), then the
  // sidecar pushing them to R2 via wrangler (only elapsed time is knowable).
  const startedAt = Date.now();
  let sent = 0;
  const total = file.size;
  const tick = () => {
    const s = Math.floor((Date.now() - startedAt) / 1000);
    const elapsed = s >= 60 ? `${Math.floor(s / 60)}분 ${s % 60}초` : `${s}초`;
    if (sent < total) {
      const pct = total ? Math.floor((sent / total) * 100) : 0;
      setAudioUploadStatus(`R2 업로드 중… (${key}, ${formatBytes(sent)} / ${formatBytes(total)} · ${pct}%, ${elapsed})`);
    } else {
      setAudioUploadStatus(`전송 완료(${formatBytes(total)}) — R2 에 반영 중… (${key}, ${elapsed})`);
    }
  };
  tick();
  const timer = setInterval(tick, 1000);
  try {
    const fd = new FormData();
    fd.append("key", key);
    fd.append("file", file, file.name);
    const res = await postAudioUpload(fd, (loaded) => {
      sent = loaded;
      tick();
    });
    let payload = null;
    try {
      payload = res.text ? JSON.parse(res.text) : null;
    } catch {}
    if (res.status < 200 || res.status >= 300) {
      throw new Error((payload && payload.error) || `업로드 실패 (${res.status})`);
    }
    set("f-enclosure-url", payload.url);
    markDirty();
    // Immediately verify the public URL serves what we just pushed.
    clearInterval(timer);
    setAudioUploadStatus(`업로드 완료(${formatBytes(total)}) — 다운로드 확인 중…`);
    const check = await apiJSON("POST", "/audio/check", { url: payload.url, size: file.size });
    if (check.ok) {
      setAudioUploadStatus(`✅ 업로드 + 다운로드 확인 완료 (${key} · ${formatBytes(total)})`, "ok done");
    } else {
      setAudioUploadStatus(`업로드는 됐지만 확인 실패: ${check.error || "다운로드 불가"}`, "err");
    }
  } catch (err) {
    setAudioUploadStatus(err.message, "err");
  } finally {
    clearInterval(timer);
    state.audioUploading = false;
    els.audioUpload.disabled = !state.audioFile;
  }
}

els.audio.addEventListener("change", () => {
  const file = els.audio.files[0];
  els.audio.value = ""; // allow re-picking the same file
  analyzeAudio(file);
});
els.audioUpload.addEventListener("click", uploadAudio);
els.audioDropzone.addEventListener("dragover", (e) => {
  e.preventDefault();
  els.audioDropzone.classList.add("drag");
});
els.audioDropzone.addEventListener("dragleave", () => els.audioDropzone.classList.remove("drag"));
els.audioDropzone.addEventListener("drop", (e) => {
  e.preventDefault();
  els.audioDropzone.classList.remove("drag");
  if (e.dataTransfer.files[0]) analyzeAudio(e.dataTransfer.files[0]);
});

function formatDuration(seconds) {
  const total = Math.round(seconds);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, "0")}`;
}

// While composing a draft, derive the enclosure URL from the id (the mp3 is
// hosted at <id>.mp3) so the author doesn't retype it.
els.id.addEventListener("input", () => {
  if (state.mode !== "draft") return;
  const tmpl = (id) => `https://retrotech-episodes.outsider.dev/${id}.mp3`;
  const urlEl = $("f-enclosure-url");
  const isTemplate = /^https:\/\/retrotech-episodes\.outsider\.dev\/.*\.mp3$/.test(urlEl.value);
  if (urlEl.value === "" || isTemplate) {
    urlEl.value = els.id.value ? tmpl(els.id.value.trim()) : "";
  }
  recomposeBody(); // the references URL in description2 follows the slug
});

// Editing the music field recomposes description2 + the body's ## 배경음악.
$("f-music").addEventListener("input", recomposeBody);

// ---------- Assist (llm-gateway sidebar) ----------

const PROVIDER_LABELS = { claude: "Claude", codex: "Codex" };

// The model picker's "직접 선택" entry; every other entry is a gateway tier.
const DIRECT = "direct";

// The gateway's tiers and models, from GET /assist/models: {defaultTier,
// tiers: [{id, label, candidates}], models: [{provider, model, label,
// efforts, isNew}], problems}. The gateway owns this list, so nothing here
// names a model or an effort level.
let assistCatalog = null;

// The list is fetched again when the window comes back into view (focus or
// visibility), so a model the gateway learned about while the editor stayed
// open — a CLI update, a new version — shows up without a reload. At most once
// per ASSIST_REFRESH_MS; an unchanged list is not redrawn, so the pickers do
// not flicker. Runs by tier or family already follow new versions on their
// own: the gateway resolves them per request.
const ASSIST_REFRESH_MS = 30_000;
let assistCatalogJSON = "";
let assistLoadedAt = 0;
let assistLoading = null;

const ASSIST_TRACE_KEY = "editor:assist-traces";

function lsGet(key) {
  try {
    return localStorage.getItem(key) || "";
  } catch {
    return "";
  }
}
function lsSet(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {}
}

const modelKey = (m) => `${m.provider}:${m.model}`;

// loadAssistModels fetches the list (one request at a time) and redraws the
// pickers when it changed. Choices are restored from localStorage, where every
// change is saved, so a redraw keeps the current pick when it is still offered.
function loadAssistModels() {
  assistLoading ??= fetchAssistModels().finally(() => (assistLoading = null));
  return assistLoading;
}

async function fetchAssistModels() {
  let catalog;
  try {
    catalog = await apiJSON("GET", "/assist/models");
  } catch (err) {
    assistCatalog = null;
    assistCatalogJSON = "";
    assistLoadedAt = Date.now();
    fillSelect(els.assistTier, [{ value: "", label: "llm-gateway에 연결하지 못했습니다" }], "");
    els.assistTuning.hidden = true;
    setAssistHint(err.message, "err");
    return false;
  }
  assistLoadedAt = Date.now();
  const json = JSON.stringify(catalog);
  if (json === assistCatalogJSON) return true;
  assistCatalog = catalog;
  assistCatalogJSON = json;
  renderTraces();
  const { tiers, models, defaultTier } = assistCatalog;
  const tierOptions = tiers.map((t) => ({ value: t.id, label: `${t.label} · ${t.candidates[0] || "쓸 수 없음"}` }));
  tierOptions.push({ value: DIRECT, label: "직접 선택" });
  if (!fillSelect(els.assistTier, tierOptions, lsGet("editor:assist-tier"))) {
    fillSelect(els.assistTier, tierOptions, defaultTier);
  }
  fillSelect(
    els.assistModel,
    models.map((m) => ({
      value: modelKey(m),
      label: `${PROVIDER_LABELS[m.provider] || m.provider} · ${m.label}${m.isNew ? " · 새 모델" : ""}`,
    })),
    lsGet("editor:assist-model"),
  );
  renderEfforts();
  return true;
}

function refreshAssistModels() {
  if (document.visibilityState !== "visible" || Date.now() - assistLoadedAt < ASSIST_REFRESH_MS) return;
  loadAssistModels();
}

// ensureAssistModels retries the list before a run when it failed to load, so
// a gateway started after the editor works without reloading the window.
async function ensureAssistModels() {
  return assistCatalog !== null || (await loadAssistModels());
}

// renderEfforts lists the levels the chosen model accepts (they differ: Luna
// stops at max, Sol goes to ultra), keeping the saved level when the model
// takes it and otherwise preferring high, the gateway's default.
function renderEfforts() {
  const chosen = (assistCatalog?.models || []).find((m) => modelKey(m) === els.assistModel.value);
  const options = (chosen?.efforts || []).map((e) => ({ value: e, label: e }));
  if (!fillSelect(els.assistEffort, options, lsGet("editor:assist-effort"))) {
    fillSelect(els.assistEffort, options, "high");
  }
  showAssistPick();
}

// showAssistPick shows the model/effort row only for "직접 선택", and under the
// picker the models a tier tries on this Mac, in fallback order.
function showAssistPick() {
  els.assistTuning.hidden = els.assistTier.value !== DIRECT;
  els.assistEffortKnob.hidden = els.assistEffort.options.length === 0;
  const tier = (assistCatalog?.tiers || []).find((t) => t.id === els.assistTier.value);
  const lines = [];
  if (tier) lines.push(tier.candidates.length ? tier.candidates.join(" → ") : "이 등급의 모델을 이 Mac에서 쓸 수 없습니다.");
  for (const p of assistCatalog?.problems || []) lines.push(p);
  setAssistHint(lines.join(" · "));
}

function setAssistHint(message, kind) {
  els.assistTierHint.textContent = message || "";
  els.assistTierHint.className = "assist-hint" + (kind ? " " + kind : "");
}

// assistChoice is the request's model pick: the tier, or the chosen model and
// effort with the provider it belongs to.
function assistChoice() {
  if (els.assistTier.value !== DIRECT) return { tier: els.assistTier.value };
  const [provider, model] = els.assistModel.value.split(":");
  return { provider, model, effort: els.assistEffort.value };
}

// fillSelect renders options and selects saved if it is on offer, else the
// first entry. It reports whether saved was found.
function fillSelect(select, options, saved) {
  select.replaceChildren();
  for (const { value, label } of options) {
    const opt = document.createElement("option");
    opt.value = value;
    opt.textContent = label;
    select.appendChild(opt);
  }
  const found = options.some((o) => o.value === saved);
  if (found) select.value = saved;
  else select.selectedIndex = 0;
  return found;
}

function setAssistStatus(message, kind) {
  els.assistStatus.textContent = message || "";
  els.assistStatus.className = "assist-status" + (kind ? " " + kind : "");
}

async function runAssist() {
  const prompt = els.assistPrompt.value.trim();
  if (!prompt) {
    setAssistStatus("프롬프트를 입력하세요.", "err");
    els.assistPrompt.focus();
    return;
  }
  setAssistStatus("실행 중…");
  els.assistOutput.textContent = "";
  els.assistRun.disabled = true;
  try {
    if (!(await ensureAssistModels())) {
      setAssistStatus("llm-gateway에 연결하지 못했습니다.", "err");
      return;
    }
    const res = await apiJSON("POST", "/assist/run", { ...assistChoice(), prompt });
    els.assistOutput.textContent = res.output || "(빈 응답)";
    setAssistStatus("완료", "ok");
    if (res.meta) addTrace(res.meta);
  } catch (err) {
    setAssistStatus(err.message, "err");
  } finally {
    els.assistRun.disabled = false;
  }
}

function readTraces() {
  try {
    return JSON.parse(lsGet(ASSIST_TRACE_KEY) || "[]");
  } catch {
    return [];
  }
}

// addTrace records one LLM call (what answered: provider / model / effort,
// the tier it was asked by, time), keeping only the most recent 3, persisted
// across reloads.
function addTrace(meta) {
  const traces = [meta, ...readTraces()].slice(0, 3);
  lsSet(ASSIST_TRACE_KEY, JSON.stringify(traces));
  renderTraces();
}

function renderTraces() {
  els.assistTraces.replaceChildren();
  for (const m of readTraces().slice(0, 3)) {
    const li = document.createElement("li");
    const prov = document.createElement("span");
    prov.className = "trace-provider";
    prov.textContent = PROVIDER_LABELS[m.provider] || m.provider || "?";
    li.append(prov);
    const rest = [];
    if (m.model) rest.push(m.model);
    if (m.effort) rest.push(m.effort);
    if (m.tier) rest.push((assistCatalog?.tiers || []).find((t) => t.id === m.tier)?.label || m.tier);
    if (m.durationMs) rest.push(`${(m.durationMs / 1000).toFixed(1)}s`);
    if (rest.length) li.append(" · " + rest.join(" · "));
    els.assistTraces.appendChild(li);
  }
}

function setImportStatus(message, kind) {
  els.assistImportStatus.textContent = message || "";
  els.assistImportStatus.className = "assist-status" + (kind ? " " + kind : "");
}

// importScript sends a dropped markdown script through llm-gateway with the
// chosen tier or model, which extracts the title / id / intro summary and
// titles the script's links as references; the result opens a fresh draft.
async function importScript(file) {
  if (!file) return;
  // One import at a time: a stray duplicate trigger (or an impatient re-drop
  // while a minutes-long analysis runs) must not start a second run.
  if (state.importing) {
    setImportStatus("이미 분석이 진행 중입니다 — 끝날 때까지 기다려 주세요.", "err");
    return;
  }
  let text;
  try {
    text = await file.text();
  } catch {
    setImportStatus("파일을 읽지 못했습니다.", "err");
    return;
  }
  if (!text.trim()) {
    setImportStatus("빈 파일입니다.", "err");
    return;
  }
  state.importing = true;
  // A long transcript can take minutes (the model titles every link), so show
  // elapsed time while waiting — otherwise the UI looks frozen.
  const startedAt = Date.now();
  const tick = () => {
    const s = Math.floor((Date.now() - startedAt) / 1000);
    const elapsed = s >= 60 ? `${Math.floor(s / 60)}분 ${s % 60}초` : `${s}초`;
    setImportStatus(`분석 중… (${file.name}, ${elapsed})`);
  };
  tick();
  const timer = setInterval(tick, 1000);
  try {
    if (!(await ensureAssistModels())) {
      setImportStatus("llm-gateway에 연결하지 못했습니다.", "err");
      return;
    }
    const res = await apiJSON("POST", "/assist/analyze", { ...assistChoice(), script: text });
    await applyScriptMeta(res);
    if (res.meta) addTrace(res.meta);
    setImportStatus("완료 — 왼쪽에 새 초안을 채웠습니다.", "ok");
  } catch (err) {
    setImportStatus(err.message, "err");
  } finally {
    clearInterval(timer);
    state.importing = false;
  }
}

// applyScriptMeta opens a draft — reusing the existing draft for the same
// episode id, else a fresh one — and fills the extracted title / id, the
// summary as the intro (the description is derived from it on save), and the
// script's links as reference rows (titled server-side per the house naming
// rules), then auto-saves it.
async function applyScriptMeta(res) {
  await newDraft(res.id || "");
  if (res.title) set("f-title", res.title);
  if (res.id) {
    set("f-id", res.id);
    els.id.dispatchEvent(new Event("input", { bubbles: true })); // derive enclosure URL
  }
  if (res.description) set("f-intro", res.description);
  if (Array.isArray(res.references) && res.references.length) {
    renderRefs(res.references.map((r) => ({ text: r.title || r.url, url: r.url, indent: 0 })));
  }
  els.formTitle.textContent = (res.title || "").trim() || "새 초안";
  flushDraftSave();
}

// ---------- Wire up ----------

els.assistRun.addEventListener("click", runAssist);
els.assistDebug.addEventListener("change", () => {
  els.assistChat.hidden = !els.assistDebug.checked;
});
els.assistTier.addEventListener("change", () => {
  lsSet("editor:assist-tier", els.assistTier.value);
  showAssistPick();
});
els.assistModel.addEventListener("change", () => {
  lsSet("editor:assist-model", els.assistModel.value);
  renderEfforts();
});
els.assistEffort.addEventListener("change", () => {
  lsSet("editor:assist-effort", els.assistEffort.value);
});
els.assistPrompt.addEventListener("keydown", (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
    e.preventDefault();
    runAssist();
  }
});
els.assistScript.addEventListener("change", () => {
  const file = els.assistScript.files[0];
  els.assistScript.value = ""; // allow re-importing the same file
  importScript(file);
});
els.assistDropzone.addEventListener("dragover", (e) => {
  e.preventDefault();
  els.assistDropzone.classList.add("drag");
});
els.assistDropzone.addEventListener("dragleave", () => els.assistDropzone.classList.remove("drag"));
els.assistDropzone.addEventListener("drop", (e) => {
  e.preventDefault();
  els.assistDropzone.classList.remove("drag");
  if (e.dataTransfer.files[0]) importScript(e.dataTransfer.files[0]);
});

// A file dropped outside a dropzone must not navigate the window to the file.
window.addEventListener("dragover", (e) => e.preventDefault());
window.addEventListener("drop", (e) => e.preventDefault());

$("btn-new").addEventListener("click", () => newDraft());
$("btn-add-ref").addEventListener("click", () => {
  addRefRow();
  markDirty();
});
$("btn-preview").addEventListener("click", preview);
$("btn-publish").addEventListener("click", publishDraft);
$("btn-close-preview").addEventListener("click", () => (els.preview.hidden = true));
els.form.addEventListener("submit", save);
els.form.addEventListener("input", markDirty);
els.form.addEventListener("change", markDirty);
els.filter.addEventListener("input", renderEpisodes);

loadAll().catch((err) => setStatus(err.message, "err"));
renderTraces();
loadAssistModels();
window.addEventListener("focus", refreshAssistModels);
document.addEventListener("visibilitychange", refreshAssistModels);
