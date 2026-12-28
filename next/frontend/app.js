"use strict";
const $ = id => document.getElementById(id);
const api = window.go.main.App;
let input = "", output = "", dictionary = "", busy = false;
function report(message) {
  $("status").textContent = message;
  $("log").textContent += message + "\n";
}
function selectInput(file) {
  if (!file || busy) return;
  if (!/\.pptx$/i.test(file)) return report("PPTX を選択してください");
  input = file;
  $("pick").textContent = file.split(/[\\/]/).pop();
  output = file.replace(/\.pptx$/i, ".mp4");
  $("save").title = $("save").textContent = output;
}
async function load() {
  const list = $("voice"), previous = list.value;
  list.replaceChildren();
  try {
    for (const speaker of await api.Speakers()) {
      for (const style of speaker.styles) {
        if (!style.type || style.type === "talk" || style.type === "streaming_talk")
          list.add(new Option(speaker.name + "（" + style.name + "）",style.id));
      }
    }
    if (previous) list.value = previous;
    else if (list.querySelector('[value="3"]')) list.value = "3";
    report(list.value ? list.selectedOptions[0].text + " を選択中" : "話者を選択してください（" + list.length + "件）");
  } catch { report("VOICEVOX を起動し、再読込してください"); }
}
$("reload").onclick = load;
$("pick").onclick = async () => selectInput(await api.Choose("pptx"));
$("speed").oninput = e => $("rate").value = Number(e.target.value).toFixed(2) + " 倍";
$("save").onclick = async () => {
  const file = await api.Choose("mp4");
  if (file) $("save").title = $("save").textContent = output = /\.mp4$/i.test(file) ? file : file + ".mp4";
};
$("dict").onclick = async () => {
  const file = await api.Choose("json");
  if (file) $("dict").textContent = dictionary = file;
};
$("clear").onclick = () => { dictionary = ""; $("dict").textContent = "JSON を選択"; };
$("create").onclick = async () => {
  if (busy) return api.Cancel();
  if (!input || !$("voice").value) return report("PPTX と話者を選択してください");
  busy = $("settings").disabled = true;
  $("create").textContent = "中止";
  $("log").textContent = "";
  try {
    await api.Create({Input:input, Output:output, Dictionary:dictionary, Style:+$("voice").value,
      Width:+$("width").value, Speed:+$("speed").value, Skip:$("empty").selectedIndex === 1, Overwrite:$("overwrite").checked});
    report("保存しました　" + output);
  } catch (error) { report(String(error)); }
  finally { busy = $("settings").disabled = false; $("create").textContent = "動画を作成"; }
};
window.runtime.EventsOn("progress",report);
window.runtime.OnFileDrop((x,y,files) => selectInput(files[0]),false);
load();
