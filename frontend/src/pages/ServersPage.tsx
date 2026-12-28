// Author: zhangmengchao

import React, { useCallback, useEffect, useState } from "react";
import { App, Alert, Button, Card, Col, Input, Popconfirm, Row, Space, Tag } from "antd";
import { CloudServerOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, ThunderboltOutlined } from "@ant-design/icons";
import type { ServerDTO, TestConnResult } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { ServerFormDrawer } from "../components/ServerFormDrawer";
import { HelpTip } from "../components/HelpTip";

export const ServersPage: React.FC = () => {
  const { message } = App.useApp();
  const [servers, setServers] = useState<ServerDTO[]>([]);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editServer, setEditServer] = useState<ServerDTO | null>(null);

  const [testingMap, setTestingMap] = useState<Record<string, boolean>>({});
  const [testResults, setTestResults] = useState<Record<string, TestConnResult>>({});

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      setServers(await api.listServers());
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const filtered = servers.filter((s) => {
    if (!keyword.trim()) return true;
    return `${s.name} ${s.host} ${s.username} ${s.remark}`.toLowerCase().includes(keyword.toLowerCase());
  });

  const handleInlineTest = async (s: ServerDTO) => {
    setTestingMap((prev) => ({ ...prev, [s.id]: true }));
    try {
      const res = await api.testServerConnection({
        id: s.id,
        name: s.name,
        host: s.host,
        port: s.port,
        username: s.username,
        authType: s.authType,
        password: "",
        privateKeyPath: s.privateKeyPath,
        passphrase: "",
        sudoPassword: "",
        remark: s.remark,
      });
      setTestResults((prev) => ({ ...prev, [s.id]: res }));
    } catch (e) {
      setTestResults((prev) => ({ ...prev, [s.id]: { success: false, message: (e as Error).message, latencyMs: 0, osInfo: "", currentUser: "", sftpOk: false } }));
    } finally {
      setTestingMap((prev) => ({ ...prev, [s.id]: false }));
    }
  };

  return (
    <div className="page-wrap">
      <div className="page-header">
        <div className="page-title-row">
          <h1 className="page-title">服务器管理</h1>
          <HelpTip title="集中管理 Linux 服务器连接信息。密码使用 Windows DPAPI 加密存储在本地 SQLite。" />
        </div>
        <Button type="primary" size="large" icon={<PlusOutlined />} onClick={() => { setEditServer(null); setDrawerOpen(true); }}>添加服务器</Button>
      </div>

      <Card className="apple-card" style={{ marginBottom: 18 }} styles={{ body: { padding: "14px 18px" } }}>
        <Space style={{ width: "100%", justifyContent: "space-between" }}>
          <Input allowClear prefix={<SearchOutlined style={{ color: "var(--apple-text-tertiary)" }} />} placeholder="搜索名称、IP、备注..." style={{ width: 280 }} value={keyword} onChange={(e) => setKeyword(e.target.value)} />
          <Button icon={<ReloadOutlined />} onClick={loadData}>刷新</Button>
        </Space>
      </Card>

      {filtered.length === 0 && !loading ? (
        <Card className="apple-card">
          <div style={{ textAlign: "center", padding: "44px 16px" }}>
            <CloudServerOutlined style={{ fontSize: 40, color: "var(--apple-blue)", marginBottom: 12 }} />
            <div style={{ fontSize: 17, fontWeight: 600, marginBottom: 8 }}>尚未添加服务器</div>
            <div style={{ color: "var(--apple-text-secondary)", marginBottom: 20 }}>添加 Linux 服务器后，在项目中选择它即可把本地代码部署上去。支持密码和私钥两种登录方式。</div>
            <Button type="primary" icon={<PlusOutlined />} onClick={() => { setEditServer(null); setDrawerOpen(true); }}>立即添加第一台服务器</Button>
          </div>
        </Card>
      ) : (
        <Row gutter={[16, 16]}>
          {filtered.map((s) => (
            <Col xs={24} md={12} xl={8} key={s.id} style={{ display: "flex" }}>
              <Card className="apple-card apple-card-hover" style={{ flex: 1, borderRadius: 18 }} styles={{ body: { padding: 20 } }}>
                <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 14 }}>
                  <div className="icon-badge" style={{ background: "rgba(0,113,227,0.1)", color: "var(--apple-blue)" }}>
                    <CloudServerOutlined />
                  </div>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div style={{ fontSize: 16, fontWeight: 700, letterSpacing: "-0.015em" }}>{s.name}</div>
                    <div className="mono-text" style={{ color: "var(--apple-text-secondary)" }}>{s.username}@{s.host}:{s.port}</div>
                  </div>
                  <Tag style={{ borderRadius: 999, marginInlineEnd: 0 }}>{s.authType === "key" ? "私钥登录" : "密码登录"}</Tag>
                </div>

                <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", display: "flex", flexDirection: "column", gap: 5, minHeight: 44 }}>
                  <div>绑定项目：<strong style={{ color: "var(--apple-text)" }}>{s.projectCount}</strong> 个</div>
                  <div>{s.remark || "暂无备注"}</div>
                </div>

                <div style={{ display: "flex", gap: 8, marginTop: 16, paddingTop: 14, borderTop: "1px solid var(--apple-hairline)" }}>
                  <Button size="small" icon={<ThunderboltOutlined />} loading={testingMap[s.id]} onClick={() => void handleInlineTest(s)}>测试连接</Button>
                  <Button size="small" onClick={() => { setEditServer(s); setDrawerOpen(true); }}>编辑</Button>
                  <Popconfirm
                    title="删除此服务器？"
                    description={s.projectCount > 0 ? `当前有 ${s.projectCount} 个项目在使用它，将被拒绝删除。` : "确认删除该服务器连接配置？"}
                    okText="删除"
                    cancelText="取消"
                    onConfirm={async () => {
                      try {
                        await api.deleteServer(s.id);
                        message.success("服务器已删除");
                        await loadData();
                      } catch (e) {
                        message.error((e as Error).message);
                      }
                    }}
                  >
                    <Button size="small" danger type="text" style={{ marginLeft: "auto" }}>删除</Button>
                  </Popconfirm>
                </div>

                {testResults[s.id] && (
                  <Alert
                    style={{ marginTop: 12, borderRadius: 10 }}
                    type={testResults[s.id].success ? (testResults[s.id].sftpOk ? "success" : "warning") : "error"}
                    showIcon
                    message={testResults[s.id].success ? "连接正常" : "连接失败"}
                    description={<span style={{ fontSize: 12, wordBreak: "break-word" }}>{testResults[s.id].message}</span>}
                    closable
                    onClose={() => setTestResults((prev) => { const n = { ...prev }; delete n[s.id]; return n; })}
                  />
                )}
              </Card>
            </Col>
          ))}
        </Row>
      )}

      <ServerFormDrawer
        open={drawerOpen}
        server={editServer}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => void loadData()}
      />
    </div>
  );
};
