// Author: zhangmengchao

import React, { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Checkbox, Input, Space, Switch, Tooltip } from "antd";
import { ArrowDownOutlined, ClearOutlined, CopyOutlined, SearchOutlined } from "@ant-design/icons";
import type { LogLineView } from "../types";

interface LogConsoleProps {
  lines?: LogLineView[];
  text?: string;
  height?: number | string;
  showToolbar?: boolean;
  stepFilter?: number | null;
  maxVisible?: number;
}

const MAX_STATIC_PARSE = 20000;

export const LogConsole: React.FC<LogConsoleProps> = ({
  lines,
  text,
  height = 480,
  showToolbar = true,
  stepFilter = null,
  maxVisible = 1500,
}) => {
  const { message } = App.useApp();
  const [keyword, setKeyword] = useState("");
  const [onlyError, setOnlyError] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const [wrap, setWrap] = useState(false);
  const [showJump, setShowJump] = useState(false);
  const [clearedSeq, setClearedSeq] = useState(0);
  const [clearedTextLen, setClearedTextLen] = useState(0);

  const bodyRef = useRef<HTMLDivElement | null>(null);
  const stickRef = useRef(true);

  const staticLines = useMemo<LogLineView[] | null>(() => {
    if (text === undefined) return null;
    const sliced = text.length > clearedTextLen ? text.slice(clearedTextLen) : text;
    const parts = sliced.replace(/\n$/, "").split("\n").filter((s) => s.length > 0);
    const limited = parts.length > MAX_STATIC_PARSE ? parts.slice(parts.length - MAX_STATIC_PARSE) : parts;
    return limited.map((line, i) => {
      let time = "";
      let content = line;
      if (line.length > 11 && line[0] === "[" && line[9] === "]") {
        time = line.slice(1, 9);
        content = line.slice(11);
      }
      let stream = "stdout";
      if (content.includes("失败") && content.startsWith("══")) stream = "system";
      else if (content.includes("──")) stream = "system";
      return { seq: i + 1, time, stepId: "", stepIndex: -1, stream, line: content };
    });
  }, [text, clearedTextLen]);

  const sourceLines = useDeferredValue(staticLines ?? lines ?? []);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    const minSeq = staticLines ? 0 : clearedSeq;
    const out: LogLineView[] = [];
    for (let i = 0; i < sourceLines.length; i++) {
      const l = sourceLines[i];
      if (l.seq <= minSeq && !staticLines) continue;
      if (stepFilter !== null && stepFilter !== undefined && l.stepIndex !== stepFilter) continue;
      if (onlyError && l.stream !== "stderr") continue;
      if (kw && !l.line.toLowerCase().includes(kw)) continue;
      out.push(l);
    }
    if (out.length > maxVisible) {
      return out.slice(out.length - maxVisible);
    }
    return out;
  }, [sourceLines, keyword, onlyError, stepFilter, clearedSeq, staticLines, maxVisible]);

  useEffect(() => {
    stickRef.current = true;
    setClearedSeq(0);
    setClearedTextLen(0);
  }, [text === undefined ? "stream" : "static"]);

  useEffect(() => {
    if (autoScroll && stickRef.current && bodyRef.current) {
      bodyRef.current.scrollTop = bodyRef.current.scrollHeight;
    }
  }, [filtered, autoScroll]);

  const handleScroll = () => {
    const el = bodyRef.current;
    if (!el) return;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    stickRef.current = atBottom;
    setShowJump(!atBottom);
  };

  const handleClear = () => {
    if (staticLines) {
      setClearedTextLen(text?.length || 0);
    } else {
      const maxSeq = lines && lines.length > 0 ? lines[lines.length - 1].seq : 0;
      setClearedSeq(maxSeq);
    }
    stickRef.current = true;
  };

  const handleCopy = async () => {
    const content = filtered.map((l) => (l.time ? `[${l.time}] ` : "") + l.line).join("\n");
    try {
      await navigator.clipboard.writeText(content);
      message.success(`已复制 ${filtered.length} 行日志到剪贴板`);
    } catch {
      message.warning("复制失败，请检查系统剪贴板权限");
    }
  };

  return (
    <div className="log-console-wrap" style={{ height, width: "100%" }}>
      {showToolbar && (
        <div className="log-console-toolbar">
          <Input
            size="small"
            allowClear
            prefix={<SearchOutlined style={{ color: "#8b949e" }} />}
            placeholder="过滤日志关键字..."
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            style={{ width: 200, background: "#0d1117", borderColor: "#30363d", color: "#e6edf3" }}
          />
          <Checkbox
            checked={onlyError}
            onChange={(e) => setOnlyError(e.target.checked)}
            style={{ color: "#c9d1d9", fontSize: 12 }}
          >
            只看错误
          </Checkbox>
          <span style={{ fontSize: 12, color: "#c9d1d9", display: "inline-flex", alignItems: "center", gap: 5 }}>
            自动滚动 <Switch size="small" checked={autoScroll} onChange={setAutoScroll} />
          </span>
          <span style={{ fontSize: 12, color: "#c9d1d9", display: "inline-flex", alignItems: "center", gap: 5 }}>
            自动换行 <Switch size="small" checked={wrap} onChange={setWrap} />
          </span>
          <Space style={{ marginLeft: "auto" }} size={6}>
            <span style={{ fontSize: 11.5, color: "#8b949e", marginRight: 4 }}>{filtered.length} 行</span>
            <Tooltip title="复制当前显示日志">
              <Button size="small" type="text" icon={<CopyOutlined style={{ color: "#c9d1d9" }} />} onClick={handleCopy} />
            </Tooltip>
            <Tooltip title="清屏（仅清空当前视图，不影响已保存日志）">
              <Button size="small" type="text" icon={<ClearOutlined style={{ color: "#c9d1d9" }} />} onClick={handleClear} />
            </Tooltip>
          </Space>
        </div>
      )}
      <div style={{ position: "relative", flex: 1, minHeight: 0, display: "flex", overflow: "hidden" }}>
        <div className="log-console-body" ref={bodyRef} onScroll={handleScroll} style={{ flex: 1 }}>
          {filtered.length === 0 ? (
            <div style={{ color: "#6e7681", textAlign: "center", marginTop: 40 }}>暂无日志输出</div>
          ) : (
            filtered.map((l, idx) => (
              <div key={`${l.seq}-${idx}`} className={`log-line ${wrap ? "log-line-wrap" : ""}`}>
                {l.time && <span className="log-time">{l.time}</span>}
                {l.stream === "tail" && (
                  <span className="log-stream-tag" style={{ background: "rgba(16,185,129,0.18)", color: "#34d399" }}>LOG</span>
                )}
                <span className={`log-text-${l.stream}`} style={{ flex: 1 }}>
                  {l.stream !== "system" && l.stream !== "stderr" && l.stream !== "tail" ? l.line : l.stream === "system" ? l.line : l.line}
                </span>
              </div>
            ))
          )}
        </div>
        {showJump && (
          <button
            type="button"
            className="scroll-bottom-btn"
            onClick={() => {
              stickRef.current = true;
              setShowJump(false);
              if (bodyRef.current) bodyRef.current.scrollTop = bodyRef.current.scrollHeight;
            }}
          >
            <ArrowDownOutlined /> 回到底部
          </button>
        )}
      </div>
    </div>
  );
};
