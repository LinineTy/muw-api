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
/**
 * Utility functions for redemption codes
 */

/**
 * Check if a Unix timestamp (in seconds) is expired
 * @param timestamp - Unix timestamp in seconds (0 means never expires)
 * @returns true if the timestamp is in the past
 */
export function isTimestampExpired(timestamp: number): boolean {
  if (timestamp === 0) return false
  return timestamp < Date.now() / 1000
}

/**
 * Check if redemption code is expired based on business logic
 * Only enabled redemption codes (status === 1) can be considered expired
 * @param expired_time - Unix timestamp in seconds (0 means never expires)
 * @param status - Redemption status (1: enabled, 2: disabled, 3: used)
 * @returns true if the code is expired
 */
export function isRedemptionExpired(
  expired_time: number,
  status: number
): boolean {
  return status === 1 && isTimestampExpired(expired_time)
}

/**
 * 把刚创建的行并进当前列表页。
 *
 * 列表刷新期间会先把上一份结果原样画出来（`placeholderData`），慢网下新行要
 * 等整次刷新回来才出现；把回带的创建结果就地插入，新码当场可见，之后全量
 * 刷新到达时按 id 去重。
 */
export function mergeCreatedRedemptions<T extends { id: number }>(
  previous: { items: T[]; total: number } | undefined,
  created: T[]
): { items: T[]; total: number } | undefined {
  if (!previous || created.length === 0) return previous
  const seen = new Set(previous.items.map((row) => row.id))
  const fresh = created.filter((row) => !seen.has(row.id))
  if (fresh.length === 0) return previous
  const pageSize = Math.max(previous.items.length, fresh.length)
  const items = [...fresh, ...previous.items]
    .sort((a, b) => b.id - a.id)
    .slice(0, pageSize)
  return { items, total: previous.total + fresh.length }
}
