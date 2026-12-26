import React, { useState } from "react";
import { Badge, Layout, Menu, Tooltip } from "antd";
import {
  AppstoreOutlined,
  CloudServerOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  HistoryOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  ProfileOutlined,
  RocketOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { useDeployContext } from "./contexts/DeployContext";
import { DashboardPage } from "./pages/DashboardPage";
import { ProjectsPage } from "./pages/ProjectsPage";
import { ServersPage } from "./pages/ServersPage";
import { DeployConsolePage } from "./pages/DeployConsolePage";
import { RemoteLogsPage } from "./pages/RemoteLogsPage";
import { HistoryPage } from "./pages/HistoryPage";
import { SettingsPage } from "./pages/SettingsPage";
import { api } from "./api";

const { Sider, Header, Content } = Layout;

const NAV_ITEMS = [
  { key: "/dashboard", icon: <AppstoreOutlined />, label: "工作台" },
  { key: "/projects", icon: <FolderOutlined />, label: "项目管理" },
  { key: "/servers", icon: <CloudServerOutlined />, label: "服务器管理" },
  { key: "/console", icon: <RocketOutlined />, label: "部署控制台" },
  { key: "/logs", icon: <ProfileOutlined />, label: "远程日志" },
  { key: "/history", icon: <HistoryOutlined />, label: "部署历史" },
  { key: "/settings", icon: <SettingOutlined />, label: "设置" },
];

export const App: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();
  const { runningCount } = useDeployContext();
  const [collapsed, setCollapsed] = useState(false);

  const selectedKey = "/" + (location.pathname.split("/")[1] || "dashboard");
  const currentNav = NAV_ITEMS.find((n) => n.key === selectedKey) || NAV_ITEMS[0];

  const menuItems = NAV_ITEMS.map((item) => {
    if (item.key === "/console" && runningCount > 0) {
      return {
        ...item,
        label: (
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", width: "100%" }}>
            <span>部署控制台</span>
            {!collapsed && (
              <span
                style={{
                  background: "#0071e3", color: "#fff", borderRadius: 999, fontSize: 11, fontWeight: 700,
                  minWidth: 20, height: 18, lineHeight: "18px", textAlign: "center", padding: "0 5px",
                }}
              >
                {runningCount}
              </span>
            )}
          </div>
        ),
      };
    }
    return item;
  });

  return (
    <Layout style={{ height: "100vh", background: "#f5f5f7" }}>
      <Sider
        width={218}
        collapsedWidth={74}
        collapsed={collapsed}
        trigger={null}
        className="apple-sider"
        style={{ position: "relative", height: "100%" }}
      >
        <div className="brand-box" style={{ padding: collapsed ? "22px 0 16px 0" : "22px 18px 16px 18px", justifyContent: collapsed ? "center" : "flex-start" }}>
          <div className="brand-logo">
            <RocketOutlined />
          </div>
          {!collapsed && (
            <div>
              <div className="brand-title">LocalDeploy</div>
              <div className="brand-subtitle">本地项目一键部署工具</div>
            </div>
          )}
        </div>

        <Menu
          mode="inline"
          className="apple-menu"
          selectedKeys={[selectedKey]}
          items={menuItems}
          onClick={({ key }) => navigate(key)}
        />

        {!collapsed && (
          <div className="sider-footer">
            <div>数据持久化：本地 SQLite</div>
            <div>密码加密：Windows DPAPI</div>
            {runningCount > 0 && (
              <div style={{ marginTop: 6, color: "#0071e3", cursor: "pointer" }} onClick={() => navigate("/console")}>
                <Badge status="processing" /> {runningCount} 个任务运行中 →
              </div>
            )}
          </div>
        )}
      </Sider>

      <Layout style={{ background: "#f5f5f7", minWidth: 0 }}>
        <Header className="apple-header">
          <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
            <Tooltip title={collapsed ? "展开侧边栏" : "收起侧边栏"}>
              <button
                type="button"
                onClick={() => setCollapsed(!collapsed)}
                style={{
                  border: "none", background: "transparent", cursor: "pointer", fontSize: 16, color: "#424245",
                  padding: "6px 8px", borderRadius: 8, display: "flex", alignItems: "center",
                }}
              >
                {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              </button>
            </Tooltip>
            <div style={{ fontSize: 13, color: "#6e6e73" }}>
              <span style={{ color: "#86868b" }}>LocalDeploy</span>
              <span style={{ margin: "0 8px", color: "#d2d2d7" }}>/</span>
              <strong style={{ color: "#1d1d1f", fontWeight: 600 }}>{currentNav.label}</strong>
            </div>
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            {runningCount > 0 && (
              <span
                onClick={() => navigate("/console")}
                style={{
                  cursor: "pointer", fontSize: 12.5, color: "#0071e3", background: "rgba(0,113,227,0.1)",
                  padding: "4px 12px", borderRadius: 999, fontWeight: 600, display: "inline-flex", alignItems: "center", gap: 6,
                }}
              >
                <span className="status-dot status-dot-pulse" style={{ background: "#0071e3" }} />
                {runningCount} 个任务正在部署
              </span>
            )}
            <Tooltip title="打开本地 SQLite 数据目录">
              <button
                type="button"
                onClick={() => void api.openDataDir()}
                style={{
                  border: "1px solid rgba(0,0,0,0.08)", background: "rgba(255,255,255,0.8)", cursor: "pointer",
                  padding: "5px 11px", borderRadius: 9, fontSize: 12, color: "#424245", display: "inline-flex", alignItems: "center", gap: 6,
                }}
              >
                <FolderOpenOutlined /> 数据目录
              </button>
            </Tooltip>
          </div>
        </Header>

        <Content className="app-content">
          <Routes>
            <Route path="/" element={<Navigate to="/dashboard" replace />} />
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route path="/projects" element={<ProjectsPage />} />
            <Route path="/servers" element={<ServersPage />} />
            <Route path="/console" element={<DeployConsolePage />} />
            <Route path="/logs" element={<RemoteLogsPage />} />
            <Route path="/history" element={<HistoryPage />} />
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="*" element={<Navigate to="/dashboard" replace />} />
          </Routes>
        </Content>
      </Layout>
    </Layout>
  );
};
