import { scripts, source } from './reference.mjs'
// 对应 bcef467 中实际生成选择框的位置。相同语义的字段复用同一组示例。
const elementGroups=[
  ['常用操作','board'],['项目与任务','folder'],['任务与执行摘要','history'],['蓝图定义','workflow'],
  ['节点参数','network'],['条件与数据','braces'],['连线与版本','git'],['代理与客户端','robot'],
  ['供应商与模型','layers'],['表单与反馈','edit'],['文件浏览','file'],['外观与导航','grid']
]
export const partGroups=elementGroups.map(([n,g])=>[n,g,'part',[]])
export const elements={}
const labels={}
const add=(key,name,page,group,kind,items,desc,original='')=>{
  const id='x-'+key
  if(elements[id])throw Error('控件重复 '+key)
  labels[key]=id
  const values=Array.isArray(items)?items:items.split('|')
  elements[id]={id,key,group,name,page,kind,values,desc,original,refs:[]}
  partGroups[group][3].push([id,name])
}
const singleTypes='文本|逻辑|整数|小数|任务|代理|会话|任务执行|任务成果|任务统计|执行信息|代理类型|任务状态|事件来源|任务建议|优先级|导出设置'.split('|')
const arrayTypes=singleTypes.map(name=>name+'数组')
const opts={
  projects:'云舟商城|文档站|组件库',agents:'功能开发|代码审查|文档整理|回归验证',
  clients:'Codex|Claude Code|Gemini CLI|OpenCode',status:'未完成|进行中|已完成',cmds:'单元测试|前端检查',
  task:'128 订单列表支持导出 CSV|127 补齐优惠券过期校验|126 统一移动端空状态|125 收货地址支持一键复制|124 补全退款进度说明|123 修正商品图片裁切',
  type:[...singleTypes,...arrayTypes],
  field:'编号|项目编号|标题|内容|状态|位置|创建时间|更新时间|完成时间|归档时间',
  comparisons:'等于|不等于|小于|小于等于|大于|大于等于|包含|开头是|结尾是',
  versions:'v4 最新保存|v3 已生效|v2|v1',suppliers:'原生配置|研发网关|测试网关|本机服务',
  launch:'自动查找|团队开发|快速验证',protocol:'Responses|Chat|Messages|Gemini',
  auth:'API Key|Bearer',models:'gpt-5.4|gpt-5-mini|claude-sonnet-4-6|claude-opus-4-6|gemini-2.5-flash|gemini-2.5-pro'
}
function selectPart(key,name,page,group,items,desc,kind='select'){
  add(key,name,page,group,kind,items,desc||'选项少时直接显示，候选增加后可以输入关键词查找。')
}
const pick=selectPart
pick('status','任务状态','task',0,opts.status,'三个状态一次看全，点击目标状态即可移动任务。归档独立处理。','stage')
pick('project','切换项目','projects',0,opts.projects,'常用项目直接切换，新建项目不再混入项目列表。')
pick('runState','执行状态筛选','history',0,'全部状态|等待执行|执行中|等待交互|已完成|已失败|已停止','常用状态可以直接切换，选择全部状态可清除筛选。','filter')
pick('clientFilter','客户端筛选','agents',0,'全部|'+opts.clients,'代理和供应商可按客户端筛选。扩展还可查找没有为任何客户端启用的项目。','filter')
pick('target','操作对象','operationEdit',0,'项目操作|任务操作','对象决定从哪里触发操作。编辑已有操作时只读展示。')
pick('kind','类型种类','typeEdit',0,'结构体|枚举','创建时先选种类，再显示字段或成员。')
pick('toggle','扩展启停','extBatch',0,'默认启用|停用','批量操作要先选清对象，最后一次提交。')
pick('keyMode','访问密钥','supplierEdit',0,'输入新密钥|引用已有密钥或环境变量|无需密钥','选择引用时只填写名称，无需再次输入密钥。')
pick('format','展示格式','nodeConfig',0,'Markdown|纯文本','格式只有两个选项，可直接比较。')
pick('rule','参数默认规则','operationEdit',0,'允许省略|设置默认值','选择设置默认值后再填写内容。代理调用的模型和扩展可继承配置，也可单独指定。')
pick('preset','项目命令预设','commands',1,'Go 测试|Go 构建|Go 格式化|Go 静态检查|npm 测试|npm 构建|npm 格式化|npm 静态检查|自定义','九项平铺会挤占空间，按工具和用途分两步填写。','preset')
pick('defaultAgent','项目默认代理','projectSettings',1,'暂不设置|'+opts.agents,'编辑已有项目时可暂不设置。新建项目时，首项为自动选择可用代理。')
pick('monitorProject','监控范围','monitor',1,'所有项目|'+opts.projects,'全部项目与当前项目同级可见，明确统计范围。','filter')
pick('backupProject','备份项目','backup',1,opts.projects,'备份前确认项目，当前选择与导出的文件名称对应。')
pick('rebind','恢复时绑定代理','restore',1,opts.agents,'在缺失的配置旁指定对应关系。')
pick('taskRef','任务参数','trigger',1,opts.task,'按编号或标题搜索，编号独立对齐。','search')
pick('enum','枚举参数','trigger',1,'高|普通|低','短枚举直接选，长枚举可以搜索。')
pick('operationFilter','按操作筛选事件','events',1,'全部事件|项目盘点|导出确认|代码审查','保留全部事件入口，直接切换到其他操作。','filter')
pick('graphFilter','按蓝图筛选执行','history',1,'全部蓝图|默认开发|项目盘点|导出确认','常用蓝图一步切换，长列表再加检索。','filter')
pick('dest','复制目标项目','operationCopy',3,opts.projects,'先核对复制目的地，复制成功后切换到目标项目。')
pick('replaceTask','重选目标任务','operationCopy',3,opts.task,'复制操作时，任务默认值必须在目标项目中重新指定。','search')
pick('member','枚举成员值类型','typeEdit',3,'文本|整数|小数|逻辑','四种基础类型直接展示。')
pick('testCommand','测试命令','verification',3,opts.cmds,'先选命令再看实际程序与参数。')
pick('reviewer','审查代理','verification',3,'跟随项目|'+opts.agents,'可以跟随项目，也可单独指定代理。每次审查都开启新会话。')
pick('types','参数和字段类型','operationEdit',3,opts.type,'内置类型和项目类型按名称查找，长列表常驻搜索。','search')
pick('eventType','任务事件','nodeConfig',4,'任务添加|任务编辑|任务状态变化|任务归档|任务恢复|任务删除','添加任务时只看变更后状态，删除任务时只看变更前状态。','filter')
pick('source','触发来源','nodeConfig',4,'不限|用户操作|蓝图操作','来源和任务状态各自独立。')
pick('beforeStatus','变更前状态','nodeConfig',4,'不限|'+opts.status,'仅在任务变更前有状态时展示。')
pick('afterStatus','变更后状态','nodeConfig',4,'不限|'+opts.status,'仅在任务变更后有状态时展示。')
pick('operation','操作节点','nodeConfig',4,'项目操作　项目盘点|任务操作　导出确认|任务操作　代码审查','监听和触发操作都需看清作用对象，避免选错同名操作。')
pick('command','调用项目命令','nodeConfig',4,opts.cmds,'可从节点查看或前往项目设置维护命令。')
pick('agent','代理配置引用','nodeConfig',4,opts.agents,'指定要读取的配置。要跟随项目默认值，可使用项目默认代理节点。')
pick('by','文件搜索范围','nodeConfig',4,'文件名|文件内容','切换搜索范围时保留关键词。')
pick('diff','文本对比方式','nodeConfig',4,'修改前后|Git 差异文本','按输入来源选择比较方式。')
pick('end','分支结果','nodeConfig',4,'成功|失败','成功和失败都是流程结果，通过文字明确区分。')
pick('symbol','插入输入或字段','nodeConfig',4,'目标任务|目标任务.标题|目标任务.内容|目标任务.状态|目标任务.编号|导出格式','按具名输入或属性路径搜索，选中后插入光标所在位置。','search')
pick('mcp','MCP 服务','nodeConfig',4,'文档检索|浏览器调试|旧版工单','先选已导入的服务，再读取可用工具。')
pick('tool','MCP 工具','nodeConfig',4,'查找文档|读取文档|获取目录|执行检索|获取示例|解析引用','按服务提供的工具名查找。','search')
pick('schema','签名类型映射','nodeConfig',4,'按签名自动映射|任务建议数组','只列出与参数或返回签名匹配的项目结构体、枚举或相应数组。此处示例为对象数组。')
pick('logic','组合条件','conditions',5,'全部满足|任一满足','让组合逻辑紧挨条件组，随时可见。')
pick('test','判断方式','conditions',5,'使用逻辑输入|组合条件','判断节点可直接接收逻辑值。筛选和查找节点的简单判断则比较字段或元素是否相等。')
pick('result','查找结果','conditions',5,'首个匹配项|首个匹配下标','按下标查找时，未匹配返回 -1。')
pick('remove','数组移除方式','conditions',5,'按值移除全部|按下标移除一项','选项直接说明会影响几项。')
pick('order','排序方向','conditions',5,'升序|降序','排序依据和方向分别选择。')
pick('numeric','数值类型','nodeConfig',5,'整数|小数','按数值类型切换输入精度。')
pick('math','数学运算','nodeConfig',5,'加法|减法|乘法|除法|取余|幂|最小值|最大值|绝对值|四舍五入|向下取整|向上取整|截去小数','运算种类多时通过名称定位。','search')
pick('compare','比较方式','conditions',5,opts.comparisons,'仅显示适用于当前数据类型的运算。','search')
pick('field','比较字段','conditions',5,'整个值|'+opts.field,'既可比较整个值，也可沿属性路径选择字段。','search')
pick('property','属性路径','nodeConfig',5,opts.field,'提取属性时列出字段路径。排序只列出可排序的值，比较时还可选择整个值。','search')
pick('shape','对象与结构体','nodeConfig',5,'任务|代理|任务执行|任务成果|任务统计|执行信息|任务建议|导出设置','读取属性可选择任务。构造结构体时不能直接创建任务。','search')
pick('scope','变量作用范围','variables',5,'整张蓝图|本次执行|当前分支','用三种作用范围避免混淆初始值与实时数据。')
pick('liveField','当前变量写入范围','liveVariable',5,'整个变量|标题|内容|状态','任务变量仅允许单独写入标题、内容和状态。编号和更新时间只读。')
for(const [key,name,p] of [
  ['constant','常量类型'],['item','数组元素类型'],['candidate','候选项类型'],['matchType','匹配值类型','conditions'],
  ['compareType','比较值类型','conditions'],['checkType','检查类型'],['dataType','数据类型'],['inType','输入类型'],['outType','目标与输出类型'],
  ['left','条件左值类型','conditions'],['variable','变量类型','variables']
]){
  let items=opts.type
  if(key==='checkType')items=['文本',...arrayTypes]
  if(key==='item'||key==='candidate')items=singleTypes
  if(key==='matchType')items=['文本','整数','代理类型','任务状态','事件来源','优先级']
  if(key==='constant'||key==='inType'||key==='outType')items=opts.type.filter(t=>!t.startsWith('会话'))
  pick(key,name,p||'nodeConfig',5,items,key==='outType'?'转换目标不含会话。多路选择的输出还可使用会话和会话数组。':'从适用类型中选择，查找时保留当前值。','search')
}
pick('port','连接来源与目标','wiring',6,'读取任务的任务值|导出确认的目标任务|导出确认的参考任务','从输入引脚连接时选择来源，从输出引脚连接时选择目标。只列兼容且可连接的引脚。')
pick('origin','组合共用来源','groups',6,'读取任务的任务值|导出确认的目标任务|不连接外部来源','合并输入时用节点名和引脚名确认共同来源。')
pick('node','定位画布节点','palette',6,'导出确认|读取任务|分析导出范围|选择导出范围|展示错误|完成','搜索节点名后定位画布。','search')
pick('visit','节点到达记录','runStep',6,'步骤 4，分支 a56b2，已完成|步骤 7，分支 c14de，已完成|步骤 9，分支 f236d，等待回答','同一次执行可多次到达同一节点，按步骤编号、分支和状态区分。')
pick('revision','查看版本','versions',6,opts.versions,'从时间线直接查看已保存版本和当前生效版。','filter')
pick('compareVersion','对比基准','versionDiff',6,'v3 已生效|v2|v1','选择对比基准时排除已打开的版本。','filter')
pick('provider','外部客户端','agentEdit',7,opts.clients,'客户端可直接比较，切换后保留各自的配置草稿。')
pick('defaultClient','新项目默认客户端','settings',7,'自动选择|'+opts.clients,'标明只影响之后新建的项目。')
pick('sourceAgent','代理值来源','trigger',7,'跟随项目|'+opts.agents+'|自定义代理','支持动态引用时可跟随项目或固定配置。也可复制配置为自定义值。')
pick('launch','启动方案','clients',7,opts.launch,'各客户端独立切换，保留管理方案入口。')
pick('fixedLaunch','代理指定的启动方案','agentEdit',7,'跟随默认|固定自动查找|团队开发|快速验证','跟随默认会随客户端切换。固定自动查找会忽略客户端选中的方案。')
pick('transport','MCP 连接方式','mcpEdit',7,'Streamable HTTP|SSE|本地命令','选定传输方式后只填写对应字段。')
pick('extensionClient','批量设置的客户端','extBatch',7,opts.clients,'先看客户端，再确认选中的服务和技能。')
pick('clientSupplier','客户端默认供应商','clients',8,opts.suppliers,'明确使用原生配置还是接入网关。')
pick('sourceSupplier','指定供应商','agentEdit',8,'跟随默认|'+opts.suppliers,'跟随和固定都需标出当前有效来源。')
pick('protocol','主要协议','supplierEdit',8,opts.protocol,'主要协议单选，其它兼容协议多选。')
pick('auth','Anthropic 认证方式','supplierEdit',8,opts.auth,'API Key 使用 x-api-key 请求头，Bearer 使用 Authorization 请求头。')
pick('ocProtocol','OpenCode 协议','supplierEdit',8,'跟随主要协议|Chat|Messages','默认跟随供应商的主要协议。这里以主要协议为 Responses 的研发网关为例，只展示已启用的其他协议。')
pick('claudeAuth','Claude Code 认证方式','supplierEdit',8,'跟随供应商|'+opts.auth,'无需例外时跟随供应商。')
pick('reasoning','推理能力','modelEdit',8,'自动|支持|不支持','选择不支持后隐藏强度。')
pick('effort','推理强度','modelEdit',8,'自动|最低|低|中|高|特高|最大|超强','按强度顺序排列，保留自动继承。','filter')
pick('modelPolicy','所选代理配置的主模型','supplierApply',8,'保留原模型|跟随默认|统一指定','仅选中代理配置时显示。跟随默认会清空指定的模型，依次使用启动方案或供应商的默认模型。')
pick('model','指定模型','supplierApply',8,opts.models,'按模型标识或名称查找，直接选中结果。','search')
const metadata=[
  ['requestInfo','请求上下文','requests',2,'云舟商城|导出确认|v3|任务 #128','项目|蓝图|版本|关联任务','把问题作为标题，来源信息按角色排列。'],
  ['runInfo','执行摘要','history',2,'导出确认|v3|任务 #128|10:36','蓝图|版本|任务|时间','执行记录按列读取，版本跟随蓝图显示。'],
  ['sessionInfo','会话摘要','sessions',2,'功能开发|Codex|98eb47a2|目录已变更','会话|客户端|标识|续接限制','把限制独立标出，避免埋在会话编号后。'],
  ['eventInfo','事件来源','event',2,'用户触发|12 月 29 日|2 次执行','来源|日期|关联执行','区分谁触发、何时触发和产生的执行。'],
  ['commandInfo','命令结果','delivery',2,'单元测试|退出码 0|32 项通过','命令|退出码|结果','执行结果与退出码分开显示。'],
  ['titleInfo','标题与所属项目','newTask',2,'新建任务|云舟商城','操作|当前项目','标题优先显示动作，项目名退到次一级。'],
  ['opInfo','操作摘要','operations',3,'项目盘点|2 个参数|1 个有效入口','名称|参数|启用的入口','保留数量和作用范围，未关联的入口单独提示。'],
  ['fileInfo','名称与路径','files',10,'云舟商城|docs|订单导出.md','项目|目录|文件','路径层级用面包屑表示，文件名保留在标题位。'],
  ['nodeInfo','节点摘要','blueprint',6,'分析导出范围|功能开发|Codex','节点|代理|客户端','主标题表达动作，配置和渠道分别呈现。'],
  ['portInfo','引脚名称与类型','wiring',6,'目标任务|任务|来自导出确认','名称|数据类型|来源','类型和连接来源各自成列，标明连线方向。'],
  ['graphInfo','节点与连线统计','blueprint',6,'5 个节点|6 条连线|1 个变量','节点|连线|变量','数量同行对齐，名称和数字各司其职。'],
  ['stepInfo','步骤与分支','runStep',6,'步骤 4|分支 main|等待回答','步骤|分支|状态','当前阶段与分支标识分开显示。'],
  ['versionInfo','已保存与已生效','versions',6,'运行中 v3|已保存 v4|空闲后自动生效','正在使用|已保存|切换条件','并排比较两个版本，切换条件另起一行。'],
  ['clientInfo','客户端与安装','clients',7,'Codex|0.118.0|看板安装','客户端|版本|来源','程序来源和版本独立显示。'],
  ['profileInfo','代理与继承来源','agents',7,'功能开发|研发网关|跟随默认','代理|供应商|选择方式','明确某一配置最终使用的值和继承关系。'],
  ['extensionInfo','扩展信息','extensions',7,'文档检索|Streamable HTTP|已启用','服务|连接方式|状态','扩展名称、协议和启用情况分开。'],
  ['supplierInfo','协议与转接','suppliers',8,'Codex|按次转接|Responses → Chat','客户端|使用方式|协议方向','需要转接时显示协议方向，原生直连不显示多余信息。'],
  ['modelInfo','模型与参数','modelEdit',8,'gpt-5.4|400K|推理强度 高','主模型|上下文窗口|推理强度','将标识、参数和数值分层，减轻横向阅读负担。'],
  ['keyInfo','密钥来源','keys',9,'TEAM_API_KEY|研发网关|已保存','名称|使用方|配置状态','仅展示名称和来源，避免误以为显示的是密钥本身。'],
  ['storageInfo','存储占用','storage',9,'数据库 86.4 MB|写入日志 3.2 MB','数据库|写入日志','数值与单位对齐，维护动作单独呈现。'],
]
for(const [key,name,page,group,items,names,desc] of metadata){
  add(key,name,page,group,'meta',items,desc,items.split('|').join(' · '))
  elements[labels[key]].names=names.split('|')
}
for(const [key,name,page,group,desc] of [
  ['card','任务卡片','board',0,'把标题、执行状态、更新时间和快捷操作分层。'],
  ['new','创建入口','board',0,'主要动作保持醒目，次要操作降低视觉权重。'],
  ['creationMode','项目创建方式','newProject',1,'创建空白目录、关联已有目录或克隆仓库，三者直接可选。'],
  ['projectSearch','项目搜索','projects',1,'项目名称和服务端路径都可查找。'],
  ['limits','并发配置','projectSettings',1,'用跟随全局、逐个执行和自定义代替记忆特殊数字。'],
  ['answer','单选答复','answer',2,'选项附带影响说明，提交前可改选。'],
  ['multiple','多选与计数','answerMany',2,'显示已选数量，勾选时反馈会加入哪些任务。'],
  ['timeFilter','时间范围','history',2,'起止日期并列，保留重置入口。'],
  ['capacity','运行名额','system',2,'空闲与占用配合文字显示。'],
  ['diffText','代码差异','delivery',2,'新增和删除同时使用符号与颜色。'],
  ['waiting','等待交互','requests',2,'问题先于来源，操作名说明接下来要做什么。'],
  ['stateBadges','步骤状态','monitor',2,'任务状态与执行状态分开，颜色之外仍有文字区别。'],
  ['toggleGraph','蓝图启停','blueprints',3,'保持当前状态和切换动作可见。'],
  ['param','参数增删','operationEdit',3,'行内添加和移除，字段与规则在同一区域。'],
  ['outlets','动作节点的出向流程','blueprint',6,'成功、取消、失败集中在标题右侧。点出口查看去向，点下方的值或加号设置输入。'],
  ['pin','可连接引脚','wiring',6,'点未连线的当前值或加号设置输入。点击已连接的输入可查看来源。'],
  ['zoom','画布缩放','blueprint',6,'放大、缩小与回到全图都有独立入口。'],
  ['trace','执行路径','run',6,'突出正在等待的节点，完成步骤可回看。'],
  ['clientSwitch','按客户端启用扩展','extensions',7,'可逐个切换，已选与未选都有明确反馈。'],
  ['compat','兼容协议','supplierEdit',8,'互相兼容的协议使用复选，避免误作主协议。'],
  ['input','输入与说明','settings',9,'标签在输入后也可见，补充单位和继承含义。'],
  ['error','字段报错','conflict',9,'提示紧邻问题字段，直接提供可用的建议。'],
  ['password','密码显隐','login',9,'提供可访问的显示开关，输入位置保持不变。'],
  ['destructive','危险操作确认','deleteTask',9,'动作写出对象，归档单独提供，避免模糊的“确定”。'],
  ['empty','无结果','list',9,'说明当前没有结果的原因，保留清除搜索入口。'],
  ['loading','进行中与取消','install',9,'提供已完成阶段和当前阶段，允许中止。'],
  ['toast','保存反馈','files',9,'保存结果明确说明对象，错误允许重试。'],
  ['tree','文件树','files',10,'文件夹和文件的点击行为分别对应展开与打开。'],
  ['save','编辑与保存','files',10,'显式显示草稿状态，成功保存后禁用保存按钮。'],
  ['picture','图片缩放','image',10,'显示当前缩放方式，随时切回适应窗口。'],
  ['sound','音频控件','audio',10,'保留浏览器熟悉的播放与进度操作。'],
  ['video','视频控件','video',10,'播放、定位和全屏直接跟随视频。'],
  ['nav','项目与功能导航','board',11,'先选项目，再进入项目内的看板、文件、蓝图和执行记录。'],
  ['views','视图切换','board',11,'看板和列表同级，归档可明确返回。'],
  ['actions','按钮层级','newTask',11,'区分主操作、取消和辅助链接。'],
  ['text','标题与正文','task',11,'用字号和留白区分重点、正文和元信息。'],
  ['palette','界面配色','settings',11,'比较强调色、背景、正文和提示色，可切换明暗。'],
  ['keyboard','快捷键提示','shortcuts',11,'快捷键靠近可点击入口，鼠标操作同样可用。'],
])add(key,name,page,group,'sample',[],desc)

