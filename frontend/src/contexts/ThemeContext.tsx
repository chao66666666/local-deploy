// Author: zhangmengchao

import React, { createContext, useContext, useEffect, useMemo, useRef, useState } from "react";
import { ConfigProvider, theme as antdTheme } from "antd";
import type { ThemeConfig } from "antd";
import zhCN from "antd/locale/zh_CN";
import { api } from "../api";

export type ThemeMode = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";

const THEME_STORAGE_KEY = "localdeploy-theme-mode";
const DARK_MEDIA_QUERY = "(prefers-color-scheme: dark)";

const FONT_FAMILY =
  '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", "PingFang SC", "Microsoft YaHei", system-ui, sans-serif';

interface ThemeContextValue {
  mode: ThemeMode;
  resolvedTheme: ResolvedTheme;
  setMode: (mode: ThemeMode) => void;
  cycleMode: () => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

const isThemeMode = (value: string | null): value is ThemeMode => {
  return value === "light" || value === "dark" || value === "system";
};

const readStoredMode = (): ThemeMode => {
  try {
    const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (isThemeMode(stored)) {
      return stored;
    }
  } catch {
    // 本地存储不可用时回退为默认深色
  }
  return "dark";
};

const writeStoredMode = (mode: ThemeMode) => {
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, mode);
  } catch {
    // 忽略本地缓存写入失败，数据库持久化不受影响
  }
};

const getSystemTheme = (): ResolvedTheme => {
  return window.matchMedia(DARK_MEDIA_QUERY).matches ? "dark" : "light";
};

const resolveTheme = (mode: ThemeMode, systemTheme: ResolvedTheme): ResolvedTheme => {
  return mode === "system" ? systemTheme : mode;
};

const applyDocumentTheme = (resolved: ResolvedTheme) => {
  const root = document.documentElement;
  root.dataset.theme = resolved;
  root.style.colorScheme = resolved;
};

// 模块加载时先同步一次主题属性，保证首屏样式表命中对应配色
applyDocumentTheme(resolveTheme(readStoredMode(), getSystemTheme()));

// 浅色主题：与原 main.tsx 保持一致，确保浅色模式视觉零变化
const lightThemeConfig: ThemeConfig = {
  token: {
    colorPrimary: "#0071e3",
    colorInfo: "#0071e3",
    colorSuccess: "#34c759",
    colorWarning: "#ff9500",
    colorError: "#ff3b30",
    colorText: "#1d1d1f",
    colorTextSecondary: "#6e6e73",
    colorBgLayout: "transparent",
    colorBgContainer: "rgba(255,255,255,0.5)",
    colorBgElevated: "rgba(255,255,255,0.88)",
    borderRadius: 12,
    fontSize: 13.5,
    fontFamily: FONT_FAMILY,
  },
  components: {
    Button: {
      fontWeight: 500,
      primaryShadow: "none",
      defaultShadow: "none",
      dangerShadow: "none",
    },
    Card: {
      borderRadiusLG: 22,
      headerBg: "transparent",
      headerFontSize: 14.5,
    },
    Table: {
      headerBg: "rgba(255,255,255,0.32)",
      headerColor: "#52525b",
      rowHoverBg: "rgba(255,255,255,0.46)",
      borderColor: "rgba(90,100,140,0.08)",
    },
    Modal: {
      contentBg: "rgba(255,255,255,0.86)",
      headerBg: "transparent",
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
      colorBgElevated: "rgba(247,249,255,0.86)",
    },
  },
};

