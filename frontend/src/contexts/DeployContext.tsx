// Author: zhangmengchao

import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import { App, Button, Tag } from "antd";
import { useNavigate } from "react-router-dom";
import type { BatchStatusEvent, TaskSummary } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { EVT, onEvent } from "../api/events";
import { formatDurationMs, getStatusMeta, triggerTypeLabel } from "../utils/format";

interface DeployContextValue {
  runningTasks: TaskSummary[];
  runningCount: number;
  batch: BatchStatusEvent | null;
  refreshRunning: () => Promise<void>;
  startDeploy: (projectId: string, skipBuild?: boolean) => Promise<string>;
  isProjectRunning: (projectId: string) => boolean;
  clearBatch: () => void;
}

const DeployContext = createContext<DeployContextValue | null>(null);

export const DeployProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { notification } = App.useApp();
  const navigate = useNavigate();
  const [runningTasks, setRunningTasks] = useState<TaskSummary[]>([]);
  const [batch, setBatch] = useState<BatchStatusEvent | null>(null);
  const batchTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const batchLastStatusRef = useRef<string>("");

  const refreshRunning = useCallback(async () => {
    try {
      const list = await api.listRunningTasks();
      setRunningTasks(list);
    } catch {
      // 忽略瞬时查询失败
    }
  }, []);

  useEffect(() => {
    refreshRunning();

    const offStatus = onEvent<import("../../bindings/local-deploy/internal/model").TaskStatusEvent>(EVT.status, (ev) => {
      if (!ev || !ev.taskId) return;
      if (ev.status === "running") {
        void refreshRunning();
        return;
      }
      // 非运行中：立即移除并重新拉一次同步其他并行任务
      setRunningTasks((prev) => prev.filter((t) => t.taskId !== ev.taskId));
      void refreshRunning();

      // 批量部署的子任务不逐个弹窗，避免刷屏（由批量汇总通知统一提示）
      if (ev.triggerType === "batch") {
        return;
      }

      const meta = getStatusMeta(ev.status);
      const key = `deploy-${ev.taskId}`;
      const desc = ev.status === "success"
        ? `耗时 ${formatDurationMs(ev.durationMs)} · ${triggerTypeLabel(ev.triggerType)}`
        : ev.status === "canceled"
          ? "任务已被手动取消"
          : (ev.errorMessage || "部署失败，点击查看完整日志");

      notification.open({
        key,
        message: (
          <span>
            <Tag color={meta.solidColor} style={{ marginRight: 8, borderRadius: 6 }}>{ev.status === "success" ? "部署成功" : ev.status === "canceled" ? "已取消" : "部署失败"}</Tag>
            <strong>{ev.projectName}</strong>
          </span>
        ),
        description: <div style={{ wordBreak: "break-word", marginTop: 4 }}>{desc}</div>,
        type: ev.status === "success" ? "success" : ev.status === "canceled" ? "warning" : "error",
        duration: ev.status === "failed" ? 8 : 4.5,
        placement: "bottomRight",
        btn: (
          <Button
            size="small"
            type="primary"
            onClick={() => {
              notification.destroy(key);
              navigate(`/console?taskId=${encodeURIComponent(ev.taskId)}`);
            }}
          >
            查看日志
          </Button>
        ),
      });
    });

    const offBatch = onEvent<BatchStatusEvent>(EVT.batch, (ev) => {
      if (!ev || !ev.batchId) return;
      setBatch(ev);
      if (batchTimer.current) clearTimeout(batchTimer.current);

      if (ev.status === "running") {
        batchLastStatusRef.current = "running";
      } else {
        // 终态：弹一次汇总通知
        if (batchLastStatusRef.current === "running") {
          batchLastStatusRef.current = ev.status;
          const isOk = ev.status === "success";
          notification.open({
            key: `batch-${ev.batchId}`,
            type: isOk ? "success" : ev.status === "canceled" ? "info" : "warning",
            message: isOk ? "批量部署全部成功" : ev.status === "canceled" ? "批量部署已取消" : "批量部署完成（含失败项）",
            description: ev.message || `已完成 ${ev.completed}/${ev.total}，失败 ${ev.failed} 个`,
            duration: 6,
            placement: "bottomRight",
            btn: (
              <Button size="small" onClick={() => navigate("/console")}>前往控制台</Button>
            ),
          });
        }
        batchTimer.current = setTimeout(() => {
          setBatch((cur) => (cur && cur.batchId === ev.batchId ? null : cur));
        }, 20000);
      }
    });

    return () => {
      offStatus();
      offBatch();
      if (batchTimer.current) clearTimeout(batchTimer.current);
    };
  }, [navigate, notification, refreshRunning]);

  const startDeploy = useCallback(async (projectId: string, skipBuild = false) => {
    const taskId = await api.startDeploy(projectId, skipBuild);
    await refreshRunning();
    return taskId;
  }, [refreshRunning]);

  const isProjectRunning = useCallback((projectId: string) => {
    return runningTasks.some((t) => t.projectId === projectId);
  }, [runningTasks]);

  const clearBatch = useCallback(() => setBatch(null), []);

  return (
    <DeployContext.Provider
      value={{
        runningTasks,
        runningCount: runningTasks.length,
        batch,
        refreshRunning,
        startDeploy,
        isProjectRunning,
        clearBatch,
      }}
    >
      {children}
    </DeployContext.Provider>
  );
};

export function useDeployContext(): DeployContextValue {
  const ctx = useContext(DeployContext);
  if (!ctx) throw new Error("useDeployContext must be used inside DeployProvider");
  return ctx;
}
