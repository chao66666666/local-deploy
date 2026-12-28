// Author: zhangmengchao

import { createRoot } from "react-dom/client";
import { App as AntdApp } from "antd";
import { HashRouter } from "react-router-dom";
import "antd/dist/reset.css";
import "./styles/global.css";
import { App } from "./App";
import { DeployProvider } from "./contexts/DeployContext";
import { TailProvider } from "./contexts/TailContext";
import { ThemeProvider } from "./contexts/ThemeContext";

const rootEl = document.getElementById("root");
if (rootEl) {
  createRoot(rootEl).render(
    <ThemeProvider>
      <AntdApp>
        <HashRouter>
          <DeployProvider>
            <TailProvider>
              <App />
            </TailProvider>
          </DeployProvider>
        </HashRouter>
      </AntdApp>
    </ThemeProvider>
  );
}
