"use strict";

const $ = id => document.getElementById(id);
const form = $("form");
const examples = window.FillcheckExamples;
const titles = {
  eventprice: ["По цене события", "Заявка исполняется целиком при касании цены. Модель не учитывает очередь и доступный объём."],
  slippage: ["С проскальзыванием", "Условия те же, что у модели по цене события. Цена сдвигается против стратегии на заданное число тиков."],
  levelvolume: ["По объёму уровня", "Исполнение ограничено объёмом сделки или видимой глубиной стакана. Очередь перед заявкой не учитывается."],
  tradequeue: ["Очередь по сделкам", "Заявка ждёт, пока сделки поглотят стоящий впереди объём. Снятие чужой заявки не двигает очередь."],
  l3queue: ["Очередь L3", "Модель восстанавливает очередь по идентификаторам заявок и учитывает отмены. Все отклонения в отчёте рассчитаны относительно этой модели."]
};
const measures = {pnl:"Прибыль и убыток", trades:"Число исполнений", max_drawdown:"Максимальная просадка"};
let catalog, current, busy = false, metric = "pnl", unit = "abs";

function el(tag, text, cls) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (cls) node.className = cls;
  return node;
}
function num(value, places = 0, plus = false) {
  return value.toLocaleString("ru-RU", {
    minimumFractionDigits:places, maximumFractionDigits:places, signDisplay:plus ? "exceptZero" : "auto"
  }).replace("-", "−");
}
function formatted(value, key, precise = true, plus = false) {
  if (key === "trades") return num(value, 0, plus);
  return num(value / 10000, precise ? 4 : 2, plus);
}
function deltaText(row, key, mode = unit) {
  if (row.is_baseline) return "База";
  const delta = row.deviation_from_baseline[key];
  if (mode === "rel") return delta.rel == null ? "н/д" : num(delta.rel * 100, 2, true) + "%";
  return formatted(delta.abs, key, true, true);
}
function dataLabel(run) {
  const date = run.date ? run.date.split("-").reverse().join(".") : "";
  return [run.instrument === "SYNTH" ? "Синтетика" : run.instrument, date, run.strategy.name,
    run.window.start + " – " + run.window.end].filter(Boolean).join("  ·  ");
}
function card(label, value, note) {
  const item = el("article", undefined, "card");
  item.append(el("h2", label), el("b", value), el("p", note));
  return item;
}
function render(result) {
  current = result;
  const rows = result.report.models;
  const base = rows.find(row => row.is_baseline);
  const first = rows.find(row => row.model === "eventprice");
  const ref = base.metrics;
  $("subtitle").textContent = dataLabel(result);
  $("cards").replaceChildren(
    card("PnL по L3", formatted(ref.pnl, "pnl", false) + " $", "Эталонная модель"),
    card("PnL по цене события", formatted(first.metrics.pnl, "pnl", false) + " $", "Без учёта очереди"),
    card("Разница с L3", formatted(first.deviation_from_baseline.pnl.abs, "pnl", false, true) + " $",
      "По цене события · " + deltaText(first, "pnl", "rel")),
    card("Сделки по L3", num(ref.trades), "Просадка " + formatted(ref.max_drawdown, "max_drawdown", false) + " $")
  );
  $("corrections").textContent = "Коррекций уровней стакана: " + num(result.report.data_corrections);
  const params = result.strategy.params || {};
  $("settings").textContent = [
    result.levels && result.levels + " ур. стакана",
    params.size && "Заявка " + params.size,
    params.max_position && "Лимит " + params.max_position,
    params.imbalance_pct && "Дисбаланс " + params.imbalance_pct + "%",
    params.cooldown && "Пауза " + params.cooldown,
    "Комиссия " + num(Number(result.fee), 4) + " $/акцию",
    "Проскальзывание, тиков: " + result.slippage
  ].filter(Boolean).join("  ·  ");
  $("identity").textContent = "Тест " + result.id + "  ·  Движок " + result.version;
  $("results").hidden = false;
  $("save").disabled = false;
  drawBars();
  drawTable();
}
function drawBars() {
  const difference = $("delta").checked;
  const rows = current.report.models;
  const values = rows.map(r => difference ? (r.deviation_from_baseline?.[metric].abs ?? 0) : r.metrics[metric]);
  const min = Math.min(0,...values);
  const range = Math.max(0,...values) - min || 1;
  const origin = -100 * min / range;
  $("chartTitle").textContent = measures[metric] + (metric === "trades" ? "" : ", $");
  $("caption").textContent = difference ? "Разница с эталоном L3 по каждой модели" : "Сравнение пяти моделей исполнения";
  $("bars").replaceChildren(...rows.map((row,i) => {
    const value = values[i];
    const line = el("button",undefined,"barRow" + (row.is_baseline ? " base" : ""));
    const track = el("span",undefined,"track");
    const zero = el("em");
    zero.style.left = origin + "%";
    track.append(zero);
    if (value !== 0) {
      const bar = el("i");
      bar.style.left = 100 * (Math.min(0,value) - min) / range + "%";
      bar.style.width = 100 * Math.abs(value) / range + "%";
      track.append(bar);
    }
    line.append(el("span", titles[row.model][0]), track, el("span",formatted(value,metric,false,difference)));
    line.onclick = () => showDetail(row);
    return line;
  }));
}
function drawTable() {
  $("rows").replaceChildren(...current.report.models.map(row => {
    const tr = el("tr", undefined, row.is_baseline ? "base" : "");
    const label = el("td");
    const btn = el("button", titles[row.model][0] + "  ›");
    btn.onclick = () => showDetail(row);
    label.append(btn);
    tr.append(label);
    for (const key of Object.keys(measures)) tr.append(el("td",formatted(row.metrics[key],key)), el("td",deltaText(row,key)));
    return tr;
  }));
}
function openDialog(title, withForm = false) {
  $("dialogTitle").textContent = title;
  $("list").replaceChildren();
  $("detail").replaceChildren();
  form.hidden = !withForm;
  $("formError").textContent = "";
  $("modal").showModal();
}
function showDetail(row) {
  const [name, description] = titles[row.model];
  openDialog(name);
  const info = $("detail");
  info.append(el("p",description));
  for (const [title,value] of [
    ["PnL, $",formatted(row.metrics.pnl,"pnl")],
    ["Заявок",num(row.orders)],["Исполнений",num(row.metrics.trades)],["Объём, акций",num(row.metrics.volume)],
    ["Комиссии, $",formatted(row.metrics.fees,"pnl")],["Конечная позиция",num(row.metrics.final_position)],
    ["Макс. просадка, $",formatted(row.metrics.max_drawdown,"max_drawdown")]
  ]) {
    const item = el("div");
    item.append(el("span",title),el("b",value));
    info.append(item);
  }
}
function notice(text = "", error = false) {
  $("notice").textContent = text;
  $("notice").hidden = !text;
  $("notice").className = error ? "error" : "";
}
async function request(path, data) {
  const options = data === undefined ? {} : {
    method:"POST", headers:{"X-Fillcheck":"1","Content-Type":"application/json"}, body: JSON.stringify(data)
  };
  const resp = await fetch("/api/" + path, options);
  if (!resp.ok) throw new Error(await resp.text());
  return resp.json();
}
async function task(label, action) {
  if (busy) return;
  busy = true;
  const submit = form.querySelector("button");
  const controls = [submit,$("launch"),$("history"),$("replay")];
  controls.forEach(b => b.disabled = true);
  const original = submit.textContent;
  if ($("modal").open) submit.textContent = label;
  $("formError").textContent = "";
  notice(label);
  try {
    const message = await action();
    notice(message);
  } catch (error) {
    if ($("modal").open) {
      $("formError").textContent = error.message;
      notice();
    } else notice(error.message,true);
  } finally {
    busy = false;
    controls.forEach(b => b.disabled = false);
    submit.textContent = original;
  }
}
async function refresh() {
  catalog = examples || await request("catalog");
  catalog.runs = catalog.runs.filter(run => run.report?.models?.length === 5 &&
    Object.keys(titles).every(model => run.report.models.some(row => row.model === model)) &&
    run.report.models.some(row => row.is_baseline));
}
function historyList() {
  openDialog(examples ? "Готовые тесты" : "История тестов");
  if (!catalog.runs.length) $("list").append(el("p","Пока нет сохранённых результатов."));
  for (const run of catalog.runs) {
    const btn = el("button",dataLabel(run),run.id === current?.id ? "current" : "");
    const base = run.report.models.find(row => row.is_baseline);
    btn.append(el("small","L3  " + formatted(base.metrics.pnl,"pnl",false) + " $   ·   " + run.id));
    btn.onclick = () => { render(run); $("modal").close(); notice(); window.scrollTo(0,0); };
    $("list").append(btn);
  }
}
$("history").onclick = () => task("Загружаем историю…",async () => {await refresh();historyList();});
$("launch").onclick = () => task("Проверяем источники…", async () => {
  await refresh();
  openDialog("Новый тест", true);
  const select = form.elements.source;
  const prior = select.value;
  select.replaceChildren(...catalog.sources.map(src => new Option(src.id === "demo" ?
    "Синтетика · 30 мин · 10 уровней" : src.id, src.id)));
  if (catalog.sources.some(src => src.id === prior)) select.value = prior;
});
$("close").onclick = () => $("modal").close();
function clock(value) {return value.length === 5 ? value + ":00" : value;}
form.onsubmit = event => {
  event.preventDefault();
  const data = Object.fromEntries(new FormData(form));
  task("Рассчитываем пять моделей…", async () => {
    if (data.start && data.end && clock(data.start) >= clock(data.end)) throw new Error("Начало периода должно быть раньше окончания.");
    const result = await request("run",{
      strategy:data.strategy, source:data.source, size:Number(data.size), limit:Number(data.limit),
      fee:data.fee, slippage:Number(data.slippage), period:{start:clock(data.start),end:clock(data.end)}
    });
    render(result);
    $("modal").close();
    window.scrollTo(0,0);
    return "Тест сохранён. Результаты всех пяти моделей доступны в истории.";
  });
};
$("replay").onclick = () => task("Повторяем расчёт…", async () => {
  const reply = await request("replay/" + current.id,{});
  if (!reply.identical) throw new Error("Повтор дал другие результаты");
  window.scrollTo(0,0);
  return "Повтор подтверждён. Результаты совпали побайтно.";
});
$("save").onclick = () => {
  const link = el("a");
  link.href = URL.createObjectURL(new Blob([JSON.stringify(current,null,2)],{type:"application/json"}));
  link.download = "fillcheck-" + current.id + ".json";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href),1000);
};
function group(id, action) {
  const buttons = $(id).querySelectorAll("button");
  for (const b of buttons) b.onclick = () => {
    buttons.forEach(other => other.setAttribute("aria-pressed", String(b === other)));
    action(b.dataset);
  };
}
group("metrics", data => {metric=data.metric; drawBars();});
group("units", data => {unit=data.unit; drawTable();});
$("delta").onchange = drawBars;
if (examples) {
  $("mode").textContent = "Сохранённые результаты";
  $("launch").hidden = $("replay").hidden = true;
  $("history").textContent = "Выбрать тест";
  $("history").className = "primary";
}
task("Готовим отчёт…", async () => {
  await refresh();
  $("build").textContent = catalog.version;
  if (catalog.runs.length) { render(catalog.runs[0]); return; }
  notice("Первый запуск. Рассчитываем пример за 30 минут на синтетических данных…");
  render(await request("run",{source:"demo",strategy:"maker",size:100,limit:500,fee:"0.0000",slippage:1}));
});
