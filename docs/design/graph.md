# 蓝图定义与编译

[设计总览](../design.md) · [运行规则](runtime.md) · [编辑器](web.md) · [样例定义](examples/catalog.json)

## 可保存的图

`Graph` 是编辑器和服务端共同读写的 JSON。保存的图保持扁平，组合、分组和画布坐标是同一份图上的显示信息。运行时只按内部节点和真实连线执行。图的 `format` 是编码格式版本，与每次保存递增的蓝图版本分开。

| 字段 | 约定 |
| --- | --- |
| `format` | 此版为整数 1 |
| `variables[]` | `id, name, type, initial, scope`。变量接口提供共享值，执行详情提供局部值 |
| `nodes[]` | `id, kind, at:[x,y]`，可带 `label, config, inputs, expand`。`kind` 选定节点定义，`config` 决定动态引脚，`inputs` 按引脚 ID 覆盖缺省取值规则 |
| `edges[]` | `kind` 为 `exec` 或 `data`，`from`、`to` 都是 `[节点ID,引脚ID]`。方向由端点位置确定，同一节点的输入和输出可同名 |
| `groups[]` | `id, name, members`。成员节点仍可见，移动分组时一起修改坐标 |
| `composites[]` | `id, name, members, ports`。每个外部引脚记录 `id, name, direction, kind, targets, hidden`，合并输入另存 `rule`。`targets` 指向实际节点及引脚 |

最小开发流程中的两条连线如下。第一条驱动调用，第二条提供刚更新的任务。删除执行线只会让动作失去这条启动路径。

```json
[
  {"kind":"exec","from":["begin","next"],"to":["work","in"]},
  {"kind":"data","from":["begin","task"],"to":["work","card"]}
]
```

**稳定 ID 和显示名分开。** 用户改名只改 `name` 或 `label`。动态参数、节点输出和结构体字段的 ID 同时用作连线端点、对象键和模板字段路径。内置引脚名保留，例如 `next`、`fail`、`raw`。同一方向内名称和 ID 应能唯一定位。复制节点和组合重新分配内部节点 ID，改写端点，保留所引用的变量、类型和操作 ID。

## 节点目录和创建预设

[节点目录](../../internal/blueprint/library.go)集中定义种类、名称、菜单分组、排列和静态初值。`GET /nodes` 仍按 `kind` 排列，编辑器按 `menu.order` 展示。菜单的 `style` 用于区分流程和数据分组，同一组可以包含不同执行类别的节点。

[创建菜单](../../web/blueprint/palette.js)根据当前项目的操作、命令、代理配置、类型和图中变量展开选项。拖线时结合引脚类型和方向调整初值，再通过项目的 `ports` 接口筛选可连接的引脚。只把选定的 `kind` 和具体 `config` 写入新节点。编辑已有节点或回放历史版本时沿用图中的配置和对应目录快照，不重新套用菜单初值。

## 值与输入规则