// 同一种选择器在多处重复出现。按原始渲染调用顺序登记，每次构建核对数量。
const selections={
  'blueprint/config':'symbol mcp tool schema eventType source beforeStatus afterStatus operation command agent constant candidate shape property shape compareType compare checkType dataType inType outType numeric math item item dataType by diff format end variable scope liveField origin',
  'blueprint/inspector':'port visit','blueprint/options':'matchType outType logic left field compare item test field result item remove property order',
  'blueprint/studio':'node','blueprint/versions':'revision compareVersion',
  board:'project',catalog:'target dest replaceTask member kind testCommand reviewer',detail:'status',
  fields:'provider sourceSupplier fixedLaunch sourceAgent taskRef enum rule types',
  forms:'preset defaultAgent status launch',maintenance:'rebind backupProject','manage-forms':'transport',
  manage:'clientSupplier launch clientFilter extensionClient toggle','model-options':'effort',
  pages:'monitorProject operationFilter graphFilter runState',settings:'defaultClient',
  'supplier-forms':'protocol keyMode auth ocProtocol claudeAuth reasoning modelPolicy model',suppliers:'clientFilter'
}
const middots={
  app:'titleInfo','blueprint/cards':'nodeInfo','blueprint/config':'portInfo','blueprint/inspector':'stepInfo','blueprint/options':'portInfo','blueprint/palette':'nodeInfo','blueprint/studio':'versionInfo','blueprint/versions':'versionInfo',
  board:'opInfo',catalog:'opInfo',clients:'clientInfo',detail:'sessionInfo',fields:'profileInfo',forms:'requestInfo',maintenance:'storageInfo','manage-forms':'extensionInfo',manage:'extensionInfo','model-options':'modelInfo',monitor:'runInfo',pages:'eventInfo',settings:'keyInfo','supplier-forms':'supplierInfo',suppliers:'supplierInfo',ui:'runInfo'
}
const dotExceptions={
  'blueprint/cards':{293:'portInfo',320:'portInfo',435:'portInfo',436:'portInfo',443:'portInfo'},
  'blueprint/config':{167:'schema',269:'operation',295:'commandInfo',518:'nodeInfo',674:'liveField',682:'liveField',816:'origin'},
  'blueprint/inspector':{47:'portInfo',73:'portInfo',109:'portInfo',120:'portInfo',121:'portInfo',145:'portInfo',147:'portInfo',151:'portInfo',254:'graphInfo',259:'graphInfo',307:'waiting',333:'commandInfo',341:'profileInfo'},
  'blueprint/palette':{74:'operation',190:'portInfo',285:'portInfo'},
  'blueprint/studio':{215:'error'},
  'blueprint/versions':{40:'portInfo'},
  board:{76:'toggleGraph',77:'profileInfo'},
  catalog:{90:'portInfo',274:'titleInfo'},
  detail:{136:'commandInfo',147:'stepInfo',192:'stateBadges'},
  fields:{61:'modelInfo',62:'sessionInfo',65:'nodeInfo',88:'extensionInfo',115:'clientInfo',188:'modelInfo',194:'modelInfo',203:'supplierInfo',204:'supplierInfo',217:'clientInfo',400:'taskRef'},
  forms:{33:'preset',34:'preset',35:'preset',36:'preset',37:'preset',38:'preset',39:'preset',40:'preset',138:'titleInfo',380:'multiple'},
  maintenance:{149:'rebind'},
  'manage-forms':{47:'transport'},
  manage:{97:'modelInfo',121:'clientSwitch',238:'clientFilter'},
  pages:{63:'requestInfo',70:'requestInfo'},
  'supplier-forms':{36:'modelInfo',47:'auth',226:'profileInfo',227:'profileInfo'},
  suppliers:{39:'modelInfo',105:'modelInfo'},ui:{83:'versionInfo'}
}
export const audit=[]
for(const file of scripts){
  const mod=file.slice(0,-3)
  const fields=selections[mod]?.split(' ')||[]
  let total=0,dots=0
  const attach=(key,n,kind,count=1)=>{
    const entry=elements[labels[key]]
    if(!entry)throw Error('未映射的控件 '+file+' '+n)
    entry.refs.push([file,n,kind,count])
  }
  source('web/'+file).split('\n').forEach((line,i)=>{
    if(!['project-setup','blueprint/canvas','ui'].includes(mod)){
      for(const match of line.matchAll(/(?<![.\w])select\(|<select\b/g))attach(fields[total++],i+1,'select')
    }
    const num=line.split('·').length-1
    if(num){dots+=num;attach(dotExceptions[mod]?.[i+1]||middots[mod],i+1,'dot',num)}
  })
  if(fields.length!==total)throw Error('控件清单与源码不一致 '+file)
  if(total||dots)audit.push({file,total,dots})
}
