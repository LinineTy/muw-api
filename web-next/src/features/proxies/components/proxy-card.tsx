// @muw-owned
import { flexRender, type Row } from "@tanstack/react-table";
import { memo } from "react";
import { useTranslation } from "react-i18next";

import { cn } from "@/lib/utils";

import type { ProxyListItem } from "../types";

/** 代理卡片：与账户卡片同一套写法（按列定义取单元格，自身数据变化才重渲染）。 */
function ProxyCardComponent({
  row,
  isSelected,
}: {
  row: Row<ProxyListItem>;
  isSelected?: boolean;
}) {
  const { t } = useTranslation();
  const cells = row.getAllCells();
  const proxy = row.original;

  const renderCell = (id: string) => {
    const cell = cells.find((item) => item.column.id === id);
    if (!cell || !cell.column.columnDef.cell) return null;
    return flexRender(cell.column.columnDef.cell, cell.getContext());
  };

  const labelClass =
    "text-muted-foreground text-[11px] font-medium select-none";
  const dot = (
    <span className="text-muted-foreground/40" aria-hidden="true">
      ·
    </span>
  );

  return (
    <div
      data-state={isSelected ? "selected" : undefined}
      className="flex flex-col gap-2.5"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span className={cn("shrink-0", labelClass)}>#{proxy.id}</span>
          <div className="min-w-0 truncate text-sm">{renderCell("name")}</div>
        </div>
        <div className="flex shrink-0 items-center">
          {renderCell("actions")}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
        <span className="inline-flex items-center gap-1.5">
          <span className={labelClass}>{t("Auth")}</span>
          {renderCell("auth")}
        </span>
        {dot}
        <span className="inline-flex items-center gap-1.5">
          <span className={labelClass}>{t("Used by")}</span>
          {renderCell("refs")}
        </span>
      </div>

      <div className="min-w-0">
        <div className={cn("mb-1", labelClass)}>{t("Address")}</div>
        <div className="min-w-0 truncate font-mono text-xs">
          {renderCell("url")}
        </div>
      </div>

      <div className="min-w-0 border-t pt-2">
        <div className={cn("mb-1", labelClass)}>{t("Last probe")}</div>
        <div className="min-w-0 text-xs">{renderCell("probe")}</div>
      </div>
    </div>
  );
}

export const ProxyCard = memo(ProxyCardComponent);
