'use strict'
const el=id=>document.getElementById(id)
const offline=window.MSL_ARCHIVE
const api=async path=>{
 if(offline)return offline[path]
 const res=await fetch('/v1/'+path,{signal:AbortSignal.timeout(6000),credentials:'omit'})
 if(res.status===404)return null
 if(!res.ok)throw Error('Index unavailable. Please retry.')
 return res.json()
}
const esc=s=>String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'","&#39;")
const short=s=>s.length>18?s.slice(0,8)+'…'+s.slice(-6):s
function money(s){
 if(!s)return 'N/A'
 const n=String(s).padStart(9,'0'),tail=n.slice(-8).replace(/0+$/,'')
 return n.slice(0,-8)+(tail?'.'+tail:'')+' MSL'
}
const link=(path,title)=>'<a href="#'+esc(path)+'">'+esc(title)+'</a>'
const hint=s=>'<span class="hint">'+esc(s)+'</span>'
const date=s=>new Date(s).toLocaleString()
const row=(a,b)=>'<div class="row"><div>'+a+'</div><div>'+b+'</div></div>'
const panel=(title,html,all='')=>'<article><h2>'+esc(title)+(all?link(all,'View all →'):'')+'</h2>'+html+'</article>'
function rows(kind,list){
 return list.map(x=>{
 if(kind==='registry')return row(link('registry/'+x.Contract,x.Name+' · '+x.Symbol)+hint(short(x.Contract)),esc(x.Standard))
 if(kind==='blocks')return row(link('blocks/'+x.Height,'#'+x.Height)+hint(date(x.Time)),x.Count+' tx'+hint(x.Bytes+' bytes'))
 if(kind==='transactions')return row(link('transactions/'+x.Hash,short(x.Hash))+hint('Block '+x.Height+' · '+x.Result),x.VMHash?esc((x.GasUsed||"—")+" gas"):esc(money(x.Amount))+hint(x.From?short(x.From):'Protocol action'))
 if(kind==='validators')return row(link('validators/'+x.ID,short(x.ID)),x.Proposed+' proposed')
 return row(link('addresses/'+x.Address,short(x.Address)),esc(money(x.Balance)))
 }).join('')||hint('No indexed records in this view.')
}
function metrics(s){
 const d=s.data
 const stats=[['Finalized block','#'+s.indexed_height],['Transactions',d.transactions],['Observed TPS',d.tps?.toFixed(3)??'N/A'],['Validators',d.validators]]
 const peak=Math.max(...d.counts,1)
 const bars=d.counts.map((n,i)=>'<rect x="'+i*10+'" width="7" y="'+(65-n/peak*63)+'" height="'+(2+n/peak*63)+'" rx="1" fill="#60e7ce"><title>'+n+' transactions</title></rect>').join('')
 return '<div class="stats">'+stats.map(([a,b])=>'<div>'+hint(a)+'<b>'+esc(b)+'</b></div>').join('')+'</div><article class="plot"><h2>Transactions per block</h2><svg aria-label="Transactions per block" viewBox="0 0 '+Math.max(10,d.counts.length*10)+' 68" preserveAspectRatio="none">'+bars+'</svg>'+hint('Last '+d.counts.length+' intervals · '+d.window_seconds.toFixed(1)+' s window · '+(d.interval?.toFixed(2)??'N/A')+' s average interval · Peak '+Math.max(0,...d.counts)+' tx/block')+'</article>'
}
const names={registry:"Token registry",blocks:'Blocks',transactions:'Transactions',addresses:'Accounts',tokens:'Native asset',validators:'Validators'}
function detail(v){
 const k=v.kind,x=v.data
 if(Array.isArray(x))return panel(names[k],rows(k,x))
 const paths={Height:'blocks',Parent:'blocks',From:'addresses',To:'addresses',Proposer:'validators'}
 const labels={Payment:'Payment ID',PreviousStateRoot:'Previous state root',Amount:'Amount',Time:'Local time',supply_raw:'Supply',Proposed:'Blocks proposed',Result:'Execution',Fee:'Network fee',Bytes:'Size in bytes',Count:'Transactions'}
 let fields=''
 for(const [key,val] of Object.entries(x)){
 if(val==='')continue
 let text=['Fee','Amount','Balance','supply_raw'].includes(key)?money(val):key==='Time'?date(val):val??'N/A'
 fields+='<dt>'+esc(labels[key]||key)+'</dt><dd>'+(paths[key]?link(paths[key]+'/'+val,text):esc(text))+'</dd>'
 }
 if(v.block_hash)fields+='<dt>Block hash</dt><dd>'+esc(v.block_hash)+'</dd>'
 if(k==='blocks')fields+='<dt>Post-state root</dt><dd>'+esc(v.post_state_root||'N/A')+'</dd>'
 let html=panel(({contracts:'Deployed contract',blocks:'Finalized block',transactions:'Transaction',addresses:'Account',validators:'Validator'})[k]||names[k],'<dl>'+fields+'</dl><button id="print">Print / Save PDF</button>')
 if(k==='registry')html+=panel('Contract check',link('contracts/'+x.Contract,'Compare deployed runtime')+hint('Supply values use token base units. Gas is paid only in native MSL.'))
 if(k==='contracts')html+=panel('Verify runtime','<label>Expected runtime bytecode <textarea id="expected" rows="4" placeholder="0x…"></textarea></label> <button id="compare">Compare</button> <output id="match"></output>')
 if(v.transactions)html+=panel('Included transactions',rows('transactions',v.transactions))
 if(v.accounts)html+=panel('Indexed accounts',rows('addresses',v.accounts))
 return html
}
let round=0
async function render(){
 const turn=++round
 try{
 const [route,cursor]=location.hash.slice(1).split('~')
 const s=await api('status')
 if(turn!==round)return
 el('health').textContent=s.status
 el('health').className=s.status==='synced'?'ok':''
 el('chain').textContent='MSL · '+s.network.slice(0,10)+'… · '+(s.archive?'SIGNED ARCHIVE':'OBSERVER INDEX')
 el('stamp').textContent=({archive:'Historical data only',synced:'Observer checkpoint',stale:'Sync delayed · Last known data',disputed:'Conflict · Updates stopped'})[s.status]+' · Block '+s.indexed_height+' · '+date(s.as_of)
 let runtime,html
 if(!route||route==='home'){
 const [b,t]=await Promise.all([api('blocks'),api('transactions')])
 html=metrics(s)+'<div class="grid">'+panel('Latest blocks',rows('blocks',b.data.slice(0,5)),'blocks')+panel('Latest transactions',rows('transactions',t.data.slice(0,5)),'transactions')+'</div>'+panel('Checkpoint','<dl><dt>Network ID</dt><dd>'+esc(s.network)+'</dd><dt>State root</dt><dd>'+esc(s.state_root)+'</dd></dl>')
 }else{
 if(!/^(blocks|transactions|addresses|validators|tokens|contracts|search)(\/[\w-]{1,96})?$/.test(route)||cursor&&!/^\d+$/.test(cursor))throw Error('Invalid search')
 let path=route.replace('search/','search?q=')
 if(cursor)path+=(path.includes('?')?'&':'?')+'cursor='+cursor
 const x=await api(path)
 runtime=x?.data?.Runtime
 html=x?detail(x):panel('No match',hint('Check the network and the signed height. Searches only use this index.'))
 if(x?.next_cursor)html+='<a class="more" href="#'+esc(route)+'~'+x.next_cursor+'">Next page →</a>'
 }
 if(turn!==round)return
 el('results').innerHTML=html
 if(el('compare'))el('compare').onclick=()=>{const code=el('expected').value.trim().toLowerCase();el('match').textContent=/^0x([a-f0-9]{2})+$/.test(code)&&code===runtime?'Runtime matches the indexed checkpoint':'No match. Check runtime bytecode.'}
 if(el('print'))el('print').onclick=()=>window.print()
 }catch(e){if(turn===round){el('health').textContent='Unavailable';el('results').textContent=e.message}}
}
el('find').onsubmit=e=>{
 e.preventDefault()
 let q=el('term').value.trim()
 if(!/^[\w-]{1,96}$/.test(q)){el('stamp').textContent='Enter a block number, hash or address.';return}
 if(/^[0-9a-f]{40}$|^[0-9a-f]{64}$/i.test(q))q=q.toLowerCase()
 if(q.toLowerCase()==='msl')q='MSL'
 location.hash='search/'+q
}
window.onhashchange=()=>{window.scrollTo(0,0);render()}
render()
if(!offline){
 const stream=new EventSource('/v1/events')
 stream.addEventListener('block.finalized',render)
 stream.onerror=()=>{el('health').textContent='Reconnecting'}
}
