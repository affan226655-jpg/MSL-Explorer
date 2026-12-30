// Run against a locally generated archive, not a public network.
const {chromium}=require('playwright-core')
const assert=require('node:assert/strict')
;(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--no-sandbox']})
 try{
 for(const url of process.argv.slice(2)){
 const p=await browser.newPage({viewport:{width:360,height:800}})
 const errors=[]
 p.on('pageerror',e=>errors.push(e.message))
 p.on('request',r=>{if(!r.url().startsWith(url))errors.push(r.url())})
 await p.goto(url,{waitUntil:'domcontentloaded'})
 await p.waitForSelector('.stats',{timeout:5000})
 assert.equal(await p.textContent('#health'),'archive')
 const search=async text=>{await p.fill('#term',text);await p.click('#find button')}
 await search('10')
 await p.waitForSelector('#print')
 assert.equal(await p.locator('.row').count(),4)
 await p.locator('.row a').first().click()
 await p.getByText('Payment ID',{exact:true}).waitFor()
 await p.locator('dd a').first().click()
 await p.locator('h2').first().waitFor()
 await search('99999')
 await p.getByText('No match',{exact:true}).waitFor()
 await p.locator('nav a').first().click()
 await p.locator('.more').click()
 await p.getByText('#120',{exact:true}).waitFor()
 for(const name of ['Validators','MSL','Transactions']){
 await p.getByRole('link',{name,exact:true}).first().click()
 await p.waitForTimeout(100)
 assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
 }
 assert.deepEqual(errors,[])
 console.log('PASS mobile archive search, pagination, links, overflow, requests',url.split(':')[0])
 await p.close()
 }
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
