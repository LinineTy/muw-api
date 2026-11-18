// @muw-owned
import { describe, expect, test } from 'vitest'

import type { SystemStatus } from '@/features/auth/types'
import {
  personalApiUrls,
  resolveApiBaseUrl,
  siteAddress,
  siteApiDomains,
} from '@/lib/api-address'

function status(data: Record<string, unknown>): SystemStatus {
  return { success: true, data } as SystemStatus
}

// 地址协议跟随页面：jsdom 跑在 http://localhost 下，这里按同样的规则取。
const SCHEME = window.location.protocol === 'http:' ? 'http' : 'https'

describe('personalApiUrls', () => {
  test('每个母域一个地址，第一个是主地址', () => {
    expect(
      personalApiUrls({
        api_label: 'abc12345',
        api_domains: ['api.example.com', 'eu.api.example.com'],
      })
    ).toEqual([
      `${SCHEME}://abc12345.api.example.com`,
      `${SCHEME}://abc12345.eu.api.example.com`,
    ])
  })

  test('只有单值母域时也能拼出地址', () => {
    expect(
      personalApiUrls({ api_label: 'abc12345', api_domain: 'api.example.com' })
    ).toEqual([`${SCHEME}://abc12345.api.example.com`])
  })

  test('标签归一化：去空白、转小写', () => {
    expect(
      personalApiUrls({
        api_label: '  ABC12345 ',
        api_domains: ['api.example.com'],
      })
    ).toEqual([`${SCHEME}://abc12345.api.example.com`])
  })

  test('没有前缀或母域时返回空数组', () => {
    expect(personalApiUrls({ api_domains: ['api.example.com'] })).toEqual([])
    expect(personalApiUrls({ api_label: 'abc12345' })).toEqual([])
    expect(personalApiUrls(null)).toEqual([])
  })
})

describe('siteApiDomains', () => {
  test('读取 /api/status 的母域列表并过滤脏值', () => {
    expect(
      siteApiDomains(status({ api_domains: ['api.example.com', '', 42, ' '] }))
    ).toEqual(['api.example.com'])
  })

  test('未配置时为空数组', () => {
    expect(siteApiDomains(status({}))).toEqual([])
    expect(siteApiDomains(null)).toEqual([])
  })
})

describe('siteAddress', () => {
  test('去尾部斜杠与空白', () => {
    expect(
      siteAddress(status({ server_address: ' https://panel.example.com/ ' }))
    ).toBe('https://panel.example.com')
  })

  test('没有站点地址时为空串', () => {
    expect(siteAddress(status({}))).toBe('')
  })
})

describe('resolveApiBaseUrl', () => {
  test('专属域优先于站点地址', () => {
    expect(
      resolveApiBaseUrl(
        { api_label: 'abc12345', api_domains: ['api.example.com'] },
        status({
          server_address: 'https://panel.example.com',
          api_domains: ['api.example.com'],
        })
      )
    ).toBe(`${SCHEME}://abc12345.api.example.com`)
  })

  test('站点已分域、母域强制拒绝、账号又没有前缀时不给地址', () => {
    expect(
      resolveApiBaseUrl(
        {},
        status({
          server_address: 'https://panel.example.com',
          api_domains: ['api.example.com'],
          api_domain_enforce: true,
        })
      )
    ).toBe('')
  })

  test('账号没有前缀但母域仍接受调用时，母域就是可用地址', () => {
    expect(
      resolveApiBaseUrl(
        {},
        status({
          server_address: 'https://panel.example.com',
          api_domains: ['api.example.com'],
          api_domain_enforce: false,
        })
      )
    ).toBe(`${SCHEME}://api.example.com`)
  })

  test('未分域时回落到站点地址', () => {
    expect(
      resolveApiBaseUrl(
        {},
        status({ server_address: 'https://panel.example.com' })
      )
    ).toBe('https://panel.example.com')
  })

  test('站点地址也没有时回落到当前源', () => {
    expect(resolveApiBaseUrl(null, status({}))).toBe(window.location.origin)
  })
})
