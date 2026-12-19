"use strict";

const $ = id => document.getElementById(id);
const form = $("form");
const examples = window.FillcheckExamples;
const titles = {
  l3queue: ["Очередь L3", "Модель восстанавливает очередь по идентификаторам заявок и учитывает отмены. Все отклонения рассчитаны относительно этой модели.", "#bef576"],
  tradequeue: ["Очередь по сделкам", "Заявка ждёт, пока сделки поглотят стоящий впереди объём. Снятие чужой заявки не двигает очередь.", "#a78aff"],
  levelvolume: ["По объёму уровня", "Исполнение ограничено объёмом сделки или видимой глубиной стакана. Очередь перед заявкой не учитывается.", "#54c6fc"],
  eventprice: ["По цене события", "Заявка исполняется целиком при касании цены. Модель не учитывает очередь и доступный объём.", "#ffb262"],
  slippage: ["С проскальзыванием", "Условия те же, что у модели по цене события. Цена сдвигается против стратегии на заданное число тиков.", "#fa7294"]
};
const measures = {pnl:"Прибыль и убыток", trades:"Число исполнений", max_drawdown:"Максимальная просадка"};
const fmt = new Map();
let catalog, current, busy = false, metric = "pnl", unit = "abs";
const timeline = createTimeline($, titles, num);

