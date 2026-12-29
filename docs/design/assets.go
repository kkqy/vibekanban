// Package design 提供程序与联调测试共用的数据库结构和蓝图模板。
package design

import "embed"

//go:embed schema.sql
var baseSchema string

//go:embed sessions.sql
var SessionSchema string

//go:embed automation.sql
var AutomationSchema string

var Schema = baseSchema + "\n" + SessionSchema + "\n" + AutomationSchema

//go:embed examples/*.json
var Examples embed.FS
