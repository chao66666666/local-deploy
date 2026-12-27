// Author: zhangmengchao

import { Events } from "@wailsio/runtime";

export const EVT = {
  log: "deploy:log",
  step: "deploy:step",
  progress: "deploy:progress",
  status: "deploy:status",
  batch: "batch:status",
  tailLog: "tail:log",
  tailStatus: "tail:status",
} as const;

// 订阅 Wails 事件并返回稳定的清理函数
export function onEvent<T>(eventName: string, handler: (data: T) => void): () => void {
  const cleanup: any = Events.On(eventName, (ev: any) => {
    const payload = ev && typeof ev === "object" && "data" in ev ? ev.data : ev;
    handler(payload as T);
  });
  return () => {
    try {
      if (typeof cleanup === "function") {
        cleanup();
      } else if (cleanup && typeof cleanup.unsubscribe === "function") {
        cleanup.unsubscribe();
      }
    } catch {
      // 忽略注销异常
    }
  };
}
