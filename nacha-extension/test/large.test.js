const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {indexFile}=require('../out/large');
const source='../load-test/inbound-2m.ach';
test('large file mode reads individual records and skips validation of fragments',async()=>{
  const index=await indexFile('../nacha-engine/samples/100-returns.ach',new AbortController().signal);
  try {
    assert.equal(index.summary.returns,100);
    const entry=await index.page('./bin/nacha',201);
    assert.equal(entry.first,200);
    assert.equal(entry.records[1].line,202);
    assert.equal(entry.records[1].layout,'return');
    assert.equal(entry.valid,undefined);
    assert.equal((await index.page('./bin/nacha',203)).records[0].layout,'fileControl');
  }finally{await index.close();}
});
test('two million entries and random access to tail and 9999th addenda',{skip:!fs.existsSync(source)},async()=>{
  const index=await indexFile(source,new AbortController().signal);
  try{
    assert.equal(index.count,4320380);
    const s=index.summary;
    assert.deepEqual([s.entries,s.batches.length,s.nocs,s.returns],[2000000,201,250000,250000]);
    const ctx=await index.page('./bin/nacha',s.batches[2].header+10000);
    assert.equal(ctx.addenda.total,9999);
    assert.equal(ctx.records.at(-1).fields[3].raw,'9999');
    assert.equal((await index.page('./bin/nacha',s.footer-2)).records.at(-1).layout,'iatReturn');
    assert.equal((await index.page('./bin/nacha',s.footer)).records[0].line,4320377);
  }finally{await index.close();}
});

const {fieldAt,recordAt,sourceWindow,SOURCE_ROWS}=require('../out/large');
test('cursor window follows 2m fixture through page boundaries and the last batch',{skip:!fs.existsSync(source)},async()=>{
  const index=await indexFile(source,new AbortController().signal);
  try {
    const cases=[[2,30,'amount'],[3,6,'paymentInformation'],[19999,0,'recordType'],
      [20000,0,'recordType'],[50005,84,'sequenceNumber'],[4320376,23,'hash']];
    for(const [current,column,name] of cases){
      const {first,last}=sourceWindow(current,index.count);
      const lines=(await index.source(first,last)).split('\n');
      assert.equal(lines.length,SOURCE_ROWS);
      const page=await index.page('./bin/nacha',current);
      const row=recordAt(page,current);
      assert.equal(lines[current-first],row.fields.map(f=>f.raw).join(''));
      assert.equal(row.fields[fieldAt(row,column)].name,name);
      assert.equal(recordAt(page,first-1),undefined);
    }
    const page=await index.page('./bin/nacha',50005);
    assert.equal(recordAt(page,40007),undefined);
    assert.equal(recordAt(page,40006).layout,'ctxEntry');
    const dne=await index.page('./bin/nacha',160009);
    const row=recordAt(dne,160009);
    assert.equal(fieldAt(row,row.details[0].start-1),row.fields.length);
  } finally {await index.close();}
});
