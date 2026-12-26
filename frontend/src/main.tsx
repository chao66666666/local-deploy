import { createRoot } from "react-dom/client";
import { App as AntdApp, ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import { HashRouter } from "react-router-dom";
import "antd/dist/reset.css";
import "./styles/global.css";
import { App } from "./App";
import { DeployProvider } from "./contexts/DeployContext";
import { TailProvider } from "./contexts/TailContext";

const rootEl = document.getElementById("root");
if (rootEl) {
  createRoot(rootEl).render(
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: "#0071e3",
          colorInfo: "#0071e3",
          colorSuccess: "#34c759",
          colorWarning: "#ff9500",
          colorError: "#ff3b30",
          colorText: "#1d1d1f",
          colorTextSecondary: "#6e6e73",
          colorBgLayout: "#f5f5f7",
          borderRadius: 10,
          fontSize: 13.5,
          fontFamily:
            '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif',
        },
        components: {
          Button: {
            fontWeight: 500,
            primaryShadow: "none",
            defaultShadow: "none",
            dangerShadow: "none",
          },
          Card: {
            borderRadiusLG: 16,
            headerBg: "#ffffff",
            headerFontSize: 14.5,
          },
          Table: {
            headerBg: "#fafafc",
            headerColor: "#6e6e73",
            rowHoverBg: "rgba(0,113,227,0.03)",
            borderColor: "rgba(0,0,0,0.05)",
          },
          Tabs: {
            itemSelectedColor: "#0071e3",
            itemHoverColor: "#0077ed",
            inkBarColor: "#0071e3",
          },
          Menu: {
            itemBg: "transparent",
          },
          Drawer: {
            colorBgElevated: "#ffffff",
          },
        },
      }}
    >
      <AntdApp>
        <HashRouter>
          <DeployProvider>
            <TailProvider>
              <App />
            </TailProvider>
          </DeployProvider>
        </HashRouter>
      </AntdApp>
    </ConfigProvider>
  );
}
