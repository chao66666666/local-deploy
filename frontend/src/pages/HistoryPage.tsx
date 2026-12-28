// Author: zhangmengchao

import React, { useCallback, useEffect, useState } from "react";
import {
  App,
  Button,
  Card,
  Drawer,
  Input,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
} from "antd";
import { DownloadOutlined, HistoryOutlined, RollbackOutlined, SearchOutlined } from "@ant-design/icons";
import { useNavigate, useSearchParams } from "react-router-dom";
import type { DeployRecordDetail, DeployRecordDTO, ProjectDTO } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { formatDurationMs, formatTimeShort, getStatusMeta, triggerTypeLabel } from "../utils/format";
import { LogConsole } from "../components/LogConsole";
import { HelpTip } from "../components/HelpTip";

export const HistoryPage: React.FC = () => {
  const { message } = App.useApp();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const initialProjectId = searchParams.get("projectId") || "";

  const [projects, setProjects] = useState<ProjectDTO[]>([]);
  const [records, setRecords] = useState<DeployRecordDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [projectId, setProjectId] = useState(initialProjectId);
  const [status, setStatus] = useState("");
  const [keyword, setKeyword] = useState("");

  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DeployRecordDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const list = await api.listHistory({ projectId, status, keyword, limit: 300, offset: 0 });
      setRecords(list);
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [projectId, status, keyword, message]);

  useEffect(() => {
    void api.listProjects().then(setProjects).catch(() => {});
  }, []);

  useEffect(() => {
    void loadData();
  }, [projectId, status, loadData]);

  const openDetail = async (id: string) => {
    setDetailOpen(true);
    setDetailLoading(true);
    try {
      setDetail(await api.getHistoryDetail(id));
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setDetailLoading(false);
    }
  };

  const handleRollback = (r: DeployRecordDTO) => {
    Modal.confirm({
      title: "确定一键回滚到该次部署前的版本？",
      content: "将使用本次备份目录中的文件覆盖回服务器目标路径；若原流水线启用了重启脚本也会自动执行。回滚过程可在部署控制台查看。",
      okText: "确认回滚",
      cancelText: "取消",
      onOk: async () => {
        try {
          const newTaskId = await api.rollback(r.id);
          message.success("回滚任务已启动");
          navigate(`/console?taskId=${encodeURIComponent(newTaskId)}`);
        } catch (e) {
          message.error((e as Error).message);
          throw e;
        }
      },
    });
  };

  return (
    <div className="page-wrap">
      <div className="page-header">
        <div className="page-title-row">
          <h1 className="page-title">部署历史</h1>
          <HelpTip title="所有部署与回滚记录完整落库（删除项目后记录仍保留）。支持查看步骤快照、完整日志和一键回滚。" />
        </div>
      </div>

      <Card className="apple-card" style={{ marginBottom: 16 }} styles={{ body: { padding: "14px 18px" } }}>
        <Space wrap size={10} style={{ width: "100%" }}>
          <Select
            allowClear
            placeholder="按项目筛选"
            style={{ width: 230 }}
            value={projectId || undefined}
            onChange={(v) => setProjectId(v || "")}
            options={projects.map((p) => ({ value: p.id, label: p.name }))}
            showSearch
            optionFilterProp="label"
          />
          <Select
            allowClear
            placeholder="按状态筛选"
            style={{ width: 140 }}
            value={status || undefined}
            onChange={(v) => setStatus(v || "")}
            options={[
              { value: "success", label: "成功" },
              { value: "failed", label: "失败" },
              { value: "canceled", label: "已取消" },
              { value: "rolled_back", label: "已回滚" },
            ]}
          />
          <Input.Search
            placeholder="搜索项目名、服务器、错误原因"
            style={{ width: 280 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onSearch={() => void loadData()}
            prefix={<SearchOutlined />}
            allowClear
          />
          <Button onClick={loadData}>刷新</Button>
        </Space>
      </Card>

      <Card className="apple-card" styles={{ body: { padding: 0 } }}>
        <Table<DeployRecordDTO>
          rowKey="id"
          dataSource={records}
          loading={loading}
          pagination={{ pageSize: 20 }}
          scroll={{ x: 1050 }}
          columns={[
            { title: "开始时间", dataIndex: "startTime", width: 170, render: (s: string) => formatTimeShort(s) },
            { title: "项目", dataIndex: "projectName", width: 190, render: (v: string) => <strong>{v}</strong> },
            { title: "服务器", width: 180, render: (_, r) => <div>{r.serverName}<div style={{ fontSize: 11.5, color: "var(--apple-text-tertiary)" }}>{r.serverHost}</div></div> },
            {
              title: "触发方式", dataIndex: "triggerType", width: 110,
              render: (t: string) => (
                <Tag color={t === "quick" ? "cyan" : t === "rollback" ? "purple" : t === "batch" ? "geekblue" : "default"} style={{ borderRadius: 6 }}>
                  {triggerTypeLabel(t)}
                </Tag>
              ),
            },
            { title: "耗时", dataIndex: "durationMs", width: 100, render: (ms: number, r) => (r.status === "running" ? "-" : formatDurationMs(ms)) },
            {
              title: "状态", dataIndex: "status", width: 100,
              render: (s: string) => {
                const m = getStatusMeta(s);
                return <span className="soft-tag" style={{ color: m.color, background: m.bg }}>{m.label}</span>;
              },
            },
            {
              title: "错误信息 / 备注", dataIndex: "errorMessage",
              render: (msg: string, r) => msg ? <Tooltip title={msg}><span style={{ color: "var(--apple-red-text)", display: "inline-block", maxWidth: 200 }} className="ellipsis-block">{msg}</span></Tooltip> : <span style={{ color: "var(--apple-text-muted)" }}>{r.backupPath ? "含备份" : "-"}</span>,
            },
            {
              title: "操作", width: 190, fixed: "right",
              render: (_, r) => (
                <Space size={4}>
                  <Button size="small" type="link" onClick={() => void openDetail(r.id)}>查看日志</Button>
                  <Tooltip title={!r.backupPath ? "该次部署未产生可恢复备份（如首次部署）" : "使用本次备份恢复部署前状态"}>
                    <Button
                      size="small"
                      type="link"
                      danger={false}
                      icon={<RollbackOutlined />}
                      disabled={!r.backupPath || !(r.status === "success" || r.status === "rolled_back")}
                      onClick={() => handleRollback(r)}
                    >
                      回滚
                    </Button>
                  </Tooltip>
                </Space>
              ),
            },
          ]}
        />
      </Card>

      <Drawer
        title={<Space><HistoryOutlined style={{ color: "var(--apple-blue)" }} /><span>部署日志详情 {detail ? `· ${detail.projectName}` : ""}</span></Space>}
        open={detailOpen}
        width={920}
        onClose={() => setDetailOpen(false)}
        footer={
          <div style={{ display: "flex", justifyContent: "space-between" }}>
            <span style={{ fontSize: 12, color: "var(--apple-text-tertiary)" }}>{detail ? `开始于 ${formatTimeShort(detail.startTime)} · 耗时 ${formatDurationMs(detail.durationMs)}` : ""}</span>
            <Space>
              {detail && <Button icon={<DownloadOutlined />} onClick={async () => {
                try {
                  const p = await api.exportTaskLog(detail.id);
                  if (p) message.success(`已导出到：${p}`);
                } catch (e) {
                  message.error((e as Error).message);
                }
              }}>导出日志</Button>}
              <Button onClick={() => setDetailOpen(false)}>关闭</Button>
            </Space>
          </div>
        }
      >
        {detailLoading || !detail ? (
          <div style={{ padding: 40, textAlign: "center", color: "var(--apple-text-tertiary)" }}>正在加载日志...</div>
        ) : (
          <div>
            <Space wrap size={10} style={{ marginBottom: 12 }}>
              <span className="soft-tag" style={{ color: getStatusMeta(detail.status).color, background: getStatusMeta(detail.status).bg }}>
                {getStatusMeta(detail.status).label}
              </span>
              <Tag style={{ borderRadius: 6 }}>{triggerTypeLabel(detail.triggerType)}</Tag>
              <span style={{ fontSize: 12.5, color: "var(--apple-text-secondary)" }}>服务器：{detail.serverName} ({detail.serverHost})</span>
              {detail.backupPath && <span style={{ fontSize: 12, color: "var(--apple-green-text)" }}>备份位置：{detail.backupPath}</span>}
            </Space>
            {detail.steps && detail.steps.length > 0 && (
              <div style={{ marginBottom: 12, fontSize: 12.5, color: "var(--apple-text-secondary)" }}>
                <strong>步骤快照：</strong>{detail.steps.map((s) => `${s.name}${s.enabled ? "" : "（未启用）"}`).join(" → ")}
              </div>
            )}
            {detail.errorMessage && (
              <div style={{ marginBottom: 12, padding: "10px 14px", background: "var(--apple-red-soft-bg)", color: "var(--apple-red-text)", borderRadius: 10, fontSize: 13 }}>
                失败原因：{detail.errorMessage}
              </div>
            )}
            <LogConsole text={detail.logText} height="calc(100vh - 300px)" />
          </div>
        )}
      </Drawer>
    </div>
  );
};
