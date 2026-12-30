// Package design 提供程序与联调测试共用的数据库结构、蓝图模板和节点手册。
package design

import "embed"

//go:embed schema.sql
var BaseSchema string

//go:embed sessions.sql
var SessionSchema string

//go:embed automation.sql
var AutomationSchema string

//go:embed documents.sql
var DocumentSchema string

//go:embed runtime_indexes.sql
var RuntimeIndexes string

//go:embed artifacts.sql
var ArtifactSchema string

//go:embed operations.sql
var OperationSchema string

//go:embed examples/*.json
var Examples embed.FS

//go:embed node-help/*.json
var NodeHelp embed.FS
