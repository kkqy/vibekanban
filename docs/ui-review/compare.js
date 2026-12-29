// 从完整场景回到同一操作的局部对比。跨页面复用的控件只在目录中出现一次。
const alsoUsed={
  board:'nav status project capacity waiting',list:'status card views',archive:'status views card',editTask:'status text actions',newTask:'status input actions',taskRuns:'runInfo runState stepInfo',legacy:'diffText commandInfo',emptyBoard:'new status',
  openProject:'creationMode projectSearch',cloneProject:'creationMode error',directory:'projectSearch tree',projectTrigger:'taskRef sourceAgent',welcome:'creationMode',files:'sound picture video',binary:'tree fileInfo',emptyFiles:'tree',
  answerInput:'requestInfo input actions',answerNext:'requestInfo actions',answerConfirm:'requestInfo actions',breakpoint:'stepInfo requestInfo trace',
  run:'outlets runInfo stepInfo waiting',wiring:'outlets nodeInfo',nodeConfig:'outlets',runStep:'outlets',history:'runInfo eventInfo monitorProject',runLogs:'commandInfo stepInfo',runFailure:'stateBadges runInfo trace',
  newBlueprint:'input actions',types:'kind member types',blueprint:'node port pin versionInfo logic target',diagnostics:'node port nodeInfo',
  agentEdit:'launch model clientSwitch',launch:'launch fixedLaunch sourceSupplier',clientAuth:'password keyMode',skills:'clientFilter clientSwitch',skillView:'text clientSwitch',skillEdit:'input actions',extImport:'multiple actions',keyEdit:'keyMode password',cleanup:'storageInfo destructive'
}
const byPage=k=>partIds.filter(key=>elements[key].page===k||alsoUsed[k]?.split(' ').includes(elements[key].key))
const pageNotes={
  board:['在项目下展开功能和三列任务','紧凑任务卡与执行输出同屏','标题、说明和更新时间按列对齐','先选项目，再查看任务进度','队列旁直接处理选中任务'],
  delivery:['按成果展开详情和原始输出','标签切换报告、差异和测试','连续阅读报告、改动和测试','先看成果生成顺序','一次聚焦一份结果'],
  list:['按列比较状态与执行','先扫状态，再核对编号','按进度分节阅读','分组查看执行进度','减少干扰，保留状态和入口'],
  task:['正文与状态并排','左侧切换记录和成果','任务内容和状态分栏核对','先定位当前进度','切换队列后就地移动和归档'],
  requests:['逐项查看并回答','左侧选请求，右侧答复','逐项编号，按问题阅读','对照请求来源与去向','从待办列表直接选择回答'],
  files:['左侧找文件，右侧编辑','文件标签和行号常驻','左侧编辑文档，右侧预览排版','目录、正文与关联任务同屏','目录、编辑与预览同屏'],
  blueprint:['项目导航可收起，画布随之加宽','集中查看节点配置','画布与节点说明横向对照','项目页签下展示完整流程','聚焦当前选中的节点'],
  history:['先筛选再比较执行','状态与编号紧凑对齐','时间在前，按顺序读','从触发对象追踪到步骤','选中记录后直接看摘要'],
  projects:['卡片对比项目与目录','路径和任务数按行展示','用分隔线串起项目清单','用醒目标识区分当前项目','项目列表和添加入口并排'],
  newProject:['并排选方式，右侧看影响','左侧选来源，右侧填写','按编号确定创建方式','图标区分三种创建方式','左侧选创建方式，右侧填信息']
}
function caption(k,v){
  const sameAs=({
    openProject:'newProject',cloneProject:'newProject',conflict:'newProject',image:'files',video:'files',audio:'files',binary:'files',events:'history'})[k]
  const notes=pageNotes[k]||pageNotes[sameAs]
  if(notes)return notes[variants.indexOf(v)]
  if(['newTask','editTask'].includes(k))return ['填写需求时核对状态','紧凑编辑与侧栏设置','按标题、正文和状态填写','说明创建后的执行路径','把输入和确认集中在一起'][variants.indexOf(v)]
  if(pages[k]?.group===3)return ['选择与请求来源分区','键盘选项和执行信息并排','从问题读到提交结果','显示回答后的执行路径','在队列旁查看请求来源并答复'][variants.indexOf(v)]
  return options[v][1]
}
