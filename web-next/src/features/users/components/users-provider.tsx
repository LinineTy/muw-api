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
import React, { useState } from 'react'

import {
  SecureVerificationDialog,
  useSecureVerification,
  type RequestVerificationOptions,
} from '@/features/auth/secure-verification'
import useDialogState from '@/hooks/use-dialog'

import type { User, UsersDialogType } from '../types'

type UsersContextType = {
  open: UsersDialogType | null
  setOpen: (str: UsersDialogType | null) => void
  currentRow: User | null
  setCurrentRow: React.Dispatch<React.SetStateAction<User | null>>
  refreshTrigger: number
  triggerRefresh: () => void
  // 用户管理的敏感操作（建管理员 / 改他人权限或密码 / 启禁用 / 删除 / 重置 2FA…）
  // 由上游改成二验后才能做：调用方先 await requestProof(...)，拿到一次性凭据再随请求
  // 发出去；用户取消时返回 null，调用方应就此返回。
  requestProof: (
    options: RequestVerificationOptions
  ) => Promise<{ proof_token: string } | null>
}

const UsersContext = React.createContext<UsersContextType | null>(null)

export function UsersProvider({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useDialogState<UsersDialogType>(null)
  const [currentRow, setCurrentRow] = useState<User | null>(null)
  const [refreshTrigger, setRefreshTrigger] = useState(0)

  const triggerRefresh = () => setRefreshTrigger((prev) => prev + 1)

  // 二验对话框挂在 Provider 上：表格行操作、编辑抽屉、删除弹窗、绑定弹窗都在它的
  // 子树里，挂一次即可，不用各处重复弹窗。
  const verification = useSecureVerification()
  const requestProof = verification.requestVerification

  return (
    <UsersContext
      value={{
        open,
        setOpen,
        currentRow,
        setCurrentRow,
        refreshTrigger,
        triggerRefresh,
        requestProof,
      }}
    >
      {children}
      <SecureVerificationDialog {...verification.dialogProps} />
    </UsersContext>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export const useUsers = () => {
  const usersContext = React.useContext(UsersContext)

  if (!usersContext) {
    throw new Error('useUsers has to be used within <UsersContext>')
  }

  return usersContext
}