| 类型表达式 | JSON 值及匹配方式 |
| --- | --- |
| `int`、`decimal`、`text`、`bool` | 整数、小数、字符串、布尔。整数与小数使用独立引脚，显式转换。前后端都用可精确表示的整数范围 |
| `task` | 任务快照，含 `id, projectId, title, content, status, position, createdAt, updatedAt` 及可能存在的 `completedAt, archivedAt`。属性读取沿用对应数字、文本或枚举类型 |
| `document` | 当前项目的文档引用。包含文本 `id, projectId, title, folderId, createdAt, updatedAt`，整数 `version, position`，逻辑值 `favorite` 和可选的文本 `deletedAt`。根目录的 `folderId` 为空文本。正文由 `document.read` 单独读取 |
| `agent` | `provider, model, instructions, mcpIds, skillIds`，见[代理值](agents.md#代理值与优先级) |
| `session` | `{"id":"…"}` 仅作当前项目内的会话引用。可连线、存入变量和数组，不能手填、构造、展开属性或隐式转换为代理 |
| `struct:ID` | 字段 ID 到值的对象，按定义 ID 匹配。`struct:suggestion` 的标题、内容、优先级和相关文件见[样例](examples/catalog.json) |
| `enum:ID` | 保存定义中的成员值，同一枚举的成员底层类型一致。按定义 ID 连线。内置 `enum:status`、`enum:source` 和 `enum:provider` 用字符串值 |
| `T[]` | 按位置保存同类型元素，递归检查每项，保留原顺序和完整内容 |

1. 数据引脚和表单共用 `{id,name,type,rule}`。`rule` 只接受 `{"default":值}` 或 `{"optional":true}` 之一。未覆盖的静态输入由节点目录补齐规则，保存后的编译结果每个数据输入都恰有一项。执行引脚没有数据规则。
2. 代理默认值可指定 `{"default":{"resolve":"projectAgent"}}` 或 `{"default":{"resolve":"profile","profileId":"daily"}}`。在操作提交或调用取参时读取。固定代理常量保存全部五项。当任务选择器选中固定目标时存任务 ID 的选择描述 `{"default":{"resolve":"task","taskId":42}}`，取参时读取对应任务。
3. 先找数据线本次路径上的值。找不到再取引脚默认，允许省略则保持未提供。`false`、`0`、`""` 和 `[]` 都是显式值。Go 内部用值和存在位，JSON 对象省略对应键，`null` 不代替未提供。断线恢复原规则。
4. 省略规则决定是否提供值，动作语义决定能否继续。例如编辑任务缺少目标、判断缺少条件、读取文件缺少路径时，报告具体输入。可选的属性赋值缺值时保留原值。普通动作没有执行过时不能借用别次执行或其他分支的输出。
5. 项目内同签名定义可改名并保留 ID。改变参数类型用新参数 ID，改变结构体字段类型或枚举值域时生成新的类型 ID，并给编辑器列出需更新的连线。旧版本带自己的类型快照。复制操作到另一项目时复制依赖的自定义类型并重映射 ID，保留内置类型和共享代理库引用，目标项目的任务或文档默认值在复制表单内指定。

## 节点目录

[节点使用指南](nodes.md)覆盖选择、数组与文本、项目命令、Git 查询、循环、交互和调试。以下记录基础接口约定。

`internal/blueprint` 提供一份节点目录，描述种类、固定引脚、动态引脚生成规则和编辑控件。编辑器从接口获取它，服务端按同一份定义编译。下表中 `T` 表示在添加节点或首次接线时确定的类型。普通动作默认有 `in → next`，可能失败的动作另有 `fail` 与文本 `error`。未写明固定默认的数据输入按允许省略生成，消费时按上节处理。

| 种类与标识 | 配置、数据和执行语义 |
| --- | --- |
| 事件 `event.task` | `config.event` 选[任务事件](data.md#项目与任务写入)。`source, beforeStatus, status` 分别按来源、变更前后状态过滤，留空不限，删除时用删除前状态。输出 `source:enum:source, before:task, after:task` 以及执行 `next` |
| 事件 `event.document` | `config.event` 选 `document.created`、`document.edited`、`document.moved`、`document.deleted` 或 `document.restored`，`source` 可选 `user` 或 `blueprint`。输出 `source:enum:source, before:document, after:document` 和执行 `next`。创建时省略 `before`，删除后的 `after` 含 `deletedAt` |
| 事件 `event.operation` | `operationId` 选择项目内操作。输出各参数 ID 和 `next`，任务和文档操作分别另有 `task` 和 `document`。一个入口对应一次独立执行 |
| 常量 `constant`、变量 `variable.get` | 前者配置 `type, value`，后者配置 `variableId`。各输出 `value:T` |
| 函数 `project.name / project.path / project.description` | 返回触发图所属项目的一项信息，输出 `value:text` |
| 函数 `agent.default / agent.profile` | 读取项目默认或通过 `profileId` 指定的当前配置，输出 `value:agent` |
| 函数 `file.read / board.list / task.get` | 分别按项目相对 `path` 读文本、按 `includeArchived` 默认假读有序任务数组、按 `id` 重读一张任务。均输出 `value` |
| 函数 `document.list / document.search / task.documents` | 按可选的 `folderId:text` 列出文档、按 `query:text` 搜索标题和正文、按 `task` 查关联，均输出 `value:document[]`，跳过回收站。省略目录取全部，明确传空文本取根目录，指定目录只取本层 |
| 函数 `field / struct.make` | `of, path` 从 `value` 逐层取字段，输出 `value`。构造函数按选定结构体字段 ID 取参，输出完整对象 |
| 函数 `equals / and / or / not` | 前三者取 `left, right`，等值要求同一 `type`，逻辑运算要求布尔。取反用 `value`，输出均为 `value:bool` |
| 函数 `math / convert` | `op` 选择单目或双目数值运算，使用 `left, right`，或指定源和目标类型转换 `value`。输出 `value`，除零或无法转换定位在本函数 |
| 函数 `array.filter / array.at / array.count` | `items:T[]` 按字段路径或条件组筛选、按零基 `index` 取项或计数。输出 `value` 分别为 `T[]`、`T`、`int`。越界报告下标 |
| 动作 `task.create / task.edit` | 创建取 `title, content, status`，内容默认空、状态默认 `todo`。编辑额外取 `task`，只写传入字段。均输出 `task` |
| 动作 `task.archive / task.restore / task.delete` | 取目标 `task`，输出归档或恢复后的任务，删除输出删除前的任务。均走统一任务用例 |
| 动作 `document.read` | 取目标 `document`，按标识读取当前版本，输出同一次读取的 `document, content:text, version:int` |
| 动作 `document.create / document.edit` | 创建取 `title` 和可选的 `content, folderId`。编辑取 `document, baseVersion:int` 和 `title, content` 中至少一项，保留省略字段。均输出 `document`。编辑另有[版本冲突出口](runtime.md#文档快照与版本冲突) `conflict` |
| 动作 `document.append / document.move / document.delete` | 均输入和输出 `document`。追加取 `content:text`。移动取 `folderId:text` 和可选的 `beforeId:text`，省略后者排在末尾。删除移入回收站 |
| 动作 `task.document.link / task.document.unlink` | 取同一项目的 `task, document`，建立或解除关联，输出 `document` |
| 动作 `operation.emit` | 按 `operationId` 选择项目、任务或文档操作。后两种分别有 `task` 和 `document` 输入，每个参数 ID 对应一个输入。输出 `eventId:text`。分发提交后走 `next` |
| 动作 `variable.set` | 选定 `variableId, path`，新值接 `value`，输出 `value` 始终是该变量写入后的完整类型 |
| 动作 `branch / fork / join / foreach` | 判断输入 `condition` 走 `yes/no`。并发按 `outputs` 列表分路。WaitGroup 用 `count` 个输入 `in0…inN-1`、一个 `next`。遍历按 `itemType` 接 `items`，走 `body/done`，体内输出 `item,index`。见[分支规则](runtime.md#并发与汇合) |
| 动作 `agent.call / session.continue` | 前者接受 `agent`，总是开始新对话。后者只按 `session` 续接。二者都提供 `raw` 和可用的 `session`，支持 `args, template, outputs`。见[调用契约](agents.md) |
| 函数 `session.agent / task.session.get` | 按会话读取代理配置，输出 `value:agent`。或按任务和名称读取关联，输出 `value:session`，缺少时可用「是否提供」判断 |
| 动作 `task.session.set / task.session.remove` | 按 `task, name` 设置或解除关联。设置时额外接入并输出 `session`，移除时保留原会话 |
| 动作 `mcp.call` | 按服务及工具签名产生动态引脚，见[调用契约](agents.md) |
| 动作 `ui.show / ui.input / ui.choose` | 展示 `text`，或按 `fields` 请求输入，或按 `itemType, multiple, min, max` 从 `items` 中选择。后两者取 `prompt`，有 `next/cancel`，输出字段或 `selected` |

## 编译与求值

1. 从图、内置目录、项目操作和类型建立 ID 索引。先为每个节点生成引脚，再覆盖保存的输入规则。操作、代理输出和结构体字段按稳定 ID 生成端点。
2. 校验端点存在、输入输出方向、执行或数据类别、类型相等、执行输出最多一条线、数据输入最多一条线。普通执行输入可接多条，数据输出可供多处使用。校验常量、变量初始值、组合映射和表单规则。同步取值链不能循环依赖自身，诊断返回整条依赖路径。
3. 校验成功后产生事件索引、执行后继表、数据源表和类型快照。执行索引键为任务或文档事件种类，或带 `operation:` 前缀的操作 ID，值为入口 ID 列表。缓存按蓝图版本分开。保存失败只回传诊断，保留本地编辑内容。未接执行出口可正常保存，抵达时按路径结束处理。
4. 每个动作到达时新建求值上下文。只沿这个动作需要的输入递归求值。同一个函数节点在这次取参期按节点 ID 缓存一次。不同动作、遍历的下一项、重试各自重新计算。空文件返回 `""`。读取失败在函数上记录路径与原因，在消费动作标记「取参失败」，动作主体不运行，可从消费动作的失败出口继续。
5. 常量来自当前执行所用版本。变量、项目属性、配置和看板取当前值。事件和已执行动作从本路径引用的步骤读取不可变输出。任何数据线都不主动调度动作。

### 动态引脚和条件

- `expand` 的元素为 `{"id":"cardTitle","port":"after","path":["title"]}`。引脚类型按字段逐级推导，边的来源为 `[节点ID,"cardTitle"]`，在读取时取原始输出中的字段。重命名和修改未展开的其他字段不改变该引脚。
- `switch / pick` 的 `keyType` 是枚举、文本或整数。枚举由定义生成成员，其他类型配置 `cases`，每一项含 `id, name, value`。每项引脚为 `case.成员ID`，另有 `other`。`select / pick / coalesce` 只求需要的参数。
- `branch / array.filter / array.find` 的 `conditions` 每项含 `id, op, path`，判断还指定左值 `type`。`logic` 为 `all` 或 `any`。判断生成 `ID.left`，数组使用当前项，二者都生成 `ID.right`。比较值按字段类型连线。未配置条件组时兼容单逻辑输入和原有等值筛选。
- `fork.outputs` 记录分支 ID 顺序，`names` 按分支 ID 指定名称。`ui.buttons.buttons` 的每项有 `id, name`，对应出口为 `button.按钮ID`，另有 `cancel`。

### 变量与属性赋值

作用范围 `scope` 为 `blueprint`、`run` 或 `branch`，缺省按蓝图共享。后两者存放在执行检查点。并发从当前分支复制局部变量，汇合创建的新分支使用声明初始值。属性赋值只复制修改路径上的对象，不改变旧步骤、同级分支或版本声明。

编辑器根据变量声明生成「读」「整值赋值」和可写属性菜单，插入时只保存用户选中的节点。整体赋值路径为 `[]`，代理模型为 `["model"]`，嵌套属性可为 `["reviewer","model"]`。结构体按定义递归，数组字段整体替换，任务只允许改标题、内容、状态等业务字段，任务身份和时间只读。读取属性使用 `field`，不为每个属性实现一个执行器。

文档常量、变量初始值、输入默认值和表单参数都用完整的文档元数据对象。可在结构体和数组里保存文档引用，整值替换引用或读取其属性。文档属性只读，不能逐字段赋值或用 `struct.make` 构造。直接比较完整值时包含标题、版本等字段，按文档身份查找和去重请使用路径 `["id"]`。

会话及包含会话的结构体变量以 `null` 表示尚未赋值，相应数组以 `[]` 开始。使用数据线写入真实引用，恢复初始值仅清空变量。

手工修改与节点执行调用同一[写入事务](data.md#事务边界)。任务变量的变更留在变量中，须显式执行 `task.edit` 才更新看板。共享变量在第一次生效时初始化，禁用、重启、编辑初始值都不覆盖当前值。恢复初始值按当前生效声明重写。待生效版的新变量只预览初始值。

### 操作签名与模板

- 新增操作只更新菜单和节点目录。改名立即更新编辑器和操作菜单，历史执行使用原名称。内置「项目盘点」恢复时按 `builtinKey` 重置名称、参数和原始参数 ID，保留操作 ID、用户固定状态和已编辑的配套蓝图。
- 文档操作使用 `target: "document"`。触发时在 `args` 外提供 `documentId`，入口的 `document` 为目标文档，参数不能占用同名标识。项目和任务操作也能声明文档类型的参数。提交时按标识核对当前项目和文档是否在用，并为目标与参数保存触发时的元数据。
- 提交表单时按当前操作定义解析参数，显式的空值保留，未提供的可选字段省略。入口按自身版本冻结的参数 ID 取值，忽略额外字段，旧入口缺少的字段按原规则补默认或保持省略。图中发出操作使用其保存时的输入签名。编辑页列出待同步的参数和连线，保存更改时再更新签名。
- 修改类型或操作后，编辑器保留同 ID、同类型的边。失去匹配的端点标明原名称和原因，可重新接线或移除。运行版和历史版始终用保存的签名。
- 从项目甲复制到乙只创建乙的操作及依赖定义。用 `documentDefaults` 指定原文档 ID 到乙项目文档 ID 的映射，同一份文档在默认值的结构体和数组中重复出现时共用映射。乙的作者自行添加入口。`project.*` 函数始终从本次执行指向的项目取值。

### 分组和组合

将所选节点折叠时，先列出所有跨界的执行和数据端点，再补上内部未接的引脚。内部独用的边不暴露。相同名称和类型默认分开，外部标签支持改名、隐藏和恢复。隐藏只影响外观，已接的线仍生效。进入组合编辑时用同一批节点和连线。

合并只接受同类型数据输入。用户选择统一默认或可选规则和一条外部来源。把规则和连线展开到每个目标输入，保留外部映射以便再次编辑。展开组合后仍保留展开得到的真实连线。若这些输入分别属于两个动作，各自动作仍在自己的取参期求值。复制组合深拷贝内部图及引脚映射，外部连线由作者重新连接。事件入口、汇合计数和调用日志始终指向真实节点 ID。

## 可复用的联调样例

[联调目录](examples/catalog.json)给出三种自定义类型和四项操作。`status, source, provider` 由引擎内置。开发和盘点图随新项目安装，交付验收、切换模型与并行审查图仅用于联调。

1. 测试库按目录中的 ID 装入定义，各样例文件均可直接作为 `graph` 字段。通过 HTTP 联调时，先从项目目录取得已安装的定义，依次创建缺少的枚举、结构体和操作，保留响应中的 ID。
2. 例如服务端分配 `verdict → t9`、`review → op7` 时，将该项目中所有 `enum:verdict` 替换为 `enum:t9`，将入口 `operationId` 改为 `op7`。同理映射 `struct:suggestion[]` 和字段类型，图内部节点、变量及参数 ID 保持原值。
3. 使用「检查」可单独调用 `validate` 校验草稿。保存时直接提交新图或版本，由服务端校验。若返回 `422 invalid_graph`，编辑器保留草稿并按 `diagnostics` 定位问题。已有开发模板时更新该图，避免误装两份同时监听的开发图。

| 图 | 测试输入 | 应观察的效果 |
| --- | --- | --- |
| [默认开发](examples/default-development.json) | `task.added`，来源 `user`，新任务 `todo`，[代理回复](agents.md#无人值守回复与具名输出)的业务字段为 `{"complete":false,"report":"分页测试未通过"}` | `doing → todo`，展示说明。改来源为 `blueprint` 时止于判断，不调用代理 |
| [交付验收](examples/delivery.json) | 手动把进行中的任务移到已完成 | 通过后保留内容并追加记录，退回时移至进行中，稍后提醒在一分钟后重新请求选择 |
| [切换审查模型](examples/review-agent.json) | 执行 `switchModel`，提供 `{"modelName":"review-b"}` | 先整值赋值再改模型，`review` 使用 `patch.value`，原指令和列表不变，原常量仍为空模型 |
| [项目盘点](examples/inventory.json) | 执行 `inventory`，指定 `requirements:document`，省略时才读取 `path`（默认 `docs/prd.md`）。模拟回复包含两项 `implemented` 和一项 `planned` | 顺序创建两张已完成和一张未完成卡，每张各发一次添加事件。若选了需求文档，两组新卡都关联它。两个数组均空时不创建 |
| [任务讨论](examples/task-session.json) | 在同一任务两次触发 `discuss`，每次提供不同的 `message` | 首次新建并关联「需求讨论」，再次触发时仅发送本次问题，使用原会话 |
| [并行审查](examples/parallel-review.json) | 在任务 42 触发 `review`，先返回检查要点，再分别给出测试、代码审查结果。汇总返回三条建议 | 汇合一次，提交下标 0、2 后按原顺序建两张卡。跳过测试时通过显式连线到达第一路，取消时不建卡 |

**无代理路径**同样使用这些规则。「统计进行中任务」事件直连 `variable.set`，数据线由 `board.list → array.filter(status=doing) → array.count` 提供，写入整型变量即可。
