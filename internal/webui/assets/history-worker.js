'use strict';
// Interactively requested, bounded observations only. Never infer a
// continuous time series or use present-day Soll rules for past samples.
function historyStatistics(rows){
 const values=rows.map(r=>r.point?.value).filter(v=>typeof v==='number'&&Number.isFinite(v)).sort((a,b)=>a-b);
 const quantile=(a,p)=>{if(!a.length)return null;const i=(a.length-1)*p,lo=Math.floor(i),hi=Math.ceil(i);return a[lo]+(a[hi]-a[lo])*(i-lo)};
 const median=quantile(values,.5),p10=quantile(values,.1),p90=quantile(values,.9);
 return {count:values.length,missing:rows.length-values.length,min:values[0]??null,max:values.at(-1)??null,median,p10,p90,spread:p10===null?null:p90-p10,mad:median===null?null:quantile(values.map(v=>Math.abs(v-median)).sort((a,b)=>a-b),.5)};
}
if(typeof self!=='undefined')self.onmessage=e=>self.postMessage(historyStatistics(e.data));
