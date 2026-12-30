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

[节点目录](../../internal/blueprint/library.go)汇总核心节点和[内置模块](modules.md)的种类、名称、菜单分组、排列和静态初值。`GET /nodes` 按 `kind` 排列，`menu.keywords` 取自节点帮助，`menu.expand` 指定新节点默认展开的输出字段。编辑器按 `menu.order` 展示。菜单的 `style` 用于区分流程和数据分组，同一组可以包含不同执行类别的节点。

当前目录有 19 个分组、164 种节点。每种行为使用独立的 `kind`，例如 `math.add` 固定接收两个数，`math.round` 只接收一个小数。组合由画布生成，另有一篇帮助，共 165 篇。使用已移除节点类型或旧版条件组配置的图不兼容，不会自动迁移。

[创建菜单](../../web/blueprint/palette.js)根据当前项目的操作、命令、代理配置、类型和图中变量展开选项。拖线时结合引脚类型和方向调整初值，再通过项目的 `ports` 接口筛选可连接的引脚。新节点保存选定的 `kind`、具体 `config` 和适用的 `expand`。编辑已有节点或回放历史版本时沿用图中的配置和对应目录快照，不重新套用菜单初值。

## 值与输入规则

| 类型表达式 | JSON 值及匹配方式 |
| --- | --- |
| `int`、`decimal`、`text`、`bool` | 整数、小数、字符串、布尔。整数与小数使用独立引脚，显式转换。前后端都用可精确表示的整数范围 |
| `task` | 任务快照，含 `id, projectId, title, content, status, position, createdAt, updatedAt` 及可能存在的 `completedAt, archivedAt`。属性读取沿用对应数字、文本或枚举类型 |
| `document` | 当前项目的文档引用。包含文本 `id, projectId, title, folderId, createdAt, updatedAt`，整数 `version, position`，逻辑值 `favorite` 和可选的文本 `deletedAt`。根目录的 `folderId` 为空文本。正文由 `document.read` 单独读取 |
| `agent` | `provider, model, instructions, mcpIds, skillIds`，见[代理值](agents.md#代理值与优先级) |
| `artifact` | 「发布文件」生成的只读文件引用。可展开元数据，不能从常量、表单、代理输出或手动赋值构造。数组和嵌套字段沿用相同限制 |
| `struct:callInfo` | 调用编号、来源、应用编号与名称、外部编号。无应用身份时应用字段为空 |
| `session` | `{"id":"…"}` 仅作当前项目内的会话引用。可连线、存入变量和数组，不能手填、构造、展开属性或隐式转换为代理 |
| `struct:ID` | 字段 ID 到值的对象，按定义 ID 匹配。`struct:suggestion` 的标题、内容、优先级和相关文件见[样例](examples/catalog.json) |
| `enum:ID` | 保存定义中的成员值，同一枚举的成员底层类型一致。按定义 ID 连线。内置 `enum:status`、`enum:source` 和 `enum:provider` 用字符串值 |
| `T[]` | 按位置保存同类型元素，递归检查每项，保留原顺序和完整内容 |

1. 数据引脚和表单共用 `{id,name,type,rule}`。`rule` 只接受 `{"default":值}` 或 `{"optional":true}` 之一，后者表示没有默认值。未覆盖的静态输入由节点目录补齐规则，保存后的编译结果每个数据输入都恰有一项。执行引脚没有数据规则。
2. 代理默认值可指定 `{"default":{"resolve":"projectAgent"}}` 或 `{"default":{"resolve":"profile","profileId":"daily"}}`。在操作提交或调用取参时读取。固定代理常量保存全部五项。当任务选择器选中固定目标时存任务 ID 的选择描述 `{"default":{"resolve":"task","taskId":42}}`，取参时读取对应任务。
3. 先找数据线本次路径上的值。找不到再取引脚默认值，没有默认值则保持未提供。`false`、`0`、`""` 和 `[]` 都是显式值。Go 内部用值和存在位，JSON 对象省略对应键，`null` 不代替未提供。断线恢复原规则。
4. 数据输入的 `required:true` 表示运行到需要该输入时必须有值，连线和默认值均可提供。编译允许暂时留空。例如「判断」的条件采用 `{"optional":true}` 时，执行到该节点仍需提供逻辑值。「编辑任务」需要目标任务，未提供的标题和内容则保留原值。普通动作没有执行过时不能借用别次执行或其他分支的输出。
5. `advanced:true` 标记高级输入。编辑器默认折叠未接线且没有默认值的高级输入。`agent.call` 的 `model, mcpIds, skillIds, directory, timeout`、`session.continue` 的 `timeout` 以及 `document.edit` 的 `baseVersion` 使用此标记。
6. 项目内同签名定义可改名并保留 ID。改变参数类型用新参数 ID，改变结构体字段类型或枚举值域时生成新的类型 ID，并给编辑器列出需更新的连线。旧版本带自己的类型快照。复制操作到另一项目时复制依赖的自定义类型并重映射 ID，保留内置类型和共享代理库引用，目标项目的任务或文档默认值在复制表单内指定。

操作的 `params` 和 `outputs` 分开定义。事件出口和返回节点引脚使用稳定的字段 `id`，开放接口在输入、输出和嵌套结构体中使用 `key`，留空时用 `id`。`required` 表示操作参数无默认值时必须提供。返回节点只接受当前操作声明的输出，每一项都需要赋值。

## 节点目录

[节点使用指南](nodes.md)覆盖选择、数组与文本、项目命令、Git 查询、循环、交互和调试。以下记录基础接口约定。

`internal/blueprint` 提供一份节点目录，描述种类、固定引脚、动态引脚生成规则和编辑控件。编辑器从接口获取它，服务端按同一份定义编译。下表中 `T` 表示在添加节点或首次接线时确定的类型。普通动作默认有 `in → next`，可能失败的动作另有 `fail` 与文本 `error`。未设置默认值的数据输入按上节规则取值。

[任务](data.md#项目与任务写入)和[文档](data.md#项目文档)的每种事件都有独立节点。`kind` 去掉开头的 `event.` 即为触发事件键，例如 `event.task.added` 对应 `task.added`。这些节点都输出执行 `next` 和来源 `source:enum:source`。`config` 只保存筛选项，`source` 可选 `user` 或 `blueprint`，各项留空不限，全部匹配时启动。任务编辑只响应标题或正文的实际变化，列内排序不触发事件。

| 种类与标识 | 配置、数据和执行语义 |
| --- | --- |
| 任务添加 `event.task.added` | 按初始状态 `status` 筛选，输出「新任务」`after:task` |
| 任务删除 `event.task.deleted` | 按删除前状态 `beforeStatus` 筛选，输出「删除前任务」`before:task` |
| 任务编辑 `event.task.edited`、任务状态变化 `event.task.status`、任务归档 `event.task.archived`、任务恢复 `event.task.restored` | 按变更前状态 `beforeStatus` 和变更后状态 `status` 筛选，输出「变更前」`before:task` 和「变更后」`after:task` |
| 文档创建 `event.document.created` | 只按来源筛选，输出「新文档」`after:document` |
| 文档编辑 `event.document.edited`、文档移动 `event.document.moved`、文档删除 `event.document.deleted`、文档恢复 `event.document.restored` | 只按来源筛选，输出「变更前」`before:document` 和「变更后」`after:document`。移入回收站时 `after` 含 `deletedAt`，从回收站取回时 `before` 含原删除时间 |
| 项目操作事件 `event.operation.project` | 按 `operationId` 绑定项目操作，输出每个参数和执行出口 `next` |
| 任务操作事件 `event.operation.task` | 绑定任务操作，另输出触发时的目标 `task` |
| 文档操作事件 `event.operation.document` | 绑定文档操作，另输出触发时的目标 `document` |
| 常量 `constant`、变量 `variable.get` | 前者配置 `type, value`，后者配置 `variableId`。各输出 `value:T` |
| 读取变量属性 `variable.getField` | 以 `variableId` 和非空 `path` 直接读取属性，按该属性类型输出 `value`，无需数据输入 |
| 获取项目信息 `project.info` | 输出 `value:struct:projectInfo`。编辑器新建节点时通过 `expand` 展开项目名称 `name`、项目路径 `path` 和项目说明 `description`，三项均为文本，完整对象仍可连线 |
| 函数 `agent.default / agent.profile` | 读取项目默认或通过 `profileId` 指定的当前配置，输出 `value:agent` |
| 函数 `file.read / board.list / task.get` | 分别按项目相对 `path` 读文本、按 `includeArchived` 默认假读有序任务数组、按 `id` 重读一张任务。均输出 `value` |
| 函数 `file.search.name`、`file.search.content` | 前者匹配文件名，后者读取内容后匹配。均接收 `query, directory, pattern, recursive, caseSensitive`，输出 `value:text[]` 路径数组 |
| 函数 `document.list / document.search / task.documents` | 按可选的 `folderId:text` 列出文档、按 `query:text` 搜索标题和正文、按 `task` 查关联，均输出 `value:document[]`，跳过回收站。省略目录取全部，明确传空文本取根目录，指定目录只取本层 |
| 函数 `field / struct.make` | `of, path` 从 `value` 逐层取字段，输出 `value`。构造函数按选定结构体字段 ID 取参，输出完整对象 |
| 函数 `equals`、`compare.ne` | 比较同一类型的 `left, right` 是否相等或不等，输出 `value:bool` |
| 函数 `compare.lt`、`compare.le`、`compare.gt`、`compare.ge` | 分别判断小于、小于等于、大于、大于等于。两侧使用相同的整数、小数或文本类型 |
| 函数 `text.contains`、`text.starts`、`text.ends` | 用 `part` 检查 `text` 的包含关系、前缀或后缀，输出 `value:bool` |
| 函数 `and`、`or`、`not` | `and` 和 `or` 先读 `left:bool`，缺失时报错。`and` 遇到假、`or` 遇到真时直接返回左值，其余情况读取 `right:bool`。`not` 取反 `value:bool`。三者均输出 `value:bool` |
| 函数 `math.add`、`math.sub`、`math.mul`、`math.div`、`math.mod`、`math.pow`、`math.min`、`math.max` | 分别执行加、减、乘、除、取余、幂、最小值、最大值。输入 `left, right` 和输出 `value` 共用所选数值类型 |
| 函数 `math.abs` | `value` 接收整数或小数，绝对值输出保持同一类型 |
| 函数 `math.round`、`math.floor`、`math.ceil`、`math.trunc` | 均接收 `value:decimal`，分别四舍五入、向下取整、向上取整、截去小数，输出 `value:int` |
| 函数 `convert` | 按 `of` 与 `type` 指定源和目标类型。无法转换时报告出错的字段或数组项 |
| 函数 `array.filter`、`array.find`、`array.findIndex` | 将 `items:T[]` 中每项的完整值或指定字段与输入 `value` 做一次比较。依次对应所有匹配项 `T[]`、首个匹配项 `T`、首个匹配下标 `int`。未找到时分别返回空数组、未提供、`-1` |
| 函数 `array.remove`、`array.removeAt` | 前者按 `value` 移除所有匹配项，可指定比较属性。后者按零基 `index` 移除一项。均输出 `value:T[]` |
| 函数 `array.at`、`array.count` | 从 `items:T[]` 取零基下标 `index` 对应的元素或求数组长度。取项越界时报告下标 |
| 创建任务 `task.create` | 取 `title, content, status`，内容默认空，初始状态默认 `todo`，输出新建的 `task` |
| 编辑任务 `task.edit` | 取目标 `task`，只更新传入的 `title` 和 `content`，输出更新后的 `task` |
| 设置任务状态 `task.status` | 取目标 `task` 和 `status:enum:status`，输出移列后的 `task`。写回完成或未完成时[核对需求版本](data.md#项目与任务写入) |
| 动作 `task.archive / task.restore / task.delete` | 取目标 `task`，输出归档或恢复后的任务，删除输出删除前的任务。均走统一任务用例 |
| 动作 `document.read` | 取目标 `document`，按标识读取当前版本，输出同一次读取的 `document, content:text, version:int` |
| 动作 `document.create / document.edit` | 创建取 `title` 和可选的 `content, folderId`。编辑取 `document` 和 `title, content` 中至少一项，保留省略字段。`baseVersion:int` 默认取传入文档的版本。均输出 `document`。编辑另有[版本冲突出口](runtime.md#文档快照与版本冲突) `conflict` |
| 动作 `document.append / document.move / document.delete` | 均输入和输出 `document`。追加取 `content:text`。移动取 `folderId:text` 和可选的 `beforeId:text`，省略后者排在末尾。删除移入回收站 |
| 动作 `task.document.link / task.document.unlink` | 取同一项目的 `task, document`，建立或解除关联，输出 `document` |
| 触发项目操作 `operation.emit.project` | 用 `operationId` 绑定项目操作，每个参数 ID 对应一个输入。分发后输出 `eventId:text`，走 `next` |
| 触发任务操作 `operation.emit.task` | 绑定任务操作，除参数外接入目标 `task`，输出 `eventId:text` |
| 触发文档操作 `operation.emit.document` | 绑定文档操作，除参数外接入目标 `document`，输出 `eventId:text` |
| 写入变量 `variable.set` | 按 `variableId` 选定变量，以同类型的 `value` 替换整值，输出写入后的 `value` |
| 写入变量属性 `variable.setField` | 按 `variableId` 和非空 `path` 选定可写属性，接收该属性类型的 `value`，输出完整变量 |
| 判断 `branch` | 唯一数据输入为 `condition:bool`。为真走 `yes`，为假走 `no`，取值失败走 `fail` 并输出 `error:text` |
| 成功结束 `end`、主动报错 `debug.error` | 分别以 `reason` 记录成功结束原因、以 `message` 记录失败信息。两者都没有后续出口 |
| 动作 `fork / join / foreach` | 并发按 `outputs` 列表分路。「等待汇合」用 `count` 个输入 `in0…inN-1`、一个 `next`。遍历按 `itemType` 接 `items`，走 `body/done`，体内输出 `item,index`。见[分支规则](runtime.md#并发与汇合) |
| 值 `call.info`、动作 `call.progress` | 获取本次调用的信息，或提交 0 至 100 的整数进度与说明 |
| 动作 `artifact.publish` | 从项目目录复制文件，输出产物引用。发布与对外交付分开，详见[文件导出](../open-api.md) |
| 终点 `call.return / call.error` | 按 `operationId` 生成结果引脚，或显式提供错误代码和说明。二者均结束当前分支 |
| 动作 `agent.call / session.continue` | 前者接受 `agent`，总是开始新对话。后者只按 `session` 续接。二者都提供 `raw` 和可用的 `session`，支持 `args, template, outputs`。见[调用契约](agents.md) |
| 函数 `session.agent / task.session.get` | 按会话读取代理配置，输出 `value:agent`。或按任务和名称读取关联，输出 `value:session`，缺少时可用「是否提供」判断 |
| 动作 `task.session.set / task.session.remove` | 按 `task, name` 设置或解除关联。设置时额外接入并输出 `session`，移除时保留原会话 |
| 动作 `mcp.call` | 按服务及工具签名产生动态引脚，见[调用契约](agents.md) |
| 动作 `git.diff.working`、`git.diff.staged` | 分别比较工作区和暂存区的改动。可接入基准版本 `from` 和文件 `path`，输出 `diff:text` |
| 动作 `git.diff.versions` | 接收起始版本 `from`、结束版本 `to` 和可选的 `path`，输出 `diff:text` |
| 动作 `ui.show`、`ui.input` | 前者展示 `text`。后者按 `fields` 请求输入，接收 `prompt`，输出回答字段，支持取消 |
| 动作 `ui.diff.text`、`ui.diff.patch` | 均接收 `title`。前者比较 `before, after`，后者展示已有的 `diff` |
| 动作 `ui.choose.single`、`ui.choose.multiple` | 按 `itemType` 接收 `items:T[]` 和提示语 `prompt`，输出分别为 `selected:T` 和 `selected:T[]`。仅多选配置 `min, max`，两者均可取消 |

## 编译与求值

1. 从图、内置目录、项目操作和类型建立 ID 索引。先为每个节点生成引脚，再覆盖保存的输入规则。操作、代理输出和结构体字段按稳定 ID 生成端点。
2. 校验端点存在、输入输出方向、执行或数据类别、类型相等、执行输出最多一条线、数据输入最多一条线。普通执行输入可接多条，数据输出可供多处使用。校验常量、变量初始值、组合映射、表单规则及模板引用。运行时可能跳过的连线仍要检查端点、类型与依赖。同步取值链不能循环依赖自身，诊断返回整条依赖路径。
3. 校验成功后产生事件索引、执行后继表、数据源表和类型快照。执行索引键为任务或文档事件种类，或带 `operation:` 前缀的操作 ID，值为入口 ID 列表。缓存按蓝图版本分开。保存失败只回传诊断，保留本地编辑内容。未接执行出口可正常保存，抵达时按路径结束处理。
4. 每个动作到达时新建求值上下文。只沿这个动作需要的输入递归求值。同一个函数节点在这次取参期按节点 ID 缓存一次。不同动作、遍历的下一项、重试各自重新计算。空文件返回 `""`。读取失败在函数上记录路径与原因，在消费动作标记「取参失败」，动作主体不运行，可从消费动作的失败出口继续。
5. `text.format` 只求值模板实际引用的具名输入。`agent.call` 和 `session.continue` 先取固定输入，`prompt` 有值时跳过所有模板参数，未提供时同样只求值实际引用的输入。未读取的连线与默认值不会产生求值记录。
6. 常量来自当前执行所用版本。变量、项目属性、配置和看板取当前值。事件和已执行动作从本路径引用的步骤读取不可变输出。任何数据线都不主动调度动作。

### 动态引脚和条件

- `expand` 的元素为 `{"id":"cardTitle","port":"after","path":["title"]}`。引脚类型按字段逐级推导，边的来源为 `[节点ID,"cardTitle"]`，在读取时取原始输出中的字段。重命名和修改未展开的其他字段不改变该引脚。
- `switch / pick` 的 `keyType` 是枚举、文本或整数。枚举由定义生成成员，其他类型配置 `cases`，每一项含 `id, name, value`。每项引脚为 `case.成员ID`。文本和整数保留「其他」`other`。枚举的 `pick` 只有各成员对应的选项，匹配值缺失时报错。枚举的 `switch` 保留 `other` 执行出口，显示为「未提供」。
- `select` 和 `pick` 只读取选中的一路。「取首个已提供值」`coalesce` 从前向后读取，遇到第一个已提供的值就停止，包括 `false`、`0`、空文本和空数组。
- `branch` 直接读取逻辑值。多个比较结果由 `and`、`or`、`not` 组合后接入 `condition`。
- `array.filter`、`array.find`、`array.findIndex` 各配置一项比较，创建预设为 `{"itemType":"task","path":["status"],"op":"eq"}`。`path` 为空数组时比较整个元素。`value` 的输入类型与所选字段或整个元素一致。
- `array.sort` 的创建预设按任务编号 `id` 排序，`array.project` 的创建预设提取任务标题 `title`。两者都用 `path` 记录所选属性。
- `fork.outputs` 记录分支 ID 顺序，`names` 按分支 ID 指定名称。`ui.buttons.buttons` 的每项有 `id, name`，对应出口为 `button.按钮ID`，另有 `cancel`。

### 变量与属性赋值

作用范围 `scope` 为 `blueprint`、`run` 或 `branch`，缺省按蓝图共享。后两者存放在执行检查点。并发从当前分支复制局部变量，汇合创建的新分支使用声明初始值。属性赋值只复制修改路径上的对象，不改变旧步骤、同级分支或版本声明。

编辑器按变量声明生成整值读写和属性读写菜单。整值节点只绑定 `variableId`，属性节点还保存字段路径，例如 `["model"]` 或 `["reviewer","model"]`。数组字段整体替换，任务只允许改标题、内容和状态，任务身份和时间只读。变量属性可直接读取，来自其他节点的对象可接到 `field` 提取属性。

文档常量、变量初始值、输入默认值和表单参数都用完整的文档元数据对象。可在结构体和数组里保存文档引用，整值替换引用或读取其属性。文档属性只读，不能逐字段赋值或用 `struct.make` 构造。直接比较完整值时包含标题、版本等字段，按文档身份查找和去重请使用路径 `["id"]`。

会话及包含会话的结构体变量以 `null` 表示尚未赋值，相应数组以 `[]` 开始。使用数据线写入真实引用，恢复初始值仅清空变量。

手工修改与节点执行调用同一[写入事务](data.md#事务边界)。任务变量的变更留在变量中，要更新看板，标题和内容用 `task.edit`，状态用 `task.status`。共享变量在第一次生效时初始化，禁用、重启、编辑初始值都不覆盖当前值。恢复初始值按当前生效声明重写。待生效版的新变量只预览初始值。

### 操作签名与模板

- 新增操作只更新菜单和节点目录。改名立即更新编辑器和操作菜单，历史执行使用原名称。内置「项目盘点」恢复时按 `builtinKey` 重置名称、参数和原始参数 ID，保留操作 ID、用户固定状态和已编辑的配套蓝图。
- 文档操作使用 `target: "document"`。触发时在 `args` 外提供 `documentId`，入口的 `document` 为目标文档，参数不能占用同名标识。项目和任务操作也能声明文档类型的参数。提交时按标识核对当前项目和文档是否在用，并为目标与参数保存触发时的元数据。
- 提交表单时按当前操作定义解析参数，显式的空值保留，未提供的可选字段省略。入口按自身版本冻结的参数 ID 取值，忽略额外字段，旧入口缺少的字段按原规则补默认或保持省略。图中发出操作使用其保存时的输入签名。编辑页列出待同步的参数和连线，保存更改时再更新签名。
- 修改类型或操作后，编辑器保留同 ID、同类型的边。失去匹配的端点标明原名称和原因，可重新接线或移除。运行版和历史版始终用保存的签名。
- 从项目甲复制到乙只创建乙的操作及依赖定义。用 `documentDefaults` 指定原文档 ID 到乙项目文档 ID 的映射，同一份文档在默认值的结构体和数组中重复出现时共用映射。乙的作者自行添加入口。`project.info` 始终从本次执行指向的项目取值。

### 分组和组合

将所选节点折叠时，先列出所有跨界的执行和数据端点，再补上内部未接的引脚。内部独用的边不暴露。相同名称和类型默认分开，外部标签支持改名、隐藏和恢复。隐藏只影响外观，已接的线仍生效。进入组合编辑时用同一批节点和连线。

合并只接受同类型数据输入。用户选择统一默认或可选规则和一条外部来源。把规则和连线展开到每个目标输入，保留外部映射以便再次编辑。展开组合后仍保留展开得到的真实连线。若这些输入分别属于两个动作，各自动作仍在自己的取参期求值。复制组合深拷贝内部图及引脚映射，外部连线由作者重新连接。事件入口、汇合计数和调用日志始终指向真实节点 ID。

## 可复用的联调样例

[联调目录](examples/catalog.json)给出三种自定义类型和四项操作。`status, source, provider` 由引擎内置。开发和盘点图随新项目安装，交付验收、切换模型与并行审查图仅用于联调。

1. 测试库按目录中的 ID 装入定义，各蓝图样例均可作为 `graph` 字段。开发验收示例还需将 `commandId` 设为项目中的测试命令标识。通过 HTTP 联调时，先从项目目录取得已安装的定义，依次创建缺少的枚举、结构体和操作，保留响应中的 ID。
2. 例如服务端分配 `verdict → t9`、`review → op7` 时，将该项目中所有 `enum:verdict` 替换为 `enum:t9`，将入口 `operationId` 改为 `op7`。同理映射 `struct:suggestion[]` 和字段类型，图内部节点、变量及参数 ID 保持原值。
3. 使用「检查」可单独调用 `validate` 校验草稿。保存时直接提交新图或版本，由服务端校验。若返回 `422 invalid_graph`，编辑器保留草稿并按 `diagnostics` 定位问题。已有开发模板时更新该图，避免误装两份同时监听的开发图。

| 图 | 测试输入 | 应观察的效果 |
| --- | --- | --- |
| [默认开发](examples/default-development.json) | `task.added`，来源 `user`，新任务 `todo`，[代理回复](agents.md#无人值守回复与具名输出)的业务字段为 `{"complete":false,"report":"分页测试未通过"}` | `doing → todo`，展示说明。改来源为 `blueprint` 或初始状态为 `doing`、`done` 时，保留事件，默认开发图不创建执行 |
| [开发验收](examples/verified-development.json) | 用户添加未完成任务，测试通过，独立审查返回 `passed=false` | 第一个「判断」走「假」，由「小于」比较修复次数与上限，第二个「判断」按结果分流。允许修复时续接开发会话，次数耗尽时退回未完成、追加记录并主动报错 |
| [交付验收](examples/delivery.json) | 手动把进行中的任务移到已完成 | 通过后保留内容并追加记录，退回时移至进行中，稍后提醒在一分钟后再次显示验收按钮 |
| [切换审查模型](examples/review-agent.json) | 执行 `switchModel`，提供 `{"modelName":"review-b"}` | 先整值赋值再改模型，`review` 使用 `patch.value`，原指令和列表不变，原常量仍为空模型 |
| [项目盘点](examples/inventory.json) | 执行 `inventory`，指定 `requirements:document`，省略时才读取 `path`（默认 `docs/prd.md`）。模拟回复包含两项 `implemented` 和一项 `planned` | 顺序创建两张已完成和一张未完成卡，每张各发一次添加事件。若选了需求文档，两组新卡都关联它。两个数组均空时不创建 |
| [任务讨论](examples/task-session.json) | 在同一任务两次触发 `discuss`，每次提供不同的 `message` | 首次新建并关联「需求讨论」，再次触发时仅发送本次问题，使用原会话 |
| [并行审查](examples/parallel-review.json) | 在任务 42 触发 `review`，先返回检查要点，再分别给出测试、代码审查结果。汇总返回三条建议 | 汇合一次，提交下标 0、2 后按原顺序建两张卡。跳过测试时通过显式连线到达第一路，取消时不建卡 |

**无代理路径**同样使用这些规则。「统计进行中任务」事件直连 `variable.set`，数据线由 `board.list → array.filter → array.count` 提供。将筛选条件设为「状态」等于「进行中」，把计数写入整数变量。
