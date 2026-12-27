// Package design 提供程序与联调测试共用的数据库结构和蓝图模板。
package design

import "embed"

//go:embed schema.sql
var Schema string

//go:embed examples/*.json
var Examples embed.FS
