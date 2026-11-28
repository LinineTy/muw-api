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
import { Check, ChevronsUpDown } from 'lucide-react'
import * as React from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

export type ComboboxInputOption = {
  value: string
  label: string
  icon?: React.ReactNode
  disabled?: boolean
  description?: string
}

interface ComboboxInputProps {
  /** 展开状态变化（供调用方在展开时按需拉数据）。 */
  onOpenChange?: (open: boolean) => void
  options: readonly ComboboxInputOption[]
  value?: string
  onValueChange: (value: string) => void
  placeholder?: string
  emptyText?: string
  className?: string
  /**
   * Class applied to the portaled dropdown. Callers that mask sensitive values
   * (usage-log filters with "hide" toggled) pass the mask class here, because
   * the dropdown no longer lives inside the masked wrapper once it portals.
   */
  popupClassName?: string
  id?: string
  allowCustomValue?: boolean
  openOnFocus?: boolean
  disabled?: boolean
  onKeyDown?: React.KeyboardEventHandler<HTMLInputElement>
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
}

export function ComboboxInput({
  options,
  value = '',
  onValueChange,
  placeholder = 'Select or type...',
  emptyText = 'No option found.',
  className,
  popupClassName,
  id,
  allowCustomValue = false,
  openOnFocus = true,
  disabled = false,
  onKeyDown,
  onOpenChange,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-invalid': ariaInvalid,
}: ComboboxInputProps) {
  const { t } = useTranslation()
  const listId = React.useId()
  const [open, setOpen] = React.useState(false)
  const onOpenChangeRef = React.useRef(onOpenChange)
  onOpenChangeRef.current = onOpenChange
  React.useEffect(() => {
    onOpenChangeRef.current?.(open)
  }, [open])
  const [searchValue, setSearchValue] = React.useState('')
  const [searchChanged, setSearchChanged] = React.useState(false)
  const [highlightedIndex, setHighlightedIndex] = React.useState(-1)
  const containerRef = React.useRef<HTMLDivElement>(null)
  const inputRef = React.useRef<HTMLInputElement>(null)
  const listRef = React.useRef<HTMLUListElement>(null)
  const dropdownRef = React.useRef<HTMLDivElement>(null)
  // The dropdown is portaled so scrolling ancestors cannot clip it. It goes
  // into the enclosing dialog when there is one, which keeps a modal parent
  // from treating option clicks as outside presses.
  // 定位坐标系跟随容器：容器里用它自己的坐标系（absolute），
  // 没有容器（body）才用视口坐标（fixed）—— 见 measure() 里的说明。
  const [dropdown, setDropdown] = React.useState<{
    container: HTMLElement
    position: 'absolute' | 'fixed'
    top: number
    left: number
    width: number
  } | null>(null)
  const pointerFocusRef = React.useRef(false)
  const selectedOption = React.useMemo(
    () => options.find((option) => option.value === value),
    [options, value]
  )
  const displayValue = open ? searchValue : (selectedOption?.label ?? value)

  const filteredOptions = React.useMemo(() => {
    if (!searchChanged || !searchValue.trim()) return options
    const search = searchValue.toLowerCase().trim()
    return options.filter(
      (option) =>
        option.label.toLowerCase().includes(search) ||
        option.value.toLowerCase().includes(search)
    )
  }, [options, searchValue, searchChanged])

  // Reset highlight when filtered options change
  React.useEffect(() => {
    setHighlightedIndex(-1)
  }, [filteredOptions])

  // Handle click outside to close
  React.useEffect(() => {
    if (!open) return

    const handleClickOutside = (e: MouseEvent) => {
      const target = e.target as Node
      if (
        containerRef.current &&
        !containerRef.current.contains(target) &&
        !dropdownRef.current?.contains(target)
      ) {
        setOpen(false)
        setSearchValue('')
      }
    }

    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [open])

  // Position the portaled dropdown under the input and follow scroll/resize.
  React.useEffect(() => {
    if (!open) {
      setDropdown(null)
      return
    }
    const input = inputRef.current
    if (!input) return
    const container =
      input.closest<HTMLElement>('[role="dialog"]') ?? document.body
    // 弹窗 / 抽屉内部用 absolute + 容器内相对坐标：
    // 这类容器自己就是 fixed 定位的，又常带 translate（居中、进场动画）
    // —— translate 会把它变成 fixed 后代的包含块，那时再用视口坐标会整体偏一个
    // 容器位移，弹层被推到容器外、再被 overflow 裁掉（看起来就是"下拉弹不出来"）。
    const inModal =
      container !== document.body && container !== document.documentElement
    const measure = () => {
      const rect = input.getBoundingClientRect()
      const box = inModal ? container.getBoundingClientRect() : null
      setDropdown({
        container,
        position: box ? 'absolute' : 'fixed',
        top: box
          ? rect.bottom + 4 - box.top + container.scrollTop
          : rect.bottom + 4,
        left: box ? rect.left - box.left + container.scrollLeft : rect.left,
        width: rect.width,
      })
    }
    measure()
    window.addEventListener('scroll', measure, true)
    window.addEventListener('resize', measure)
    return () => {
      window.removeEventListener('scroll', measure, true)
      window.removeEventListener('resize', measure)
    }
  }, [open])

  const handleSelect = (selectedValue: string) => {
    onValueChange(selectedValue)
    setOpen(false)
    setSearchValue('')
    inputRef.current?.focus()
  }

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (!open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault()
      setSearchValue(allowCustomValue ? value : '')
      setSearchChanged(false)
      setOpen(true)
      return
    }

    if (!open) return

    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault()
        setHighlightedIndex((prev) =>
          prev < filteredOptions.length - 1 ? prev + 1 : 0
        )
        break
      case 'ArrowUp':
        e.preventDefault()
        setHighlightedIndex((prev) =>
          prev > 0 ? prev - 1 : filteredOptions.length - 1
        )
        break
      case 'Enter':
        if (highlightedIndex >= 0 && filteredOptions[highlightedIndex]) {
          e.preventDefault()
          handleSelect(filteredOptions[highlightedIndex].value)
        } else if (allowCustomValue && searchValue.trim()) {
          e.preventDefault()
          handleSelect(searchValue.trim())
        } else {
          if (!onKeyDown) e.preventDefault()
          // No highlighted option, just close the dropdown and keep current value
          setOpen(false)
          setSearchValue('')
        }
        break
      case 'Escape':
        e.preventDefault()
        e.stopPropagation()
        setOpen(false)
        setSearchValue('')
        break
    }
  }

  // Scroll highlighted item into view
  React.useEffect(() => {
    if (highlightedIndex < 0 || !listRef.current) return
    const item = listRef.current.children[highlightedIndex] as HTMLElement
    item?.scrollIntoView({ block: 'nearest' })
  }, [highlightedIndex])

  const showDropdown =
    open &&
    !disabled &&
    (filteredOptions.length > 0 || (allowCustomValue && searchValue.trim()))

  return (
    <div ref={containerRef} className='relative flex items-center'>
      <Input
        ref={inputRef}
        id={id}
        type='text'
        role='combobox'
        disabled={disabled}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-invalid={ariaInvalid}
        aria-expanded={!!showDropdown}
        aria-controls={
          showDropdown && filteredOptions.length > 0 ? listId : undefined
        }
        aria-activedescendant={
          showDropdown && highlightedIndex >= 0
            ? `${listId}-${highlightedIndex}`
            : undefined
        }
        aria-haspopup='listbox'
        aria-autocomplete='list'
        autoComplete='off'
        placeholder={placeholder}
        value={displayValue}
        onChange={(e) => {
          const nextValue = e.target.value
          setSearchValue(nextValue)
          setSearchChanged(true)
          if (allowCustomValue) {
            onValueChange(nextValue)
          }
          if (!open) setOpen(true)
        }}
        onPointerDown={() => {
          pointerFocusRef.current = true
          if (document.activeElement === inputRef.current && !open) {
            setSearchValue(allowCustomValue ? value : '')
            setSearchChanged(false)
            setOpen(true)
          }
        }}
        onFocus={() => {
          // 聚焦时把当前值填入搜索框便于编辑；setSearchChanged(false) 让
          // 下拉展示全部选项，避免当前值被当作过滤词显示 "No option found"。
          setSearchValue(allowCustomValue ? value : '')
          setSearchChanged(false)
          if (openOnFocus || pointerFocusRef.current) {
            setOpen(true)
          }
          pointerFocusRef.current = false
        }}
        onBlur={() => {
          setOpen(false)
          setSearchValue('')
        }}
        onKeyDown={(event) => {
          handleKeyDown(event)
          if (!event.defaultPrevented) onKeyDown?.(event)
        }}
        className={cn('pr-9', className)}
      />
      {/* 指示器按包裹层居中（top-1/2）。包裹层必须 flex items-center：
          上游把调用方（如模型重定向行 grid grid-cols-[1fr_1fr_auto]）的 items-center 去掉后，
          输入框（h-8）会被行高（h-10 的删除按钮）拉成 stretch，包裹层 40px 而输入框只有 32px，
          指示器随即比输入框中心低 4px（2026-09-22 实测）。 */}
      <ChevronsUpDown className='pointer-events-none absolute top-1/2 right-3 size-4 shrink-0 -translate-y-1/2 opacity-50' />

      {showDropdown &&
        dropdown &&
        createPortal(
          <div
            ref={dropdownRef}
            style={{
              position: dropdown.position,
              top: dropdown.top,
              left: dropdown.left,
              width: dropdown.width,
            }}
            className={cn(
              'bg-[var(--surface-dialog)] text-popover-foreground layer-popup rounded-md border shadow-md',
              popupClassName
            )}
          >
            {filteredOptions.length > 0 ? (
              <ul
                ref={listRef}
                id={listId}
                role='listbox'
                className='max-h-[200px] overflow-y-auto p-1'
              >
                {filteredOptions.map((option, index) => (
                  <li
                    key={option.value}
                    id={`${listId}-${index}`}
                    role='option'
                    aria-selected={value === option.value}
                    data-highlighted={index === highlightedIndex}
                    className={cn(
                      'relative flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm select-none',
                      index === highlightedIndex &&
                        'bg-accent text-accent-foreground',
                      value === option.value && 'font-medium'
                    )}
                    onMouseEnter={() => setHighlightedIndex(index)}
                    onMouseDown={(e) => {
                      e.preventDefault() // Prevent blur
                      handleSelect(option.value)
                    }}
                  >
                    <Check
                      className={cn(
                        'size-4 shrink-0',
                        value === option.value ? 'opacity-100' : 'opacity-0'
                      )}
                    />
                    {option.icon && <span aria-hidden>{option.icon}</span>}
                    <span className='truncate'>{option.label}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <div className='px-2 py-6 text-center text-sm'>
                {t(emptyText)}
                {allowCustomValue && searchValue.trim() && (
                  <div className='text-muted-foreground mt-1 text-xs'>
                    {t('Press Enter to use "{{value}}"', {
                      value: searchValue.trim(),
                    })}
                  </div>
                )}
              </div>
            )}
          </div>,
          dropdown.container
        )}
    </div>
  )
}
