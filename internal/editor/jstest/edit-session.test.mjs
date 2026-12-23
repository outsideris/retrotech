// Tests for the editing session (../assets/edit-session.mjs). They live outside
// assets/ because everything in there is embedded in the editor binary.
import assert from "node:assert/strict";
import { beforeEach, mock, test } from "node:test";

import { newEditSession } from "../assets/edit-session.mjs";

// setup stands in for app.js: `form` is what is typed in the form, `stored` what
// the server has. Every save waits until the test lets it finish.
function setup({ stay = false } = {}) {
  const t = { form: { text: "" }, stored: {}, saves: [], asked: [], states: [] };
  t.session = newEditSession({
    read: () => ({ ...t.form }),
    saveDraft: (key, form) =>
      new Promise((resolve, reject) => {
        t.saves.push({
          key,
          form,
          ok() {
            t.stored[key] = form.text;
            resolve();
          },
          fail: (message) => reject(new Error(message)),
        });
      }),
    confirmLeave: (mode) => {
      t.asked.push(mode);
      return !stay;
    },
    onState: (name, err) => t.states.push(err ? `${name}: ${err.message}` : name),
  });
  t.open = (mode, key, text) => {
    t.form = { text };
    t.session.opened(mode, key);
  };
  t.type = (text) => {
    t.form = { text };
    t.session.edited();
  };
  return t;
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

beforeEach(() => {
  mock.timers.reset();
  mock.timers.enable({ apis: ["setTimeout"] });
});

test("a draft saves itself once typing pauses", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("a");
  mock.timers.tick(500);
  t.type("ab");
  mock.timers.tick(500);
  assert.equal(t.saves.length, 0, "saved while still typing");
  mock.timers.tick(200);
  assert.deepEqual(t.saves[0].form, { text: "ab" });
  t.saves[0].ok();
  await settle();
  assert.equal(t.session.unsaved(), false);
  assert.deepEqual(t.states, ["editing", "editing", "saving", "saved"]);
});

test("leaving a draft before the auto-save has run saves it first", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("typed just now");
  let left = null;
  t.session.leave().then((ok) => (left = ok));
  await settle();
  assert.equal(t.saves.length, 1);
  assert.equal(left, null, "left before the save was done");
  t.saves[0].ok();
  await settle();
  assert.equal(left, true);
  assert.deepEqual(t.stored, { d1: "typed just now" });
  assert.deepEqual(t.asked, []);
});

test("what is typed while a save is on its way is saved too", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("one");
  const left = t.session.leave();
  t.type("one two");
  t.saves[0].ok();
  await settle();
  assert.equal(t.saves.length, 2);
  t.saves[1].ok();
  assert.equal(await left, true);
  assert.deepEqual(t.stored, { d1: "one two" });
});

test("two flushes at once share one save", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("a");
  const both = Promise.all([t.session.flush(), t.session.flush()]);
  await settle();
  assert.equal(t.saves.length, 1);
  t.saves[0].ok();
  assert.deepEqual(await both, [true, true]);
});

test("a draft that cannot be saved is not left without asking", async () => {
  const t = setup({ stay: true });
  t.open("draft", "d1", "");
  t.type("a");
  const left = t.session.leave();
  t.saves[0].fail("disk full");
  assert.equal(await left, false);
  assert.deepEqual(t.asked, ["draft"]);
  assert.equal(t.states.at(-1), "failed: disk full");
  assert.equal(t.session.unsaved(), true, "the text still counts as unsaved");

  // Saving again works once the cause is gone.
  const saved = t.session.flush();
  t.saves[1].ok();
  assert.equal(await saved, true);
  assert.deepEqual(t.stored, { d1: "a" });
});

test("a published episode is never saved by itself, only asked about", async () => {
  const stay = setup({ stay: true });
  stay.open("episode", "2i", "old");
  assert.equal(await stay.session.leave(), true, "nothing changed, nothing to ask");
  assert.deepEqual(stay.asked, []);
  stay.type("new");
  mock.timers.tick(10_000);
  assert.equal(await stay.session.leave(), false);
  assert.deepEqual(stay.asked, ["episode"]);
  assert.equal(stay.session.unsaved(), true);

  const go = setup();
  go.open("episode", "2i", "old");
  go.type("new");
  assert.equal(await go.session.leave(), true);
  assert.equal(go.saves.length + stay.saves.length, 0);
});

test("a change that is undone is not unsaved", () => {
  const t = setup();
  t.open("episode", "2i", "old");
  t.type("new");
  t.type("old");
  assert.equal(t.session.unsaved(), false);
});

test("saving an episode by hand covers what was sent, not what came after", () => {
  const t = setup();
  t.open("episode", "2i", "old");
  t.type("new");
  const sent = { text: "new" };
  t.type("newer"); // typed before the server answered
  t.session.markSaved(sent);
  assert.equal(t.session.unsaved(), true);
  t.type("new");
  assert.equal(t.session.unsaved(), false);
});

test("the auto-save of one draft never fires on the next item", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("a");
  const left = t.session.leave();
  t.saves[0].ok();
  await left;
  t.open("draft", "d2", "other");
  mock.timers.tick(10_000);
  assert.equal(t.saves.length, 1);
  assert.deepEqual(t.stored, { d1: "a" });
});

test("a closed item has nothing left to save", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("a");
  t.session.closed(); // published or deleted
  mock.timers.tick(10_000);
  assert.equal(t.session.unsaved(), false);
  assert.equal(await t.session.leave(), true);
  assert.equal(t.saves.length, 0);
});

test("deleting a draft while it is being saved reports no error", async () => {
  const t = setup();
  t.open("draft", "d1", "");
  t.type("a");
  mock.timers.tick(700);
  t.session.closed();
  t.saves[0].fail("not found");
  await settle();
  assert.deepEqual(t.states, ["editing", "saving"]);
});
