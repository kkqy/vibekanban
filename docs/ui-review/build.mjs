// 运行 node docs/ui-review/build.mjs 即可生成不依赖服务器的评审文件。
import {readFileSync,writeFileSync} from 'node:fs'
import {fileURLToPath} from 'node:url'
import {createServer} from 'node:http'
import {groups,designs} from './catalog.mjs'
import {audit,elements,partGroups} from './parts.mjs'
import {media} from './media.mjs'
import currentUI from './baseline.mjs'

const read=p=>readFileSync(new URL(p,import.meta.url),'utf8')
const extraIcons = {
  image:'<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m5 19 9-9 7 7"/>',
  video:'<rect x="2" y="5" width="14" height="14" rx="2"/><path d="m16 10 6-4v12l-6-4z"/>',
  sound:'<path d="M3 10v4M7 6v12M12 3v18M17 7v10M21 10v4"/>',
  laptop:'<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M1 20h22"/>',
  star:'<path d="m12 3 2.9 5.9 6.6 1-4.8 4.6 1.1 6.5-5.8-3.1L6.2 21l1.1-6.5-4.8-4.6 6.6-1z"/>',
  pair:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M12 4v16"/>',
  book:'<path d="M12 6q-4-3-10-2v15q5-1 10 2 5-3 10-2V4q-6-1-10 2v15"/>',
  open:'<path d="M14 4h6v6M20 4 9 15M10 5H5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-5"/>'
}
export const icons=read('../../web/icons.js').replace('export function icon','function icon')+'\nObject.assign(paths,'+JSON.stringify(extraIcons)+')'
export const logo=read('../../web/logo.svg').trim()
export const pages=Object.fromEntries(groups.flatMap(([, ,handler,items],group)=>items.map(([id,name,desc,custom])=>[id,{name,desc,handler:custom||handler,group}])))
export const json=value=>JSON.stringify(value).replaceAll('<','\\u003c')
export function preview(elements={},media={},files=['core','board','flow','admin','tasks','project','files','elements']){
  const js=files.map(name=>read(name+'.js')).join('\n')
  const css=files.map(name=>read(name+'.css')).join('\n')
  return `<!doctype html><html lang="zh-CN" class="VARIANT"><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}</style><body><div id="app"></div><div id="notice" role="status" hidden></div><script>
    (()=>{
      const {groups,pages,elements,media,logoSVG}=${json({groups,pages,elements,media,logoSVG:logo})}
      ${icons}
      ${js}
    })()
  </script></body></html>`
}

async function build() {
  const src=preview(elements,media)
  const baseline=await currentUI()
  for(const [id,doc] of Object.entries(baseline.docs)){
    baseline.docs[id]=doc.replaceAll('REVIEW_AUDIO',media.audio).replaceAll('REVIEW_VIDEO',media.video)
  }
  for(const key of Object.keys(pages))if(!baseline.docs[key])throw Error('缺少改版前参照 '+key)
  for(const el of Object.values(elements))if(!pages[el.page])throw Error('控件对应场景不存在 '+el.id)
  const data={groups,pages,designs,logo,partGroups,elements,audit,src,baseline}
  const js=`const {groups,pages,designs,logo,partGroups,elements,audit,src,baseline}=${json(data)}
${icons}
${read('compare.js')}
${read('gallery.js')}`
  new Function(js)
  new Function(src.split('<script>')[1].split('</script>')[0])
  const html=read('gallery.html').replace('/* 评审器样式 */',()=>read('gallery.css')).replace('/* 评审器逻辑 */',()=>js)
  writeFileSync(new URL('../ui-review.html',import.meta.url),html)
  console.log('已生成 docs/ui-review.html，'+Object.keys(pages).length+' 个场景，'+Object.keys(elements).length+' 个控件，'+Object.keys(baseline.docs).length+' 份改版前参照。')
  if(process.argv.includes('--preview')){
    createServer((req,res)=>{
      if(req.url!=='/')return res.writeHead(404).end()
      res.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store'}).end(read('../ui-review.html'))
    }).listen(18771,'127.0.0.1',()=>console.log('本机预览 http://127.0.0.1:18771/'))
  }
}
if(process.argv[1]===fileURLToPath(import.meta.url))await build()
