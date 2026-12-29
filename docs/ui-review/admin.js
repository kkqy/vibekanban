// 代理、供应商和维护共用同一批示例数据。每个方案独立保留选择与草稿。
function adminPage(id, v, s) {
  const inputs = s.inputs ||= {}
  const clients = ['Codex', 'Claude Code', 'Gemini CLI', 'OpenCode']
  const project = s.project
  const native = '原生配置'
  const baseModel = 'gpt-5.4'
  const versions = s.adVersions ||= ['0.118.0', '2.1.20', '0.25.0', '']
  const packages = ['@openai/codex', '@anthropic-ai/claude-code', '@google/gemini-cli', 'opencode-ai']
  const cli = ['codex','claude','gemini','opencode']
  const clientKeys = ['CODEX_API_KEY','ANTHROPIC_API_KEY','GEMINI_API_KEY','OPENAI_API_KEY']
  const keys = s.adKeys ||= [
    ['TEAM_API_KEY','研发网关','已保存',true],
    ['CODEX_API_KEY','Codex','环境变量',true],
    ['ANTHROPIC_API_KEY','Claude Code','已保存',false],
    ['GEMINI_API_KEY','Gemini CLI','未配置',false],
    ['OPENAI_API_KEY','OpenCode','未配置',false],
    ['DOCS_TOKEN','文档检索','已保存',false],
    ['QA_KEY','测试网关','未配置',false],
  ]
  const profiles = s.adProfiles ||= [
    {name:'功能开发',c:0,source:'跟随默认',launch:'跟随默认',model:'',instruction:'先定位受影响的模块。改动后运行相关测试，说明验证结果。'},
    {name:'代码审查',c:1,source:'研发网关',launch:'跟随默认',model:'claude-sonnet-4-6',instruction:'按影响范围整理问题，给出文件位置和修改建议。'},
    {name:'文档整理',c:2,source:'原生配置',launch:'自动查找',model:'gemini-2.5-flash',instruction:'整理变更清单，补齐用户文档中的操作说明。'},
    {name:'回归验证',c:0,source:'跟随默认',launch:'快速验证',model:'gpt-5-mini',instruction:'只运行相关测试，列出失败项与复现步骤。'},
  ]
  const defaultFor = name => s['adDefault'+name] ?? ({docs:2,components:1}[workspaces.get(name).projectKind]??0)
  const active = defaultFor(project)
  const projectProfile = profiles[active]
  const usedBy = index => s.projects.filter(name=>defaultFor(name)===index)
  const extensions = s.adMcp ||= [
    ['文档检索','查询接口说明与参数示例','Streamable HTTP','~/.codex/config.toml',[0,1]],
    ['浏览器调试','验证界面与交互','本地命令','~/.claude.json',[0,2]],
    ['旧版工单','读取历史工单','SSE','~/.config/opencode.json',[1]],
  ]
  const skills = s.adSkills ||= [
    ['变更审查','检查新增代码与兼容性','技能','~/.agents/skills/review',[1,0],'## 检查本次变更\n\n1. 对照任务目标阅读差异。\n2. 关注输入边界、旧数据与失败路径。\n3. 复核相关测试，记录未验证项。\n\n## 输出格式\n\n按严重程度列出问题，注明文件、行号和复现条件。'],
    ['接口文档','更新调用示例与错误说明','技能','~/.claude/skills/api-docs',[2],'## 更新接口文档\n\n检查参数名、响应字段和错误码。\n\n每个接口至少保留一段可复用的请求样例。'],
    ['发布清单','整理面向用户的版本说明','技能','看板创建',[],'## 写作要求\n\n按功能、修复和兼容性分类。\n\n逐条说明用户可以感知的变化。'],
  ]
  const protocols = ['Responses','Chat','Messages','Gemini']
  const suppliers = s.adSources ||= [
    {name:'研发网关',url:'https://ai.yunzhou.example/v1',key:'TEAM_API_KEY',apis:['Responses','Messages','Chat'],model:baseModel,models:[
      [baseModel,'GPT 5.4','400000','128000','高',true],
      ['gpt-5-mini','GPT 5 mini','400000','128000','支持'],
      ['claude-sonnet-4-6','Claude Sonnet 4.6','200000','64000','支持'],
      ['gemini-2.5-flash','Gemini 2.5 Flash','1048576','65536','支持'],
    ]},
    {name:'测试网关',url:'https://qa.yunzhou.example/v1',key:'QA_KEY',apis:['Chat'],model:'',models:[]},
    {name:'本机服务',url:'http://127.0.0.1:8317',key:'',apis:['Chat'],model:'qwen3-coder',models:[['qwen3-coder','Qwen3 Coder','262144','65536','不支持',true]]},
    {name:'旧版审查接口',url:'',key:'ANTHROPIC_API_KEY',apis:['Messages'],model:'claude-sonnet-4-6',models:[]},
  ]
  const supplier = suppliers[s.adSource || 0] || suppliers[0]
  const clientId = Number(s.adClient || 0)
  const client = clients[clientId]
  const clientDefaults = s.adDefaults ||= ['研发网关',native,native,native]
  const activeLaunch = s.adActiveLaunch ||= ['团队开发','自动查找','自动查找','自动查找']
  const plans = s.adPlans ||= [
    [['团队开发','','work',''],['快速验证','/opt/bin/codex','check','gpt-5-mini']],
    [['本机审查','','/config/claude/settings.json','']],
    [['文档生成','','/home/runner','']], [['团队账号','','/config/opencode.json','']],
  ]
  const agentTabs = [['agents','代理配置'],['clients','客户端'],['extensions','MCP 服务'],['skills','技能']]
  const systemTabs = [['settings','运行设置'],['keys','密钥'],['storage','存储与清理'],['backup','项目备份']]
  const input = (name, value='', placeholder='', type='text', attrs='') =>
    '<input type="'+type+'" name="ad'+name+'" value="'+esc(String(value))+'" placeholder="'+esc(placeholder)+'" '+attrs+'>'
  const typed = (name, initial='') => inputs['ad'+name] ?? initial
  const number = (name, value, min=0) => input(name,value,'','number','min="'+min+'" step="1"')
  const area = (name, value, rows=3, hint='') =>
    '<textarea name="ad'+name+'" rows="'+rows+'" placeholder="'+esc(hint)+'">'+esc(value)+'</textarea>'
  const check = (name,label,yes=false,disabled=false) => '<label class="adm-check"><input type="checkbox" '+(disabled?'disabled':'name="ad'+name+'"'+(yes?' checked':''))+'>'+esc(label)+'</label>'
  const join = parts => parts.filter(Boolean).join('')
  const row = (...parts) => '<div class="row adm-row">'+join(parts)+'</div>'
  const cols = (...parts) => '<div class="adm-cols">'+join(parts)+'</div>'
  const stack = (...parts) => '<div class="adm-stack">'+join(parts)+'</div>'
  const note = (message,tone='') => '<p class="adm-note '+tone+'">'+icon(tone?'error':'info',16)+'<span>'+esc(message)+'</span></p>'
  const hint = message => '<p class="muted small">'+esc(message)+'</p>'
  const mono = label => '<code class="mono adm-code">'+esc(label)+'</code>'
  const facts = pairs => '<dl class="adm-facts">'+pairs.map(([key,value])=>'<dt>'+esc(key)+'</dt><dd>'+esc(String(value))+'</dd>').join('')+'</dl>'
  // 保留当前页的展开位置，调整客户端例外时仍可继续编辑同一组字段。
  const openSections = new Map([...document.querySelectorAll('.adm-'+id+' [data-ad-section]')].map(el=>[el.dataset.adSection,el.open]))
  const details = (label,content,open=false,key=label) => '<details class="adm-more" data-ad-section="'+esc(key)+'" '+((openSections.get(key)??open)?'open':'')+'><summary>'+esc(label)+'</summary>'+content+'</details>'
  const set = (key,value) => '@ad'+key+'='+value
  const pick = (key,items,initial=items[0]) => choice('ad'+key, items, initial)
  const primary = (label,target,glyph='') => btn(label,target,glyph,'primary')
  const mini = (label,target,glyph='') => btn(label,target,glyph,'mini')
  const seq = n => String(n+1).padStart(2,'0')
  const page = (name,actions,content,sub='') => '<div class="adm adm-'+id+'">'+title(name,actions,sub)+content+'</div>'
  const agentNav = () => '<div class="adm-tabs">'+tabs(agentTabs,id)+
    btn(project+' 默认代理　'+(projectProfile?.name||'暂未设置'),'projectSettings','flag','ghost mini')+'</div>'
  const systemNav = () => '<div class="adm-tabs">'+tabs(systemTabs,id)+
    (id==='backup'?'':btn(project+' 的项目设置','projectSettings','folder','ghost mini'))+'</div>'
  const status = (name='') => keys.find(k=>k[0]===name)?.[2] || '未配置'
  const unavailable = src => src.key && status(src.key)==='未配置'
  const sourceOf = p => p.source==='跟随默认'?clientDefaults[p.c]:p.source
  const modelOf = p => p.model || plans[p.c].find(x=>x[0]===(p.launch==='跟随默认'?activeLaunch[p.c]:p.launch))?.[3] ||
    suppliers.find(src=>src.name===sourceOf(p))?.model || '客户端默认'
  const route = (apis,c,open='') => {
    const api = ['Responses','Messages','Gemini',open||apis[0]][c]
    return apis.includes(api)?'直连 '+api:api+' 转接至 '+apis[0]
  }
  // 页内操作随当前预览更新，切页仍交给评审器统一处理。
  if (!document.adHandlers) {
    document.addEventListener('keydown',event=>{
      const el = event.target.closest('.adm-item,.adm-jumps button')
      if (!el || !['ArrowUp','ArrowDown','ArrowLeft','ArrowRight'].includes(event.key)) return
      event.preventDefault()
      const items = [...el.parentElement.querySelectorAll('button')]
      const delta = ['ArrowUp','ArrowLeft'].includes(event.key)?-1:1
      const next = items[(items.indexOf(el)+delta+items.length)%items.length]
      next.focus()
      next.click()
    })
    document.addEventListener('click', event=>{
      const link = event.target.closest('[data-ad-jump]')
      if (link) {
        const n=link.dataset.adJump
        state['adSection'+state.page]=n
        const main=link.closest('main')
        for (const tab of link.parentElement.children) tab.setAttribute('aria-current',tab===link?'location':'false')
        const target=main.querySelector('[data-ad-part="'+n+'"]')
        target.focus({preventScroll:true})
        main.scrollTop+=target.getBoundingClientRect().top-main.getBoundingClientRect().top-16
        return
      }
      const suggestion = event.target.closest('[data-ad-model]')
      if (suggestion) {
        const name = suggestion.dataset.adOutput
        const el = document.querySelector('[name="'+name+'"]')
        el.value = state.inputs[name] = suggestion.dataset.adModel
        suggestion.closest('details').open=false
        el.focus()
        return
      }
      const el = event.target.closest('[data-ad-action]')
      if (el) document.adHandlers[el.dataset.adAction]()
    })
    document.addEventListener('input',event=>{
      const el = event.target
      if (el.hasAttribute('data-ad-lookup')) {
        const list=el.closest('.adm-suggest')
        const buttons=[...list.querySelectorAll('[data-ad-model]')]
        for (const button of buttons) button.hidden=!button.textContent.toLowerCase().includes(el.value.trim().toLowerCase())
        list.querySelector('p').hidden=buttons.some(button=>!button.hidden)
        return
      }
      if (!el.dataset.adSearch || event.isComposing) return
      const cursor = el.selectionStart
      state[el.dataset.adSearch] = el.value
      paint()
      const next = document.querySelector('[data-ad-search="'+el.dataset.adSearch+'"]')
      next.focus({preventScroll:true})
      next.setSelectionRange(cursor,cursor)
    })
  }
  const actions = document.adHandlers = []
  function action(label,fn,glyph='',style='') {
    return '<button class="btn '+style+'" data-ad-action="'+(actions.push(fn)-1)+'">'+(glyph?icon(glyph,16):'')+esc(label)+'</button>'
  }
  const visit = (target,changes,message) => {
    Object.assign(s,changes)
    if (target===id) paint()
    else go(target)
    if (message) notice(message)
  }
  const link = (label,target,changes,glyph='',style='') => action(label,()=>visit(target,changes),glyph,style)
  const search = (key,hint) => '<label class="adm-search">'+icon('search',16)+'<input type="search" data-ad-search="ad'+key+'" placeholder="'+esc(hint)+'" aria-label="'+esc(hint)+'" value="'+esc(s['ad'+key]||'')+'"></label>'
  const matches = (key,...values) => values.join(' ').toLowerCase().includes((s['ad'+key]||'').trim().toLowerCase())
  const empty = (label,target='') => stack(hint(label),target)
  function confirmInline(label,key,message,fn) {
    if(s.adConfirm!==key) return btn(label,set('Confirm',key),'trash','danger mini')
    return stack(note(message,'bad'),row(btn('取消',set('Confirm','no')),action('确认'+label,()=>{s.adConfirm='';fn()},'trash','danger')))
  }
  const toggle = (label,on,fn,disabled=false) =>
    '<button class="adm-toggle" aria-pressed="'+on+'" '+(disabled?'disabled':'data-ad-action="'+(actions.push(fn)-1)+'"')+'>'+icon(on?'check':'plus',14)+esc(label)+'</button>'
  function flip(array,value,on=!array.includes(value)) {
    if (on && !array.includes(value)) array.push(value)
    if (!on && array.includes(value)) array.splice(array.indexOf(value),1)
  }
  // 工作台平铺编辑区，控制台按属性组定位，纸页按栏对照，画布点选阶段，收件箱常驻导航和摘要。
  function form(name,back,scope,blocks,summary,save,tools='',nav='') {
    const key = 'Section'+id
    const current = Math.min(Number(s['ad'+key]||0),blocks.length-1)
    const section = ([label,glyph,body],i) => '<section class="adm-panel adm-section" tabindex="-1" data-ad-part="'+i+'"><h3><span class="adm-step">'+(v==='c'?seq(i):icon(glyph,17))+'</span>'+esc(label)+'</h3><div class="adm-stack">'+body+'</div></section>'
    const jumps = '<div class="adm-jumps">'+blocks.map(([label,glyph],i)=>
      '<button '+(v==='e'?'data-ad-jump="'+i+'"':'data-go="'+set(key,i)+'"')+
      ' aria-current="'+(i===current?'location':'false')+'">'+(v==='d'?'<span>'+seq(i)+'</span>':icon(glyph,16))+esc(label)+(v==='e'?icon('right',15):'')+'</button>').join('')+'</div>'
    const end = '<div class="adm-end row">'+save+'</div>'
    const review = '<aside class="adm-panel adm-review"><h3>'+icon('target',17)+'影响范围</h3>'+hint(scope)+summary+'</aside>'
    const one = section(blocks[current],current)
    const fields = '<div class="adm-fields adm-count-'+blocks.length+'">'+blocks.map(section).join('')+'</div>'
    const side = '<div class="adm-stack adm-lock">'+review+end+'</div>'
    let body
    if (v==='a') body = '<div class="adm-work">'+fields+side+'</div>'
    if (v==='b') body = '<div class="adm-console"><div class="adm-files"><b>'+icon('folder',15)+'属性</b>'+jumps+'</div><div class="adm-stack">'+one+end+'</div>'+review+'</div>'
    if (v==='c') body = '<div class="adm-paper"><div class="adm-lead">'+hint(scope)+end+'</div>'+fields+'<div class="adm-proof">'+summary+'</div></div>'
    if (v==='d') body = jumps+'<div class="adm-work">'+one+side+'</div>'
    if (v==='e') body = '<div class="adm-focus"><div class="adm-stack adm-lock">'+jumps+review+'</div><div class="adm-stack">'+fields+end+'</div></div>'
    return page(name,join([back&&btn(back[1],back[0],'left','ghost'),tools]),nav+body)
  }
  // 列表项共享选中状态。纸页展开全文，控制台提供树形定位，画布展示连接顺序。
  function collection(items,key,caption,selected,show,reset) {
    if(!items.length) return '<div class="adm-panel">'+empty('没有匹配的结果。',reset)+'</div>'
    if (v==='e') items.sort((a,b)=>Number(b.tone==='warn')-Number(a.tone==='warn'))
    const current = items.find(it=>it.index===Number(selected)) || items[0]
    const button = (it,i) => {
      const chain = v==='d' && it.chain
      return '<button class="adm-item" aria-pressed="'+(it===current)+'" data-go="'+set(key,it.index)+'">'+
        (v==='b'?'<span class="adm-index mono">'+seq(i)+'</span>':'')+
        '<span class="adm-mark">'+icon(it.glyph,v==='b'?15:20)+'</span><span class="adm-caption"><strong>'+esc(it.name)+'</strong>'+
        (chain?'<span class="adm-chain">'+it.chain.map(x=>'<span>'+esc(x)+'</span>').join(icon('arrow',14))+'</span>':'<small>'+esc(it.sub)+'</small>')+'</span>'+
        (it.state?badge(it.state,it.tone):'')+icon('right',15)+'</button>'
    }
    if (v==='c') return '<div class="adm-ledger adm-count-'+Math.min(items.length,4)+'">'+items.map((it,i)=>
      '<section class="adm-entry"><span class="adm-index">'+seq(i)+'</span>'+show(it,true)+'</section>').join('')+'</div>'
    const pending = items.filter(x=>x.tone==='warn').length
    const list = '<div class="adm-panel adm-list" data-scroll="adm'+key+'"><div class="row spread adm-list-head"><b>'+esc(caption)+'</b>'+
      (v==='e'&&pending?badge(pending+' 项待处理','warn'):badge(String(items.length)))+'</div>'+items.map(button).join('')+'</div>'
    return '<div class="adm-collection">'+list+'<section class="adm-panel adm-inspect">'+show(current,false)+'</section></div>'
  }
  function modelInput(label,key,value,inherit,models=[],help='') {
    const buttons = models.map(([id,name,context,out])=>'<button data-ad-model="'+esc(id)+'" data-ad-output="ad'+key+'"><b>'+esc(id)+'</b>'+
      hint(name+(context?'　上下文 '+modelCount(context):'')+(out?'　输出 '+modelCount(out):''))+'</button>').join('')
    return field(label,input(key,value,inherit),help)+(buttons?details('从模型目录选择（'+models.length+'）',
      '<div class="adm-suggest"><input type="search" data-ad-lookup aria-label="搜索模型" placeholder="搜索标识或名称">'+buttons+'<p hidden>没有匹配的模型，可手动输入标识。</p></div>',false,key):'')
  }
  function optionFields(c,key,initial='',inherit='跟随默认',isNative=false,models=[]) {
    const extra = [['Haiku 模型','Sonnet 模型','Opus 模型','子代理模型','备用模型'],['代码库调查模型'],['轻量模型']][c-1]
    const model = modelInput('主模型',key+'Model',initial,inherit,models,isNative&&c===3?'填写 provider/model。':'')
    if (!c) return model+effort(key)
    if (c===2 && isNative) return model+hint('调查模型由 Gemini CLI 的原生配置管理。')
    return model+'<div class="adm-cols">'+extra.map((label,i)=>stack(
      field(label,input(key+'Opt'+i,'','自动'),i===4?'主模型过载时使用。':c===3?'1.x 处理轻量任务，2.x 生成会话标题。':''),
      c===2&&row(action('跟随主模型',()=>{inputs['ad'+key+'Opt'+i]='inherit';paint()},'branch','ghost mini'))
    )).join('')+'</div>'
  }
  const effort = (key,initial='自动') => field('Codex 推理强度',pick(key+'Effort',['自动','最低','低','中','高','特高','最大','超强'],initial),'可选档位由模型决定。')
  const modelCount = count => Number(count).toLocaleString('zh-CN')
  const intro = (glyph,name,sub,state='') => '<div class="row spread"><div class="row adm-row"><span class="adm-mark">'+icon(glyph,20)+'</span><div><h2>'+esc(name)+'</h2>'+hint(sub)+'</div></div>'+state+'</div>'
  const editMode = (mode,noun) => (mode==='new'?'新建':mode==='copy'?'复制':'编辑')+noun
  const cleared = prefix => {
    for(const key in inputs) if(key.startsWith('ad'+prefix)) delete inputs[key]
    for(const key in s) if(key.startsWith('ad'+prefix)) delete s[key]
  }
  const start = (label,target,prefix,changes,glyph,style='') => action(label,()=>{
    cleared(prefix)
    visit(target,{...changes,['adSection'+target]:0})
  },glyph,style)

  if (id==='agents') {
    const items = profiles.map((p,index)=>({
      ...p,index,glyph:'robot',sub:clients[p.c]+' / '+modelOf(p),chain:[clients[p.c],modelOf(p)],
      state:index===active?'项目默认':versions[p.c]?'已检测':'缺少程序',tone:index===active?'info':versions[p.c]?'ok':'warn',
    })).filter(p=>(!s.adAgentFilter || s.adAgentFilter==='全部' || s.adAgentFilter===clients[p.c]) && matches('AgentSearch',p.name,p.sub,p.source,p.launch))
    const edit = (mode,index,label,glyph,style='')=>start(label,'agentEdit','Pf',{adProfile:index,adProfileMode:mode},glyph,style)
    const profileActions = p => row(
      edit('edit',p.index,'编辑配置','edit',v==='a'?'mini':'primary'),edit('copy',p.index,'复制','copy',v==='a'?'mini':''),
      p.index!==active && action('设为项目默认',()=>visit(id,{['adDefault'+project]:p.index},project+' 已切换默认代理'),'flag','ghost mini'))
    const ext = (p,items,key) => items.filter((it,i)=>p[key]?.includes(i)||(!p[key+'Only']&&it[4].includes(p.c))).map(it=>it[0]).join('、')||'未启用'
    const show = p => {
      const info = [['供应商',p.source==='跟随默认'?clientDefaults[p.c]+'（跟随默认）':p.source],['启动方案',p.launch==='跟随默认'?activeLaunch[p.c]+'（跟随默认）':p.launch],['主模型',modelOf(p)+(p.model?'（固定）':'（跟随）')],['MCP 服务',ext(p,extensions,'mcp')],['技能',ext(p,skills,'skill')]]
      return stack(intro('robot',p.name,clients[p.c],badge(p.state,p.tone)),facts(info),p.instruction&&hint(p.instruction),profileActions(p))
    }
    const table = v==='a'&&items.length?'<div class="adm-panel adm-profiles"><div class="adm-profile-row adm-profile-header"><b>代理配置</b><b>供应商与启动方案</b><b>主模型</b><b>操作</b></div>'+
      items.map(p=>'<div class="adm-profile-row"><div>'+row('<strong>'+esc(p.name)+'</strong>',badge(p.state,p.tone))+hint(clients[p.c])+'</div><div>'+
        esc(p.source==='跟随默认'?clientDefaults[p.c]+'（跟随）':p.source)+hint(p.launch==='跟随默认'?activeLaunch[p.c]+'（跟随）':p.launch)+'</div><div>'+
        esc(modelOf(p))+hint(p.model?'固定模型':'跟随默认')+'</div>'+profileActions(p)+
        details('扩展和指令',facts([['MCP 服务',ext(p,extensions,'mcp')],['技能',ext(p,skills,'skill')],['指令',p.instruction||'未填写']]),false,'profile'+p.index)+'</div>').join('')+'</div>':''
    return page('代理中心',edit('new',0,'新建代理配置','plus','primary'),agentNav()+stack(
      row(search('AgentSearch','搜索名称、模型或供应商'),pick('AgentFilter',['全部',...clients])),
      table||collection(items,'Profile','代理配置',s.adProfile,show,link('清除筛选',id,{adAgentFilter:'全部',adAgentSearch:''},'refresh'))))
  }

  if (id==='agentEdit') {
    const mode = s.adProfileMode || 'edit'
    const n = Number(s.adProfile ?? Math.max(0,active))
    const p = mode==='new'?{name:'',c:0,source:'跟随默认',launch:'跟随默认',model:'',instruction:''}:profiles[n]
    const c = s.adPfClient?clients.indexOf(s.adPfClient):p.c
    const key = 'Pf'+c
    const original = c===p.c
    const source = s['ad'+key+'Source'] || (original?p.source:'跟随默认')
    const launch = s['ad'+key+'Launch'] || (original?p.launch:'跟随默认')
    const src = source==='跟随默认'?clientDefaults[c]:source
    const selected = suppliers.find(x=>x.name===src)
    const launchName = launch==='跟随默认'?activeLaunch[c]:launch
    const inherited = modelOf({c,source,launch})
    const name = p.name+(mode==='copy'?' 副本':'')
    const model = original?p.model:''
    const extensionsFor = (items,type) => {
      const only = s['adPf'+type] || (p[type+'Only']?'仅用所选':'继承并追加')
      const active = items.filter(x=>x[4].includes(c)).map(x=>x[0])
      return stack(pick('Pf'+type,['继承并追加','仅用所选'],only),
        only==='继承并追加'&&hint(active.length?'已继承 '+active.join('、'):'客户端未默认启用扩展。'),
        row(...items.map((x,j)=>c===0&&x[2]==='SSE'?hint(x[0]+' 不兼容 Codex'):check('Pf'+type+j,x[0],p[type]?.includes(j)))))
    }
    const save = action('保存配置',()=>{
      if(!typed('PfName',name).trim()) return notice('请填写配置名称')
      const updated = {name:typed('PfName',name),c,source,launch,model:typed(key+'Model',model),instruction:typed('PfNote',p.instruction)}
      for(const [items,type] of [[extensions,'mcp'],[skills,'skill']]) {
        updated[type+'Only'] = s['adPf'+type]?s['adPf'+type]==='仅用所选':p[type+'Only']
        updated[type] = items.flatMap((x,j)=>typed('Pf'+type+j,p[type]?.includes(j))&&!(c===0&&x[2]==='SSE')?[j]:[])
      }
      const index = mode==='edit'?n:profiles.length
      profiles[index]=updated
      visit('agents',{adProfile:index,adAgentSearch:'',adAgentFilter:'全部',adProfileMode:'edit'},'代理配置已保存')
    },'save','primary')
    return form(editMode(mode,'代理配置'),['agents','代理中心'],'所有使用这份配置的新会话都会跟随修改。',[
      ['名称和客户端','robot',field('配置名称',input('PfName',name,'例如，日常审查'))+
        field('外部客户端',pick('PfClient',clients,clients[p.c]))+
        (!versions[c]?row(badge('未安装','warn'),link('安装客户端','install',{adClient:c},'download')):'')+
        details('查看接入能力',facts([['会话','支持续接，客户端管理上下文'],['模型','可指定名称'],['扩展',c?'MCP、技能':'MCP 不支持 SSE，可使用技能'],['结构化输出','按蓝图字段和类型校验'],['用量','以接口报告为准']]))],
      ['接入与启动','network',field('供应商',pick(key+'Source',['跟随默认',native,...suppliers.filter(x=>x.url||c===1).map(x=>x.name)],source),'当前默认使用'+clientDefaults[c]+'。')+
        field('启动方案',pick(key+'Launch',['跟随默认','自动查找',...plans[c].map(x=>x[0])],launch),'当前默认使用'+activeLaunch[c]+'。')],
      ['模型与指令','cube',optionFields(c,key,model,'留空使用 '+inherited,src===native,selected?.models)+field('常用指令',area('PfNote',p.instruction))],
      ['附加扩展','plug',field('MCP 服务',extensionsFor(extensions,'mcp'))+field('技能',extensionsFor(skills,'skill'))+hint('这里仅控制看板附加的内容。客户端还可能加载自己的扩展。')],
    ],stack(facts([['默认使用的项目',mode==='edit'&&usedBy(n).join('、')||'暂无'],['客户端',clients[c]],['供应商',src],['启动方案',launchName],['后备模型',inherited]]),selected&&unavailable(selected)&&note('需先配置 '+selected.key,'warn'),hint('主模型留空时，先用启动方案，再用供应商和客户端默认值。')),save)
  }

  if (id==='clients') {
    const jobs = s.adJobs || {}
    const items = clients.map((name,index)=>({
      name,index,sub:versions[index]?'v'+versions[index]+' / '+clientDefaults[index]:packages[index],
      glyph:'terminal',chain:[versions[index]?'v'+versions[index]:'未安装',clientDefaults[index]],
      state:jobs[index]==='running'?'安装中':versions[index]?'已检测到':'未安装',tone:versions[index]?'ok':'warn',
    }))
    const show = it => {
      const c = it.index
      const installed = versions[c]
      const custom = plans[c].find(x=>x[0]===activeLaunch[c])?.[1]
      const src = suppliers.find(x=>x.name===clientDefaults[c])
      const setDefault = (options,values) => row(...options.map(value=>toggle(value,values[c]===value,()=>{values[c]=value;paint();notice('已修改 '+clients[c]+' 的默认设置')})))
      const setup = stack(
        installed?mono(custom || (c===2&&!s.adGeminiManaged?'/usr/local/bin/':'/data/cli/bin/')+cli[c]):hint('可直接安装，或在启动方案中指定程序路径。'),
        row(link(!installed?'安装客户端':jobs[c]==='running'?'查看进度':'管理版本','install',{adClient:c},'download',installed?'mini':'primary'),link('登录与密钥','clientAuth',{adClient:c},'keyboard','mini')),
        facts([['使用此客户端',profiles.filter(p=>p.c===c).map(p=>p.name).join('、')||'无代理配置'],['默认项目',s.projects.filter(name=>profiles[defaultFor(name)]?.c===c).join('、')||'无']]))
      const options = stack(
        field('默认供应商',setDefault([native,...suppliers.filter(x=>x.url||c===1).map(x=>x.name)],clientDefaults)),
        src&&unavailable(src)?link('补齐 '+src.key,'keyEdit',{adKey:src.key},'error','danger'):hint('默认模型　'+modelOf({c,source:'跟随默认',launch:'跟随默认'})),
        field('默认启动方案',setDefault(['自动查找',...plans[c].map(x=>x[0])],activeLaunch)),
        row(start('管理启动方案','launch','Ln',{adClient:c,adPlan:undefined},'settings'),start('添加供应商','supplierEdit','SeForm',{adSupplierMode:'new'},'plus','ghost')))
      return stack(intro('terminal',it.name,installed?'v'+installed:packages[c],badge(it.state,it.tone)),
        '<div class="adm-pane-pair">'+setup+options+'</div>')
    }
    return page('代理中心',btn('管理供应商','suppliers','layers')+btn('重新检测','!已完成检测','refresh'),agentNav()+stack(
      hint('修改默认值只影响新会话。检测到程序后仍需登录或配置密钥。'),
      collection(items,'Client','本机客户端',s.adClient,show),
      note('代理可以直接运行命令和改动文件，无需逐次确认。可访问范围由后台进程或容器的权限决定。','warn')))
  }

  const version = versions[clientId]
  const clientSource = suppliers.find(x=>x.name===clientDefaults[clientId])
  if (id==='install') {
    const jobs = s.adJobs ||= {}
    const state = jobs[clientId] || 'idle'
    const managed = version && (clientId!==2 || s.adGeminiManaged)
    const latest = ['0.120.0','2.1.22','0.27.0','1.3.0'][clientId]
    const next = s['adRelease'+clientId] || '最新版'
    const selected = next==='指定版本'?typed('Exact'+clientId,''):next==='当前版本'?version:latest
    const begin = (release)=>{
      if (!/^\d+\.\d+\.\d+$/.test(release)) return notice('请输入完整版本号，如 '+latest)
      jobs[clientId]='running'
      s['adInstalling'+clientId]=release
      paint()
      setTimeout(()=>{
        if(jobs[clientId]!=='running') return
        jobs[clientId]='done'
        versions[clientId]=release
        if(clientId===2) s.adGeminiManaged=true
        paint()
        notice(client+' 已安装 v'+release)
      },3800)
    }
    const log = state==='running'||state==='done'||state==='cancel'
    const result = state==='running'?'正在安装':state==='cancel'?'已取消':state==='done'?'安装完成':version?'已安装':'未安装'
    const release = s['adInstalling'+clientId]
    return form(client+' 版本管理',['clients','客户端'],'新调用优先使用看板安装的版本。方案指定的路径保持不变。',[
      ['安装版本','download',intro('terminal',client,packages[clientId],badge(result,state==='done'?'ok':'info'))+
        (state==='running'?'<progress aria-label="正在安装"></progress>'+hint('可离开页面，安装会在后台继续。'):
          field('版本',pick('Release'+clientId,['最新版',...(managed?['当前版本']:[]),'指定版本']), '最新版 v'+latest)+(next==='指定版本'?field('版本号',input('Exact'+clientId,'',latest)):'')+
          (managed?row(action('重装当前版本',()=>begin(version),'refresh','mini'),confirmInline('卸载','uninstall'+clientId,'仅删除看板安装的 v'+version+'。系统程序、登录信息和代理配置会保留。',()=>{
            versions[clientId]=clientId===2?'0.25.0':''
            if(clientId===2) s.adGeminiManaged=false
            jobs[clientId]='idle'
            s['adRelease'+clientId]='最新版'
            paint()
          })):''))],
      ['安装日志','list',log?mono('npm  '+packages[clientId]+'@'+release+'\n检查运行环境    Node.js 24\n下载客户端      '+(state==='done'?'已完成\n验证版本        v'+release:result)):hint('开始安装后，可在这里查看进度和验证结果。')],
    ],stack(facts([['当前版本',version?'v'+version:'尚未安装'],['来源',managed?'看板安装':version?'系统程序':'npm'],['安装位置','看板数据目录']]),hint('首次安装缺少 Node.js 或 npm 时，将下载独立运行环境。')),
      state==='running'?action('取消安装',()=>{jobs[clientId]='cancel';paint()},'stop','danger'):
        action(state==='cancel'?'重试':next==='当前版本'?'重装':managed?'更新版本':'安装',()=>begin(state==='cancel'?release:next==='指定版本'?typed('Exact'+clientId):selected),'download','primary'))
  }

  if (id==='launch') {
    const list = s['adLnList'+clientId] ||= plans[clientId].map(item=>item.slice())
    const index = s.adPlan ?? list.findIndex(x=>x[0]===activeLaunch[clientId])
    const item = list[index]
    const key = 'Ln'+clientId+'X'+index+'X'
    const updateDraft = () => {
      if (item) list[index]=['Name','Exe','Ref','Model'].map((field,i)=>typed(key+field,item[i]))
    }
    const add = copy => {
      updateDraft()
      const name = copy?list[index][0]+' 副本':'新方案 '+(list.length+1)
      list.push(copy?[name,...list[index].slice(1)]:[name,'','',''])
      visit(id,{adPlan:list.length-1})
    }
    const blocks = [['启用方案','flag',row(...['自动查找',...list.map(x=>x[0])].map((name,j)=>toggle(name,index===j-1,()=>{
      updateDraft()
      visit(id,{adPlan:j-1})
    })),action('新增',()=>add(false),'plus','mini'))+
      (item?field('方案名称',input(key+'Name',item[0]))+row(action('复制方案',()=>add(true),'copy','mini'),action('删除方案',()=>{
        list.splice(index,1)
        cleared('Ln'+clientId+'X')
        visit(id,{adPlan:-1})
      },'trash','danger mini')):hint('自动查找程序，其他已保存的启动方案和供应商会保留。'))]]
    if (item) blocks.push(
      ['程序和原生配置','terminal',field('程序路径',input(key+'Exe',item[1],'留空自动查找 '+cli[clientId]),'使用服务端绝对路径。Docker 部署填写容器内路径。')+
        field(['原生配置名称','设置文件路径','用户目录','配置文件路径'][clientId],input(key+'Ref',item[2],'留空跟随客户端'),['Codex 的 --profile 名称。','Claude Code 设置文件的绝对路径。','包含 .gemini 的目录绝对路径。','OpenCode 配置文件的绝对路径。'][clientId])],
      ['默认模型','cube',optionFields(clientId,key,item[3],'跟随供应商或客户端',!clientSource,clientSource?.models)])
    return form(client+' 启动方案',['clients','客户端'],'修改客户端默认方案。固定其他方案的代理和正在进行的调用不受影响。',blocks,
      stack(facts([['客户端',client],['当前默认',activeLaunch[clientId]],['将启用',item?.[0]||'自动查找']]),hint('代理配置未填写的模型选项会沿用本方案。')),
      action('保存并应用',()=>{
        updateDraft()
        plans[clientId]=list
        cleared('Ln')
        activeLaunch[clientId]=list[index]?.[0] || '自动查找'
        visit('clients',{adPlan:undefined},'已更新 '+client+' 启动方案')
      },'save','primary'))
  }

  if (id==='clientAuth') {
    const key = clientSource?clientSource.key:clientKeys[clientId]
    const command = (clientId===2&&!s.adGeminiManaged?'/usr/local/bin/':'/data/cli/bin/')+cli[clientId]+[' login',' auth login','',' auth login'][clientId]
    return form(client+' 登录与密钥',['clients','客户端'],'请在看板运行环境中，以运行看板的用户登录。',[
      ['使用密钥','keyboard',key?stack(mono(key),hint('可在系统设置中保存，也可从服务端环境变量读取。'),link('设置密钥','keyEdit',{adKey:key},'edit')):hint('当前供应商未指定密钥。')],
      ['使用客户端账号','terminal',version?stack(hint('在终端执行以下命令。Docker 部署时在容器内执行。'),mono(command),hint('检测到程序不代表已登录。')):btn('先安装客户端','install','download')],
    ],stack(facts([['供应商',clientDefaults[clientId]],['密钥',key?status(key):'无需密钥'],['程序',version?'已检测到':'未安装']]),hint('客户端负责维护会话与压缩上下文。')),primary('返回客户端','clients','check'))
  }

  if (['extensions','skills','mcpEdit','skillEdit','skillView','extBatch'].includes(id)) {
    const isSkill = ['skills','skillEdit','skillView'].includes(id) || (id==='extBatch'&&s.adExtKind==='skills')
    const kind = isSkill?'skills':'extensions'
    const editId = isSkill?'skillEdit':'mcpEdit'
    const label = isSkill?'技能':'MCP 服务'
    const items = isSkill?skills:extensions
    const key = isSkill?'Sk':'Mc'
    const glyph = isSkill?'skill':'plug'
    const edit = (index,mode,text,style='') => start(text,editId,key+'Form',{adExtId:index,adExtMode:mode},mode==='new'?'plus':'edit',style)
    const checked = s['adPicked'+key] ||= []
    const i = s.adExtId || 0
    const ext = items[i] || items[0]
    if (id===kind) {
      const query = key+'Search'
      const filter = s['ad'+key+'Filter'] || '全部'
      const entries = items.map(([name,description,protocol,source,enabled],index)=>({
        name,description,protocol,source,enabled,index,glyph,sub:description,state:enabled.length?enabled.length+' 个客户端':'未启用',
        tone:enabled.length?'ok':'',chain:[protocol,...enabled.map(c=>clients[c])],
      })).filter(x=>matches(query,x.name,x.description,x.protocol,x.source)&&
        (filter==='全部'||(filter==='未启用'?!x.enabled.length:x.enabled.includes(clients.indexOf(filter)))))
      const all = entries.every(it=>checked.includes(it.index))
      const show = it => {
        const enabled = c=>it.enabled.includes(c)
        const select = toggle('选择',checked.includes(it.index),()=>{flip(checked,it.index);paint()})
        const buttons = row(...clients.map((name,c)=>toggle(c===0&&it.protocol==='SSE'?'Codex 不支持 SSE':name,enabled(c),()=>{flip(it.enabled,c);paint()},c===0&&it.protocol==='SSE')))
        const test = s.adTest===it.index
        const actions = row(isSkill?link('预览','skillView',{adExtId:it.index},'eye','mini'):action(test?'收起结果':'测试连接',()=>visit(id,{adTest:test?-1:it.index}),'activity','mini'),
          edit(it.index,'edit','编辑','mini'),confirmInline('移除',kind+it.index,'移除「'+it.name+'」，保留原始文件。',()=>{
            items.splice(it.index,1)
            checked.length=0
            visit(id,{adTest:-1})
          }))
        return '<div class="adm-ext-body">'+
          '<div class="adm-ext-name">'+row(select,'<strong>'+esc(it.name)+'</strong>',!isSkill&&badge(it.protocol))+hint(it.description)+hint(it.source)+'</div>'+
          buttons+actions+(!isSkill&&test?'<div class="adm-tools">'+row(badge('连接成功','ok'),hint('可用工具'),mono(['search_docs   read_page','open_tab   snapshot   click','list_issues   read_issue'][it.index]||'list_tools'))+'</div>':'')+'</div>'
      }
      const clear = link('清除筛选',kind,{['ad'+key+'Search']:'',['ad'+key+'Filter']:'全部'},'refresh')
      let list
      if(v==='a'||v==='b') list = entries.length?'<section class="adm-panel adm-matrix"><div class="adm-ext-body adm-ext-header"><b>'+label+'</b><b>默认启用的客户端</b><b>操作</b></div>'+entries.map(show).join('')+'</section>':empty('未找到扩展。',clear)
      else list = collection(entries,key+'Item',label,s['ad'+key+'Item'],show,clear)
      return page('代理中心',btn('导入扩展','extImport','download')+edit(0,'new',isSkill?'新建技能':'新建服务','primary'),agentNav()+stack(
        row(search(query,'搜索名称、说明或来源'),pick(key+'Filter',['全部',...clients,'未启用'])),
        '<div class="row spread">'+row(entries.length&&toggle('全选当前结果',all,()=>{entries.forEach(it=>flip(checked,it.index,!all));paint()}),
        checked.length?link('批量设置 ('+checked.length+')','extBatch',{adExtKind:kind},'settings','mini'):btn('批量设置','','settings','mini'))+
        hint(isSkill?'启用后，调用时附加技能指令。':'点按客户端切换默认值，只影响看板发起的调用。')+'</div>',list))
    }
    if (id==='extBatch') {
      const selected = checked.length?checked:[0,1].filter(n=>items[n])
      const c = clients.indexOf(s.adBatchClient||clients[0])
      const on = s.adBatchMode!=='停用'
      const incompatible = on && !c && selected.some(n=>items[n][2]==='SSE')
      return form('批量设置'+label,[kind,'返回列表'],'只修改所选客户端，保留其他客户端设置。',[
        ['核对所选扩展',glyph,selected.map(n=>intro(glyph,items[n][0],items[n][3],badge(items[n][4].includes(c)?'已启用':'未启用'))).join('')],
        ['选择客户端','terminal',field('客户端',pick('BatchClient',clients))+field('操作',pick('BatchMode',['默认启用','停用']))+(incompatible?note('Codex 不支持 SSE，请调整所选服务或更换客户端。','warn'):'')],
      ],facts([['客户端',clients[c]],['所选扩展',selected.length+' 项'],['操作',on?'默认启用':'停用']]),
      incompatible?btn('应用设置','','check','primary'):action('应用设置',()=>{
        selected.forEach(n=>flip(items[n][4],c,on))
        checked.length=0
        visit(kind,{},'已更新 '+clients[c]+' 的扩展')
      },'check','primary'))
    }
    if (id==='skillView') {
      const content = ext[5].split('\n').filter(Boolean).map(line=>line.startsWith('## ')?'<h3>'+esc(line.slice(3))+'</h3>':'<p>'+esc(line)+'</p>').join('')
      return form(ext[0],['skills','技能'],ext[1],[
        ['技能指令','skill',content],
        ['资源目录','folder',mono(ext[3])+hint('编辑只会更新看板内的副本。')],
      ],facts([['默认启用',ext[4].map(c=>clients[c]).join('、')||'无'],['文件','SKILL.md']]),
      row(btn('下载 SKILL.md','!已准备好技能文件','download'),edit(i,'edit','编辑技能','primary')))
    }
    const fresh = s.adExtMode==='new'||!ext
    const [name,description,protocol,source,enabled,content] = fresh?['','','Streamable HTTP','看板创建',[],'']:ext
    const prefix = key+'Form'
    const transport = s['ad'+prefix+'Protocol'] || protocol
    const local = transport==='本地命令'
    const contentBlock = isSkill?field('技能正文',area(prefix+'Body',content,8,'用 Markdown 编写工作步骤和输出要求'),'名称和说明单独填写。导入的技能只更新看板副本。'):
      field('连接方式',pick(prefix+'Protocol',['Streamable HTTP','SSE','本地命令'],protocol))+
      (local?cols(field('启动命令',input(prefix+'Cmd','npx')),field('工作目录',input(prefix+'Dir','','可选，服务端路径')))+
        cols(field('启动参数',area(prefix+'Args','-y\n@playwright/mcp',3),'每行一个参数。'),field('环境变量',area(prefix+'Env','',3,'API_KEY=${TEAM_API_KEY}'))):
        field('服务地址',input(prefix+'Url',fresh?'':transport==='SSE'?'https://issues.example/sse':'https://docs.example/mcp','https://example.com/mcp','url'))+
        field('请求头',area(prefix+'Headers',fresh?'':'Authorization=Bearer ${DOCS_TOKEN}',2)))+
      hint('每行一组 名称=值。用 ${名称} 引用系统密钥或环境变量，保留掩码即可沿用原值。')
    const disabled = !isSkill&&transport==='SSE'
    return form((fresh?'新建':'编辑')+label,[kind,'返回列表'],'未默认启用的扩展仍可在代理配置中单独选择。',[
      ['基本信息',glyph,cols(field('名称',input(prefix+'Name',name)),field('简短说明',input(prefix+'Desc',description,'用途或使用场景')))],
      [isSkill?'技能指令':'连接配置',isSkill?'file':'network',contentBlock],
      ['默认启用','terminal',row(...clients.map((client,c)=>check(prefix+'C'+c,client,enabled.includes(c)&&!(disabled&&!c),disabled&&!c)))+
        (disabled?note('Codex 不支持 SSE，保存时将为它停用此服务。','warn'):'')],
    ],facts([['类型',isSkill?'技能':transport],['来源',source]]),
    action('保存'+label,()=>{
      if(!typed(prefix+'Name',name).trim()) return notice('请填写名称')
      const active = clients.flatMap((_,c)=>typed(prefix+'C'+c,enabled.includes(c))&&!(disabled&&!c)?[c]:[])
      const index = fresh?items.length:i
      items[index]=[typed(prefix+'Name',name),typed(prefix+'Desc',description),isSkill?'技能':transport,source,active,typed(prefix+'Body',content)]
      visit(kind,{['ad'+key+'Item']:index,adExtMode:'edit',adExtId:index},'已保存'+label)
    },'save','primary'))
  }

  if (id==='extImport') {
    const mode = s.adImportMode || '扫描本机'
    const ready = s.adScanned===mode || !s.adImportMode && s.adScanned===undefined
    const imported = [
      ['数据库字典','MCP 服务','~/.codex/config.toml'],
      ['数据库字典','MCP 服务','~/.claude.json'],
      ['文档检索','覆盖已有服务','~/.cursor/mcp.json'],
      ['前端验收','技能','~/.agents/skills/ui-check/SKILL.md'],
    ]
    const selected = s.adImportSelected ||= [0,3]
    const from = mode==='扫描本机'?stack(mono(s.adSavedSettings?.Import||'/home/runner'),hint('扫描服务端的 Codex、Claude Code、Gemini CLI、OpenCode 和 Cursor 配置。'),mini('修改扫描目录','settings','folder')):
      mode==='选择文件'?stack('<input type="file" multiple accept=".json,.jsonc,.toml,.md" aria-label="配置或技能文件">',hint('可同时选择 JSON、JSONC、TOML 或 SKILL.md。带脚本的技能建议使用本机扫描。')):
      field('配置内容',area('ImportText','',5,'粘贴 MCP 配置或以 --- 开头的 SKILL.md 全文'))
    const preview = link(mode==='扫描本机'?'扫描并预览':'预览配置',id,{adScanned:mode,adSectionextImport:1},'search')
    return form('导入扩展',['extensions','代理中心'],'只导入勾选的内容。同名扩展只能选择一个来源。',[
      ['选择来源','folder',pick('ImportMode',['扫描本机','选择文件','粘贴配置'])+from+row(preview)],
      ['核对扩展','blocks',ready?imported.map(([name,type,source],n)=>'<div class="adm-import">'+
        row(toggle(name,selected.includes(n),()=>{
          if(n<2) flip(selected,1-n,false)
          flip(selected,n)
          paint()
        }),badge(type,n===2?'warn':'info'))+hint(mode==='扫描本机'?source:mode)+'</div>').join(''):hint('请先预览选中的来源。')],
    ],stack(facts([['来源',mode],['已选择',ready?selected.length+' 项':'待预览']]),note('MCP 可能启动本地命令，请只导入可信来源。','warn')),
    !ready?preview:!selected.length?btn('导入所选','','download','primary'):action('导入所选 ('+selected.length+')',()=>{
      for(const n of selected) {
        const [name,,source]=imported[n]
        const list=n===3?skills:extensions
        const entry = list.find(x=>x[0]===name)
        if(entry) entry[3]=source
        else list.push([name,n===3?'核对交互和布局':'查询表结构',n===3?'技能':'Streamable HTTP',source,[],n===3?'## 核对界面\n\n验证窄屏与键盘操作。':''])
      }
      visit(selected.length===1&&selected[0]===3?'skills':'extensions',{},'已导入 '+selected.length+' 项扩展')
    },'download','primary'))
  }

  const sourceBack = ['suppliers','供应商']
  if (id==='suppliers') {
    const edit = (n,mode,label,glyph,style) => start(label,'supplierEdit','SeForm',{adSource:n,adSupplierMode:mode},glyph,style)
    const create = edit(0,'new','添加供应商','plus','primary')
    const entries = suppliers.map((src,index)=>({
      ...src,index,glyph:'layers',sub:src.url?src.apis.join(' / '):'按客户端配置',chain:[src.apis[0],src.model||'自动'],
      state:unavailable(src)?'缺少密钥':src.models.length+' 个模型',tone:unavailable(src)?'warn':'',
    })).filter(x=>matches('SourceSearch',x.name,x.url,x.key,...x.models.map(m=>m[0]))&&
        (x.url || !s.adSupClient || ['全部','Claude Code'].includes(s.adSupClient)))
    function detail(src,all) {
      const data = suppliers[src.index]
      const missing = unavailable(src)
      const bindings = profiles.filter(p=>p.source===src.name).map(p=>p.name)
      const routes = clients.flatMap((name,c)=>!src.url&&c!==1?[]:[[name+(clientDefaults[c]===src.name?' 默认':''),route(src.apis,c)]])
      const modify = (i,label) => start(label,'modelEdit','MoForm',{adSource:src.index,adModel:i},i===-1?'plus':'edit','mini')
      const models = src.models.map(([name,display,context,out,reason,manual],i)=>{
        if(!matches('ModelSearch'+src.index,name,display))return ''
        const active = src.model===name
        return '<div class="adm-model">'+stack(row('<b>'+esc(name)+'</b>',active&&badge('默认','info'),manual&&badge('手动')),display&&hint(display))+
          '<span class="adm-model-data">'+esc(context?modelCount(context):'—')+' / '+esc(out?modelCount(out):'—')+'<small>推理 '+esc(reason)+'</small></span>'+
          row(action(active?'取消默认':'设为默认',()=>{data.model=active?'':name;paint()},'','ghost mini'),modify(i,'调整'))+'</div>'
      }).join('')
      const catalog = stack(
        row('<b>模型目录</b>',badge(String(src.models.length)),modify(-1,'添加模型'),missing?btn('刷新','','refresh','mini'):mini('刷新','!已刷新模型，保留手动设置','refresh')),
        row(search('ModelSearch'+src.index,'按模型标识或名称搜索'),hint('上下文 / 最大输出（Token）')),
        '<div>'+ (models||hint(src.models.length?'没有匹配的模型。':missing?'配置密钥后刷新，或手动添加模型。':'刷新列表或手动添加模型。'))+'</div>')
      const overview = stack(
        intro('layers',src.name,src.url||'按客户端配置',missing?badge('缺少密钥','warn'):badge(src.key?'密钥已配置':'无需密钥','ok')),
        row(missing?link('配置 '+src.key,'keyEdit',{adKey:src.key},'keyboard','primary'):link('应用到代理','supplierApply',{adSource:src.index,adApplyTo:[],adSectionsupplierApply:0},'check','primary'),
          edit(src.index,'edit','编辑','edit','mini'),edit(src.index,'copy','复制','copy','mini'),
          confirmInline('删除','sup'+src.index,'移除供应商及其模型设置。已有调用记录和独立密钥会保留。',()=>{
            suppliers.splice(src.index,1)
            visit(id,{adSource:0},'供应商已移除')
          })),
        row(...src.apis.map(api=>badge(api,'info')),hint(bindings.length?'已固定到 '+bindings.join('、'):'没有固定使用的代理配置')),
        hint('默认代理使用此供应商的项目　'+(s.projects.filter(name=>{
          const p=profiles[defaultFor(name)]
          return p&&sourceOf(p)===src.name
        }).join('、')||'暂无')),
        details('客户端接入方式',facts(routes),!all,'routes'+src.index))
      const directory = !src.url?stack(mono('Claude Code   https://review.example/api'),hint('保存统一地址后即可获取模型并启用按次转接。')):
        all?details('查看 '+src.models.length+' 个模型',catalog,src.index===0,'catalog'+src.index):catalog
      return '<div class="adm-pane-pair">'+overview+directory+'</div>'
    }
    return page('供应商',create,stack(
      '<div class="row spread">'+row(search('SourceSearch','搜索名称、地址、密钥或模型'),pick('SupClient',['全部',...clients]))+
      (projectProfile?btn(project+' 默认使用　'+sourceOf(projectProfile),'agents','robot','ghost mini'):btn('为'+project+'设置默认代理','agents','robot','ghost mini'))+'</div>',
      collection(entries,'Source','模型服务',s.adSource,detail,entries.length||suppliers.length?link('清除筛选',id,{adSourceSearch:'',adSupClient:'全部'}):create)))
  }

  if(id==='supplierEdit') {
    const mode=s.adSupplierMode || (!supplier?'new':'edit')
    const initial=mode==='new'?{name:'',url:'',key:'',apis:['Responses'],models:[],model:''}:supplier
    const prefix='SeForm'
    const templates=[
      ['OpenAI','https://api.openai.com/v1',[0,1]],['Anthropic','https://api.anthropic.com',[2]],
      ['Google Gemini','https://generativelanguage.googleapis.com',[3]],['CLIProxyAPI','http://127.0.0.1:8317',[0,1,2,3]],['多协议网关','',[0,1,2,3]],
    ]
    const preset = row(...templates.map(([name,url,apis])=>action(name,()=>{
      inputs.adSeFormName=name
      inputs.adSeFormUrl=url
      visit(id,{adSeFormPrimary:protocols[apis[0]],adSeFormApis:apis.map(c=>protocols[c]),adSeFormOpen:'跟随主要协议'})
    },'','mini')))
    const api = s.adSeFormPrimary||initial.apis[0]
    const other = s.adSeFormApis ||= initial.apis.slice(1)
    const apis = [api,...other.filter(x=>x!==api)]
    if (!apis.includes(s.adSeFormOpen)) s.adSeFormOpen='跟随主要协议'
    const auth = ['API Key','Bearer']
    const authKey = s.adSeFormAccess || (initial.key?'引用已有':mode==='new'?'新密钥':'无需密钥')
    const name = initial.name+(mode==='copy'?' 副本':'')
    const overrides = clients.map((cl,c)=>details(cl+'　'+route(apis,c),stack(
      optionFields(c,prefix+'Client'+c,'','使用统一设置',false,initial.models),
      c===3&&field('OpenCode 协议',pick(prefix+'Open',['跟随主要协议',...apis.slice(1)])),
      c===1&&apis.includes('Messages')&&field('Claude Code 认证',pick(prefix+'AuthClaude',['跟随供应商',...auth])),
      field('接口地址',input(prefix+'Addr'+c,'','留空使用统一地址','url'))),false,'override'+c)).join('')
    const routes = clients.map((cl,c)=>[cl,route(apis,c,apis.includes(s.adSeFormOpen)?s.adSeFormOpen:'')])
    return form(mode==='new'?'添加供应商':editMode(mode,'供应商'),sourceBack,'不支持客户端原生协议时，看板为每次调用临时转接到主要协议。',[
      ['接口地址','network',(mode!=='edit'?preset:'')+field('供应商名称',input(prefix+'Name',name,'团队网关'))+
        field('接口根地址',input(prefix+'Url',initial.url,'https://api.example.com/v1','url'),'保留路径前缀，省略具体请求路径。')],
      ['协议与认证','plug',field('主要协议',pick(prefix+'Primary',protocols,api),'Responses 和 Chat 使用 OpenAI 协议，Messages 使用 Anthropic 协议。')+
        field('其他兼容协议',row(...protocols.filter(x=>x!==api).map(x=>toggle(x,other.includes(x),()=>{flip(other,x);paint()}))),'只启用供应商本身支持的协议。')+
        (apis.includes('Messages')?field('Anthropic 认证',pick(prefix+'Auth',auth),'API Key 使用 x-api-key，Bearer 使用 Authorization。'):'')],
      ['访问密钥','keyboard',pick(prefix+'Access',['新密钥','引用已有','无需密钥'],authKey)+
        (authKey==='新密钥'?field('API 密钥','<input type="password" autocomplete="new-password" placeholder="粘贴新密钥">','单独保存在服务端，可在系统设置中管理。'):authKey==='引用已有'?
          field('密钥或环境变量名称',input(prefix+'Key',initial.key,'TEAM_API_KEY'))+
          row(...keys.filter(k=>k[2]!=='未配置').map(k=>action(k[0],()=>{inputs.adSeFormKey=k[0];paint()},'','mini'))):hint('连接时不附加密钥。'))],
      ['默认模型与客户端例外','cube',modelInput('默认模型',prefix+'Model',initial.model,'按协议自动选择',initial.models)+
        hint('以下设置仅对对应客户端生效。留空沿用统一设置。')+overrides],
    ],stack(facts(routes),hint('保存后自动获取模型，手动参数会保留。')),
    action('保存并获取模型',()=>{
      const nameValue=typed(prefix+'Name',name).trim()
      const url=typed(prefix+'Url',initial.url).trim()
      if(!nameValue||!url) return notice('请填写供应商名称和接口地址')
      const key=authKey==='引用已有'?typed(prefix+'Key',initial.key):authKey==='新密钥'?'GATEWAY_KEY_'+(keys.length+1):''
      if(key&&!keys.find(k=>k[0]===key)) keys.push([key,nameValue,authKey==='新密钥'?'已保存':'未配置',false])
      const n=mode==='edit'?Number(s.adSource||0):suppliers.length
      suppliers[n]={name:nameValue,url,key,apis,model:typed(prefix+'Model',initial.model),models:initial.models.map(x=>[...x])}
      visit('suppliers',{adSource:n,adSupplierMode:'edit',adSourceSearch:''},key&&status(key)==='未配置'?'已保存，请先配置密钥':'已保存供应商')
    },'save','primary'))
  }

  if(id==='supplierApply') {
    const chosen=s.adApplyTo ||= ['p0']
    const selected=profiles.filter((_,i)=>chosen.includes('p'+i))
    const count=chosen.length-selected.length
    const opt=s.adApplyMode||'保留原模型'
    const pickOne=(label,sub,key,active)=>'<div class="row spread adm-target">'+
      row(toggle(label,chosen.includes(key)||active,()=>{flip(chosen,key);paint()},active),hint(sub))+(active?badge('已使用','ok'):'')+'</div>'
    const ids=supplier.models.map(m=>m[0])
    const chosenModel=ids.includes(s.adApplyModel)?s.adApplyModel:ids[0]
    return form('应用「'+supplier.name+'」',sourceBack,'只影响新会话。已开始的调用与原有会话沿用原设置。',[
      ['设为客户端默认','terminal',hint('跟随客户端默认值的代理会一起切换。')+
        clients.map((cl,i)=>pickOne(cl,route(supplier.apis,i),'c'+i,clientDefaults[i]===supplier.name)).join('')],
      ['固定到代理配置','robot',hint('这些配置会固定使用该供应商，后续不再跟随客户端切换。')+
        profiles.map((p,i)=>pickOne(p.name,clients[p.c]+' / '+modelOf(p),'p'+i,p.source===supplier.name)).join('')],
      ['所选代理的主模型','cube',selected.length?pick('ApplyMode',['保留原模型','跟随默认',...(ids.length?['统一指定']:[])])+
        (opt==='统一指定'?search('ApplySearch','搜索模型')+row(...ids.filter(x=>matches('ApplySearch',x)).map(x=>toggle(x,chosenModel===x,()=>visit(id,{adApplyModel:x})))):opt==='跟随默认'?hint('清空代理指定的主模型，跟随启动方案或供应商。'):hint('保留每份配置当前指定的模型。')):hint('未选择代理配置，主模型保持不变。')],
    ],stack(facts([['客户端默认',count+' 个'],['固定配置',selected.length+' 份'],['模型策略',selected.length?opt:'保持原样'],
      ['默认代理受影响的项目',s.projects.filter(name=>{
        const p=profiles[defaultFor(name)]
        return p&&(selected.includes(p)||p.source==='跟随默认'&&chosen.includes('c'+p.c))
      }).join('、')||'暂无']]),hint('常用指令、启动方案和扩展保持不变。')),
    chosen.length?action('应用到 '+chosen.length+' 项',()=>{
      clients.forEach((_,i)=>{if(chosen.includes('c'+i)) clientDefaults[i]=supplier.name})
      selected.forEach(p=>{p.source=supplier.name;if(opt!=='保留原模型')p.model=opt==='统一指定'?chosenModel:''})
      visit('suppliers',{adApplyTo:[]},'已更新 '+count+' 个客户端和 '+selected.length+' 份配置')
    },'check','primary'):btn('请先选择目标','','','primary'))
  }

  if(id==='modelEdit') {
    const index = s.adModel ?? (supplier.models.length?0:-1)
    const fresh = index===-1
    const [name,display,context,out,reason,manual] = supplier.models[index] || ['','','','','自动',false]
    const initial = reason==='不支持'?'不支持':reason==='自动'?'自动':'支持'
    const ability = s.adMoFormReason||initial
    const active = !fresh&&supplier.model===name
    return form(fresh?'添加模型':'调整模型参数',sourceBack,'只修改「'+supplier.name+'」中的模型，刷新目录时保留手动设置。',[
      ['模型标识','cube',field('模型 ID',input('MoFormId',name,'供应商提供的标识','text',fresh?'':'readonly'))+
        field('显示名称',input('MoFormName',manual?display:'',display||'自动'))+check('MoFormDefault','设为供应商默认模型',active)],
      ['上下文与输出','layers',cols(field('上下文窗口',input('MoFormContext',manual?context:'',context||'自动','number','min="1"')),
        field('最大输出',input('MoFormOut',manual?out:'',out||'自动','number','min="1"')))+hint('单位为 Token。留空时优先读取供应商返回值，再查内置模型目录。')],
      ['推理','bolt',field('推理能力',pick('MoFormReason',['自动','支持','不支持'],initial))+
        (ability!=='不支持'?effort('MoForm',manual&&reason!=='支持'?reason:'自动'):'')],
    ],stack(facts([['供应商',supplier.name],['参数来源',manual?'手动配置':fresh?'新增':'模型目录']]),manual&&confirmInline('移除手动配置','model'+index,'若供应商提供该模型，将恢复自动参数。',()=>{
      supplier.models[index][5]=false
      visit('suppliers',{},'已移除手动配置')
    })),action('保存模型',()=>{
      const model=typed('MoFormId',name)
      if(!model.trim())return notice('请填写模型标识')
      if(fresh&&supplier.models.some(x=>x[0]===model))return notice('该模型已存在，可直接调整参数')
      const value=s.adMoFormEffort||(reason==='不支持'?'自动':reason)
      supplier.models[fresh?supplier.models.length:index]=[model,typed('MoFormName',display),typed('MoFormContext',context),typed('MoFormOut',out),ability==='不支持'?ability:value==='自动'?ability:value,true]
      if(typed('MoFormDefault',active)) supplier.model=model
      else if(active) supplier.model=''
      visit('suppliers',{},'已保存模型')
    },'save','primary'))
  }

  const settings=s.adSavedSettings ||= {Default:'自动选择',Slots:4,Timeout:'30m',Limit:100,Days:30,Projects:'/data/projects',Import:'/home/runner'}
  if(id==='settings') {
    const setInput=(label,name,help,min)=>field(label,min===undefined?input('Run'+name,settings[name]):number('Run'+name,settings[name],min),help)
    const summary=stack(facts([['调用名额','已用 2 / '+settings.Slots],['调用时限',settings.Timeout],['执行上限',Number(settings.Limit)||100],['自动清理',Number(settings.Days)?'保留 '+settings.Days+' 天':'已关闭']]),hint('以上为当前生效值。'))
    return form('系统设置',null,'所有项目共用。保存后立即生效，正在进行的调用沿用原设置。',[
      ['运行限制','activity',cols(setInput('代理并发上限','Slots','所有项目共用的调用名额。',1),setInput('单次调用时限','Timeout','适用于代理与 MCP，如 30m 或 2h。'))+
        setInput('每条事件链的执行上限','Limit','上下游和并行执行共用额度，重试不重复计数。填 0 使用默认值 100。',0)],
      ['新项目与目录','folder',field('新项目默认客户端',pick('RunDefault',['自动选择',...clients],settings.Default))+
        cols(setInput('默认项目目录','Projects','用于新建和克隆，已有项目不会移动。'),setInput('扩展导入目录','Import','扫描 MCP 和技能。容器部署填写容器内路径。'))],
      ['自动清理','history',setInput('历史保留天数','Days','填 0 关闭。启用后在服务启动时及之后每 24 小时清理。',0)+hint('过期执行产生的任务记录和成果一并清理，任务和会话保留。')+row(mini('预览手动清理','storage','eye'))],
    ],summary,row(action('保存设置',()=>{
      for(const key of Object.keys(settings)) settings[key] = key==='Default'?s.adRunDefault||settings.Default:typed('Run'+key,settings[key])
      paint()
      notice('运行设置已保存')
    },'save','primary'),action('撤销更改',()=>{cleared('Run');paint()},'undo','ghost')),btn('管理客户端','clients','terminal'),systemNav())
  }
  const keyEdit=(key,text,style='')=>start(text,'keyEdit','Credential',{adKey:key},key?'edit':'plus',style)
  if(id==='keys') {
    const entries=keys.map(([name,sub,state,env],index)=>({
      name,index,sub,state,env,chain:[state,sub],glyph:'keyboard',tone:state==='未配置'?'warn':state==='已保存'?'ok':'info',
    })).filter(x=>matches('KeySearch',x.name,x.sub)&&(!s.adKeyFilter||s.adKeyFilter==='全部'||s.adKeyFilter===x.state))
    const show=it=>stack(intro('keyboard',it.name,it.sub,badge(it.state,it.tone)),facts([['引用方',it.sub],['同名环境变量',it.env?'可用':'未检测到'],['后续调用',it.state==='已保存'?'优先使用已保存值':it.env?'使用环境变量':'需要配置密钥或登录']]),
      row(keyEdit(it.name,it.state==='已保存'?'更新密钥':'配置密钥','primary'),
        it.state==='已保存'&&confirmInline('清除','key'+it.index,'清除 '+it.name+' 后，'+(it.env?'后续调用使用同名环境变量。':'依赖它的调用需要重新配置密钥。'),()=>{
          keys[it.index][2]=it.env?'环境变量':'未配置'
          paint()
          notice('已清除保存的密钥')
        })))
    return page('系统设置',keyEdit('','添加密钥','primary'),systemNav()+stack(
      row(search('KeySearch','搜索名称或引用方'),pick('KeyFilter',['全部','已保存','环境变量','未配置'])),
      note('密钥单独保存在服务端数据目录中，文件未加密。保存后无法查看原值。','warn'),
      collection(entries,'KeyIndex','系统密钥',s.adKeyIndex,show,link('清除筛选',id,{adKeySearch:'',adKeyFilter:'全部'}))))
  }
  if(id==='keyEdit') {
    const name=s.adKey??'TEAM_API_KEY'
    const found=keys.find(x=>x[0]===name)
    return form(name?'配置密钥':'添加密钥',['keys','系统密钥'],'保存后优先于同名环境变量，后续调用和续接会话均使用新值。',[
      ['名称与引用','keyboard',field('密钥名称',input('CredentialName',name,'TEAM_API_KEY','text',name?'readonly':''),'客户端、供应商和 MCP 按名称引用。')+
        (found?facts([['当前来源',found[2]],['引用方',found[1]]]):'')],
      ['写入新值','edit',field('新密钥','<input type="password" autocomplete="new-password" placeholder="输入新密钥">','保存会覆盖同名密钥。原值无法查看。')+
        note('密钥单独保存在服务端数据目录，文件未加密。','warn')],
    ],facts([['生效范围','所有项目'],['保存位置','credentials.json'],['同名环境变量',found?.[3]?'存在':'未检测到']]),
    action('保存密钥',()=>{
      const value=typed('CredentialName',name).trim()
      if(!value)return notice('请填写密钥名称')
      const index=keys.findIndex(x=>x[0]===value)
      if(index===-1)keys.push([value,'暂无引用','已保存',false])
      else keys[index][2]='已保存'
      visit('keys',{adKeyIndex:index===-1?keys.length-1:index,adKeyFilter:'全部',adKeySearch:''},'已保存密钥')
    },'save','primary'))
  }

  if(id==='storage'||id==='cleanup') {
    const days=Number(typed('Keep',settings.Days||30))
    const records=[['事件',2480,185],['执行',842,52],['步骤',5432,214],['日志',18952,1352],['交互记录',316,19],['蓝图版本',105,3]]
    const table=preview=>'<div class="adm-metrics">'+records.map(([label,total,deleted])=>'<div><small>'+label+'</small><strong>'+modelCount(preview?deleted:s.adCleaned?total-deleted:total)+'</strong></div>').join('')+'</div>'
    const keep=stack(hint('任务和会话会保留。未结束或近期有活动的事件链完整保留。'),hint('当前生效、最新保存及保留的执行仍在引用的蓝图版本会保留。'))
    const scope='涉及所有项目。本次清理不会改变自动清理设置。'
    if(id==='storage')return form('存储与清理',null,scope,[
      ['存储占用','layers',row('<h2>86.4 MB</h2>',hint('数据库'),'<b>3.2 MB</b>',hint('写入日志'))+
        '<div class="adm-bar"><span></span></div>'+table(false)],
      ['手动清理','history',field('本次保留天数',number('Keep',settings.Days||30,1),'至少保留 1 天。先核对预计清理的记录，再确认删除。')+keep],
    ],stack(facts([['自动清理',Number(settings.Days)?'保留 '+settings.Days+' 天':'已关闭'],['范围','所有项目']]),s.adCleaned&&note('已清理 1,825 条记录，空间可供数据库继续使用。')),
    action('预览清理',()=>Number(typed('Keep',settings.Days||30))>=1?go('cleanup'):notice('请至少保留 1 天'),'eye','primary'),btn('刷新统计','!存储统计已刷新','refresh'),systemNav())
    const hasRecords=!s.adCleaned&&days<180
    return form('预览清理',['storage','存储与清理'],scope,[
      ['预计删除','trash',hasRecords?table(true)+note('过期执行产生的任务记录和成果也会删除。清理后无法撤销。','bad'):hint('没有符合条件的历史记录。')],
      ['保留内容','check',keep],
    ],facts([['影响范围','所有项目'],['保留最近',days+' 天'],['预计删除',hasRecords?'1,825 条':'0 条']]),
    row(btn('取消','storage'),hasRecords&&action('确认清理',()=>visit('storage',{adCleaned:true},'已清理历史记录'),'trash','danger')))
  }

  if(!s.projects.includes(s.backupSource))s.backupSource=project
  const selected=s.backupSource
  const source=workspaces.get(selected)
  const counts=[source.tasks.length,source.flName3?4:3,source.flOperations?.length??3,(source.flTypes?.length??6)-4,source.prCmds?.length??2]
  const contents=facts([['任务（含归档）',counts[0]],['蓝图最新保存版',counts[1]+' 张'],['操作与类型',counts[2]+' 个操作，'+counts[3]+' 个类型'],['项目设置与命令',counts[4]+' 条命令']])
  if(id==='backup') {
    return form('项目备份',null,'备份只包含所选项目。恢复时会新建项目，原项目不受影响。',[
      ['选择项目','folder',choice('backupSource',s.projects,selected)+contents],
      ['核对备份范围','file',hint('不包含项目文件、执行历史、会话或系统密钥。')+note('任务正文和命令参数会原样写入备份，请妥善保管文件。','warn')],
    ],stack(mono(selected+'-项目备份.json'),facts([['默认代理',profiles[defaultFor(selected)]?.name||'暂未设置'],['项目目录',s.projectPaths[selected]]]),hint('需要恢复旧项目时，选择之前导出的 JSON 文件。')),
    primary('下载备份','!已准备好 '+selected+' 的项目备份','download'),start('从备份恢复','restore','Restored',{adReplacement:undefined,adSwapFile:false},'upload'),systemNav())
  }

  if(id==='restore') {
    const backup = !s.adSwapFile
    const profile = s.adReplacement||profiles[defaultFor(selected)]?.name||profiles[0].name
    let number=2
    while(s.projects.includes(selected+'-'+number))number++
    const proposed=selected+'-'+number
    const path=s.adRestorePath==='已有目录'
    return form('从备份恢复项目',['backup','项目备份'],'创建一个新项目，所有蓝图默认停用。原项目和代码目录不会被覆盖。',[
      ['核对备份文件','file',backup?row(mono(selected+'-项目备份.json'),mini('更换文件',set('SwapFile','yes'),'refresh'))+contents:
        stack('<input type="file" accept=".json,application/json" aria-label="项目备份文件">',action('读取备份',()=>visit(id,{adSwapFile:false}),'upload'))],
      ['替换缺少的代理','robot',note('备份中的默认代理「开发助手」在当前看板不可用。请选择替代配置。','warn')+
        field('项目默认代理',pick('Replacement',profiles.map(x=>x.name),profile))+
        hint('其他代理、扩展和供应商需在当前看板可用，密钥需单独配置。')],
      ['新项目名称与位置','folder',field('新项目名称',input('RestoredName',proposed),selected+'已存在，留空时自动编号。')+
        field('项目目录',pick('RestorePath',['创建空目录','已有目录']),'备份不含代码文件。')+
        (path?field('服务端已有目录',input('RestoredPath','',settings.Projects+'/'+proposed),'选择尚未关联项目的目录。'):'')],
    ],facts([['原项目',selected],['替代代理',profile],['蓝图','全部停用'],['项目文件',path?'使用已有目录':'空目录']]),
    backup?action('恢复为新项目',()=>{
      const name=typed('RestoredName',proposed).trim()||proposed
      if(s.projects.includes(name))return notice('名称已占用，请修改项目名称')
      const directory=path?typed('RestoredPath').trim():settings.Projects+'/'+name
      if(!directory)return notice('请填写服务端已有目录')
      if(Object.values(s.projectPaths).includes(directory))return notice('该目录已关联项目，请更换目录')
      const restored=workspace(name,'new',source.tasks.map(t=>({...t,progress:''})))
      for(const key of Object.keys(source)) {
        if (/^fl(Name|Graph)\d+$/.test(key)||['flOperations','flTypes','prCmds','prDescription','prCap'].includes(key)) restored[key]=structuredClone(source[key])
      }
      for(let i=0;i<counts[1];i++)restored['flEnabled'+i]=false
      workspaces.set(name,restored)
      s.projects.push(name)
      s.projectPaths[name]=directory
      s['adDefault'+name]=profiles.findIndex(p=>p.name===profile)
      cleared('Restored')
      switchProject(name)
      notice('已恢复到「'+name+'」，蓝图已停用')
    },'upload','primary'):btn('请先选择备份','','','primary'))
  }
}
