// Optional UI regression test. Run with node --test tests/overwrite.cjs.
const test = require("node:test");
const assert = require("node:assert/strict");

test("overwrite permission stays with the selected destination", async () => {
  const controls = new Map();
  function get(id) {
    if (!controls.has(id)) controls.set(id, {checked:false, replaceChildren(){}});
    return controls.get(id);
  }
  let drop, selected, job;
  global.document = {getElementById:get};
  global.window = {
    runtime:{EventsOn(){}, OnFileDrop(fn){drop = fn;}},
    go:{main:{App:{
      Speakers:async () => [],
      ToolInfo:async () => ({Current:"9.1"}),
      Choose:async () => selected,
      ChooseOutput:async () => selected,
      Create:async value => {job = value;}
    }}}
  };
  require("../frontend/app.js");
  await new Promise(resolve => setImmediate(resolve));
  get("voice").value = "3";
  drop(0,0,["/test/A.pptx"]);
  get("overwrite").checked = true;
  drop(0,0,["/test/B.pptx"]);
  await get("create").onclick();
  assert.equal(job.Output, "/test/B.mp4");
  assert.equal(job.Overwrite, false);
  get("overwrite").checked = true;
  for (selected of ["", "/test/B.mp4"]) {
    await get("save").onclick();
    assert.equal(get("overwrite").checked, true);
  }
  selected = "/test/C.mp4";
  await get("save").onclick();
  await get("create").onclick();
  assert.equal(job.Output, selected);
  assert.equal(job.Overwrite, false);
  get("overwrite").checked = true;
  selected = "/test/D.pptx";
  await get("pick").onclick();
  assert.equal(get("overwrite").checked, false);
});
