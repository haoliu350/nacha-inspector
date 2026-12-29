const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {JSDOM}=require('jsdom');
const {inspect,bounds,locate,summarize,group}=require('../out/engine');
const load=name=>fs.readFileSync('../nacha-engine/samples/100-'+name+'.ach','utf8');
const read=text=>inspect('./bin/nacha',text,new AbortController().signal);
for(const [name,layout,code,amount] of [['returns','return','R01','$25.00'],['nocs','noc','C01','$0.00']]){
  test(name+' real engine → fields → webview navigation',async()=>{
    const text=load(name);
    const {valid,records}=await read(text);
    assert.ok(valid);
    assert.equal(records.length,210);
    assert.equal(records[3].layout,layout);
    assert.equal(records[3].fields[2].raw,code);
    for(const [index,row] of records.entries())for(const [field,f] of row.fields.entries()){
      const {line,start,end}=bounds(row,f);
      assert.equal(text.split('\n')[line].slice(start,end),f.raw);
      for(const col of [start,end-1])assert.deepEqual(locate(records,line,col),{index,field});
    }
    const {window}=new JSDOM('<main id="app"></main>',{runScripts:'outside-only'});
    const messages=[];
    window.acquireVsCodeApi=()=>({postMessage:m=>messages.push(m)});
    window.eval(fs.readFileSync('media/viewer.js','utf8'));
    assert.equal(messages.pop().type,'ready');
    const display=i=>window.dispatchEvent(new window.MessageEvent('message',{data:{
      current:i,...group(records,i),count:records.length,selected:0,generation:5,summary:summarize(records),valid
    }}));
    display(2);
    const b=window.document.querySelectorAll('.field')[5];
    assert.ok(b.textContent.includes(amount));
    assert.ok(b.textContent.includes('30–39'));
    b.click();
    assert.equal(messages.at(-1).field,5);
    assert.match(window.document.querySelector('select').textContent,/Batch 0000001 .*100 entries/);
    assert.match(window.document.body.textContent,/TEST0000000001/);
    assert.ok(!window.document.body.textContent.includes('Reveal values'));
    const tables=window.document.querySelectorAll('.fields');
    assert.equal(tables.length,2);
    assert.ok(tables[1].textContent.includes(code));
    tables[1].querySelectorAll('.field')[2].click();
    assert.equal(messages.at(-1).index,3);
    display(3);
    assert.ok(window.document.body.textContent.includes(code));
    assert.equal(window.document.querySelectorAll('.fields').length,2);
    for(const [title,index,value] of [['Batch header',1,'TEST COMPANY'],['Batch footer',202,'Entry hash'],['File footer',203,'Block count']]){
      window.document.querySelector('[aria-label="'+title+'"]').click();
      assert.equal(messages.at(-1).index,index);
      display(index);
      assert.ok(window.document.querySelector('.fields').textContent.includes(value));
    }
    window.close();
  });
}
test('invalid edits keep positional data',async()=>{
  const data=await read(load('returns').replace('0000002500','0000002600'));
  assert.equal(data.valid,false);
  assert.equal(data.records[2].fields[5].raw,'0000002600');
});
test('concatenated records',async()=>{
  const {records}=await read(load('returns').replaceAll('\n',''));
  assert.deepEqual(locate(records,0,217),{index:2,field:5});
});
test('two inbound batches, trimmed file footer, distinct batch numbers and counts',async()=>{
  const {records}=await read(fs.readFileSync('../ach/test/testdata/return-WEB.ach','utf8').trimEnd());
  const s=summarize(records);
  assert.deepEqual(s.batches.map(b=>[b.number,b.entries,b.header,b.footer]),[['0000001',1,1,4],['0000002',1,5,8]]);
  assert.equal(s.footer,9);
  assert.equal(s.debit,'000000012354');
  assert.equal(s.credit,'000000004565');
});
test('IAT and ADV layouts, multiple consecutive addenda',async()=>{
  for(const name of ['iat-debit','adv']){
    const {records}=await read(fs.readFileSync('../ach/test/testdata/'+name+'.ach','utf8'));
    assert.ok(records.every(r=>r.layout!=='raw'));
    const summary=summarize(records);
    assert.ok(summary.entries>0);
    assert.ok(summary.footer>0);
    if(name==='iat-debit'){
      const detail=group(records,4);
      assert.equal(detail.first,2);
      assert.ok(detail.records.length>=8);
      assert.equal(detail.records[1].layout,'addenda10');
    }
  }
});
test('short records and domestic inbound payments',async()=>{
  const text=load('returns').split('\n').slice(0,3);
  text[0]=text[0].slice(0,75);
  text[1]=text[1].replace('PPD','TEL');
  text.push('705'+'INBOUND'.padEnd(80)+'00010000001');
  const {records}=await read(text.join('\r\n'));
  assert.equal(records[0].layout,'fileHeader');
  assert.equal(records[0].fields.at(-1).end,75);
  assert.equal(records[1].layout,'batchHeader');
  assert.equal(records[2].layout,'entry');
  assert.equal(group(records,2).records[1].fields[2].raw.trim(),'INBOUND');
});
test('diagnostics link to original fields and preserve usable entries',async()=>{
  const {diagnose,fieldIndex}=require('../out/engine');
  const path='../nacha-engine/samples/inspection-warnings.ach';
  const {records,...report}=await read(fs.readFileSync(path,'utf8'));
  assert.deepEqual(await diagnose('./bin/nacha',path,new AbortController().signal),report);
  const {window}=new JSDOM('<main id="app"></main>',{runScripts:'outside-only',pretendToBeVisual:true});
  const messages=[];
  window.acquireVsCodeApi=()=>({postMessage:m=>messages.push(m)});
  window.eval(fs.readFileSync('media/viewer.js','utf8'));
  const doc=window.document;
  const display=(current,extra={})=>window.dispatchEvent(new window.MessageEvent('message',{data:{
    current,...group(records,current),count:records.length,selected:0,generation:9,summary:summarize(records),report,...extra
  }}));
  display(2);
  assert.match(doc.body.textContent,/Readable with validation skipped/);
  assert.equal(doc.querySelector('.valid'),null);
  assert.match(doc.querySelector('.flagged').textContent,/Account number/);
  doc.querySelectorAll('.findings button')[2].click();
  const msg=messages.pop();
  assert.equal(msg.index,100);
  assert.equal(records[msg.index].fields[fieldIndex(records[msg.index],msg.fieldName)].start,12);
  display(198);
  assert.match(doc.body.textContent,/R01/);
  display(2,{large:true,report:undefined});
  doc.querySelector('header button').click();
  assert.equal(messages.pop().type,'check');
  display(2,{large:true,report:undefined,checking:true});
  assert.ok(doc.querySelector('header button').disabled);
  const noc=await read(load('nocs').split('\n').map((line,i)=>i===2?line.slice(0,29)+' '.repeat(10)+line.slice(39):line).join('\n'));
  display(2,{report:noc,...group(noc.records,2)});
  assert.match(doc.body.textContent,/Moov passed · source warnings/);
  assert.match(doc.querySelector('.flagged').textContent,/Amount/);
  window.close();
});
