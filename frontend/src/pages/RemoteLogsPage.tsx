// Author: zhangmengchao

import React, { useEffect, useMemo, useState } from "react";
import {
  Alert,
  App,
  Button,
  Card,
  Form,
  Input,
  Radio,
  Select,
  Space,
  Tag,
  Tooltip,
} from "antd";
import {
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
  SignalFilled,
  WarningOutlined,
} from "@ant-design/icons";
import { Tabs } from "antd";
import { useSearchParams } from "react-router-dom";
import type { ServerDTO } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { useTailContext } from "../contexts/TailContext";
import type { TailSessionItem } from "../types";
import { LogConsole } from "../components/LogConsole";
import { RemoteDirPickerModal } from "../components/RemoteDirPickerModal";
import { HelpTip } from "../components/HelpTip";

const TailSessionPanel: React.FC<{ session: TailSessionItem; servers: ServerDTO[]; recentLogPaths: string[] }> = React.memo(({ session, servers, recentLogPaths }) => {
  const { message } = App.useApp();
  const { startSession, stopSession } = useTailContext();

  const [mode, setMode] = useState<"tail" | "journal" | "custom">("tail");
  const [serverId, setServerId] = useState(session.serverId || servers[0]?.id || "");
  const [filePath, setFilePath] = useState("");
  const [linesNum, setLinesNum] = useState(200);
  const [serviceName, setServiceName] = useState("");
  const [customCmd, setCustomCmd] = useState("");
  const [pickerOpen, setPickerOpen] = useState(false);
  const [starting, setStarting] = useState(false);

  useEffect(() => {
    if (!serverId && servers.length > 0) setServerId(servers[0].id);
  }, [servers, serverId]);

  const builtCommand = useMemo(() => {
    if (mode === "tail") {
      const fp = filePath.trim().replace(/"/g, '\\"');
      return fp ? `tail -F -n ${linesNum} "${fp}"` : "";
    }
    if (mode === "journal") {
      const svc = serviceName.trim();
      return svc ? `journalctl -u ${svc} -f -n ${linesNum}` : "";
    }
    return customCmd.trim();
  }, [mode, filePath, linesNum, serviceName, customCmd]);

  const handleStart = async () => {
    if (!serverId) return message.warning("请先选择服务器");
    if (!builtCommand) return message.warning("请填写完整的日志文件路径或命令");
    const srv = servers.find((s) => s.id === serverId);
    const titleBase = mode === "journal" ? serviceName : filePath ? filePath.split("/").pop() || filePath : "自定义命令";
    setStarting(true);
    try {
      await startSession(session.sessionId, {
        serverId,
        serverName: srv?.name || "",
        command: builtCommand,
        title: `${srv?.name || ""} · ${titleBase}`,
        logPathHint: mode === "tail" ? filePath.trim() : undefined,
      });
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setStarting(false);
    }
  };

  if (!session.started) {
    return (
      <Card className="apple-card" style={{ borderRadius: 16, maxWidth: 860, margin: "8px auto" }} styles={{ body: { padding: 26 } }}>
        <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 20 }}>
          <h3 style={{ fontSize: 18, fontWeight: 700, margin: 0, letterSpacing: "-0.018em" }}>配置远程日志追踪</h3>
          <HelpTip title="支持同时打开多个标签，跨页面切换也不会中断追踪或丢失日志（退出软件时自动断开）。" />
        </div>

        {session.statusMsg && session.statusMsg !== "未启动" && (
          <Alert type="error" showIcon message={session.statusMsg} style={{ marginBottom: 16, borderRadius: 10 }} />
        )}

        <Form layout="vertical">
          <Form.Item label="选择服务器" required>
            <Select
              size="large"
              showSearch
              optionFilterProp="label"
              placeholder="选择要查看日志的服务器"
              value={serverId || undefined}
              onChange={setServerId}
              options={servers.map((s) => ({ value: s.id, label: `${s.name} (${s.username}@${s.host}:${s.port})` }))}
            />
          </Form.Item>
          <Form.Item label="追踪方式">
            <Radio.Group value={mode} onChange={(e) => setMode(e.target.value)} optionType="button" buttonStyle="solid">
              <Radio.Button value="tail">tail -F 文件</Radio.Button>
              <Radio.Button value="journal">journalctl -u 服务</Radio.Button>
              <Radio.Button value="custom">自定义命令</Radio.Button>
            </Radio.Group>
          </Form.Item>

          {mode === "tail" && (
            <>
              <Form.Item label="日志文件路径" tooltip="填写日志文件或目录的绝对路径" required>
                <Space.Compact style={{ width: "100%" }}>
                  <Input size="large" value={filePath} onChange={(e) => setFilePath(e.target.value)} placeholder="如 /opt/app/logs/app.log 或 /var/log/nginx/access.log" />
                  <Button size="large" icon={<SearchOutlined />} onClick={() => {
                    if (!serverId) return message.warning("请先选择服务器");
                    setPickerOpen(true);
                  }}>浏览服务器</Button>
                </Space.Compact>
                {recentLogPaths.length > 0 && (
                  <div style={{ marginTop: 8 }}>
                    <span style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginRight: 6 }}>最近使用：</span>
                    {recentLogPaths.slice(0, 5).map((p) => (
                      <Tag key={p} style={{ cursor: "pointer", borderRadius: 6, marginBottom: 4 }} onClick={() => setFilePath(p)}>{p}</Tag>
                    ))}
                  </div>
                )}
              </Form.Item>
            </>
          )}

          {mode === "journal" && (
            <Form.Item label="systemd 服务名称" required>
              <Input size="large" value={serviceName} onChange={(e) => setServiceName(e.target.value)} placeholder="如 myapp.service（不带 .service 后缀也可以）" />
            </Form.Item>
          )}

          {mode === "custom" && (
            <Form.Item label="自定义追踪命令" required>
              <Input size="large" value={customCmd} onChange={(e) => setCustomCmd(e.target.value)} placeholder="例如：tail -F /var/log/syslog" style={{ fontFamily: "var(--mono-font)" }} />
            </Form.Item>
          )}

          {mode !== "custom" && (
            <Form.Item label="初始显示行数" tooltip="对应命令的 -n 参数，即先显示末尾多少行">
              <Select value={linesNum} onChange={setLinesNum} style={{ width: 200 }} options={[50, 100, 200, 500, 1000].map((n) => ({ value: n, label: `${n} 行` }))} />
            </Form.Item>
          )}

          <div style={{ background: "var(--lg-inset-bg)", border: "1px solid var(--apple-inset-border)", borderRadius: 12, padding: "10px 14px", marginBottom: 18, fontFamily: "var(--mono-font)", fontSize: 12.5, color: builtCommand ? "var(--apple-text)" : "var(--apple-text-tertiary)" }}>
            将执行：{builtCommand || "（请填写完整路径/服务名）"}
          </div>

          <Button type="primary" size="large" icon={<PlayCircleOutlined />} loading={starting} onClick={() => void handleStart()}>
            开始追踪
          </Button>
        </Form>

        <RemoteDirPickerModal
          open={pickerOpen}
          serverId={serverId}
          mode="file"
          initialPath={filePath}
          onCancel={() => setPickerOpen(false)}
          onSelect={(p) => {
            setFilePath(p);
            setPickerOpen(false);
          }}
        />
      </Card>
    );
  }

  const isJournalOrSudo = session.command.includes("sudo ");

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 12, height: "calc(100vh - 200px)", minHeight: 420 }}>
      <div style={{ background: "var(--apple-glass-strip-bg)", backdropFilter: "blur(20px) saturate(180%)", borderRadius: 20, border: "1px solid var(--apple-glass-strip-border)", boxShadow: "var(--apple-glass-strip-shadow)", padding: "10px 16px", display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 10 }}>
        <Space size={12} wrap>
          <span style={{ display: "inline-flex", alignItems: "center", gap: 7, fontSize: 13, fontWeight: 600 }}>
            <span
              className={`status-dot ${session.running ? "status-dot-pulse" : ""}`}
              style={{ background: session.running ? "#34c759" : session.statusMsg.includes("断开") || session.statusMsg.includes("失败") ? "#ff9500" : "var(--apple-text-tertiary)" }}
            />
            {session.statusMsg || (session.running ? "实时追踪中" : "已停止")}
          </span>
          {session.serverName && <Tag style={{ borderRadius: 6 }}>{session.serverName}</Tag>}
          <Tooltip title={session.command}>
            <span className="mono-text" style={{ color: "var(--apple-text-secondary)", maxWidth: 360 }}>{session.command}</span>
          </Tooltip>
          {isJournalOrSudo && (
            <Tooltip title="sudo 交互密码可能需先配置免密">
              <WarningOutlined style={{ color: "#ff9500" }} />
            </Tooltip>
          )}
        </Space>
        <Space size={6}>
          {session.running ? (
            <Button size="small" danger icon={<PauseCircleOutlined />} onClick={() => void stopSession(session.sessionId)}>停止追踪</Button>
          ) : (
            <Button size="small" type="primary" icon={<ReloadOutlined />} loading={starting} onClick={() => void handleStart()}>重新开始 / 重连</Button>
          )}
        </Space>
      </div>
      {!session.running && session.statusMsg && (session.statusMsg.includes("断开") || session.statusMsg.includes("失败")) && (
        <Alert type="warning" showIcon message="远程日志流已中断" description={session.statusMsg} style={{ borderRadius: 10, padding: "6px 14px" }} />
      )}
      <div style={{ flex: 1, minHeight: 0 }}>
        <LogConsole lines={session.lines} height="100%" />
      </div>
    </div>
  );
});
TailSessionPanel.displayName = "TailSessionPanel";

