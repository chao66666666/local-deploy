// Author: zhangmengchao

import React, { useCallback, useEffect, useState } from "react";
import { App, Button, Card, Input, Popconfirm, Select, Space, Table, Tooltip } from "antd";
import { PlusOutlined, RocketOutlined, SearchOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { ProjectDTO } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { useDeployContext } from "../contexts/DeployContext";
import { formatRelative, getStatusMeta } from "../utils/format";
import { PRESET_META } from "../utils/stepFactory";
import { PresetTypeTag, ProjectTypeBadge } from "../utils/projectIcon";
import { PresetPickerModal } from "../components/PresetPickerModal";
import { HelpTip } from "../components/HelpTip";
import { ProjectFormDrawer } from "./ProjectFormDrawer";

export const ProjectsPage: React.FC = () => {
  const { message } = App.useApp();
  const navigate = useNavigate();
  const { startDeploy, isProjectRunning } = useDeployContext();

  const [projects, setProjects] = useState<ProjectDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [typeFilter, setTypeFilter] = useState("");

  const [presetPickerOpen, setPresetPickerOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editProject, setEditProject] = useState<ProjectDTO | null>(null);
  const [newPreset, setNewPreset] = useState("springboot");

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      setProjects(await api.listProjects());
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const filtered = projects.filter((p) => {
    if (typeFilter && p.type !== typeFilter) return false;
    if (keyword && !`${p.name} ${p.localPath} ${p.targetDir} ${p.serverName}`.toLowerCase().includes(keyword.toLowerCase())) return false;
    return true;
  });

  const handleDeploy = async (p: ProjectDTO) => {
    try {
      const taskId = await startDeploy(p.id, false);
      navigate(`/console?taskId=${encodeURIComponent(taskId)}`);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  return (
    <div className="page-wrap">
      <div className="page-header">
        <div className="page-title-row">
          <h1 className="page-title">项目管理</h1>
          <HelpTip title="管理每个项目的本地路径、构建命令、服务器目标路径与流水线步骤；同一项目可「复制」快速配置多套环境。" />
        </div>
        <Button type="primary" size="large" icon={<PlusOutlined />} onClick={() => setPresetPickerOpen(true)}>新建项目</Button>
      </div>

      <Card className="apple-card" styles={{ body: { padding: 0 } }}>
        <div style={{ padding: "14px 18px", display: "flex", gap: 10, flexWrap: "wrap", borderBottom: "1px solid var(--apple-hairline)" }}>
          <Input
            allowClear
            prefix={<SearchOutlined style={{ color: "var(--apple-text-tertiary)" }} />}
            placeholder="搜索项目名、本地或远程目录..."
            style={{ width: 280 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
          <Select
            allowClear
            placeholder="全部类型"
            style={{ width: 190 }}
            value={typeFilter || undefined}
            onChange={(v) => setTypeFilter(v || "")}
            options={Object.keys(PRESET_META).map((k) => ({ value: k, label: PRESET_META[k].name }))}
          />
          <Button style={{ marginLeft: "auto" }} onClick={loadData}>刷新</Button>
        </div>

        <Table<ProjectDTO>
          rowKey="id"
          loading={loading}
          dataSource={filtered}
          pagination={{ pageSize: 15 }}
          scroll={{ x: 1050 }}
          columns={[
            {
              title: "项目",
              dataIndex: "name",
              width: 240,
              render: (v: string, p) => (
                <Space size={10}>
                  <ProjectTypeBadge type={p.type} size={32} />
                  <div>
                    <div style={{ fontWeight: 600 }}>{v}</div>
                    <div style={{ fontSize: 11.5, color: "var(--apple-text-tertiary)" }}>{p.tag || "未设置环境标签"}</div>
                  </div>
                </Space>
              ),
            },
            { title: "类型", dataIndex: "type", width: 150, render: (t: string) => <PresetTypeTag type={t} /> },
            {
              title: "本地路径 / 远程目录",
              render: (_, p) => (
                <div style={{ fontSize: 12, lineHeight: 1.6 }}>
                  <Tooltip title={p.localPath}><div className="mono-text" style={{ maxWidth: 260 }}>本地：{p.localPath}</div></Tooltip>
                  <Tooltip title={p.targetDir}><div className="mono-text" style={{ maxWidth: 260, color: "var(--apple-blue)" }}>远端：{p.targetDir}</div></Tooltip>
                </div>
              ),
            },
            {
              title: "服务器",
              width: 200,
              render: (_, p) => <div><div>{p.serverName}</div><div style={{ fontSize: 11.5, color: "var(--apple-text-tertiary)" }}>{p.serverUsername}@{p.serverHost}</div></div>,
            },
            {
              title: "最近部署",
              width: 150,
              render: (_, p) => {
                const m = getStatusMeta(isProjectRunning(p.id) ? "running" : p.lastDeployStatus);
                return <span style={{ color: m.color, fontSize: 12.5 }}>{m.label} · {formatRelative(p.lastDeployAt)}</span>;
              },
            },
            {
              title: "操作",
              width: 280,
              fixed: "right",
              render: (_, p) => (
                <Space size={4} wrap>
                  <Button size="small" type="primary" icon={<RocketOutlined />} onClick={() => void handleDeploy(p)}>部署</Button>
                  <Button size="small" type="link" onClick={() => { setEditProject(p); setDrawerOpen(true); }}>编辑</Button>
                  <Button
                    size="small"
                    type="link"
                    onClick={async () => {
                      try {
                        const copy = await api.duplicateProject(p.id);
                        message.success(`已复制为「${copy.name}」`);
                        await loadData();
                        setEditProject(copy);
                        setDrawerOpen(true);
                      } catch (e) {
                        message.error((e as Error).message);
                      }
                    }}
                  >
                    复制
                  </Button>
                  <Button size="small" type="link" onClick={() => navigate(`/history?projectId=${encodeURIComponent(p.id)}`)}>历史</Button>
                  <Popconfirm
                    title="确定删除该项目？"
                    description="不会删除服务器上的文件，历史记录保留。"
                    okText="删除"
                    cancelText="取消"
                    onConfirm={async () => {
                      try {
                        await api.deleteProject(p.id);
                        message.success("已删除");
                        await loadData();
                      } catch (e) {
                        message.error((e as Error).message);
                      }
                    }}
                  >
                    <Button size="small" type="link" danger>删除</Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      </Card>

      <PresetPickerModal
        open={presetPickerOpen}
        onCancel={() => setPresetPickerOpen(false)}
        onPick={(id) => {
          setPresetPickerOpen(false);
          setEditProject(null);
          setNewPreset(id);
          setDrawerOpen(true);
        }}
      />
      <ProjectFormDrawer
        open={drawerOpen}
        project={editProject}
        initialPreset={newPreset}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => void loadData()}
      />
    </div>
  );
};