function el(tag, text, cls) {
  const node=document.createElement(tag);
  if(text!==undefined) node.textContent=text;
  if(cls) node.className=cls;
  return node;
}
function num(value, places=0, plus=false) {
  const key=places+":"+plus;
  if(!fmt.has(key)) fmt.set(key,new Intl.NumberFormat("ru-RU",{
    minimumFractionDigits:places,maximumFractionDigits:places,signDisplay:plus?"exceptZero":"auto"
  }));
  return fmt.get(key).format(value).replace("-", "−");
}
function formatted(value,key,precise=true,plus=false) {
  return key==="trades"?num(value,0,plus):num(value/10000,precise?4:2,plus);
}
function deltaText(row,key,mode=unit) {
  if(row.is_baseline) return "База";
  const delta=row.deviation_from_baseline[key];
  if(mode==="rel") return delta.rel==null?"н/д":num(delta.rel*100,2,true)+"%";
  return formatted(delta.abs,key,true,true);
}
function clock(value) {return value.length===5?value+":00":value}
function period(run) {
  const {start,end}=run.window;
  const n=start.slice(0,8)===end.slice(0,8)?18:8;
  return start.slice(0,n)+" – "+end.slice(0,n);
}
function symbol(run) {return run.instrument==="SYNTH"?"Синтетика":run.instrument}
function strategy(run) {return run.strategy.name.charAt(0).toUpperCase()+run.strategy.name.slice(1)}
function date(run) {
  if(!run.date || !/^\d{4}-\d\d-\d\d$/.test(run.date)) return run.date || "Без даты";
  return new Date(run.date+"T12:00:00").toLocaleDateString("ru-RU",{year:"numeric",month:"long",day:"numeric"}).replace(/ г\.$/,"");
}
function card(label,value,note,series) {
  const node=el("article",undefined,"card");
  node.append(el("h3",label),el("b",num(value/10000,2,true)+" $",value>0?"positive":value<0?"negative":""),el("p",note));
  const spark=el("canvas");
  spark.dataset.spark=series;
  spark.setAttribute("aria-hidden","true");
  node.append(spark);
  return node;
}
function info(run) {
  const params=run.strategy.params||{};
  return [
    ["Инструмент",symbol(run)],["Дата",date(run)],["Период",period(run)],["Стратегия",strategy(run)],
    ["Уровни стакана",run.levels],["Размер заявки",params.size],["Лимит позиции",params.max_position],
    ["Порог дисбаланса",params.imbalance_pct&&params.imbalance_pct+"%"],["Пауза, событий",params.cooldown],
    ["Комиссия за акцию",num(+run.fee,4)+" $"],["Проскальзывание, тиков",String(run.slippage)],
    ["Тест",run.id],["Версия движка",run.version]
  ].filter(pair=>pair[1]);
}
function drawReport(result) {
  current=result;
  const rows=result.report.models;
  const ref=rows.find(r=>r.is_baseline).metrics;
  const first=rows.find(r=>r.model==="eventprice");
  const diff=first.deviation_from_baseline.pnl.abs;
  $("symbol").textContent=symbol(result);
  $("algo").textContent=strategy(result);
  $("day").textContent=date(result);
  $("window").textContent=period(result);
  document.title=symbol(result)+" · "+strategy(result)+" — Fillcheck";
  const fourth=card("Макс. просадка L3",0,"От пика до минимума","drop");
  fourth.querySelector("b").textContent=num(ref.max_drawdown/10000,2)+" $";
  $("cards").replaceChildren(
    card("PnL по L3",ref.pnl,"Исполнений · "+num(ref.trades),"l3queue"),
    card("PnL по цене события",first.metrics.pnl,"Исполнений · "+num(first.metrics.trades),"eventprice"),
    card("Разница с L3",diff,"По цене события · "+deltaText(first,"pnl","rel"),"difference"),
    fourth
  );
  $("corrections").textContent="Коррекций уровней стакана · "+num(result.report.data_corrections);
  $("settings").textContent=info(result).slice(4,-2).map(([k,v])=>k+" "+v).join("   ·   ");
  $("identity").textContent="Тест "+result.id;
  $("results").hidden=false;
  drawBars();
  drawTable();
}
async function render(result) {
  timeline.clear();
  drawReport(result);
  try{
    const curve=examples?result.curve:await request("curve/"+result.id,{});
    if(!curve) throw new Error("График не сохранён. Откройте этот тест в локальной программе и повторите экспорт.");
    timeline.load(curve,result.report.models);
    const ref=curve.models.l3queue;
    if(result.report.models.find(r=>r.is_baseline).metrics.max_drawdown>0){
      const card=$("cards").lastChild;
      const link=el("button",timeline.time(ref.peak)+" – "+timeline.time(ref.trough),"inspect");
      link.title="Показать максимальную просадку L3";
      link.onclick=()=>timeline.inspectDrop("l3queue");
      card.querySelector("p").replaceChildren(link);
    }
  }catch(err){
    timeline.clear("График недоступен. "+err.message);
    return;
  }
  try{
    const frames=examples?result.book:await request("book/"+result.id,{});
    timeline.loadBook(frames,result);
  }catch(err){
    timeline.book.clear("Стакан недоступен. "+err.message);
  }
}
function drawBars() {
  const difference=$("delta").checked;
  const rows=current.report.models;
  const values=rows.map(r=>difference?(r.deviation_from_baseline?.[metric].abs??0):r.metrics[metric]);
  const min=Math.min(0,...values),range=Math.max(0,...values)-min||1,origin=-100*min/range;
  $("chartTitle").textContent=measures[metric]+(metric==="trades"?"":", $");
  $("bars").replaceChildren(...rows.map((row,i)=>{
    const value=values[i];
    const line=el("button",undefined,"barRow"+(row.is_baseline?" base":""));
    const track=el("span",undefined,"track"),zero=el("em");
    zero.style.left=origin+"%";
    track.append(zero);
    if(value!==0) {
      const bar=el("i");
      bar.style.left=100*(Math.min(0,value)-min)/range+"%";
      bar.style.width=100*Math.abs(value)/range+"%";
      bar.style.background=titles[row.model][2];
      track.append(bar);
    }
    line.append(el("span",titles[row.model][0]),track,el("span",formatted(value,metric,false,difference)));
    line.onclick=()=>showDetail(row);
    return line;
  }));
}
function drawTable() {
  $("rows").replaceChildren(...current.report.models.map(row=>{
    const tr=el("tr",undefined,row.is_baseline?"base":"");
    const label=el("td"),btn=el("button",titles[row.model][0]);
    btn.style.setProperty("--series",titles[row.model][2]);
    btn.title="Подробности модели";
    btn.onclick=()=>showDetail(row);
    label.append(btn);tr.append(label);
    for(const key of Object.keys(measures)){
      const val=row.metrics[key];
      tr.append(el("td",formatted(val,key,true,key==="pnl"),key!=="pnl"||!val?"":val>0?"positive":"negative"),
        el("td",deltaText(row,key),"delta"));
    }
    return tr;
  }));
}
function openDialog(title,withForm=false) {
  timeline.pause();
  $("dialogTitle").textContent=title;
  $("list").replaceChildren();
  $("detail").replaceChildren();
  form.hidden=!withForm;
  $("modal").showModal();
}
function facts(rows) {
  for(const [name,value] of rows){
    const row=el("div");
    row.append(el("span",name),el("b",value));$("detail").append(row);
  }
}
function showDetail(row) {
  openDialog(titles[row.model][0]);
  const m=row.metrics;
  $("detail").append(el("p",titles[row.model][1]));
  facts([["PnL, $",formatted(m.pnl,"pnl")],["Заявок",num(row.orders)],["Исполнений",num(m.trades)],
    ["Объём, акций",num(m.volume)],["Комиссии, $",formatted(m.fees,"pnl")],["Конечная позиция",num(m.final_position)],
    ["Макс. просадка, $",formatted(m.max_drawdown,"pnl")]]);
  const series=timeline.series(row.model);
  if(series&&m.max_drawdown>0){
    facts([["Пик перед просадкой",timeline.time(series.peak,true)],["Дно просадки",timeline.time(series.trough,true)]]);
    const show=el("button","Показать просадку на графике","outline showDrop");
    show.onclick=()=>{$("modal").close();timeline.inspectDrop(row.model)};
    $("detail").append(show);
  }
}
$("conditions").onclick=()=>{openDialog("Параметры теста");facts(info(current))};
$("chartHelp").onclick=()=>{
  if($("eventMode").getAttribute("aria-pressed")==="true"){
    openDialog("Как читать события");
    for(const text of [
      "Стрелки ← и → перемещают на одну строку биржевой истории. У событий может совпадать время. Их порядок задают номера строк исходного файла. Пробел включает и останавливает воспроизведение.",
      "Выберите «Продвижения», «Исполнения» или «Отмены», чтобы переходить только между такими событиями. «Влияние на нас» объединяет их и истечение рыночных заявок. Счётчики относятся ко всему тесту.",
      "Введите ID нашей заявки и нажмите Enter, чтобы найти её постановку и последующие изменения. Отмена или активация в начале шага вызвана решением стратегии на предыдущем событии.",
      "«До» показывает состояние после предыдущей строки, до применения отложенных команд. «После события» учитывает и эти команды, и новое биржевое сообщение. При выборе строки в ленте или перемотке фильтры сбрасываются.",
      "Синяя часть очереди показывает объём впереди. Уменьшение этого объёма продвигает нашу заявку. Восстановление анонимного объёма при сверке со снимком показывается отдельно."
    ])$("detail").append(el("p",text));
    return;
  }
  if($("bookMode").getAttribute("aria-pressed")==="true"){
    openDialog("Как читать стакан");
    for(const text of [
      "Салатовая линия показывает накопленный результат L3 в долларах. Когда вы следите за одной заявкой, синяя линия показывает количество акций перед ней. Спред равен разнице между лучшей продажей и покупкой.",
      "Полосы в стакане показывают объём по цене. Внизу видна доля каждой стороны в суммарном объёме выбранных уровней. Салатовые метки показывают наши заявки отдельно от рыночного объёма.",
      "В карточке заявки очередь идёт слева направо. Перед нами стоят более ранние заявки по той же цене. Их отмена или исполнение продвигают нас вперёд. Нажмите на карточку для просмотра отдельных заявок.",
      "Кнопка «Проследить заявку» замедляет фрагмент с изменением очереди. По стрелкам у кнопки воспроизведения можно пройти по одному срезу. «Весь период» возвращает исходный масштаб.",
      "Стакан и график показывают одни и те же моменты. В промежутке между срезами заявка может появиться и уйти. Для подробного просмотра запустите тест с коротким периодом."
    ])$("detail").append(el("p",text));
    return;
  }
  openDialog("Как читать график");
  for(const text of [
    "Капитал показывает накопленную прибыль или убыток с учётом комиссии. Стартовый капитал равен нулю. Открытая позиция оценивается по середине спреда.",
    "Просадка показывает, на сколько долларов капитал в этот момент ниже своего предыдущего максимума. Максимум за день считается по всем событиям, включая события между точками графика.",
    "Наведите курсор для сравнения, нажмите на график, чтобы зафиксировать время. Выделите участок мышью для увеличения. Стрелки переключают время, Esc возвращает весь период.",
    "Нажмите на модель, чтобы скрыть линию, или включите воспроизведение. Скорость 1× показывает весь выбранный отрезок за 30 секунд. Карточки и таблица всегда относятся ко всему тесту.",
    "Чтобы разобрать максимальную просадку, нажмите на интервал в её карточке или откройте нужную модель в таблице. Маркер на одиночной линии показывает точное значение в момент события."
  ]) $("detail").append(el("p",text));
};
function notice(text="",error=false) {
  $("notice").textContent=text;
  $("notice").hidden=!text;
  $("notice").className=error?"error":"";
}
async function request(path,data,signal) {
  const resp=await fetch("/api/"+path,data===undefined?{}:{
    method:"POST",headers:{"X-Fillcheck":"1","Content-Type":"application/json"},body:JSON.stringify(data),signal
  });
  if(!resp.ok) throw new Error(await resp.text());
  return resp.json();
}
async function task(label,action) {
  if(busy)return;
  busy=true;
  const submit=form.querySelector("button");
  const controls=[submit,$("launch"),$("history"),$("replay")];
  controls.forEach(b=>b.disabled=true);
  const original=submit.textContent;
  if($("modal").open)submit.textContent=label;
  $("formError").textContent="";
  notice(label);
  try{notice(await action())}
  catch(error){
    if($("modal").open&&!form.hidden){$("formError").textContent=error.message;notice()}
    else notice(error.message,true);
  }finally{
    controls.forEach(b=>b.disabled=false);submit.textContent=original;busy=false;
  }
}
async function refresh() {
  catalog=examples||await request("catalog");
  catalog.runs=catalog.runs.filter(run=>run.report?.models?.length===5 &&
    Object.keys(titles).every(model=>run.report.models.some(row=>row.model===model)) &&
    run.report.models.some(row=>row.model==="l3queue"&&row.is_baseline));
}
function historyList() {
  openDialog(examples?"Готовые тесты":"История тестов");
  if(!catalog.runs.length)$("list").append(el("p","Пока нет сохранённых результатов."));
  for(const run of catalog.runs){
    const btn=el("button",undefined,run.id===current?.id?"current":"");
    const base=run.report.models.find(row=>row.is_baseline);
    btn.append(el("b",symbol(run)+"  ·  "+strategy(run)),el("span",formatted(base.metrics.pnl,"pnl",false,true)+" $ · L3"),
      el("small",date(run)+"  ·  "+period(run)+"  ·  "+num(Number(run.fee),4)+" $/акцию"),
      el("small","Заявка "+run.strategy.params?.size+"  ·  Лимит "+run.strategy.params?.max_position+"  ·  "+run.id));
    btn.onclick=()=>task("",async()=>{
      $("modal").close();window.scrollTo(0,0);await render(run);
    });
    $("list").append(btn);
  }
}
$("history").onclick=()=>task("Загружаем историю…",async()=>{await refresh();historyList()});
$("launch").onclick=()=>task("Проверяем источники…",async()=>{
  await refresh();
  openDialog("Новый тест",true);
  const select=form.elements.source;
  select.replaceChildren(...catalog.sources.map(src=>new Option(src.id==="demo"?
    "Синтетика · 30 мин · 10 уровней":src.id,src.id)));
  const match=catalog.sources.find(src=>src.ticker===current?.instrument&&src.date===current?.date&&src.levels===current?.levels);
  if(match)select.value=match.id;
  if(!current)return;
  const p=current.strategy.params||{};
  const values={strategy:current.strategy.name,size:p.size||100,limit:p.max_position||500,fee:current.fee,slippage:current.slippage};
  for(const [name,value] of Object.entries(values))form.elements[name].value=value;
  for(const name of ["start","end"])form.elements[name].value=current.window[name].includes(".")?"":current.window[name];
});
$("close").onclick=()=>$("modal").close();
form.elements.source.onchange=()=>{form.elements.start.value="";form.elements.end.value=""};
form.onsubmit=event=>{
  event.preventDefault();
  const data=Object.fromEntries(new FormData(form));
  task("Рассчитываем пять моделей…",async()=>{
    if(data.start&&data.end&&clock(data.start)>=clock(data.end))throw new Error("Начало периода должно быть раньше окончания.");
    const result=await request("run",{
      strategy:data.strategy,source:data.source,size:Number(data.size),limit:Number(data.limit),
      fee:data.fee,slippage:Number(data.slippage),period:{start:clock(data.start),end:clock(data.end)}
    });
    $("modal").close();window.scrollTo(0,0);
    await render(result);
    return "Тест сохранён. Результаты всех пяти моделей доступны в истории.";
  });
};
$("replay").onclick=()=>task("Повторяем расчёт…",async()=>{
  timeline.pause();
  const reply=await request("replay/"+current.id,{});
  if(!reply.identical) throw new Error("Повтор дал другие результаты");
  window.scrollTo(0,0);
  return "Повтор подтверждён. Результаты совпали побайтно.";
});
$("save").onclick=async()=>{
  const link=el("a");
  const data={...current,curve:timeline.data(),book:timeline.book.data()};
  link.href=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:"application/json"}));
  link.download="fillcheck-"+current.id+".json";link.click();
  setTimeout(()=>URL.revokeObjectURL(link.href),1000);
};
function group(id,action) {
  const buttons=$(id).querySelectorAll("button");
  for(const b of buttons)b.onclick=()=>{
    buttons.forEach(other=>other.setAttribute("aria-pressed",String(b===other)));
    action(b.dataset)
  };
}
group("metrics",data=>{metric=data.metric;drawBars()});
group("units",data=>{unit=data.unit;drawTable()});
group("views",data=>{
  const table=data.view==="table";
  $("tableBox").hidden=$("units").hidden=!table;
  $("barView").hidden=$("metrics").hidden=table;
});
$("delta").onchange=drawBars;
if(examples){
  $("mode").textContent="Автономный отчёт";
  $("launch").hidden=$("replay").hidden=true;
}
task("Готовим отчёт…",async()=>{
  await refresh();
  $("build").textContent="Локальная версия · Движок "+catalog.version;
  if(catalog.runs.length){
    const params=new URLSearchParams(location.search);
    const selected=catalog.runs.find(r=>r.id===params.get("run"))||catalog.runs.find(r=>r.events)||catalog.runs[0];
    await render(selected);
    notice();
    if(params.has("events")||selected.events){
      const n=Number(params.get("events"));
      await timeline.openEvents(Number.isSafeInteger(n)&&n>0?{index:n-1}:undefined);
    }
    return;
  }
  notice("Первый запуск. Рассчитываем пример за 30 минут на синтетических данных…");
  await render(await request("run",{source:"demo",strategy:"maker",size:100,limit:500,fee:"0.0000",slippage:1}));
});
