// Author: zhangmengchao

import React, { useState } from "react";
import { Badge, Layout, Menu, Tooltip } from "antd";
import {
  AppstoreOutlined,
  CloudServerOutlined,
  DesktopOutlined,
  FolderOpenOutlined,
  FolderOutlined,
  HistoryOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MoonOutlined,
  ProfileOutlined,
  RocketOutlined,
  SettingOutlined,
  SunOutlined,
} from "@ant-design/icons";
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { useDeployContext } from "./contexts/DeployContext";
import { useTheme } from "./contexts/ThemeContext";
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
  const { mode, resolvedTheme, cycleMode } = useTheme();
  const [collapsed, setCollapsed] = useState(false);

  const themeMeta =
    mode === "light"
      ? { icon: <SunOutlined />, tip: "主题：浅色（点击切换深色）" }
      : mode === "dark"
        ? { icon: <MoonOutlined />, tip: "主题：深色（点击切换跟随系统）" }
        : { icon: <DesktopOutlined />, tip: `主题：跟随系统（当前${resolvedTheme === "dark" ? "深色" : "浅色"}，点击切换浅色）` };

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
    <Layout style={{ height: "100vh", background: "transparent" }}>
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
            <img src="/logo.png" alt="LocalDeploy" />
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
              <div style={{ marginTop: 6, color: "var(--apple-blue)", cursor: "pointer" }} onClick={() => navigate("/console")}>
                <Badge status="processing" /> {runningCount} 个任务运行中 →
              </div>
            )}
          </div>
        )}
      </Sider>

      <Layout style={{ background: "transparent", minWidth: 0 }}>
        <Header className="apple-header">
          <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
            <Tooltip title={collapsed ? "展开侧边栏" : "收起侧边栏"}>
              <button
                type="button"
                className="glass-icon-btn"
                onClick={() => setCollapsed(!collapsed)}
              >
                {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              </button>
            </Tooltip>
            <div style={{ fontSize: 13, color: "var(--apple-text-secondary)" }}>
              <span style={{ color: "var(--apple-text-tertiary)" }}>LocalDeploy</span>
              <span style={{ margin: "0 8px", color: "var(--apple-divider)" }}>/</span>
              <strong style={{ color: "var(--apple-text)", fontWeight: 600 }}>{currentNav.label}</strong>
            </div>
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            {runningCount > 0 && (
              <span
                onClick={() => navigate("/console")}
                style={{
                  cursor: "pointer", fontSize: 12.5, color: "var(--apple-blue)", background: "var(--apple-blue-soft)",
                  padding: "4px 12px", borderRadius: 999, fontWeight: 600, display: "inline-flex", alignItems: "center", gap: 6,
                }}
              >
                <span className="status-dot status-dot-pulse" style={{ background: "var(--apple-blue)" }} />
                {runningCount} 个任务正在部署
              </span>
            )}
            <Tooltip title={themeMeta.tip}>
              <button
                type="button"
                className="glass-icon-btn"
                aria-label="切换明暗主题"
                onClick={cycleMode}
              >
                {themeMeta.icon}
              </button>
            </Tooltip>
            <Tooltip title="打开本地 SQLite 数据目录">
              <button
                type="button"
                className="glass-chip-btn"
                onClick={() => void api.openDataDir()}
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
