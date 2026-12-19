"use strict";

function createTimeline($, titles, num) {
  const keys=Object.keys(titles);
  const plot=$("plot"),seek=$("seek"),box=$("timeline");
  const legend=new Map(),enabled=new Set(keys);
  const speeds=[1,2,4,0.5];
  let data,mode="book",start=0,end=0,at=0,hover=null,drag=null,focus=null;
  const baseline=new Set(["l3queue"]);
  const visible=()=>mode==="book"?baseline:enabled;
  let playing=false,speed=0,frame,geometry,base,overlay,epoch,offset,metrics;
  const time=(ns,fractions=false)=>{
    const seconds=Math.floor(ns/1e9);
    const two=v=>String(v).padStart(2,"0");
    const text=two(Math.floor(seconds/3600))+":"+two(Math.floor(seconds/60)%60)+":"+two(seconds%60);
    return fractions?text+"."+String(ns%1e9).padStart(9,"0").replace(/0{1,6}$/,""):text;
  };
  const clamp=(v,min,max)=>Math.max(min,Math.min(max,v));
  const size=()=>data.times.length-1;
  const book=createBook($,num,time,followOrder,id=>openEvents({order:id}));
  const events=createEvents($,num,time,book);
  const tracking=()=>mode==="book"&&book.tracked();
  const val=(key,i)=>tracking()?book.volume(i):data.models[key][mode==="drawdown"?"drawdown":"pnl"][i]/10000;
  const lineColor=key=>tracking()?"#7da9ef":titles[key][2];
  const textTime=i=>{
    const span=data.times[end]-data.times[start];
    return span>=1e9*(end-start)?time(data.times[i]):time(data.times[i],true).slice(0,span<1e6*(end-start)?18:12);
  };
  function labelTime(t){
    const span=data.times[end]-data.times[start];
    if(span<12e9)return time(t,true).slice(0,span<1e7?18:12);
    if(span<600e9)return time(t);
    return time(Math.round(t/60e9)*60e9).slice(0,5);
  }
  const x=i=>geometry.left+(i-start)/Math.max(1,end-start)*geometry.width;
  const y=v=>geometry.top+(geometry.max-v)/(geometry.max-geometry.min)*geometry.height;
  const bright=id=>!focus||focus===id||!visible().has(focus);
  const tickNumber=(v,step)=>num(v,Math.max(0,Math.min(4,Math.ceil(-Math.log10(step))+Number(step.toPrecision(2).startsWith("2.5")))));
  const inRange=ns=>ns>=data.times[start]&&ns<=data.times[end];
  const pxTime=ns=>geometry.left+geometry.width*(ns-data.times[start])/Math.max(1,data.times[end]-data.times[start]);
  function check(curve,models){
    const t=curve?.times;
    if(!Array.isArray(t)||!t.length||!t.every((v,i)=>Number.isSafeInteger(v)&&v>=0&&v<=86400e9&&(!i||v>t[i-1])))return false;
    return models.every(({model,metrics:m})=>{
      const s=curve.models?.[model];
      return s && Number.isSafeInteger(s.peak)&&Number.isSafeInteger(s.trough)&&s.peak>=t[0]&&s.trough>=s.peak&&s.trough<=t.at(-1)&&
       Array.isArray(s.pnl)&&s.pnl.length===t.length&&s.pnl.every(Number.isSafeInteger)&&s.pnl.at(-1)===m.pnl&&
       Array.isArray(s.drawdown)&&s.drawdown.length===t.length&&s.drawdown.every(v=>Number.isSafeInteger(v)&&v>=0&&v<=m.max_drawdown);
    });
  }
  function context(canvas) {
    const ratio=window.devicePixelRatio||1;
    const rect=canvas.getBoundingClientRect();
    canvas.width=Math.round(rect.width*ratio);canvas.height=Math.round(rect.height*ratio);
    const ctx=canvas.getContext("2d");
    ctx.scale(ratio,ratio);
    ctx.font="500 12px "+getComputedStyle(document.body).fontFamily;
    ctx.lineJoin="round";ctx.lineCap="round";
    return ctx;
  }
  function sparks(){
    const a=data.models.l3queue,b=data.models.eventprice;
    const series={
      l3queue:[a.pnl,titles.l3queue[2]], eventprice:[b.pnl,titles.eventprice[2]],
      difference:[b.pnl.map((n,i)=>n-a.pnl[i]),"#a78aff"],
      drop:[a.drawdown.map(v=>-v),"#fc7893"]
    };
    for(const canvas of document.querySelectorAll("[data-spark]")){
      const ctx=context(canvas),width=canvas.clientWidth,height=canvas.clientHeight;
      if(!width||!height)continue;
      const [points,color]=series[canvas.dataset.spark],min=Math.min(...points),max=Math.max(...points);
      const n=Math.min(points.length,Math.max(2,Math.round(width*0.75)));
      ctx.beginPath();
      for(let i=0;i<n;i++){
        const point=points[Math.round((points.length-1)*i/Math.max(1,n-1))];
        ctx.lineTo(1+(width-2)*i/Math.max(1,n-1),3+(height-8)*(max===min?0.5:(max-point)/(max-min)));
      }
      ctx.strokeStyle=color;ctx.lineWidth=1.45;ctx.stroke();
      const grad=ctx.createLinearGradient(0,0,0,height);
      grad.addColorStop(0,color+"42");grad.addColorStop(1,color+"00");
      ctx.lineTo(width,height);ctx.lineTo(0,height);ctx.fillStyle=grad;ctx.fill();
    }
  }
  function scale(){
    const w=plot.clientWidth,h=plot.clientHeight;
    let min=0,max=0;
    for(const key of visible()){
      if(mode==="drawdown"&&inRange(data.models[key].trough))max=Math.max(max,metrics[key].max_drawdown/10000);
      for(let i=start;i<=end;i++){
        const value=val(key,i);
        min=Math.min(min,value);max=Math.max(max,value);
      }
    }
    const raw=(max-min||1)/Math.max(2,Math.floor((h-48)/50));
    const mag=10**Math.floor(Math.log10(raw));
    const steps=tracking()&&mag>=100?[1,1.25,1.5,2,2.5,4,5,8,10]:[1,2,2.5,4,5,8,10];
    const step=(steps.find(f=>mag*f>=raw)||10)*mag;
    if(max===min)max=min+step*4;
    const low=Math.floor((min+step*0.000001)/step), high=Math.ceil((max-step*0.000001)/step);
    const ticks=Array.from({length:high-low+1},(_,i)=>(i+low)*step);
    const left=Math.max(42,...ticks.map(v=>base.measureText(tickNumber(v,step)).width+16));
    const right=w<600?18:26;
    return {w,h,left,width:w-left-right,top:15,height:h-54,step,min:low*step,max:high*step,ticks};
  }
  function line(ctx,x1,y1,x2,y2,color){
    ctx.beginPath();ctx.moveTo(x1,y1);ctx.lineTo(x2,y2);
    ctx.strokeStyle=color;ctx.lineWidth=1;ctx.stroke();
  }
  function axes(){
    const g=geometry,c=base;
    c.textAlign="right";c.textBaseline="middle";
    for(const v of g.ticks){
      const py=y(v);
      c.fillStyle=v?"#8b96a7":"#c0c6d0";
      c.fillText(tickNumber(v,g.step),g.left-13,py);
      c.setLineDash(v?[3,5]:[]);
      line(c,g.left,py,g.left+g.width,py,v?"#2c333d":"#424b56");
    }
    c.setLineDash([2,6]);
    const first=data.times[start],last=data.times[end],span=last-first;
    const gap=Math.max(66,c.measureText(labelTime(first)).width+18);
    const timeStep=[1,2,5,10,15,30,60,120,300,600,900,1800,3600,7200,14400,28800]
      .map(v=>v*1e9).find(n=>n*g.width>=gap*span)||Math.max(span,1);
    c.fillStyle="#939eaf";c.textAlign="left";
    c.fillText(labelTime(first),g.left-5,g.h-13);
    if(span>0&&g.width>gap*1.6){
      c.textAlign="right";c.fillText(labelTime(last),g.left+g.width+8,g.h-13);
      c.textAlign="center";
      for(let t=Math.ceil(first/timeStep)*timeStep;t<last;t+=timeStep){
        const px=pxTime(t);
        if(px-g.left<gap*1.35||g.left+g.width-px<gap*1.35)continue;
        line(c,px,g.top,px,g.top+g.height,"#252c35");
        c.fillText(labelTime(t),px,g.h-13);
      }
    }
    c.setLineDash([]);
  }
  function dot(ctx,key,i,radius){
    const px=x(i),py=y(val(key,i));
    ctx.beginPath();ctx.arc(px,py,radius,0,2*Math.PI);
    ctx.fillStyle=lineColor(key);ctx.fill();
    ctx.strokeStyle="#151a20";ctx.lineWidth=1.4;ctx.stroke();
  }
  function drawWorst(key){
    const series=data.models[key],amount=metrics[key].max_drawdown/10000;
    if(mode!=="drawdown"||enabled.size!==1||!amount||!inRange(series.trough)||series.trough>data.times[at])return;
    const px=pxTime(series.trough),py=y(amount),color=titles[key][2];
    const txt="Макс. "+num(amount,2)+" $ · "+time(series.trough);
    const width=base.measureText(txt).width+14;
    const left=clamp(px-width/2,geometry.left,geometry.w-width-1);
    base.fillStyle=color+"12";
    base.fillRect(Math.max(geometry.left,pxTime(series.peak)),geometry.top,px-Math.max(geometry.left,pxTime(series.peak)),geometry.height);
    base.setLineDash([3,4]);line(base,px,py,px,geometry.top+geometry.height,color);base.setLineDash([]);
    base.fillStyle=color;base.beginPath();base.arc(px,py,4,0,Math.PI*2);base.fill();
    base.fillStyle="#10151b";base.fillRect(left,py+8,width,24);
    base.fillStyle=color;base.textAlign="left";base.textBaseline="middle";
    base.fillText(txt,left+7,py+20);
  }
  function draw(){
    if(!data||!base)return;
    const g=geometry;
    base.clearRect(0,0,g.w,g.h);axes();
    for(const key of keys.slice().reverse()){
      if(!visible().has(key))continue;
      base.save();
      const color=lineColor(key);
      base.globalAlpha=bright(key)?1:0.19;
      if(!playing&&at<end){
        base.strokeStyle=color+"45";base.lineWidth=1.4;base.beginPath();
        for(let i=at;i<=end;i++){
          if(tracking()&&i>at)base.lineTo(x(i),y(val(key,i-1)));
          base.lineTo(x(i),y(val(key,i)));
        }
        base.stroke();
      }
      base.lineWidth=focus===key?2.45:key==="l3queue"?2:1.55;
      base.strokeStyle=color;
      base.beginPath();
      for(let i=start;i<=at;i++){
        if(tracking()&&i>start)base.lineTo(x(i),y(val(key,i-1)));
        base.lineTo(x(i),y(val(key,i)));
      }
      base.stroke();
      if(visible().size===1){
        const grad=base.createLinearGradient(0,0,0,g.h-32);
        grad.addColorStop(0,color+"33");grad.addColorStop(1,color+"02");
        base.fillStyle=grad;base.lineTo(x(at),g.top+g.height);base.lineTo(x(start),g.top+g.height);base.fill();
      }
      dot(base,key,at,3.8);
      drawWorst(key);
      base.restore();
    }
    cursor();
  }
  function cursor(){
    if(!data||!overlay)return;
    const g=geometry,c=overlay;
    c.clearRect(0,0,g.w,g.h);
    const i=hover??at;
    const cursor=$("cursorTime");
    cursor.hidden=hover===null&&at===end;
    if(!cursor.hidden){
      const px=x(i);
      if(drag!==null){
        c.fillStyle="#a5ceff20";c.fillRect(x(drag),g.top,px-x(drag),g.height);
      }
      c.setLineDash([4,4]);
      line(c,px,g.top,px,g.top+g.height,"#bac4d1");
      c.setLineDash([]);
      for(const key of visible())dot(c,key,i,4.4);
      cursor.textContent=textTime(i);
      const edge=cursor.offsetWidth/2+2;
      cursor.style.left=clamp(px,edge,g.w-edge)+"px";
    }
    if(mode==="book"){
      book.draw(i,data.models.l3queue.pnl[i]/10000,textTime(i));
      if(tracking())$("chartUnit").textContent=num(book.volume(i))+" шт.";
      $("prevFrame").disabled=at===start;
      $("nextFrame").disabled=at===end;
    }else for(const key of keys){
      const row=legend.get(key);
      row.lastChild.textContent=enabled.has(key)?num(val(key,i),2,mode==="pnl"):"—";
    }
    $("clock").textContent=textTime(mode==="book"?i:at);
    $("selection").textContent=hover!==null||at!==end?"На "+textTime(i):"На конец периода";
    seek.value=String(at);seek.setAttribute("aria-valuetext",textTime(at));
    seek.style.setProperty("--progress",((at-start)/(end-start||1))*100+"%");
  }
  function refresh(){
    if(!data||!plot.clientWidth)return;
    $("lineTitle").textContent=tracking()?"Перед заявкой #"+tracking().id:{pnl:"Динамика капитала",drawdown:"Текущая просадка",book:"Биржевой стакан"}[mode];
    if(!tracking())$("chartUnit").textContent=mode==="book"?"L3":"USD";
    base=context($("lines"));overlay=context($("cross"));
    geometry=scale();
    $("selectAll").textContent=enabled.size===keys.length?"Только L3":"Показать все";
    for(const [key,btn] of legend)btn.setAttribute("aria-pressed",enabled.has(key));
    $("resetZoom").hidden=start===0&&end===size()&&!book.tracked();
    $("until").textContent=textTime(end);
    seek.min=String(start);seek.max=String(end);
    seek.disabled=$("play").disabled=end===start;
    draw();
  }
  function toggle(key){
    if(enabled.has(key)){
      if(enabled.size===1)keys.forEach(k=>enabled.add(k));
      else enabled.delete(key);
    }else enabled.add(key);
    focus=null;refresh();
  }
  function setMode(key){
    if(key==="events"){openEvents();return}
    if(mode==="events"){
      const t=events.leave();
      if(t!==undefined){
        const i=data.times.findLastIndex(v=>v<=t);
        at=Math.max(0,i);
        if(at<start||at>end){start=0;end=size();book.untrack()}
      }
    }
    mode=key;focus=hover=drag=null;
    box.classList.toggle("withBook",key==="book");
    for(const button of $("modes").children)button.setAttribute("aria-pressed",button.dataset.key===key);
    refresh();
  }
  function openEvents(query){
    if(!data||$("eventMode").disabled)return;
    const here=data.times[at];
    if(mode==="events")return events.open(query);
    pause();
    hover=drag=focus=null;mode="events";
    box.classList.add("withBook");
    for(const b of $("modes").children)b.setAttribute("aria-pressed",b.dataset.key==="events");
    $("lineTitle").textContent="Разбор событий";
    $("chartUnit").textContent="L3";
    return events.open(query??(book.tracked()?{order:book.tracked().id}:at<size()?{time:here}:undefined));
  }
  function pause(){
    events.pause();
    cancelAnimationFrame(frame);playing=false;
    $("play").querySelector("use").setAttribute("href","#i-play");
    $("play").title="Воспроизвести";$("play").setAttribute("aria-label","Воспроизвести");
  }
  function play(){
    if(!data||start===end)return;
    if(mode==="book"){
      const fits=box.offsetHeight<=window.innerHeight;
      if(fits)box.scrollIntoView({block:"nearest"});
      else if($("bookView").getBoundingClientRect().bottom>window.innerHeight)
        $("play").closest(".playbar").scrollIntoView({block:"start"});
    }
    if(at>=end)at=start;
    hover=null;playing=true;offset=at;epoch=performance.now();
    $("play").title="Пауза";$("play").setAttribute("aria-label","Пауза");
    $("play").querySelector("use").setAttribute("href","#i-pause");
    draw();
    function step(now){
      if(!playing)return;
      const duration=book.tracked()?Math.min(30000,Math.max(3000,160*(end-start))):30000;
      const next=Math.min(end,offset+Math.floor(Math.max(0,now-epoch)*speeds[speed]*(end-start)/duration));
      if(next!==at){at=next;draw()}
      if(at===end)pause();
      else frame=requestAnimationFrame(step);
    }
    frame=requestAnimationFrame(step);
  }
  function zoom(first,last){
    pause();start=first;at=end=last;drag=hover=null;
    book.untrack();
    refresh();
  }
  function followOrder(order){
    zoom(order.first,order.last);
    book.track(order);
    refresh();
    play();
  }
  function stepFrame(delta){
    if(!data)return;
    pause();hover=null;at=clamp(at+delta,start,end);draw();
  }
  function point(e){
    const rel=(e.clientX-plot.getBoundingClientRect().left-geometry.left)/geometry.width;
    return clamp(Math.round(start+rel*(end-start)),start,end);
  }
  function expand(on){
    box.classList.toggle("expanded",on);document.body.classList.toggle("locked",on);
    const b=$("expand");
    b.querySelector("use").setAttribute("href",on?"#i-shrink":"#i-expand");
    b.title=on?"Свернуть график":"Развернуть график";b.setAttribute("aria-label",b.title);
    for(const child of document.querySelectorAll("header, #results > :not(.timeline), footer"))child.inert=on;
    if(on)(mode==="events"?$("eventMode"):plot).focus({preventScroll:true});
    else b.focus({preventScroll:true});
    refresh();
  }
  function clear(message="Загружаем график…"){
    pause();
    events.clear();
    if(mode==="events")mode="book";
    book.clear();
    data=null;geometry=null;legend.clear();focus=hover=drag=null;
    $("graph").hidden=true;$("chartMessage").hidden=false;
    $("chartMessage").textContent=message;
    $("expand").disabled=true;
  }
  function load(curve,models){
    if(!check(curve,models))throw new Error("Проверьте файл curve.json и совпадение итогов.");
    data=curve;
    metrics=Object.fromEntries(models.map(row=>[row.model,row.metrics]));
    $("chartMessage").hidden=true;$("graph").hidden=false;$("expand").disabled=false;
    $("series").replaceChildren();
    enabled.clear();
    for(const key of keys){
      enabled.add(key);
      const btn=document.createElement("button"), name=document.createElement("span"), money=document.createElement("b");
      btn.style.setProperty("--series",titles[key][2]);btn.dataset.model=key;
      name.textContent=titles[key][0];btn.append(name,money);
      btn.onclick=()=>toggle(key);
      btn.onpointerenter=()=>{focus=key;draw()};
      btn.onpointerleave=()=>{focus=null;draw()};
      btn.title="Скрыть или показать линию";
      legend.set(key,btn);$("series").append(btn);
    }
    start=0;at=end=size();
    setMode(mode);sparks();
  }
  function inspectDrop(key){
    if(!data)return;
    const group=data.models[key],times=data.times;
    const a=times.findIndex(t=>t>=group.peak),b=times.findIndex(t=>t>=group.trough);
    const margin=Math.max(12,Math.ceil((b-a)*0.35));
    enabled.clear();enabled.add(key);
    setMode("drawdown");
    zoom(Math.max(0,a-margin),Math.min(size(),b+margin));
    box.scrollIntoView({block:"nearest"});
  }
  $("selectAll").onclick=()=>{
    if(!data)return;
    if(enabled.size===keys.length){enabled.clear();enabled.add("l3queue")}
    else keys.forEach(key=>enabled.add(key));
    focus=null;refresh();
  };
  $("expand").onclick=()=>expand(!box.classList.contains("expanded"));
  for(const button of $("modes").children)button.onclick=()=>setMode(button.dataset.key);
  $("play").onclick=()=>playing?pause():play();
  $("prevFrame").onclick=()=>stepFrame(-1);
  $("nextFrame").onclick=()=>stepFrame(1);
  $("speed").onclick=()=>{
    speed=(speed+1)%speeds.length;
    $("speed").textContent=String(speeds[speed]).replace(".",",")+"×";
    if(playing){offset=at;epoch=performance.now()}
  };
  seek.oninput=()=>{pause();at=+seek.value;hover=null;draw()};
  $("resetZoom").onclick=()=>zoom(0,size());
  plot.onpointerdown=e=>{
    if(!data||e.target.tagName!=="CANVAS"||e.button!==0)return;
    pause();drag=hover=point(e);plot.setPointerCapture(e.pointerId);cursor();
  };
  plot.onpointermove=e=>{
    if(!data||playing||e.target===$("resetZoom"))return;
    if(e.pointerType==="touch"&&drag===null)return;
    hover=point(e);cursor();
  };
  plot.onpointerup=e=>{
    if(drag===null||!data)return;
    const first=drag,last=point(e);drag=null;
    if(Math.abs(first-last)>=4){zoom(Math.min(first,last),Math.max(first,last));return}
    at=last;hover=null;draw();
  };
  plot.onpointerleave=()=>{if(drag===null){hover=null;cursor()}};
  plot.onpointercancel=()=>{drag=hover=null;cursor()};
  plot.onkeydown=e=>{
    if(!data||!["ArrowLeft","ArrowRight","Home","End"," "].includes(e.key))return;
    e.preventDefault();
    if(e.key===" "){$("play").click();return}
    pause();hover=null;
    at=e.key==="Home"?start:e.key==="End"?end:clamp(at+(e.key==="ArrowLeft"?-1:1)*(e.shiftKey?10:1),start,end);
    draw();
  };
  document.addEventListener("keydown",e=>{
    if(e.key!=="Escape"||$("modal").open||!data)return;
    if(box.classList.contains("expanded"))expand(false);
    else if(mode==="events")setMode("book");
    else zoom(0,size());
  });
  document.addEventListener("visibilitychange",()=>{if(document.hidden)pause()});
  new ResizeObserver(()=>{if(data){refresh();sparks()}}).observe(plot);
  function loadBook(frames,run){
    book.load(frames,data.times,run.strategy.name,metrics.l3queue);
    events.init(run);
    if(mode==="book")cursor();
  }
  return {clear,load,pause,time,inspectDrop,loadBook,book,openEvents,series:key=>data?.models[key],data:()=>data??undefined};
}
