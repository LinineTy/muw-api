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
import { describe, expect, it, vi } from 'vitest'

import { extractOpenDesignToken } from '../opendesign-authorize-dialog'

// 后端只需要 session token；用户粘进来的多半是整段 "Copy as cURL"，
// 这里负责把 token 抽出来、把 UA / referer 等杂质丢掉。
describe('extractOpenDesignToken', () => {
  it('从 Copy as cURL 里取出 token（去掉引号与后续头）', () => {
    const curl = [
      "curl --url 'https://amr-api.open-design.ai/api/v1/workspaces/w1/billing/coding-plan-usage' \\",
      "  -H 'accept: application/json' \\",
      "  -b 'od_attr=%7B%7D; __Secure-better-auth.session_token=abc.def%2Fghi%3D' \\",
      "  -H 'x-vela-workspace-id: w1' ;",
    ].join('\n')
    expect(extractOpenDesignToken(curl)).toBe('abc.def%2Fghi%3D')
  })

  it('单独一个 Cookie 串也能取到', () => {
    expect(
      extractOpenDesignToken(
        'od_attr=x; __Secure-better-auth.session_token=t0k.en%2Fv; other=1'
      )
    ).toBe('t0k.en%2Fv')
  })

  it('直接粘 token 时原样返回', () => {
    expect(extractOpenDesignToken('  rawtoken.value  ')).toBe('rawtoken.value')
  })

  it('空输入返回空串', () => {
    expect(extractOpenDesignToken('   ')).toBe('')
  })
})