// 深色主题：darkAlgorithm 派生组件状态色，再覆盖液态玻璃暗色基底与文字对比度
const darkThemeConfig: ThemeConfig = {
  algorithm: antdTheme.darkAlgorithm,
  token: {
    colorPrimary: "#0a84ff",
    colorInfo: "#0a84ff",
    colorLink: "#2b95ff",
    colorLinkHover: "#4da8ff",
    colorSuccess: "#30d158",
    colorWarning: "#ff9f0a",
    colorError: "#ff453a",
    colorText: "#f2f2f7",
    colorTextSecondary: "#b4b4c0",
    colorTextTertiary: "#9d9daa",
    colorBgLayout: "transparent",
    colorBgContainer: "rgba(38,42,58,0.72)",
    colorBgElevated: "rgba(38,42,56,0.94)",
    colorBorder: "rgba(255,255,255,0.16)",
    colorBorderSecondary: "rgba(255,255,255,0.1)",
    colorFillSecondary: "rgba(255,255,255,0.08)",
    colorFillTertiary: "rgba(255,255,255,0.06)",
    borderRadius: 12,
    fontSize: 13.5,
    fontFamily: FONT_FAMILY,
  },
  components: {
    Button: {
      fontWeight: 500,
      primaryShadow: "none",
      defaultShadow: "none",
      dangerShadow: "none",
    },
    Card: {
      borderRadiusLG: 22,
      headerBg: "transparent",
      headerFontSize: 14.5,
      colorBgContainer: "rgba(32,36,50,0.6)",
    },
    Table: {
      headerBg: "rgba(255,255,255,0.06)",
      headerColor: "#b4b4c0",
      rowHoverBg: "rgba(255,255,255,0.06)",
      borderColor: "rgba(255,255,255,0.09)",
    },
    Modal: {
      contentBg: "rgba(34,38,52,0.84)",
      headerBg: "transparent",
    },
    Tabs: {
      itemColor: "#b4b4c0",
      itemSelectedColor: "#4da8ff",
      itemHoverColor: "#4da8ff",
      inkBarColor: "#0a84ff",
    },
    Menu: {
      itemBg: "transparent",
      itemColor: "#d1d1d6",
      itemSelectedColor: "#4da8ff",
      itemHoverBg: "rgba(255,255,255,0.08)",
    },
    Drawer: {
      colorBgElevated: "rgba(32,36,50,0.86)",
    },
    Select: {
      optionSelectedBg: "rgba(10,132,255,0.22)",
      optionActiveBg: "rgba(255,255,255,0.09)",
    },
    Pagination: {
      itemBg: "rgba(255,255,255,0.06)",
      itemActiveBg: "rgba(10,132,255,0.2)",
    },
  },
};

export const ThemeProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [mode, setModeState] = useState<ThemeMode>(readStoredMode);
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(getSystemTheme);
  const userInteractedRef = useRef(false);

  useEffect(() => {
    const media = window.matchMedia(DARK_MEDIA_QUERY);
    const handleChange = (event: MediaQueryListEvent) => {
      setSystemTheme(event.matches ? "dark" : "light");
    };
    media.addEventListener("change", handleChange);
    return () => media.removeEventListener("change", handleChange);
  }, []);

  // 启动后以 SQLite 数据库中的主题设置为准，localStorage 仅作首屏防闪烁缓存
  useEffect(() => {
    let cancelled = false;
    api.getSettings()
      .then((settings) => {
        if (cancelled || userInteractedRef.current) {
          return;
        }
        const dbMode = isThemeMode(settings.themeMode) ? settings.themeMode : "dark";
        setModeState(dbMode);
        writeStoredMode(dbMode);
      })
      .catch((err) => {
        console.warn("读取数据库主题设置失败，暂使用本地缓存主题：", err);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const resolvedTheme = resolveTheme(mode, systemTheme);

  useEffect(() => {
    applyDocumentTheme(resolvedTheme);
  }, [resolvedTheme]);

  const setMode = (nextMode: ThemeMode) => {
    userInteractedRef.current = true;
    setModeState(nextMode);
    writeStoredMode(nextMode);
    api.saveThemeMode(nextMode).catch((err) => {
      console.warn("保存主题设置到数据库失败，已保留本地缓存：", err);
    });
  };

  const cycleMode = () => {
    if (mode === "light") {
      setMode("dark");
    } else if (mode === "dark") {
      setMode("system");
    } else {
      setMode("light");
    }
  };

  const contextValue = useMemo<ThemeContextValue>(
    () => ({ mode, resolvedTheme, setMode, cycleMode }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [mode, resolvedTheme],
  );

  const antdThemeConfig = resolvedTheme === "dark" ? darkThemeConfig : lightThemeConfig;

  return (
    <ThemeContext.Provider value={contextValue}>
      <ConfigProvider locale={zhCN} theme={antdThemeConfig}>
        {children}
      </ConfigProvider>
    </ThemeContext.Provider>
  );
};

export const useTheme = (): ThemeContextValue => {
  const context = useContext(ThemeContext);
  if (!context) {
    throw new Error("useTheme 必须在 ThemeProvider 内部使用");
  }
  return context;
};
