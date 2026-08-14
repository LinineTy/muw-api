/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseProjectVersion(t *testing.T) {
	// 标准 project 版本号解析成可比数组 [X, Y, Z, 稳定度, rc, muw]。
	assert.Equal(t, []int{1, 1, 0, 0, 0, 24, 1}, parseProjectVersion("v1.0.0-rc.24-muw.1"))
	assert.Equal(t, []int{1, 1, 0, 0, 0, 23, 5}, parseProjectVersion("v1.0.0-rc.23-muw.5"))
	// 历史误标的杂后缀(.ts)忽略,不影响比较。
	assert.Equal(t, []int{1, 1, 0, 0, 0, 23, 3}, parseProjectVersion("v1.0.0-rc.23-muw.3.ts"))
	// 无 rc 段视为正式版(稳定度=1);无 muw 段视为 muw.0。
	assert.Equal(t, []int{1, 1, 0, 0, 1, 0, 0}, parseProjectVersion("v1.0.0"))
	assert.Equal(t, []int{1, 1, 0, 0, 0, 24, 0}, parseProjectVersion("v1.0.0-rc.24"))

	// 日期制版本:epoch=2,后跟 YY.MM.DD + muw 号。
	assert.Equal(t, []int{2, 26, 8, 14, 1}, parseProjectVersion("v26.08.14.muw.1"))
	assert.Equal(t, []int{2, 26, 8, 14, 0}, parseProjectVersion("v26.08.14"))
	assert.Equal(t, []int{2, 26, 1, 1, 5}, parseProjectVersion("v26.01.01-muw.5"))

	// 非版本 tag / 乱串解析失败,更新检查据此跳过。
	assert.Nil(t, parseProjectVersion("latest"))
	assert.Nil(t, parseProjectVersion("abc"))
	assert.Nil(t, parseProjectVersion(""))
}

func TestCompareProjectVersions(t *testing.T) {
	// rc 号优先,其次 muw 号。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v1.0.0-rc.24-muw.1"),
		parseProjectVersion("v1.0.0-rc.23-muw.5"),
	) > 0)
	// 同 rc 比 muw;杂后缀不影响。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v1.0.0-rc.23-muw.5"),
		parseProjectVersion("v1.0.0-rc.23-muw.3.ts"),
	) > 0)
	// 同 rc 无 muw(上游风格)视为旧于有 muw 的 project 版本。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v1.0.0-rc.24-muw.1"),
		parseProjectVersion("v1.0.0-rc.24"),
	) > 0)
	// 主版本优先。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v2.0.0-rc.1-muw.1"),
		parseProjectVersion("v1.9.9-rc.99-muw.99"),
	) > 0)
	// 相同版本相等。
	require.NotNil(t, parseProjectVersion("v1.0.0-rc.24-muw.1"))
	assert.Equal(t, 0, compareProjectVersions(
		parseProjectVersion("v1.0.0-rc.24-muw.1"),
		parseProjectVersion("v1.0.0-rc.24-muw.1"),
	))

	// 日期制恒大于旧格式:旧版本号部署一律提示更新到新体系。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v26.08.14.muw.1"),
		parseProjectVersion("v1.0.0-rc.99-muw.99"),
	) > 0)
	// 日期制之间按日期优先、同日期按 muw 号。
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v26.08.15.muw.1"),
		parseProjectVersion("v26.08.14.muw.99"),
	) > 0)
	assert.True(t, compareProjectVersions(
		parseProjectVersion("v26.08.14.muw.2"),
		parseProjectVersion("v26.08.14.muw.1"),
	) > 0)
}

func TestExtractChangelogSection(t *testing.T) {
	const md = `# 更新日志

## v26.08.14.muw.1 (2026-08-14)

### 云空间
- 新增购买

### 游乐场
- 修复同步

## v26.08.13.muw.2 (2026-08-13)

- 上一版内容
`
	assert.Equal(t, "### 云空间\n- 新增购买\n\n### 游乐场\n- 修复同步", extractChangelogSection(md, "v26.08.14.muw.1"))
	assert.Equal(t, "- 上一版内容", extractChangelogSection(md, "v26.08.13.muw.2"))
	// 不存在 / 版本号是另一版本前缀时不误匹配。
	assert.Equal(t, "", extractChangelogSection(md, "v26.08.14.muw.10"))
	assert.Equal(t, "", extractChangelogSection(md, "v99"))
}
