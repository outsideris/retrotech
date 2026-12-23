// Tests for the fields the editor fills in for the author and for turning a
// script analysis into a draft (../assets/draft-form.mjs).
import assert from "node:assert/strict";
import { test } from "node:test";

import { applyScript, credits, enclosureURL, musicOf, saveScriptDraft } from "../assets/draft-form.mjs";

const MUSIC = "Music from #Uppbeat (free for Creators!):\nhttps://uppbeat.io/t/zoo/x\nLicense code: ABC";
const HOME = "레퍼런스는 홈페이지 참고:\nhttps://retrotech.outsider.dev/episodes/2j";

test("the credit is written once and appears in both fields", () => {
  assert.deepEqual(credits("2j", MUSIC), {
    description2: `${HOME}\n\n${MUSIC}`,
    extra:
      "## 배경음악\nMusic from #Uppbeat (free for Creators!):\nhttps://uppbeat.io/t/zoo/x\n\nLicense code: ABC",
  });
  assert.deepEqual(credits("2j", ""), { description2: HOME, extra: "" });
  assert.deepEqual(credits("", ""), { description2: "", extra: "" });
});

test("the credit is read back from either field", () => {
  const { extra, description2 } = credits("2j", MUSIC);
  assert.equal(musicOf({ extra, description2: "" }).replace("\n\n", "\n"), MUSIC);
  assert.equal(musicOf({ extra: "", description2 }), MUSIC);
  assert.equal(musicOf({ extra: "", description2: HOME }), "");
  assert.equal(musicOf({}), "");
  // Reading and writing again changes nothing more.
  assert.deepEqual(credits("2j", musicOf({ extra })), { extra, description2 });
});

test("the audio URL follows the id unless the author typed another one", () => {
  const url = (id) => `https://retrotech-episodes.outsider.dev/${id}.mp3`;
  assert.equal(enclosureURL("2j", ""), url("2j"));
  assert.equal(enclosureURL("2jk", url("2j")), url("2jk"));
  assert.equal(enclosureURL("", url("2j")), "");
  assert.equal(enclosureURL("2j", "https://example.com/a.mp3"), "https://example.com/a.mp3");
});

// A new draft as POST /drafts returns it.
const EMPTY = {
  id: "", title: "", date: "2026/12/23", description: "", description2: "", feedDescription: "",
  enclosureUrl: "", enclosureSize: 0, duration: "", badges: { Apple: "" }, chapters: null,
  intro: "", references: null, extra: "", rawBody: "", structured: true,
};

test("an analysis fills a new draft", () => {
  const form = applyScript(EMPTY, {
    id: "2j",
    title: "2j. VCS: Git",
    description: "요약입니다.",
    references: [
      { url: "https://git-scm.com/", title: "Git" },
      { url: "https://example.com/untitled", title: "" },
    ],
  });
  assert.deepEqual(form, {
    ...EMPTY,
    id: "2j",
    title: "2j. VCS: Git",
    intro: "요약입니다.",
    description2: HOME,
    enclosureUrl: "https://retrotech-episodes.outsider.dev/2j.mp3",
    references: [
      { text: "Git", url: "https://git-scm.com/", indent: 0 },
      { text: "https://example.com/untitled", url: "https://example.com/untitled", indent: 0 },
    ],
  });
});

test("importing a script again keeps what the author added and it did not find", () => {
  const before = {
    ...EMPTY,
    id: "2j",
    title: "내가 고친 제목",
    intro: "내가 고친 도입부",
    ...credits("2j", MUSIC),
    enclosureUrl: "https://example.com/a.mp3",
    enclosureSize: 123,
    duration: "61:02",
    chapters: [{ start: "00:00", title: "인트로" }],
    references: [{ text: "Git", url: "https://git-scm.com/", indent: 1 }],
  };
  assert.deepEqual(applyScript(before, { id: "", title: "", description: "", references: [] }), before);
});

// fakeAPI answers like the server and records the calls.
function fakeAPI(answers) {
  const calls = [];
  const api = async (method, path, body) => {
    calls.push(`${method} ${path}`);
    const answer = answers[`${method} ${path}`];
    if (answer instanceof Error) throw answer;
    return answer(body);
  };
  return { api, calls };
}

test("an analysis is stored in the draft the server picks", async () => {
  let asked;
  const { api, calls } = fakeAPI({
    "POST /drafts": (body) => ((asked = body), { slug: "draft 1", form: EMPTY }),
    "PUT /drafts/draft%201": (form) => ({ ...form, description: "서버가 만든 설명\n" }),
  });
  const { slug, form } = await saveScriptDraft(api, { id: "2j", title: "2j. VCS: Git", description: "요약" });
  assert.deepEqual(asked, { id: "2j" }, "the id lets the server find an earlier draft");
  assert.deepEqual(calls, ["POST /drafts", "PUT /drafts/draft%201"]);
  assert.equal(slug, "draft 1");
  assert.equal(form.title, "2j. VCS: Git");
  assert.equal(form.description, "서버가 만든 설명\n", "the form is what the server stored");
});

test("a draft that cannot be made is an error and writes nothing", async () => {
  const { api, calls } = fakeAPI({ "POST /drafts": new Error("permission denied") });
  await assert.rejects(saveScriptDraft(api, { id: "2j", title: "2j. VCS: Git" }), /permission denied/);
  assert.deepEqual(calls, ["POST /drafts"]);
});
