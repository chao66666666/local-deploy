// Author: zhangmengchao

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  App,
  Button,
  Card,
  Empty,
  Popconfirm,
  Progress,
  Space,
  Switch,
  Tag,
} from "antd";
import {
  CheckCircleFilled,
  ClockCircleOutlined,
  CloseCircleFilled,
  DownloadOutlined,
  LoadingOutlined,
  MinusCircleOutlined,
  RocketOutlined,
  StopOutlined,
  FieldTimeOutlined,
  CloseOutlined,
} from "@ant-design/icons";
import { useNavigate, useSearchParams } from "react-router-dom";
import type {
  DeployRecordDetail,
  DeployRecordDTO,
  LogEvent,
  ProgressEvent,
  StepEvent,
} from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { EVT, onEvent } from "../api/events";
import { useDeployContext } from "../contexts/DeployContext";
import { formatBytes, formatDurationMs, formatSpeed, formatTimeShort, getStatusMeta, triggerTypeLabel } from "../utils/format";
import type { LogLineView } from "../types";
import { LogConsole } from "../components/LogConsole";
import { HelpTip } from "../components/HelpTip";

export const DeployConsolePage: React.FC = () => {
  const { message } = App.useApp();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { runningTasks, batch, refreshRunning } = useDeployContext();

  const [recent, setRecent] = useState<DeployRecordDTO[]>([]);
  const [selectedTaskId, setSelectedTaskId] = useState<string>("");
  const [detail, setDetail] = useState<DeployRecordDetail | null>(null);
  const [taskStatus, setTaskStatus] = useState<string>("");
  const [taskError, setTaskError] = useState<string>("");
  const [stepStates, setStepStates] = useState<Record<number, StepEvent>>({});
  const [logs, setLogs] = useState<LogLineView[]>([]);
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [progressStepId, setProgressStepId] = useState<string>("");
  const [stepFilter, setStepFilter] = useState<number | null>(null);
  const [followRunningStep, setFollowRunningStep] = useState(true);
  const lastRunningStepIdxRef = useRef<number | null>(null);

  // 每秒跳动更新运行时长显示
  const [nowTick, setNowTick] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNowTick(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  const loadRecent = useCallback(async () => {
    try {
      setRecent(await api.listHistory({ limit: 30 }));
    } catch {
      // 忽略
    }
  }, []);

  useEffect(() => {
    void loadRecent();
    void refreshRunning();
    const off = onEvent(EVT.status, (ev: any) => {
      if (ev && ev.status !== "running") {
        void loadRecent();
      }
    });
    return () => off();
  }, [loadRecent, refreshRunning]);

  // URL taskId 同步
  useEffect(() => {
    const q = searchParams.get("taskId");
    if (q) {
      setSelectedTaskId(q);
    }
  }, [searchParams]);

  // 初始没有选中时默认选第一个运行中任务或最近一条历史
  useEffect(() => {
    if (selectedTaskId) return;
    if (runningTasks.length > 0) {
      setSelectedTaskId(runningTasks[0].taskId);
    } else if (recent.length > 0) {
      setSelectedTaskId(recent[0].id);
    }
  }, [runningTasks, recent, selectedTaskId]);

  const selectTask = (taskId: string) => {
    setSelectedTaskId(taskId);
    setSearchParams({ taskId }, { replace: true });
  };

  // 订阅选中任务的实时日志与步骤状态，合并快照时按 seq 去重
  useEffect(() => {
    setLogs([]);
    setStepStates({});
    setProgress(null);
    setProgressStepId("");
    setStepFilter(null);
    setFollowRunningStep(true);
    lastRunningStepIdxRef.current = null;
    setDetail(null);
    setTaskError("");

    if (!selectedTaskId) return;

    let cancelled = false;
    let ready = false;
    let localLogs: LogLineView[] = [];
    let localLastSeq = 0;
    const queue: LogEvent[] = [];

    const pushLogs = (list: LogEvent[]) => {
      const added: LogLineView[] = [];
      for (const ev of list) {
        if (!ev || ev.taskId !== selectedTaskId) continue;
        if (ev.seq <= localLastSeq) continue;
        localLastSeq = ev.seq;
        added.push({
          seq: ev.seq,
          time: ev.time,
          stepId: ev.stepId,
          stepIndex: ev.stepIndex,
          stream: ev.stream,
          line: ev.line,
        });
      }
      if (added.length > 0) {
        localLogs = localLogs.concat(added);
        if (localLogs.length > 12000) localLogs = localLogs.slice(localLogs.length - 12000);
        // 必须传入新数组引用，否则 React 与 LogConsole 的 useMemo 会命中旧引用缓存导致日志不刷新
        setLogs(localLogs);
      }
    };

    const offLog = onEvent<LogEvent>(EVT.log, (ev) => {
      if (!ev || ev.taskId !== selectedTaskId) return;
      if (!ready) {
        queue.push(ev);
      } else {
        pushLogs([ev]);
      }
    });

    const offStep = onEvent<StepEvent>(EVT.step, (ev) => {
      if (!ev || ev.taskId !== selectedTaskId) return;
      setStepStates((prev) => ({ ...prev, [ev.stepIndex]: ev }));
    });

    const offProgress = onEvent<ProgressEvent>(EVT.progress, (ev) => {
      if (!ev || ev.taskId !== selectedTaskId) return;
      setProgress(ev);
      setProgressStepId(ev.stepId);
    });

    const offStatus = onEvent(EVT.status, (ev: any) => {
      if (!ev || ev.taskId !== selectedTaskId || ev.status === "running") return;
      setTaskStatus(ev.status);
      setTaskError(ev.errorMessage || "");
      setProgress(null);
      void loadRecent();
      // 结束时若快照尚未完成或需补齐落库尾部，再拉一次
      setTimeout(() => {
        void api.getTaskLogs(selectedTaskId).then((snap) => {
          if (cancelled) return;
          pushLogs(snap.logs || []);
          setTaskStatus(snap.status || ev.status);
        }).catch(() => {});
      }, 350);
    });

    void (async () => {
      try {
        const d = await api.getHistoryDetail(selectedTaskId);
        if (cancelled) return;
        setDetail(d);
        setTaskStatus(d.status);
        setTaskError(d.errorMessage || "");
      } catch {
        // 任务可能刚启动尚在写库，下方快照会兜底状态
      }
      try {
        const snap = await api.getTaskLogs(selectedTaskId);
        if (cancelled) return;
        localLogs = (snap.logs || []).map((l) => ({
          seq: l.seq,
          time: l.time,
          stepId: l.stepId,
          stepIndex: l.stepIndex,
          stream: l.stream,
          line: l.line,
        }));
        localLastSeq = snap.lastSeq || 0;
        ready = true;
        pushLogs(queue);
        setLogs(localLogs);
        setTaskStatus((prev) => (snap.status && snap.status !== "" ? snap.status : prev));
        if (snap.errorMessage) setTaskError(snap.errorMessage);

        const initSteps: Record<number, StepEvent> = {};
        for (const se of snap.steps || []) {
          initSteps[se.stepIndex] = se;
        }
        setStepStates((prev) => ({ ...initSteps, ...prev }));
      } catch (e) {
        if (!cancelled) setTaskError((e as Error).message);
      }
    })();

    return () => {
      cancelled = true;
      offLog();
      offStep();
      offProgress();
      offStatus();
    };
  }, [selectedTaskId, loadRecent]);

  const isRunning = taskStatus === "running";
  const statusMeta = getStatusMeta(taskStatus);

  // 当前正在执行的步骤名与 tail 判断
  const currentRunningStep = useMemo(() => {
    if (!isRunning) return null;
    const running = Object.values(stepStates).filter((s) => s.status === "running");
    if (running.length === 0) return null;
    return running.reduce((max, s) => (s.stepIndex > max.stepIndex ? s : max), running[0]);
  }, [stepStates, isRunning]);

  // 仅在流水线推进到新运行步骤时自动切换日志过滤目标；用户手动点击其他步骤查看时不打断，直到下一步启动
  useEffect(() => {
    if (!isRunning || !currentRunningStep) {
      lastRunningStepIdxRef.current = null;
      return;
    }
    const idx = currentRunningStep.stepIndex;
    const prevIdx = lastRunningStepIdxRef.current;
    if (prevIdx !== idx) {
      lastRunningStepIdxRef.current = idx;
      if (followRunningStep && prevIdx !== null && stepFilter !== null) {
        setStepFilter(idx);
      }
    }
  }, [isRunning, currentRunningStep, followRunningStep, stepFilter]);

  const isTailing = !!currentRunningStep && (detail?.steps?.find((s) => s.id === currentRunningStep.stepId)?.type === "tail_log" || currentRunningStep.stepName.includes("日志") || currentRunningStep.stepName.includes("观察"));

  const handleCancel = async () => {
    try {
      await api.cancelTask(selectedTaskId);
      message.info("已发送取消指令，正在终止当前进程...");
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleStopTail = async () => {
    try {
      await api.stopCurrentTail(selectedTaskId);
      message.success("已停止日志观察，部署将正常完成");
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleRedeploy = async () => {
    if (!detail?.projectId) return message.warning("无法获取原项目 ID");
    try {
      const taskId = await api.startDeploy(detail.projectId, false);
      await refreshRunning();
      selectTask(taskId);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleExport = async () => {
    try {
      const path = await api.exportTaskLog(selectedTaskId);
      if (path) message.success(`日志已导出到：${path}`);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleCancelBatch = async () => {
    if (!batch) return;
    try {
      await api.cancelBatch(batch.batchId);
      message.info("已请求取消批量任务");
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const stepIcon = (status: string) => {
    switch (status) {
      case "success": return <CheckCircleFilled style={{ color: "#34c759", fontSize: 16 }} />;
      case "running": return <LoadingOutlined style={{ color: "var(--apple-blue)", fontSize: 16 }} />;
      case "failed":
      case "canceled": return <CloseCircleFilled style={{ color: "#ff3b30", fontSize: 16 }} />;
      case "skipped": return <MinusCircleOutlined style={{ color: "var(--apple-text-muted)", fontSize: 16 }} />;
      default: return <ClockCircleOutlined style={{ color: "var(--apple-icon-muted)", fontSize: 16 }} />;
    }
  };

  const currentTaskRunningObj = runningTasks.find((t) => t.taskId === selectedTaskId);
  const showProgressBar = progress && progress.percent < 100 && (isRunning && (!progressStepId || !currentRunningStep || currentRunningStep.stepId === progressStepId));

  return (
    <div className="page-wrap" style={{ height: "calc(100vh - 132px)", display: "flex", flexDirection: "column" }}>
      <div className="page-header" style={{ marginBottom: 16, flexShrink: 0 }}>
        <div className="page-title-row">
          <h1 className="page-title">部署控制台</h1>
          <HelpTip title="实时查看每条流水线的步骤进度、上传速度与终端日志；支持中途取消与停止日志观察。" />
        </div>
      </div>

      <div style={{ display: "flex", gap: 16, flex: 1, minHeight: 0 }}>
        {/* 左栏：运行中 + 最近任务 */}
        <div style={{ width: 280, flexShrink: 0, display: "flex", flexDirection: "column", gap: 12, overflowY: "auto", paddingRight: 2 }}>
          {batch && (
            <Card
              size="small"
              className="apple-card"
              style={{ borderRadius: 14, borderColor: batch.status === "running" ? "rgba(0,113,227,0.28)" : undefined }}
            >
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 6 }}>
                <span style={{ fontWeight: 700, fontSize: 13 }}>
                  {batch.status === "running" ? "批量部署进行中" : getStatusMeta(batch.status).label}
                </span>
                {batch.status === "running" && (
                  <Button size="small" danger type="link" onClick={() => void handleCancelBatch()}>取消批量</Button>
                )}
              </div>
              <Progress percent={batch.total > 0 ? Math.round((batch.completed / batch.total) * 100) : 0} size="small" status={batch.status === "running" ? "active" : "normal"} />
              <div style={{ fontSize: 12, color: "var(--apple-text-secondary)", marginTop: 4 }}>
                {batch.status === "running" ? `已完成 ${batch.completed}/${batch.total}：${batch.currentProjectName || "准备中"}` : batch.message}
              </div>
            </Card>
          )}

          <Card
            size="small"
            className="apple-card"
            title={<span style={{ fontSize: 13 }}>运行中 ({runningTasks.length})</span>}
            styles={{ body: { padding: 8 } }}
          >
            {runningTasks.length === 0 ? (
              <div style={{ padding: "10px 8px", fontSize: 12, color: "var(--apple-text-tertiary)" }}>当前没有正在执行的任务</div>
            ) : (
              runningTasks.map((t) => {
                const elapsed = Math.max(0, nowTick - new Date(t.startTime).getTime());
                const active = selectedTaskId === t.taskId;
                return (
                  <div
                    key={t.taskId}
                    onClick={() => selectTask(t.taskId)}
                    style={{
                      padding: "10px 12px", borderRadius: 10, cursor: "pointer", marginBottom: 4,
                      background: active ? "var(--apple-blue-soft)" : "var(--lg-subcard-bg)",
                      border: `1px solid ${active ? "rgba(0,113,227,0.3)" : "var(--apple-hairline)"}`,
                    }}
                  >
                    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                      <span style={{ fontWeight: 600, fontSize: 13, color: "var(--apple-text)" }}>{t.projectName}</span>
                      <span className="status-dot status-dot-pulse" style={{ background: "var(--apple-blue)" }} />
                    </div>
                    <div style={{ fontSize: 11.5, color: "var(--apple-blue)", marginTop: 4 }}>{t.currentStepName || "准备开始..."}</div>
                    <div style={{ fontSize: 11, color: "var(--apple-text-tertiary)", marginTop: 2 }}>{t.serverHost} · 已运行 {formatDurationMs(elapsed)}</div>
                  </div>
                );
              })
            )}
          </Card>

          <Card
            size="small"
            className="apple-card"
            title={<span style={{ fontSize: 13 }}>最近部署记录</span>}
            extra={<Button type="link" size="small" onClick={() => navigate("/history")}>全部</Button>}
            styles={{ body: { padding: 8 } }}
          >
            {recent.length === 0 ? (
              <div style={{ padding: "10px 8px", fontSize: 12, color: "var(--apple-text-tertiary)" }}>暂无历史记录</div>
            ) : (
              recent.map((r) => {
                const m = getStatusMeta(r.status);
                const active = selectedTaskId === r.id;
                return (
                  <div
                    key={r.id}
                    onClick={() => selectTask(r.id)}
                    style={{
                      padding: "8px 12px", borderRadius: 10, cursor: "pointer", marginBottom: 2,
                      background: active ? "var(--apple-blue-soft)" : "transparent",
                    }}
                  >
                    <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                      <span className="status-dot" style={{ background: m.color }} />
                      <span style={{ fontSize: 12.5, fontWeight: 500, flex: 1 }} className="ellipsis-block">{r.projectName}</span>
                      <span style={{ fontSize: 11, color: m.color }}>{m.label}</span>
                    </div>
                    <div style={{ fontSize: 11, color: "var(--apple-text-tertiary)", marginTop: 2, paddingLeft: 13 }}>
                      {formatTimeShort(r.startTime).slice(5, 16)} · {triggerTypeLabel(r.triggerType)}
                    </div>
                  </div>
                );
              })
            )}
          </Card>
        </div>

        {/* 右栏：任务详情 */}
        <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 12 }}>
          {!selectedTaskId ? (
            <Card className="apple-card" style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center" }}>
              <Empty description="从左侧选择一个任务查看实时日志，或前往工作台点击「立即部署」" />
            </Card>
          ) : (
            <>
              <Card className="apple-card" styles={{ body: { padding: "14px 18px" } }} style={{ borderRadius: 14, flexShrink: 0 }}>
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 12, flexWrap: "wrap" }}>
                  <div>
                    <Space size={8} align="center" wrap>
                      <span style={{ fontSize: 17, fontWeight: 700, letterSpacing: "-0.015em" }}>
                        {detail?.projectName || currentTaskRunningObj?.projectName || "任务详情"}
                      </span>
                      <span className="soft-tag" style={{ color: statusMeta.color, background: statusMeta.bg }}>
                        {statusMeta.label}
                      </span>
                      {triggerTypeLabel(detail?.triggerType || currentTaskRunningObj?.triggerType) && (
                        <Tag style={{ borderRadius: 6, marginInlineEnd: 0 }}>
                          {triggerTypeLabel(detail?.triggerType || currentTaskRunningObj?.triggerType)}
                        </Tag>
                      )}
                    </Space>
                    <div style={{ fontSize: 12, color: "var(--apple-text-secondary)", marginTop: 6 }}>
                      服务器：{detail?.serverName || currentTaskRunningObj?.serverName} ({detail?.serverHost || currentTaskRunningObj?.serverHost})
                      {detail?.startTime && <span style={{ marginLeft: 12 }}>开始时间：{formatTimeShort(detail.startTime)}</span>}
                      {detail?.durationMs && !isRunning ? <span style={{ marginLeft: 12 }}>耗时：{formatDurationMs(detail.durationMs)}</span> : null}
                    </div>
                  </div>
                  <Space size={6} wrap>
                    {isRunning && (
                      <Popconfirm title="确定取消该部署任务？" description="将立即终止本地构建进程或断开远程会话。" okText="取消任务" cancelText="保留运行" onConfirm={() => void handleCancel()}>
                        <Button danger icon={<StopOutlined />}>取消任务</Button>
                      </Popconfirm>
                    )}
                    {isRunning && isTailing && (
                      <Button type="primary" ghost icon={<FieldTimeOutlined />} onClick={() => void handleStopTail()}>
                        停止日志观察并完成部署
                      </Button>
                    )}
                    {!isRunning && detail?.projectId && (
                      <Button type="primary" icon={<RocketOutlined />} onClick={() => void handleRedeploy()}>重新部署</Button>
                    )}
                    <Button icon={<DownloadOutlined />} onClick={() => void handleExport()}>导出日志</Button>
                  </Space>
                </div>

                {/* 步骤胶囊进度条 */}
                {(detail?.steps && detail.steps.length > 0) ? (
                  <div style={{ marginTop: 14 }}>
                    <div style={{ display: "flex", gap: 8, overflowX: "auto", paddingBottom: 4 }}>
                      {detail.steps.map((s, idx) => {
                        const se = stepStates[idx];
                        const st = se?.status || "pending";
                        const selected = stepFilter === idx;
                        return (
                          <div
                            key={s.id || idx}
                            onClick={() => setStepFilter(selected ? null : idx)}
                            style={{
                              display: "flex", alignItems: "center", gap: 8, padding: "8px 12px", borderRadius: 12,
                              background: selected ? "var(--apple-blue-soft)" : st === "skipped" ? "var(--apple-step-cell-muted-bg)" : "var(--apple-step-cell-bg)",
                              border: `1.5px solid ${selected ? "var(--apple-blue)" : "var(--apple-hairline)"}`,
                              cursor: "pointer", flexShrink: 0, minWidth: 130, maxWidth: 230,
                              transition: "all 0.2s ease",
                            }}
                          >
                            {stepIcon(st)}
                            <div style={{ minWidth: 0 }}>
                              <div style={{ fontSize: 12.5, fontWeight: 600, color: st === "skipped" ? "var(--apple-text-tertiary)" : "var(--apple-text)" }} className="ellipsis-block" title={s.name}>
                                {s.name}
                              </div>
                              <div style={{ fontSize: 11, color: "var(--apple-text-tertiary)", marginTop: 2 }}>
                                {st === "running" ? "执行中..." : st === "skipped" ? "已跳过" : se && se.durationMs > 0 ? formatDurationMs(se.durationMs) : st === "pending" ? "等待中" : st === "failed" ? "失败" : st === "canceled" ? "已取消" : "完成"}
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                    {stepFilter !== null && detail.steps[stepFilter] && (
                      <div style={{ marginTop: 6, fontSize: 12, color: "var(--apple-blue)", display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
                        <span>当前仅显示步骤「{detail.steps[stepFilter]?.name}」的日志</span>
                        {isRunning && (
                          <span style={{ color: "var(--apple-text-secondary)", display: "inline-flex", alignItems: "center", gap: 5 }}>
                            新步骤自动跟随
                            <Switch
                              size="small"
                              checked={followRunningStep}
                              onChange={(checked) => {
                                setFollowRunningStep(checked);
                                if (checked && currentRunningStep) {
                                  setStepFilter(currentRunningStep.stepIndex);
                                }
                              }}
                            />
                          </span>
                        )}
                        <a onClick={() => setStepFilter(null)} style={{ cursor: "pointer" }}>显示全部日志 <CloseOutlined style={{ fontSize: 10 }} /></a>
                      </div>
                    )}
                  </div>
                ) : null}

                {showProgressBar && progress && (
                  <div style={{ marginTop: 12, background: "var(--lg-inset-bg)", borderRadius: 12, padding: "10px 14px" }}>
                    <div style={{ display: "flex", justifyContent: "space-between", fontSize: 12, color: "var(--apple-text)", marginBottom: 4 }}>
                      <span>正在上传：{progress.fileName}</span>
                      <span>{formatBytes(progress.uploadedBytes)} / {formatBytes(progress.totalBytes)} · {formatSpeed(progress.speedBps)}</span>
                    </div>
                    <Progress percent={Math.round(progress.percent * 10) / 10} size="small" strokeColor="var(--apple-blue)" />
                  </div>
                )}

                {taskError && !isRunning && taskStatus === "failed" && (
                  <div style={{ marginTop: 10, padding: "8px 12px", background: "var(--apple-red-soft-bg)", borderRadius: 10, color: "var(--apple-red-text)", fontSize: 12.5, wordBreak: "break-word" }}>
                    失败原因：{taskError}
                  </div>
                )}
              </Card>

              <div style={{ flex: 1, minHeight: 240, display: "flex", overflow: "hidden" }}>
                <LogConsole lines={logs} height="100%" stepFilter={stepFilter} />
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
