// Author: zhangmengchao

import React, { useEffect, useState } from "react";
import {
  Alert,
  Breadcrumb,
  Button,
  Input,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  App,
} from "antd";
import {
  ArrowUpOutlined,
  FileOutlined,
  FolderAddOutlined,
  FolderOpenOutlined,
  HomeOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import type { RemoteDirEntry, ServerDTO } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { formatBytes, joinPosix, parentPosixPath } from "../utils/format";
import { HelpTip } from "./HelpTip";

interface RemoteDirPickerModalProps {
  open: boolean;
  serverId: string;
  mode?: "dir" | "file";
  initialPath?: string;
  onCancel: () => void;
  onSelect: (path: string) => void;
}

export const RemoteDirPickerModal: React.FC<RemoteDirPickerModalProps> = ({
  open,
  serverId,
  mode = "dir",
  initialPath,
  onCancel,
  onSelect,
}) => {
  const { message } = App.useApp();
  const [servers, setServers] = useState<ServerDTO[]>([]);
  const [curServerId, setCurServerId] = useState(serverId);
  const [curPath, setCurPath] = useState("");
  const [inputPath, setInputPath] = useState("");
  const [selectedPath, setSelectedPath] = useState("");
  const [selectedIsDir, setSelectedIsDir] = useState(false);
  const [entries, setEntries] = useState<RemoteDirEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  const [newDirName, setNewDirName] = useState("");
  const [creatingLoading, setCreatingLoading] = useState(false);

  useEffect(() => {
    if (open) {
      setCurServerId(serverId);
      setCreating(false);
      setNewDirName("");
      void api.listServers().then(setServers).catch(() => setServers([]));
    }
  }, [open, serverId]);

  useEffect(() => {
    if (open && curServerId) {
      void loadDir(initialPath || "");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, curServerId]);

  const loadDir = async (p: string) => {
    if (!curServerId) return;
    setLoading(true);
    setError("");
    try {
      const res = await api.listRemoteDir(curServerId, p);
      const pathRes = res.path || p || "/";
      setCurPath(pathRes);
      setInputPath(pathRes);
      setEntries(res.entries || []);
      // 默认把当前浏览目录作为选择项，用户单击子项可改选
      setSelectedPath(pathRes);
      setSelectedIsDir(true);
    } catch (e) {
      setError((e as Error).message);
      setEntries([]);
    } finally {
      setLoading(false);
    }
  };

  const handleCreateDir = async () => {
    const name = newDirName.trim();
    if (!name) return;
    if (name.includes("/")) {
      message.warning("文件夹名称不能包含 /，如需多级目录请逐级创建");
      return;
    }
    setCreatingLoading(true);
    try {
      await api.createRemoteDir(curServerId, joinPosix(curPath, name));
      setNewDirName("");
      setCreating(false);
      message.success("文件夹已创建");
      await loadDir(curPath);
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setCreatingLoading(false);
    }
  };

  // 面包屑
  const breadcrumbItems: { title: React.ReactNode; onClick?: () => void }[] = [];
  breadcrumbItems.push({
    title: <span style={{ cursor: "pointer" }}><HomeOutlined /> /</span>,
    onClick: () => void loadDir("/"),
  });
  const trimmed = curPath.replace(/\/+$/, "");
  if (trimmed && trimmed !== "/") {
    const parts = trimmed.split("/").filter(Boolean);
    let acc = "";
    parts.forEach((part, idx) => {
      acc += "/" + part;
      const target = acc;
      breadcrumbItems.push({
        title: idx === parts.length - 1 ? <strong>{part}</strong> : <span style={{ cursor: "pointer" }}>{part}</span>,
        onClick: idx === parts.length - 1 ? undefined : () => void loadDir(target),
      });
    });
  }

  const confirmSelect = () => {
    if (!curServerId) {
      message.warning("请先选择要浏览的服务器");
      return;
    }
    const target = (selectedPath || curPath || "").trim();
    if (!target) {
      message.warning("请先选择路径");
      return;
    }
    if (!target.startsWith("/")) {
      message.warning("远程路径应以 / 开头");
      return;
    }
    onSelect(target);
  };

  return (
    <Modal
      title={
        <Space>
          <FolderOpenOutlined style={{ color: "var(--apple-blue)" }} />
          <span>{mode === "file" ? "选择服务器上的文件" : "选择服务器上的目录"}</span>
        </Space>
      }
      open={open}
      width={780}
      onCancel={onCancel}
      destroyOnClose
      onOk={confirmSelect}
      okText="确定选择"
      cancelText="取消"
    >
      {!curServerId ? (
        <div style={{ padding: "16px 0 8px 0" }}>
          <div style={{ marginBottom: 8, color: "var(--apple-text-secondary)" }}>请先在下方选择要浏览的远程服务器：</div>
          <Select
            style={{ width: "100%" }}
            placeholder="选择服务器"
            value={curServerId || undefined}
            onChange={(v) => setCurServerId(v)}
            options={servers.map((s) => ({ value: s.id, label: `${s.name} (${s.username}@${s.host}:${s.port})` }))}
          />
        </div>
      ) : (
        <div>
          {/* 服务器快速切换与路径栏 */}
          <div style={{ display: "flex", gap: 8, marginBottom: 10, marginTop: 4 }}>
            {servers.length > 0 && (
              <Select
                size="small"
                style={{ width: 220, flexShrink: 0 }}
                value={curServerId}
                onChange={(v) => setCurServerId(v)}
                options={servers.map((s) => ({ value: s.id, label: s.name }))}
              />
            )}
            <Button size="small" icon={<ArrowUpOutlined />} onClick={() => void loadDir(parentPosixPath(curPath))}>上级</Button>
            <Button size="small" icon={<ReloadOutlined />} onClick={() => void loadDir(curPath)}>刷新</Button>
            <Input
              size="small"
              value={inputPath}
              onChange={(e) => setInputPath(e.target.value)}
              onPressEnter={() => void loadDir(inputPath)}
              placeholder="输入绝对路径后回车跳转"
              style={{ flex: 1 }}
            />
            <Button size="small" icon={<FolderAddOutlined />} onClick={() => setCreating(!creating)}>新建文件夹</Button>
          </div>

          {creating && (
            <div style={{ display: "flex", gap: 8, marginBottom: 10, padding: 10, background: "var(--lg-inset-bg)", borderRadius: 12 }}>
              <Input
                size="small"
                placeholder="输入新文件夹名称，回车创建"
                value={newDirName}
                onChange={(e) => setNewDirName(e.target.value)}
                onPressEnter={handleCreateDir}
                autoFocus
              />
              <Button size="small" type="primary" loading={creatingLoading} onClick={handleCreateDir}>创建</Button>
              <Button size="small" onClick={() => setCreating(false)}>取消</Button>
            </div>
          )}

          <div style={{ marginBottom: 8, padding: "4px 0" }}>
            <Breadcrumb items={breadcrumbItems} />
          </div>

          {error && (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 10, borderRadius: 10 }}
              message="读取远程目录失败"
              description={error}
              action={<Button size="small" onClick={() => void loadDir(curPath)}>重试</Button>}
            />
          )}

          <Table<RemoteDirEntry>
            size="small"
            rowKey="path"
            loading={loading}
            dataSource={entries}
            pagination={false}
            scroll={{ y: 330 }}
            rowClassName={(r) => (selectedPath === r.path ? "ant-table-row-selected" : "")}
            onRow={(r) => ({
              onClick: () => {
                setSelectedPath(r.path);
                setSelectedIsDir(r.isDir);
              },
              onDoubleClick: () => {
                if (r.isDir) {
                  void loadDir(r.path);
                } else if (mode === "file") {
                  onSelect(r.path);
                }
              },
            })}
            columns={[
              {
                title: (
                  <span>
                    名称 <HelpTip title="单击选中；双击进入文件夹，或双击直接选择文件。" />
                  </span>
                ),
                dataIndex: "name",
                render: (text: string, r) => (
                  <Space size={8}>
                    {r.isDir ? <FolderOpenOutlined style={{ color: "var(--apple-blue)", fontSize: 15 }} /> : <FileOutlined style={{ color: "var(--apple-text-tertiary)", fontSize: 14 }} />}
                    <span style={{ fontWeight: r.isDir ? 500 : 400 }}>{text}</span>
                  </Space>
                ),
              },
              {
                title: "大小",
                dataIndex: "size",
                width: 110,
                render: (size: number, r) => (r.isDir ? <Tag style={{ marginInlineEnd: 0, borderRadius: 6 }}>目录</Tag> : formatBytes(size)),
              },
              { title: "修改时间", dataIndex: "modTime", width: 160 },
            ]}
          />

          <div style={{ marginTop: 14, padding: "10px 12px", background: "var(--lg-inset-bg)", borderRadius: 12, display: "flex", alignItems: "center", gap: 10 }}>
            <span style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", flexShrink: 0 }}>将选择：</span>
            <Tooltip title="可直接编辑路径">
              <Input
                size="small"
                value={selectedPath}
                onChange={(e) => setSelectedPath(e.target.value)}
                style={{ fontFamily: "var(--mono-font)", flex: 1 }}
              />
            </Tooltip>
            {selectedPath && selectedIsDir && selectedPath !== curPath && (
              <Button size="small" onClick={() => void loadDir(selectedPath)}>进入此目录</Button>
            )}
          </div>
        </div>
      )}
    </Modal>
  );
};
