// Author: zhangmengchao

import {
  DeployService,
  DialogService,
  LogTailService,
  ProjectService,
  ServerService,
  SettingService,
} from "../../bindings/local-deploy/internal/service";
import type {
  AppSettings,
  AnalyzeResult,
  DataInfo,
  DeployRecordDetail,
  DeployRecordDTO,
  HistoryFilter,
  ImportResult,
  PresetInfo,
  PresetInput,
  ProjectDTO,
  ProjectInput,
  RemoteDirListing,
  ServerDTO,
  ServerInput,
  Step,
  TaskLogsSnapshot,
  TaskSummary,
  TestConnResult,
} from "../../bindings/local-deploy/internal/model";

export function extractError(e: unknown): Error {
  if (e instanceof Error) return e;
  if (typeof e === "string") return new Error(e);
  if (e && typeof e === "object") {
    const obj = e as Record<string, unknown>;
    if (typeof obj.message === "string" && obj.message) return new Error(obj.message);
    if (typeof obj.error === "string" && obj.error) return new Error(obj.error);
  }
  return new Error(String(e));
}

async function run<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    throw extractError(e);
  }
}

export const api = {
  // 对话框
  pickDirectory: (title: string, defaultDir = "") =>
    run(() => DialogService.PickDirectory(title, defaultDir)),
  pickFiles: (title: string, defaultDir = "", filterName = "", filterPattern = "") =>
    run(() => DialogService.PickFiles(title, defaultDir, filterName, filterPattern)).then((r) => r ?? []),
  openDataDir: () => run(() => DialogService.OpenDataDir()),

  // 服务器
  listServers: (): Promise<ServerDTO[]> =>
    run(() => ServerService.ListServers()).then((r) => r ?? []),
  saveServer: (input: ServerInput): Promise<ServerDTO> =>
    run(() => ServerService.SaveServer(input)).then((r) => {
      if (!r) throw new Error("保存服务器失败");
      return r;
    }),
  deleteServer: (id: string) => run(() => ServerService.DeleteServer(id)),
  testServerConnection: (input: ServerInput): Promise<TestConnResult> =>
    run(() => ServerService.TestServerConnection(input)).then((r) => r ?? { success: false, message: "无返回结果", latencyMs: 0, osInfo: "", currentUser: "", sftpOk: false }),
  listRemoteDir: (serverID: string, path: string): Promise<RemoteDirListing> =>
    run(() => ServerService.ListRemoteDir(serverID, path)).then((r) => r ?? { path, entries: [] }),
  createRemoteDir: (serverID: string, path: string) =>
    run(() => ServerService.CreateRemoteDir(serverID, path)),

  // 项目
  listProjects: (): Promise<ProjectDTO[]> =>
    run(() => ProjectService.ListProjects()).then((r) => r ?? []),
  getProject: (id: string): Promise<ProjectDTO> =>
    run(() => ProjectService.GetProject(id)).then((r) => {
      if (!r) throw new Error("项目不存在");
      return r;
    }),
  saveProject: (input: ProjectInput): Promise<ProjectDTO> =>
    run(() => ProjectService.SaveProject(input)).then((r) => {
      if (!r) throw new Error("保存项目失败");
      return r;
    }),
  deleteProject: (id: string) => run(() => ProjectService.DeleteProject(id)),
  duplicateProject: (id: string): Promise<ProjectDTO> =>
    run(() => ProjectService.DuplicateProject(id)).then((r) => {
      if (!r) throw new Error("复制项目失败");
      return r;
    }),
  analyzeLocalDir: (dir: string): Promise<AnalyzeResult> =>
    run(() => ProjectService.AnalyzeLocalDir(dir)).then((r) => r ?? {
      exists: false, detectedType: "", suggestedName: "", packageScripts: [], defaultArtifact: "",
      hasDist: false, hasRootIndexHTML: false, hasRequirements: false, hintMessage: "",
    }),
  getPresets: (): Promise<PresetInfo[]> =>
    run(() => ProjectService.GetPresets()).then((r) => r ?? []),
  buildPresetSteps: (projectType: string, presetInput: PresetInput): Promise<Step[]> =>
    run(() => ProjectService.BuildPresetSteps(projectType, presetInput)).then((r) => r ?? []),

  // 部署
  startDeploy: (projectID: string, skipBuild: boolean): Promise<string> =>
    run(() => DeployService.StartDeploy(projectID, skipBuild)),
  batchDeploy: (projectIDs: string[], stopOnError: boolean): Promise<string> =>
    run(() => DeployService.BatchDeploy(projectIDs, stopOnError)),
  cancelTask: (taskID: string) => run(() => DeployService.CancelTask(taskID)),
  cancelBatch: (batchID: string) => run(() => DeployService.CancelBatch(batchID)),
  stopCurrentTail: (taskID: string) => run(() => DeployService.StopCurrentTail(taskID)),
  listRunningTasks: (): Promise<TaskSummary[]> =>
    run(() => DeployService.ListRunningTasks()).then((r) => r ?? []),
  getTaskLogs: (taskID: string): Promise<TaskLogsSnapshot> =>
    run(() => DeployService.GetTaskLogs(taskID)).then((r) => r ?? { taskId: taskID, status: "", logs: [], lastSeq: 0, errorMessage: "", steps: [] }),
  listHistory: (filter: Partial<HistoryFilter>): Promise<DeployRecordDTO[]> => {
    const full: HistoryFilter = {
      projectId: filter.projectId ?? "",
      status: filter.status ?? "",
      keyword: filter.keyword ?? "",
      limit: filter.limit ?? 100,
      offset: filter.offset ?? 0,
    };
    return run(() => DeployService.ListHistory(full)).then((r) => r ?? []);
  },
  getHistoryDetail: (id: string): Promise<DeployRecordDetail> =>
    run(() => DeployService.GetHistoryDetail(id)).then((r) => {
      if (!r) throw new Error("部署记录不存在");
      return r;
    }),
  rollback: (recordID: string): Promise<string> => run(() => DeployService.Rollback(recordID)),
  exportTaskLog: (recordID: string): Promise<string> => run(() => DeployService.ExportTaskLog(recordID)),

  // 远程日志会话
  startTail: (serverID: string, sessionID: string, command: string) =>
    run(() => LogTailService.StartTail(serverID, sessionID, command)),
  stopTail: (sessionID: string) => run(() => LogTailService.StopTail(sessionID)),

  // 设置
  getSettings: (): Promise<AppSettings> =>
    run(() => SettingService.GetSettings()).then((r) => r ?? {
      mvnArgs: "-DskipTests", defaultTailDurationSec: 60, maxLogLines: 10000, defaultKeepBackups: 5, recentLogPaths: [], themeMode: "dark",
    }),
  saveSettings: (s: AppSettings) => run(() => SettingService.SaveSettings(s)),
  saveThemeMode: (themeMode: string) => run(() => SettingService.SetThemeMode(themeMode)),
  rememberLogPath: (p: string) => run(() => SettingService.RememberLogPath(p)),
  getDataInfo: (): Promise<DataInfo> =>
    run(() => SettingService.GetDataInfo()).then((r) => r ?? { dbPath: "", dataDir: "", version: "1.0.0" }),
  changeDataDir: (newDir: string): Promise<DataInfo> =>
    run(() => SettingService.ChangeDataDir(newDir)).then((r) => {
      if (!r) throw new Error("更改数据目录失败");
      return r;
    }),
  restartApp: () => run(() => SettingService.RestartApp()),
  exportConfig: (includePasswords: boolean) => run(() => SettingService.ExportConfig(includePasswords)),
  importConfig: (): Promise<ImportResult | null> => run(() => SettingService.ImportConfig()),
};
