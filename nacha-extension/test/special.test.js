const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {JSDOM}=require('jsdom');
const {inspect,bounds,locate,summarize,group}=require('../out/engine');
const read=text=>inspect('./bin/nacha',text,new AbortController().signal);
const pad=(n,width)=>String(n).padStart(width,'0');
const fill=(s,width)=>s+' '.repeat(width-Array.from(s).length);

// Construct one synthetic batch independently of the reader and its count checks.
function file(sec,count,info='TEST*123~',description='TEST') {
  const atx=sec==='ATX';
  const service=atx?'220':'225';
  const company='1234567890', origin='02100002',seq='0000001';
  const total=pad(atx?0:2500,12)+pad(0,12);
  const hash='0003130001';
  const lines=[
    fs.readFileSync('../nacha-engine/samples/100-returns.ach','utf8').split('\n')[0],
    '5'+service+fill('TEST COMPANY',36)+company+sec+fill(description,10)+'      261228   1'+origin+seq,
    (atx?'624':'627')+'031300012'+fill('TESTACCOUNT',17)+
      pad(atx?0:2500,10)+'031300010000001'+pad(count,4)+fill('RECEIVER',18)+'  1'+origin+seq
  ];
  for(let n=1;n<=count;n++)lines.push('705'+fill(info,80)+pad(n,4)+seq);
  lines.push('8'+service+pad(count+1,6)+hash+total+company+' '.repeat(25)+origin+seq);
  lines.push(fill('9000001'+pad(Math.ceil((count+5)/10),6)+pad(count+1,8)+hash+total,94));
  while(lines.length%10)lines.push('9'.repeat(94));
  assert.ok(lines.every(l=>Array.from(l).length===94));
  return lines.join('\n')+'\n';
}
function panel({records,valid}) {
  const {window}=new JSDOM('<main id="app"></main>',{runScripts:'outside-only'});
  const messages=[];
  window.acquireVsCodeApi=()=>({postMessage:m=>messages.push(m)});
  window.eval(fs.readFileSync('media/viewer.js','utf8'));
  const summary=summarize(records);
  function show(current){
    window.dispatchEvent(new window.MessageEvent('message',{data:{
      current,...group(records,current),count:records.length,selected:0,generation:1,summary,valid
    }}));
  }
  return {window,show,messages,doc:window.document};
}
for(const sec of ['CTX','ATX'])test(sec+' full 9,999 addenda through Moov and viewer',async()=>{
  const data=await read(file(sec,9999));
  assert.ok(data.valid);
  const {records}=data;
  const start=group(records,2);
  assert.equal(start.addenda.total,9999);
  assert.equal(start.records.length,11);
  assert.equal(start.addenda.notice,'');
  assert.equal(records[2].fields[6].name,sec==='ATX'?'originalTrace':'individualId');
  const {window,show,messages,doc}=panel(data);
  show(2);
  doc.querySelector('[aria-label="Next addenda page"]').click();
  assert.equal(messages.at(-1).index,13);
  const jump=doc.querySelector('[aria-label="Jump to addenda number"]');
  jump.value=9999;
  jump.dispatchEvent(new window.KeyboardEvent('keydown',{key:'Enter'}));
  assert.equal(messages.at(-1).index,10001);
  show(10001);
  assert.match(doc.body.textContent,/#9999/);
  assert.equal(doc.querySelectorAll('.fields').length,10);
  doc.querySelectorAll('.fields')[9].querySelectorAll('.field')[2].click();
  assert.equal(messages.at(-1).index,10001);
  assert.equal(records[10001].fields[3].raw,'9999');
  window.close();
});
test('strict uppercase reversal label scoped to company description',async()=>{
  for(const description of ['REVERSAL  ',' REVERSAL ','  REVERSAL','reversal','Reversal','REVERSALX','R EVERSAL']){
    const data=await read(file('CTX',1,'REVERSAL',description));
    const {window,show,doc}=panel(data);
    show(2);
    assert.equal(!!doc.querySelector('.reversal'),description.trim()==='REVERSAL');
    window.close();
  }
});
test('DNE and ENR subfields preserve payment data and exact nested selection',async()=>{
  for(const [sec,info,values] of [
    ['DNE','    DATE OF DEATH*082824*CUSTOMERSSN*000000000*AMOUNT*123.45\\',['082824','000000000','123.45']],
    ['DNE','DATE OF DEATH*010218*CUSTOMER SSN*#########*AMOUNT*$$$$.cc\\',['010218','#########','$$$$.cc']],
    ['ENR','22*03130001*2*TEST*000000000*TEST*USER*1\\',['22','03130001','2','TEST','000000000','TEST','USER','1']]
  ]){
    const text=file(sec,1,info);
    const data=await read(text);
    const r=data.records[3];
    assert.deepEqual(r.details.map(f=>f.raw),values);
    const {window,show,doc,messages}=panel(data);
    show(2);
    assert.ok(doc.body.textContent.includes(sec+' payment details'));
    for(const [i,f] of r.details.entries()){
      const b=bounds(r,f);
      assert.equal(text.split('\n')[b.line].slice(b.start,b.end),values[i]);
      const field=r.fields.length+i;
      assert.deepEqual(locate(data.records,3,b.start),{index:3,field});
      doc.querySelectorAll('.fields')[1].querySelectorAll('.field')[field].click();
      assert.equal(messages.at(-1).field,field);
      assert.equal(messages.at(-1).index,3);
    }
    window.close();
  }
  const bad=await read(file('DNE',1,'DATE OF DEATH*999999*CUSTOMER SSN*TEST*AMOUNT*123.45'));
  assert.match(bad.records[3].warning,/Cannot decode DNE/);
  assert.ok(!bad.records[3].details);
  assert.match(bad.records[3].fields[2].raw,/999999/);
});
test('CTX punctuation, Unicode and control characters remain inspectable without relaxing validation',async()=>{
  for(const [info,valid] of [['INV*~|^<script>&"\\é',true],['PAY💵*\t\u001d\u202e~',false]]){
    const text=file('CTX',1,info);
    const data=await read(text);
    const r=data.records[3];
    assert.equal(data.valid,valid);
    assert.equal(r.fields[2].raw.trimEnd(),info);
    const b=bounds(r,r.fields[3]);
    assert.equal(text.split('\n')[3].slice(b.start,b.end),'0001');
    assert.deepEqual(locate(data.records,3,b.start),{index:3,field:3});
    const {window,show,doc}=panel(data);
    show(2);
    assert.equal(doc.querySelectorAll('script').length,0);
    if(!valid){
      assert.match(r.warning,/U\+1F4B5 at column 7/);
      assert.match(doc.body.textContent,/U\+001D/);
    }else assert.ok(doc.body.textContent.includes(info));
    window.close();
  }
});
test('copied CTX reply counts, forward mismatches and offset entries',async()=>{
  const text=file('CTX',1).replace('0001RECEIVER','0017RECEIVER');
  const forward=await read(text);
  assert.match(group(forward.records,2).addenda.notice,/found 1/);
  const reply=await read(text.replace('705','799'));
  assert.match(group(reply.records,2).addenda.notice,/carried over/);
  const offset=await read(text.replace('0017RECEIVER','OFFSET      '));
  assert.equal(offset.records[2].layout,'entry');
});
test('TXP tax information and separate tax amounts',async()=>{
  const data=await read(file('CTX',1,'TXP*000000000*TEST*261231*S*100*I*250\\'));
  assert.deepEqual(data.records[3].details.filter(f=>f.name==='taxAmount').map(f=>f.raw),['100','250']);
  const {window,show,doc}=panel(data);
  show(3);
  assert.match(doc.body.textContent,/TXP payment details/);
  assert.match(doc.body.textContent,/\$2.50/);
  window.close();
});
test('Moov example files retain all source fields and their offsets',async()=>{
  const directory='../ach/examples/testdata/';
  for(const name of fs.readdirSync(directory).filter(s=>s.endsWith('.ach'))){
    const source=fs.readFileSync(directory+name,'utf8');
    const lines=source.split(/\r?\n/);
    const data=await read(source);
    assert.ok(data.valid,name);
    for(const r of data.records){
      assert.notEqual(r.layout,'raw',name);
      assert.ok(!r.warning,name);
      if(r.layout==='addenda05' && /^(dne|enr)-/.test(name))assert.ok(r.details.length>=3);
      for(const f of r.fields.concat(r.details||[])){
        const {line,start,end}=bounds(r,f);
        assert.equal(lines[line].slice(start,end),f.raw,name);
      }
    }
  }
});
test('compound C07 correction fields and R14 date interpretation',async()=>{
  const original=fs.readFileSync('../nacha-engine/samples/100-nocs.ach','utf8');
  const lines=original.split('\n');
  lines[3]='798C07'+lines[3].slice(6,35)+'031300012'+fill('TEST ACCOUNT',17)+'27 '+lines[3].slice(64);
  const data=await read(lines.join('\n'));
  assert.deepEqual(data.records[3].details.map(f=>f.raw),['031300012','TEST ACCOUNT','27']);
  const r=fs.readFileSync('../nacha-engine/samples/100-returns.ach','utf8').split('\n');
  r[3]='799R14'+r[3].slice(6,21)+'240831'+r[3].slice(27);
  const {show,doc,window}=panel(await read(r.join('\n')));
  show(3);
  assert.match(doc.body.textContent,/08\/31\/24/);
  window.close();
});
