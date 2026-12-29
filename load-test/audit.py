"""Check the serialized fixture independently of Moov. Run with Python 3."""
from collections import Counter
from pathlib import Path
import json
directory=Path(__file__).parent
sec_counts=Counter()
types=Counter()
codes=Counter()
responses=Counter()
counts=[0]*4
n_batches=n_entries=n_returns=n_nocs=forward02=forward05=0
expect=None
with (directory/'inbound-2m.ach').open('rb') as f:
 for i,line in enumerate(f,1):
  assert len(line)==95 and line[94:]==b'\n',(i,len(line))
  r=line[:94]
  k=r[:1]
  if k==b'5':
   sec=r[50:53].decode()
   n_batches+=1
   assert int(r[87:])==n_batches
   sums=[0]*4
  elif k==b'6':
   assert expect is None
   n_entries+=1
   assert int(r[87:])==n_entries
   assert r[78:79]==b'1'
   expect=b'forward' if n_entries<=1500000 else b'98' if sec=='COR' else b'99'
   sec_counts[sec]+=1
   codes[r[1:3].decode()]+=1
   sums[0]+=1
   sums[1]+=int(r[3:11])
   sums[2 if int(r[2:3])>=5 else 3]+=int(r[29:39])
   trace=r[79:]
   seq=0
  elif k==b'7':
   sums[0]+=1
   t=r[1:3]
   types[t.decode()]+=1
   if t==b'05':
    seq+=1
    assert int(r[83:87])==seq and r[87:]==trace[8:]
    if seq==1:
     assert expect==b'forward'
     forward05+=1
     expect=None
   elif t==b'02':
    assert expect==b'forward' and r[79:]==trace
    forward02+=1
    expect=None
   elif t in (b'98',b'99'):
    assert expect==t and r[79:]==trace
    responses[r[3:6].decode()]+=1
    n_returns+=t==b'99'
    n_nocs+=t==b'98'
    expect=None
  elif k==b'8':
   assert expect is None
   assert [int(r[4:10]),int(r[10:20]),int(r[20:32]),int(r[32:44])]==[sums[0],sums[1]%10**10,*sums[2:]]
   counts=[x+y for x,y in zip(counts,sums)]
  elif k==b'9' and r!=b'9'*94:
   assert int(r[1:7])==n_batches
   blocks=int(r[7:13])
   assert [int(r[13:21]),int(r[21:31]),int(r[31:43]),int(r[43:55])]==[counts[0],counts[1]%10**10,*counts[2:]]
  else: assert (i==1 and k==b'1') or r==b'9'*94
assert blocks*10==i and n_entries==2000000 and forward02+forward05==1500000 and n_returns==n_nocs==250000
print(json.dumps(dict(entries=n_entries,records=i,batches=n_batches,inbound05=forward05,inbound02=forward02,returns=n_returns,nocs=n_nocs,bySEC=sec_counts,addenda=types,transactions=codes,responses=responses),indent=2))
