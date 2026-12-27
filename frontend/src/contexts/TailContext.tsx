// Author: zhangmengchao

import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import type { TailLogEvent, TailStatusEvent } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { EVT, onEvent } from "../api/events";
import type { LogLineView, TailSessionItem } from "../types";
import { genId } from "../utils/format";

interface TailContextValue {
  sessions: TailSessionItem[];
  activeSessionId: string | null;
  setActiveSessionId: (id: string | null) => void;
  createSession: () => string;
  startSession: (sessionId: string, opts: { serverId: string; serverName: string; command: string; title: string; logPathHint?: string }) => Promise<void>;
  createAndStart: (opts: { serverId: string; serverName: string; command: string; title: string; logPathHint?: string }) => string;
  stopSession: (sessionId: string) => Promise<void>;
  removeSession: (sessionId: string) => Promise<void>;
}

const TailContext = createContext<TailContextValue | null>(null);

const MAX_BUFFER_LINES = 8000;

export const TailProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [sessions, setSessions] = useState<TailSessionItem[]>([]);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);

  // 高频日志先写 ref 缓冲，定时批量合并到 React state（200ms 一次），避免每一行都重渲染整棵页面
  const buffersRef = useRef<Record<string, LogLineView[]>>({});
  const maxSeqRef = useRef<Record<string, number>>({});
  const dirtyIdsRef = useRef<Set<string>>(new Set());
  const sessionsRef = useRef<TailSessionItem[]>([]);
  sessionsRef.current = sessions;

  useEffect(() => {
    const timer = setInterval(() => {
      const dirty = dirtyIdsRef.current;
      if (dirty.size === 0) return;
      dirtyIdsRef.current = new Set();

      setSessions((prev) =>
        prev.map((s) => {
          if (!dirty.has(s.sessionId)) return s;
          const buf = buffersRef.current[s.sessionId] || [];
          const trimmed = buf.length > MAX_BUFFER_LINES ? buf.slice(buf.length - MAX_BUFFER_LINES) : buf;
          return { ...s, lines: [...trimmed], maxSeq: maxSeqRef.current[s.sessionId] || 0 };
        })
      );
    }, 200);

    const offLog = onEvent<TailLogEvent>(EVT.tailLog, (ev) => {
      if (!ev || !ev.sessionId) return;
      const lastSeq = maxSeqRef.current[ev.sessionId] || 0;
      if (ev.seq && ev.seq <= lastSeq) return;
      maxSeqRef.current[ev.sessionId] = Math.max(lastSeq, ev.seq || 0);

      if (!buffersRef.current[ev.sessionId]) buffersRef.current[ev.sessionId] = [];
      buffersRef.current[ev.sessionId].push({
        seq: ev.seq,
        time: ev.time,
        stepId: "",
        stepIndex: -1,
        stream: "tail",
        line: ev.line,
      });
      dirtyIdsRef.current.add(ev.sessionId);
    });

    const offStatus = onEvent<TailStatusEvent>(EVT.tailStatus, (ev) => {
      if (!ev || !ev.sessionId) return;
      // 仅当会话仍在列表里时更新状态（已被用户关闭的会话不再复活）
      if (!sessionsRef.current.some((s) => s.sessionId === ev.sessionId)) return;
      setSessions((prev) =>
        prev.map((s) =>
          s.sessionId === ev.sessionId ? { ...s, running: ev.running, statusMsg: ev.message } : s
        )
      );
    });

    return () => {
      clearInterval(timer);
      offLog();
      offStatus();
    };
  }, []);

  const createSession = useCallback((): string => {
    const sessionId = genId();
    const item: TailSessionItem = {
      sessionId,
      title: "新日志追踪",
      serverId: "",
      serverName: "",
      command: "",
      running: false,
      statusMsg: "未启动",
      started: false,
      lines: [],
      maxSeq: 0,
    };
    buffersRef.current[sessionId] = [];
    maxSeqRef.current[sessionId] = 0;
    setSessions((prev) => [...prev, item]);
    setActiveSessionId(sessionId);
    return sessionId;
  }, []);

  const startSession = useCallback(async (
    sessionId: string,
    opts: { serverId: string; serverName: string; command: string; title: string; logPathHint?: string }
  ) => {
    buffersRef.current[sessionId] = [];
    maxSeqRef.current[sessionId] = 0;
    dirtyIdsRef.current.delete(sessionId);

    setSessions((prev) =>
      prev.map((s) =>
        s.sessionId === sessionId
          ? {
              ...s,
              serverId: opts.serverId,
              serverName: opts.serverName,
              command: opts.command,
              title: opts.title || opts.serverName,
              running: true,
              statusMsg: "正在连接...",
              started: true,
              lines: [],
              maxSeq: 0,
            }
          : s
      )
    );
    if (opts.logPathHint) {
      void api.rememberLogPath(opts.logPathHint);
    }
    try {
      await api.startTail(opts.serverId, sessionId, opts.command);
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setSessions((prev) =>
        prev.map((s) => (s.sessionId === sessionId ? { ...s, running: false, statusMsg: msg } : s))
      );
      throw e;
    }
  }, []);

  const createAndStart = useCallback((opts: { serverId: string; serverName: string; command: string; title: string; logPathHint?: string }) => {
    const sessionId = createSession();
    void startSession(sessionId, opts).catch(() => {});
    return sessionId;
  }, [createSession, startSession]);

  const stopSession = useCallback(async (sessionId: string) => {
    await api.stopTail(sessionId);
    setSessions((prev) =>
      prev.map((s) => (s.sessionId === sessionId ? { ...s, running: false, statusMsg: "已停止追踪" } : s))
    );
  }, []);

  const removeSession = useCallback(async (sessionId: string) => {
    try {
      await api.stopTail(sessionId);
    } catch {
      // 忽略已断开情况
    }
    delete buffersRef.current[sessionId];
    delete maxSeqRef.current[sessionId];
    dirtyIdsRef.current.delete(sessionId);

    const remaining = sessionsRef.current.filter((s) => s.sessionId !== sessionId);
    setSessions(remaining);
    setActiveSessionId((cur) => {
      if (cur !== sessionId) return cur;
      return remaining.length > 0 ? remaining[remaining.length - 1].sessionId : null;
    });
  }, []);

  return (
    <TailContext.Provider
      value={{
        sessions,
        activeSessionId,
        setActiveSessionId,
        createSession,
        startSession,
        createAndStart,
        stopSession,
        removeSession,
      }}
    >
      {children}
    </TailContext.Provider>
  );
};

export function useTailContext(): TailContextValue {
  const ctx = useContext(TailContext);
  if (!ctx) throw new Error("useTailContext must be used inside TailProvider");
  return ctx;
}
