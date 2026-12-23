// The editing session: which item the form holds, what it looked like when it
// was last saved, and what has to happen before another item takes its place.
// Drafts save themselves, so leaving one saves it first. A published episode is
// saved only by hand, so leaving one with changes asks first. Nothing typed into
// the form may be dropped without one or the other.
//
// No DOM here: app.js passes in how to read the form, store a draft and ask.
// That is also what lets node --test run it (../jstest/edit-session.test.mjs).

// newEditSession takes:
//   read()               the form as it would be sent to the server
//   saveDraft(key, form) stores a draft; rejects when it could not
//   confirmLeave(mode)   asks whether to give up unsaved changes
//   onState(state, err)  "editing" | "saving" | "saved" | "failed", for drafts
export function newEditSession({ read, saveDraft, confirmLeave, onState = () => {}, delayMs = 700 }) {
  let item = null; // { mode: "draft" | "episode", key }, null when nothing is open
  let baseline = ""; // the form as last loaded or saved
  let timer = null; // the pending auto-save
  let saving = null; // the draft save in flight

  const unsaved = () => item !== null && JSON.stringify(read()) !== baseline;

  function save() {
    const saved = item;
    const form = read();
    onState("saving");
    return saveDraft(saved.key, form)
      .then(
        () => {
          if (item === saved) baseline = JSON.stringify(form);
          return true;
        },
        (err) => {
          if (item === saved) onState("failed", err);
          return false;
        },
      )
      .finally(() => (saving = null));
  }

  // flush saves the open draft now and reports whether nothing is left to save.
  // It repeats, because more may be typed while a save is on its way.
  async function flush() {
    clearTimeout(timer);
    while (item?.mode === "draft" && unsaved()) {
      if (!(await (saving ??= save()))) return false;
    }
    if (item?.mode === "draft") onState("saved");
    return !unsaved();
  }

  return {
    unsaved,
    flush,

    // opened starts over with the item the form has just been filled with.
    opened(mode, key) {
      clearTimeout(timer);
      item = { mode, key };
      baseline = JSON.stringify(read());
    },

    // closed ends the session: the item was published, deleted or put away.
    closed() {
      clearTimeout(timer);
      item = null;
    },

    // markSaved records what was just saved by hand. It takes the form that was
    // sent, so anything typed since then still counts as unsaved.
    markSaved(form) {
      baseline = JSON.stringify(form);
    },

    // edited schedules a draft's auto-save after a change to the form.
    edited() {
      if (item?.mode !== "draft") return;
      onState("editing");
      clearTimeout(timer);
      timer = setTimeout(flush, delayMs);
    },

    // leave reports whether another item may take the form's place.
    async leave() {
      return (await flush()) || confirmLeave(item.mode);
    },
  };
}