export const RemoteLogsPage: React.FC = () => {
  const { sessions, activeSessionId, setActiveSessionId, createSession, createAndStart, removeSession } = useTailContext();
  const [servers, setServers] = useState<ServerDTO[]>([]);
  const [recentLogPaths, setRecentLogPaths] = useState<string[]>([]);
  const [searchParams, setSearchParams] = useSearchParams();
  const queryHandled = React.useRef(false);

  useEffect(() => {
    void api.listServers().then(setServers).catch(() => {});
    void api.getSettings().then((s) => setRecentLogPaths(s.recentLogPaths || [])).catch(() => {});
  }, []);

  // 处理外部跳转（如项目卡片“查看该项目远程日志”）自动打开一个 tail 会话
  useEffect(() => {
    if (queryHandled.current || servers.length === 0) return;
    const serverId = searchParams.get("serverId");
    const logFile = searchParams.get("logFile");
    const title = searchParams.get("title");
    if (serverId && logFile) {
      queryHandled.current = true;
      const srv = servers.find((s) => s.id === serverId);
      const sid = createAndStart({
        serverId,
        serverName: srv?.name || "",
        command: `tail -F -n 200 "${logFile}"`,
        title: title ? `${title}` : logFile.split("/").pop() || "日志",
        logPathHint: logFile,
      });
      setActiveSessionId(sid);
      setSearchParams({}, { replace: true });
    }
  }, [servers, searchParams, createAndStart, setActiveSessionId, setSearchParams]);

  // 首次进入且无会话时自动新建一个配置 Tab
  useEffect(() => {
    if (sessions.length === 0 && !searchParams.get("serverId")) {
      createSession();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const items = sessions.map((s) => ({
    key: s.sessionId,
    label: (
      <span style={{ display: "inline-flex", alignItems: "center", gap: 6, maxWidth: 220 }}>
        <SignalFilled style={{ fontSize: 12, color: s.running ? "#34c759" : "var(--apple-text-muted)" }} />
        <span className="ellipsis-block">{s.title}</span>
      </span>
    ),
    children: <TailSessionPanel session={s} servers={servers} recentLogPaths={recentLogPaths} />,
  }));

  return (
    <div className="page-wrap">
      <div className="page-header" style={{ marginBottom: 12 }}>
        <div className="page-title-row">
          <h1 className="page-title">远程日志</h1>
          <HelpTip title="多标签同时 tail 多台服务器或不同日志文件；切换左侧菜单再回来，追踪不会中断、日志不丢失。退出软件时自动断开。" />
        </div>
      </div>

      <Tabs
        type="editable-card"
        activeKey={activeSessionId || undefined}
        onChange={(k) => setActiveSessionId(k)}
        onEdit={(key, action) => {
          if (action === "add") {
            createSession();
          } else {
            void removeSession(String(key));
          }
        }}
        items={items}
      />
    </div>
  );
};
