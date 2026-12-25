/* No requests leave this process. Inputs model nominal and malformed server responses. */
const assert=require('node:assert/strict')
global.location=new URL("https://www.bilibili.com/video/BV0000000001/")
let output
global.fetch=async(url,opts)=>{
  if(String(url).endsWith("/nav")) return {ok:true,json:async()=>({code:0,data:{isLogin:true,mid:42}})};
  assert.equal(opts.method,"GET")
  assert.equal(opts.credentials,"include")
  return {ok:true,json:async()=>({code:0,data:output})}
}
require("../../ui/extension/account.js")
const read=yaoAccount.read
const bv=i=>'BV'+String(i).padStart(10,"0")
const row=i=>({bvid:bv(i),title:"T"+i,pic:"https://i0.hdslb.com/bfs/example.jpg",duration:42})
const post=i=>({type:"DYNAMIC_TYPE_AV",modules:{module_author:{name:"Fixture",mid:1,pub_ts:1700000200-i},module_dynamic:{major:{archive:{...row(i),cover:row(i).pic,duration_text:"01:21"}}}}})
async function main(){
  for(const start of [16,15]){
    output={items:Array.from({length:15},(_,i)=>post(1+i)),offset:"cursor-A",has_more:true}
    const first=await read("updates","",1)
    output={items:Array.from({length:20},(_,i)=>post(start+i)),offset:"cursor-B",has_more:false}
    const second=await read("updates",first.next,2)
    const combined=[...first.rows,...second.rows]
    assert.equal(combined.length,start===15?34:35)
    assert.ok(combined.every(x=>x.seconds===81&&!!x.image))
    const unique=new Set(combined.map(x=>x.key)).size
    console.log("feed with",start===15?1:0,"overlap: rows",combined.length,"unique",unique)
    assert.equal(unique,combined.length)
  }
  output={items:[{type:'DYNAMIC_TYPE_WORD'}],offset:'opaque',has_more:true}
  const empty=await read("updates","",1)
  output={items:[post(1),post(1)],offset:'opaque',has_more:true}
  const repeated=await read("updates",empty.next,2)
  assert.equal(empty.rows.length,0);assert.ok(empty.more)
  assert.equal(repeated.rows.length,1);assert.equal(repeated.more,false)
  console.log("filtered empty page continues, duplicate within a page removed, non-moving cursor stops")
  const list=Array.from({length:593},(_,i)=>row(i+1))
  output={count:593,list}
  const watch=await read("watchQueue","",1)
  assert.equal(watch.rows.length,593);assert.equal(watch.rows[592].key,bv(593)+":1")
  const all=await read("later","",30)
  assert.equal(all.rows.length,13);assert.equal(all.more,false)
  console.log("full watch payload: queue 593, later page 30 has 13")
  output={count:593,list:list.slice(0,20),has_more:true}
  await assert.rejects(read("watchQueue","",1),/不完整/)
  output={count:593}
  await assert.rejects(read("watchQueue","",1),/格式异常/)
  output={list:[row(1),row(1),{...row(2),state:-1},{...row(3),title:"已失效视频"},row(4)]}
  assert.deepEqual((await read("watchQueue","",1)).rows.map(r=>r.key),[bv(1)+":1",bv(4)+":1"])
  console.log('duplicates and unavailable watch rows filtered')
}
main().catch(e=>{console.error(e);process.exitCode=1})
