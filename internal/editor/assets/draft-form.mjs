// What the editor fills in for the author, as plain functions on the form data
// (the EpisodeForm JSON the server sends and takes). No DOM here, so app.js can
// use them both on the open form and on a draft that is not open, and
// node --test can run them (../jstest/draft-form.test.mjs).

// ---- description2 / 배경음악 ----
// The frontmatter description2 and the body "## 배경음악" section are both
// derived from one "배경음악 라이센스" field plus the episode id, so the author
// edits the music credit once.

const REF_HOME_PREFIX = "레퍼런스는 홈페이지 참고:";

// musicOf pulls the background-music credit out of a form for display: the body
// "## 배경음악" section if present, else the part of description2 after the
// references line.
export function musicOf(form) {
  const section = (form.extra || "").match(/^##\s*배경음악\s*\n([\s\S]*)$/);
  if (section) return section[1].trim();
  const d2 = form.description2 || "";
  if (d2.startsWith(REF_HOME_PREFIX)) {
    const i = d2.indexOf("\n\n");
    if (i >= 0) return d2.slice(i + 2).trim();
  }
  return "";
}

// credits builds the two fields from the episode id and the credit. In the body
// the license code sits in its own paragraph, one blank line below the track
// and its link, so the section renders as two paragraphs on the site;
// description2 keeps one line per entry.
export function credits(id, music) {
  const extra = music ? `## 배경음악\n${music.replace(/\n+(License code:)/gi, "\n\n$1")}` : "";
  let description2 = "";
  if (id || music) {
    description2 = REF_HOME_PREFIX + (id ? `\nhttps://retrotech.outsider.dev/episodes/${id}` : "");
    if (music) description2 += "\n\n" + music.replace(/\n{2,}/g, "\n");
  }
  return { extra, description2 };
}

// enclosureURL derives the audio URL from the id (the mp3 is hosted at
// <id>.mp3) unless the author typed an address of their own.
export function enclosureURL(id, current) {
  if (current && !/^https:\/\/retrotech-episodes\.outsider\.dev\/.*\.mp3$/.test(current)) return current;
  return id ? `https://retrotech-episodes.outsider.dev/${id}.mp3` : "";
}

// ---- Script import ----

// applyScript returns a draft's form with a script analysis filled in: title,
// id (and what follows from it), the summary as the intro (the server derives
// the description from it) and the script's links as references. What the
// analysis did not find stays as it was.
export function applyScript(form, res) {
  const id = res.id || form.id || "";
  const out = {
    ...form,
    id,
    title: res.title || form.title,
    intro: res.description || form.intro,
    enclosureUrl: enclosureURL(id, form.enclosureUrl),
    ...credits(id, musicOf(form)),
  };
  if (res.references?.length) {
    out.references = res.references.map((r) => ({ text: r.title || r.url, url: r.url, indent: 0 }));
  }
  return out;
}

// saveScriptDraft stores an analysis as a draft and returns {slug, form}. The
// server picks the draft: the one that already carries the episode id, so
// importing a script again updates it, else a new one. The open form is not
// involved — a draft that could not be made or saved leaves it alone.
export async function saveScriptDraft(api, res) {
  const { slug, form } = await api("POST", "/drafts", res.id ? { id: res.id } : null);
  const saved = await api("PUT", `/drafts/${encodeURIComponent(slug)}`, applyScript(form, res));
  return { slug, form: saved };
}
