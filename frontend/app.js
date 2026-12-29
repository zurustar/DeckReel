"use strict";
const $ = id => document.getElementById(id);
const api = window.go.app.App;
let input = "", output = "", dictionary = "", busy = false;
function report(message) {
  $("status").textContent = message;
  const log = $("log");
  log.textContent += message + "\n";
  log.scrollTop = log.scrollHeight; // the log area keeps its size and scrolls
}
function selectOutput(path) {
  if (output !== path) $("overwrite").checked = false;
  output = path;
  $("save").title = $("save").textContent = output;
}
function selectInput(file) {
  if (!file || busy) return;
  if (!/\.pptx$/i.test(file)) return report("PPTX を選択してください");
  if (input !== file) $("overwrite").checked = false;
  input = file;
  $("pick").textContent = file.split(/[\\/]/).pop();
  selectOutput(file.replace(/\.pptx$/i, ".mp4"));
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
  const file = await api.ChooseOutput(output);
  if (file) selectOutput(/\.mp4$/i.test(file) ? file : file + ".mp4");
};
$("dict").onclick = async () => {
  const file = await api.Choose("json");
  if (file) $("dict").textContent = dictionary = file;
};
$("clear").onclick = () => { dictionary = ""; $("dict").textContent = "JSON を選択"; };
$("create").onclick = async () => {
  if (busy) return api.Cancel();
  if (!current) return $("updates").showModal();
  if (!input || !$("voice").value) return report("PPTX と話者を選択してください");
  busy = $("settings").disabled = true;
  $("create").textContent = "中止";
  $("log").textContent = "";
  try {
    const job = {Input:input, Output:output, Dictionary:dictionary, Style:+$("voice").value,
      Width:+$("width").value, Speed:+$("speed").value, Skip:$("empty").selectedIndex === 1, Overwrite:$("overwrite").checked};
    let credit;
    while ((credit = await api.Create(job))) {
      const dialog = $("credit");
      $("candidate").textContent = credit;
      $("copyCredit").textContent = "表記例をコピー";
      dialog.returnValue = "back";
      await new Promise(resolve => {
        dialog.addEventListener("close",resolve,{once:true});
        dialog.showModal();
      });
      if (dialog.returnValue !== "continue") return report("動画の作成を取りやめました");
      job.ConfirmedCredit = credit;
    }
    report("保存しました　" + output);
  } catch (error) { report(String(error)); }
  finally { busy = $("settings").disabled = false; $("create").textContent = "動画を作成"; }
};
window.runtime.EventsOn("progress",report);
window.runtime.OnFileDrop((x,y,files) => selectInput(files[0]),false);
load();
$("help").onclick = () => {
  $("copy").textContent = "例をコピー";
  $("guide").showModal();
};
async function copyText(button,source) {
  try {
    await window.runtime.ClipboardSetText($(source).textContent);
    $(button).textContent = "コピーしました";
  } catch { $(button).textContent = "手動でコピーしてください"; }
}
$("copy").onclick = () => copyText("copy","example");
$("copyCredit").onclick = () => copyText("copyCredit","candidate");
$("tools").onclick = () => $("updates").showModal();
let current = "", latest = "";
async function refresh(action) {
  $("check").disabled = true;
  $("install").hidden = true;
  $("result").textContent = {local:"読み込み中…",check:"配布版を確認中…",install:"ダウンロードと検証中…"}[action];
  try {
    const info = action === "install" ? await api.UpdateTools(latest) : await api.ToolInfo(action === "check");
    current = info.Current;
    latest = info.Latest;
    $("tools").textContent = !current ? "FFmpeg 未導入  ›" :
      "FFmpeg " + current + (info.Available ? " ・更新あり" : "  ›");
    $("current").textContent = current ? "使用中のバージョン　" + current : "動画の作成には両ツールが必要です。";
    $("check").textContent = current ? "更新を確認" : "配布版を確認";
    $("install").textContent = current ? "更新する" : "インストール";
    $("result").textContent = !latest ?
      (current ? "更新は未確認です。" : "配布版を確認してインストールしてください。") :
      info.Available ? "バージョン " + latest + (current ? " に更新できます。" : " をインストールできます。") :
      action === "install" ? "インストールが完了しました。" : "新しい更新はありません。配布版 " + latest;
    $("install").hidden = !info.Available;
    if (!current && action === "local" && !$("updates").open) $("updates").showModal();
  } catch (error) {
    $("result").textContent = "確認またはインストールに失敗しました。\n" + error;
    if (!current) $("tools").textContent = "FFmpeg を確認  ›";
  } finally { $("check").disabled = false; }
}
$("check").onclick = () => refresh("check");
$("install").onclick = () => refresh("install");
refresh("local");
