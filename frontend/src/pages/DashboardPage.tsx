// Author: zhangmengchao

import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  App,
  Badge,
  Button,
  Card,
  Checkbox,
  Col,
  Dropdown,
  Input,
  Row,
  Segmented,
  Select,
  Space,
  Switch,
  Table,
  Tooltip,
} from "antd";
import {
  AppstoreOutlined,
  CloudServerOutlined,
  CopyOutlined,
  EditOutlined,
  HistoryOutlined,
  MoreOutlined,
  PlusOutlined,
  ProfileOutlined,
  RocketOutlined,
  SearchOutlined,
  CheckSquareOutlined,
  ThunderboltOutlined,
  UnorderedListOutlined,
} from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { DeployRecordDTO, ProjectDTO, ServerDTO } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { useDeployContext } from "../contexts/DeployContext";
import { EVT, onEvent } from "../api/events";
import { formatRelative, getStatusMeta, isToday } from "../utils/format";
import { PRESET_META } from "../utils/stepFactory";
import { ProjectTypeBadge } from "../utils/projectIcon";
import { PresetPickerModal } from "../components/PresetPickerModal";
import { ProjectFormDrawer } from "./ProjectFormDrawer";
import { HelpTip } from "../components/HelpTip";

export const DashboardPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const navigate = useNavigate();
  const { runningCount, runningTasks, startDeploy, isProjectRunning, refreshRunning } = useDeployContext();

  const [projects, setProjects] = useState<ProjectDTO[]>([]);
  const [servers, setServers] = useState<ServerDTO[]>([]);
  const [todayHistory, setTodayHistory] = useState<DeployRecordDTO[]>([]);
  const [loading, setLoading] = useState(false);

  const [keyword, setKeyword] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [tagFilter, setTagFilter] = useState("");
  const [serverFilter, setServerFilter] = useState("");
  const [viewMode, setViewMode] = useState<"card" | "table">("card");

  const [batchMode, setBatchMode] = useState(false);
  const [checkedIds, setCheckedIds] = useState<string[]>([]);
  const [stopOnError, setStopOnError] = useState(true);
  const [batchStarting, setBatchStarting] = useState(false);

  const [presetPickerOpen, setPresetPickerOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editProject, setEditProject] = useState<ProjectDTO | null>(null);
  const [newPreset, setNewPreset] = useState<string>("springboot");

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [p, s, h] = await Promise.all([
        api.listProjects(),
        api.listServers(),
        api.listHistory({ limit: 1000, offset: 0 }),
      ]);
      setProjects(p);
      setServers(s);
      setTodayHistory(h);
      await refreshRunning();
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [message, refreshRunning]);

  useEffect(() => {
    void loadData();
    const off = onEvent(EVT.status, (ev: any) => {
      if (ev && ev.status !== "running") {
        void api.listProjects().then(setProjects).catch(() => {});
      }
    });
    return () => {
      off();
    };
  }, [loadData]);

  const tagOptions = useMemo(() => {
    const set = new Set<string>(["测试", "预发", "生产"]);
    projects.forEach((p) => {
      if (p.tag) set.add(p.tag);
    });
    return Array.from(set).map((t) => ({ value: t, label: t }));
  }, [projects]);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return projects.filter((p) => {
      if (typeFilter && p.type !== typeFilter) return false;
      if (tagFilter && p.tag !== tagFilter) return false;
      if (serverFilter && p.serverId !== serverFilter) return false;
      if (kw) {
        const hay = `${p.name} ${p.localPath} ${p.targetDir} ${p.serverName} ${p.serverHost}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [projects, keyword, typeFilter, tagFilter, serverFilter]);

  const todaySuccess = todayHistory.filter((h) => isToday(h.startTime) && h.status === "success").length;
  const todayTotal = todayHistory.filter((h) => isToday(h.startTime)).length;

  const handleDeploy = async (p: ProjectDTO, skipBuild: boolean) => {
    try {
      const taskId = await startDeploy(p.id, skipBuild);
      navigate(`/console?taskId=${encodeURIComponent(taskId)}`);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleDuplicate = async (p: ProjectDTO) => {
    try {
      const copy = await api.duplicateProject(p.id);
      message.success(`已复制为「${copy.name}」，请修改服务器和目标目录后保存`);
      await loadData();
      setEditProject(copy);
      setDrawerOpen(true);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleDelete = (p: ProjectDTO) => {
    modal.confirm({
      title: `确定删除项目「${p.name}」？`,
      content: "仅删除项目配置，服务器上的文件不会被删除；历史部署记录也会保留。",
      okText: "删除项目",
      okButtonProps: { danger: true },
      cancelText: "取消",
      onOk: async () => {
        try {
          await api.deleteProject(p.id);
          message.success("项目已删除");
          await loadData();
        } catch (e) {
          message.error((e as Error).message);
        }
      },
    });
  };

  const handleBatchStart = async () => {
    if (checkedIds.length === 0) return message.warning("请先勾选要部署的项目");
    setBatchStarting(true);
    try {
      await api.batchDeploy(checkedIds, stopOnError);
      message.success(`已启动批量部署（共 ${checkedIds.length} 个项目，按顺序串行执行）`);
      setBatchMode(false);
      setCheckedIds([]);
      navigate("/console");
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setBatchStarting(false);
    }
  };

  const openViewLogs = (p: ProjectDTO) => {
    const lf = p.logFile || (p.targetDir ? p.targetDir.replace(/\/$/, "") + "/app.log" : "");
    navigate(`/logs?serverId=${encodeURIComponent(p.serverId)}&logFile=${encodeURIComponent(lf)}&title=${encodeURIComponent(p.name)}`);
  };

  const toggleCheck = (id: string) => {
    setCheckedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const renderCard = (p: ProjectDTO) => {
    const stMeta = getStatusMeta(isProjectRunning(p.id) ? "running" : p.lastDeployStatus);
    const running = isProjectRunning(p.id);
    const checked = checkedIds.includes(p.id);
    return (
      <Card
        key={p.id}
        className="apple-card apple-card-hover"
        style={{ height: "100%", borderRadius: 18 }}
        styles={{ body: { padding: 18 } }}
      >
        <div style={{ display: "flex", alignItems: "flex-start", gap: 12 }}>
          {batchMode && (
            <Checkbox checked={checked} onChange={() => toggleCheck(p.id)} style={{ marginTop: 12 }} />
          )}
          <ProjectTypeBadge type={p.type} size={42} />
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
              <span className="project-card-title ellipsis-block" style={{ maxWidth: 180 }} title={p.name}>{p.name}</span>
              {p.tag && (
                <span className="soft-tag" style={{ color: p.tag === "生产" ? "var(--apple-red-text)" : "var(--apple-blue)", background: p.tag === "生产" ? "var(--apple-red-soft)" : "var(--apple-blue-soft)" }}>
                  {p.tag}
                </span>
              )}
            </div>
            <div style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginTop: 4 }}>
              {PRESET_META[p.type]?.name || p.type}
            </div>
          </div>
          <Dropdown
            trigger={["click"]}
            menu={{
              items: [
                { key: "quick", label: "跳过构建快速发布", icon: <ThunderboltOutlined /> },
                { key: "edit", label: "编辑配置", icon: <EditOutlined /> },
                { key: "dup", label: "复制到其他环境", icon: <CopyOutlined /> },
                { type: "divider" },
                { key: "logs", label: "查看该项目远程日志", icon: <ProfileOutlined /> },
                { key: "history", label: "部署历史", icon: <HistoryOutlined /> },
                { type: "divider" },
                { key: "del", label: "删除项目", danger: true },
              ],
              onClick: ({ key }) => {
                if (key === "quick") void handleDeploy(p, true);
                else if (key === "edit") {
                  setEditProject(p);
                  setDrawerOpen(true);
                } else if (key === "dup") void handleDuplicate(p);
                else if (key === "logs") openViewLogs(p);
                else if (key === "history") navigate(`/history?projectId=${encodeURIComponent(p.id)}`);
                else if (key === "del") handleDelete(p);
              },
            }}
          >
            <Button type="text" size="small" icon={<MoreOutlined />} />
          </Dropdown>
        </div>

        <div style={{ margin: "14px 0", display: "flex", flexDirection: "column", gap: 6 }}>
          <div className="meta-row">
            <CloudServerOutlined style={{ flexShrink: 0 }} />
            <span className="ellipsis-block" title={`${p.serverUsername}@${p.serverHost}`}>
              {p.serverName} <span style={{ color: "var(--apple-text-tertiary)" }}>({p.serverHost})</span>
            </span>
          </div>
          <Tooltip title={`目标目录：${p.targetDir}\n本地目录：${p.localPath}`}>
            <div className="meta-row">
              <span style={{ fontSize: 11, color: "var(--apple-text-tertiary)", width: 32, flexShrink: 0 }}>远端</span>
              <span className="mono-text ellipsis-block">{p.targetDir}</span>
            </div>
          </Tooltip>
        </div>

        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", paddingTop: 12, borderTop: "1px solid var(--apple-hairline)", gap: 8 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12, minWidth: 0 }}>
            <span
              className={`status-dot ${stMeta.label === "运行中" ? "status-dot-pulse" : ""}`}
              style={{ background: stMeta.color }}
            />
            <span style={{ color: stMeta.color, fontWeight: 500, whiteSpace: "nowrap" }}>{stMeta.label}</span>
            {p.lastDeployAt && <span style={{ color: "var(--apple-text-tertiary)", fontSize: 11.5, whiteSpace: "nowrap" }} className="ellipsis-block">{formatRelative(p.lastDeployAt)}</span>}
          </div>

          <Space size={6} style={{ flexShrink: 0 }}>
            {batchMode ? (
              <Button size="small" type={checked ? "primary" : "default"} onClick={() => toggleCheck(p.id)}>
                {checked ? "已选择" : "选择"}
              </Button>
            ) : (
              <Button
                type="primary"
                icon={running ? undefined : <RocketOutlined />}
                loading={running}
                onClick={() => {
                  if (running) {
                    const rt = runningTasks.find((t) => t.projectId === p.id);
                    if (rt) navigate(`/console?taskId=${encodeURIComponent(rt.taskId)}`);
                  } else {
                    void handleDeploy(p, false);
                  }
                }}
              >
                {running ? "部署中" : "立即部署"}
              </Button>
            )}
          </Space>
        </div>
      </Card>
    );
  };

  return (
    <div className="page-wrap">
      <div className="page-header">
        <div className="page-title-row">
          <h1 className="page-title">工作台</h1>
          <HelpTip title="本地打包、上传、重启与日志追踪，一键自动完成。所有配置与密码加密存储在本机。" />
        </div>
        <Space wrap>
          <Button
            icon={<CheckSquareOutlined />}
            onClick={() => {
              setBatchMode(!batchMode);
              if (batchMode) setCheckedIds([]);
            }}
          >
            {batchMode ? "退出批量模式" : "批量部署"}
          </Button>
          <Button
            type="primary"
            size="large"
            icon={<PlusOutlined />}
            style={{ borderRadius: 12, paddingInline: 20 }}
            onClick={() => setPresetPickerOpen(true)}
          >
            新建项目
          </Button>
        </Space>
      </div>

      {/* 统计卡片 */}
      <Row gutter={[16, 16]} style={{ marginBottom: 20 }}>
        <Col xs={12} md={6}>
          <Card className="apple-card" styles={{ body: { padding: 18 } }}>
            <div className="stat-card-label">项目总数</div>
            <div className="stat-card-value" style={{ marginTop: 6 }}>{projects.length}</div>
            <div style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginTop: 4 }}>SpringBoot · 前端 · Python</div>
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card className="apple-card" styles={{ body: { padding: 18 } }}>
            <div className="stat-card-label">服务器数量</div>
            <div className="stat-card-value" style={{ marginTop: 6 }}>{servers.length}</div>
            <div style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginTop: 4 }}>SSH / SFTP 已配置</div>
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card
            className="apple-card apple-card-hover"
            styles={{ body: { padding: 18 } }}
            onClick={() => navigate("/console")}
            style={{ cursor: "pointer" }}
          >
            <div className="stat-card-label">正在运行的任务</div>
            <div className="stat-card-value" style={{ marginTop: 6, color: runningCount > 0 ? "var(--apple-blue)" : undefined }}>{runningCount}</div>
            <div style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginTop: 4 }}>{runningCount > 0 ? "点击查看实时日志 →" : "当前无任务执行"}</div>
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card className="apple-card" styles={{ body: { padding: 18 } }}>
            <div className="stat-card-label">今日部署（成功 / 总数）</div>
            <div className="stat-card-value" style={{ marginTop: 6 }}>
              <span style={{ color: "var(--apple-green-text)" }}>{todaySuccess}</span>
              <span style={{ color: "var(--apple-text-muted)", fontSize: 22, margin: "0 4px" }}>/</span>
              <span>{todayTotal}</span>
            </div>
            <div style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginTop: 4 }}>部署明细见「部署历史」</div>
          </Card>
        </Col>
      </Row>

      {/* 批量操作浮条 */}
      {batchMode && (
        <Card className="apple-card" style={{ marginBottom: 16, background: "var(--apple-blue-tint-bg)", borderColor: "var(--apple-blue-tint-border)" }} styles={{ body: { padding: "12px 18px" } }}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 12 }}>
            <Space size={16}>
              <strong style={{ color: "var(--apple-blue)" }}>批量部署模式</strong>
              <span>已选 <strong>{checkedIds.length}</strong> 个项目</span>
              <HelpTip title="按当前顺序串行执行，避免 Maven 本地仓库并发冲突" />
              <Checkbox checked={checkedIds.length === filtered.length && filtered.length > 0} onChange={(e) => setCheckedIds(e.target.checked ? filtered.map((p) => p.id) : [])}>
                全选当前筛选结果
              </Checkbox>
              <span style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13 }}>
                <Switch size="small" checked={stopOnError} onChange={setStopOnError} /> 遇错停止后续
              </span>
            </Space>
            <Space>
              <Button onClick={() => { setBatchMode(false); setCheckedIds([]); }}>取消</Button>
              <Button type="primary" icon={<RocketOutlined />} loading={batchStarting} onClick={handleBatchStart}>
                开始串行部署 ({checkedIds.length})
              </Button>
            </Space>
          </div>
        </Card>
      )}

      {/* 筛选工具栏 */}
      <Card className="apple-card" style={{ marginBottom: 18 }} styles={{ body: { padding: "14px 18px" } }}>
        <div style={{ display: "flex", gap: 10, flexWrap: "wrap", alignItems: "center" }}>
          <Input
            allowClear
            prefix={<SearchOutlined style={{ color: "var(--apple-text-tertiary)" }} />}
            placeholder="搜索项目名称、路径、服务器..."
            style={{ width: 260 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
          <Select
            allowClear
            placeholder="全部类型"
            style={{ width: 180 }}
            value={typeFilter || undefined}
            onChange={(v) => setTypeFilter(v || "")}
            options={Object.keys(PRESET_META).map((k) => ({ value: k, label: PRESET_META[k].name }))}
          />
          <Select
            allowClear
            placeholder="环境标签"
            style={{ width: 130 }}
            value={tagFilter || undefined}
            onChange={(v) => setTagFilter(v || "")}
            options={tagOptions}
          />
          <Select
            allowClear
            placeholder="按服务器筛选"
            style={{ width: 200 }}
            value={serverFilter || undefined}
            onChange={(v) => setServerFilter(v || "")}
            options={servers.map((s) => ({ value: s.id, label: s.name }))}
          />
          <Space style={{ marginLeft: "auto" }}>
            <Segmented
              value={viewMode}
              onChange={(v) => setViewMode(v as "card" | "table")}
              options={[
                { value: "card", label: <AppstoreOutlined /> },
                { value: "table", label: <UnorderedListOutlined /> },
              ]}
            />
            <Button onClick={loadData} loading={loading}>刷新</Button>
          </Space>
        </div>
      </Card>

      {filtered.length === 0 && !loading ? (
        <Card className="apple-card" style={{ borderRadius: 20 }}>
          <div style={{ textAlign: "center", padding: "46px 20px" }}>
            <div style={{ fontSize: 44, color: "var(--apple-blue)", marginBottom: 14 }}><RocketOutlined /></div>
            <h3 style={{ fontSize: 20, fontWeight: 700, letterSpacing: "-0.02em", margin: "0 0 8px 0" }}>
              {projects.length === 0 ? "欢迎使用 LocalDeploy" : "没有匹配的项目"}
            </h3>
            <p style={{ color: "var(--apple-text-secondary)", maxWidth: 540, margin: "0 auto 24px auto", lineHeight: 1.7 }}>
              {projects.length === 0
                ? "只需三步即可开启一键部署：① 在「服务器管理」添加 Linux 服务器 ② 选择本地项目目录（自动识别 SpringBoot / 前端 / Python）③ 点击「立即部署」并在控制台查看实时日志。"
                : "试试清空搜索关键字或筛选条件。"}
            </p>
            <Space size={12}>
              {projects.length === 0 && (
                <Button size="large" icon={<CloudServerOutlined />} onClick={() => navigate("/servers")}>先添加服务器</Button>
              )}
              <Button size="large" type="primary" icon={<PlusOutlined />} onClick={() => setPresetPickerOpen(true)}>新建部署项目</Button>
            </Space>
          </div>
        </Card>
      ) : viewMode === "card" ? (
        <Row gutter={[16, 16]}>
          {filtered.map((p) => (
            <Col xs={24} sm={12} md={12} lg={8} xl={6} key={p.id} style={{ display: "flex" }}>
              {renderCard(p)}
            </Col>
          ))}
        </Row>
      ) : (
        <Card className="apple-card" styles={{ body: { padding: 0 } }}>
          <Table<ProjectDTO>
            rowKey="id"
            dataSource={filtered}
            loading={loading}
            pagination={{ pageSize: 15 }}
            columns={[
              { title: "项目名称", dataIndex: "name", render: (v: string, p) => <Space><ProjectTypeBadge type={p.type} size={28} /><strong>{v}</strong>{p.tag && <Badge status="processing" text={p.tag} />}</Space> },
              { title: "类型", dataIndex: "type", width: 160, render: (t: string) => PRESET_META[t]?.name || t },
              { title: "目标服务器", render: (_, p) => `${p.serverName} (${p.serverHost})` },
              { title: "目标目录", dataIndex: "targetDir", render: (v: string) => <span className="mono-text">{v}</span> },
              {
                title: "上次部署", dataIndex: "lastDeployStatus", width: 150,
                render: (s: string, p) => {
                  const m = getStatusMeta(s);
                  return <span style={{ color: m.color }}>{m.label} · {formatRelative(p.lastDeployAt)}</span>;
                },
              },
              {
                title: "操作", width: 260, fixed: "right",
                render: (_, p) => (
                  <Space size={4}>
                    <Button size="small" type="primary" onClick={() => void handleDeploy(p, false)}>部署</Button>
                    <Button size="small" onClick={() => void handleDeploy(p, true)}>快发</Button>
                    <Button size="small" type="link" onClick={() => { setEditProject(p); setDrawerOpen(true); }}>编辑</Button>
                    <Button size="small" type="link" danger onClick={() => handleDelete(p)}>删除</Button>
                  </Space>
                ),
              },
            ]}
          />
        </Card>
      )}

      <PresetPickerModal
        open={presetPickerOpen}
        onCancel={() => setPresetPickerOpen(false)}
        onPick={(presetId) => {
          setPresetPickerOpen(false);
          setEditProject(null);
          setNewPreset(presetId);
          setDrawerOpen(true);
        }}
      />

      <ProjectFormDrawer
        open={drawerOpen}
        project={editProject}
        initialPreset={newPreset}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => {
          void loadData();
        }}
      />
    </div>
  );
};
