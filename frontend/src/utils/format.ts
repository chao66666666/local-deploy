// Author: zhangmengchao

import type { ProjectDTO, ServerDTO } from "../../bindings/local-deploy/internal/model";

export function formatBytes(n: number): string {
  if (!n || n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  const val = n / Math.pow(1024, i);
  return `${val >= 100 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
}

export function formatSpeed(bps: number): string {
  if (!bps || bps <= 0) return "0 B/s";
  return `${formatBytes(bps)}/s`;
}

export function formatDurationMs(ms: number): string {
  if (!ms || ms < 0) return "0ms";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 60000) return `${(ms / 1000).toFixed(1)}s`;
  const m = Math.floor(ms / 60000);
  const s = Math.floor((ms % 60000) / 1000);
  return `${m}m ${s}s`;
}

export function formatTimeShort(s?: string | null): string {
  if (!s) return "-";
  // 兼容 RFC3339Nano 与 YYYY-MM-DD HH:mm:ss
  if (s.includes("T")) {
    const d = new Date(s);
    if (!Number.isNaN(d.getTime())) {
      const pad = (n: number) => String(n).padStart(2, "0");
      return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    }
  }
  return s.slice(0, 19).replace("T", " ");
}

export function formatRelative(s?: string | null): string {
  if (!s) return "从未部署";
  const d = new Date(s.includes("T") ? s : s.replace(" ", "T"));
  if (Number.isNaN(d.getTime())) return formatTimeShort(s);
  const diff = Date.now() - d.getTime();
  if (diff < 60 * 1000) return "刚刚";
  if (diff < 3600 * 1000) return `${Math.floor(diff / 60000)} 分钟前`;
  if (diff < 86400 * 1000) return `${Math.floor(diff / 3600000)} 小时前`;
  if (diff < 7 * 86400 * 1000) return `${Math.floor(diff / 86400000)} 天前`;
  return formatTimeShort(s).slice(0, 16);
}

export function isToday(s?: string | null): boolean {
  if (!s) return false;
  const d = new Date(s.includes("T") ? s : s.replace(" ", "T"));
  if (Number.isNaN(d.getTime())) return false;
  const now = new Date();
  return d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
}

export interface StatusMeta {
  label: string;
  color: string;
  bg: string;
  solidColor: string;
}

// color/bg 使用 CSS 变量以随明暗主题切换；solidColor 供 <Tag color> 实心背景场景使用，保持白字对比度
export const STATUS_MAP: Record<string, StatusMeta> = {
  "": { label: "未部署", color: "var(--status-neutral-text)", bg: "var(--status-neutral-bg)", solidColor: "#86868b" },
  running: { label: "运行中", color: "var(--status-running-text)", bg: "var(--status-running-bg)", solidColor: "#0071e3" },
  success: { label: "成功", color: "var(--status-success-text)", bg: "var(--status-success-bg)", solidColor: "#248a3d" },
  failed: { label: "失败", color: "var(--status-failed-text)", bg: "var(--status-failed-bg)", solidColor: "#d70015" },
  canceled: { label: "已取消", color: "var(--status-canceled-text)", bg: "var(--status-canceled-bg)", solidColor: "#c93400" },
  rolled_back: { label: "已回滚", color: "var(--status-rollback-text)", bg: "var(--status-rollback-bg)", solidColor: "#7c3aed" },
  partial_failed: { label: "部分失败", color: "var(--status-canceled-text)", bg: "var(--status-canceled-bg)", solidColor: "#c93400" },
};

export function getStatusMeta(status?: string): StatusMeta {
  return STATUS_MAP[status ?? ""] || STATUS_MAP[""];
}

export function triggerTypeLabel(t?: string): string {
  switch (t) {
    case "quick": return "快速发布";
    case "batch": return "批量部署";
    case "rollback": return "一键回滚";
    default: return "手动部署";
  }
}

export function genId(): string {
  if (typeof crypto !== "undefined" && crypto.randomUUID) {
    return crypto.randomUUID();
  }
  return "id-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
}

export function parentPosixPath(p: string): string {
  if (!p || p === "/") return "/";
  const trimmed = p.replace(/\/+$/, "");
  const idx = trimmed.lastIndexOf("/");
  if (idx <= 0) return "/";
  return trimmed.slice(0, idx);
}

export function joinPosix(dir: string, name: string): string {
  if (!dir) return name;
  return dir.endsWith("/") ? dir + name : `${dir}/${name}`;
}

export type { ProjectDTO, ServerDTO };
