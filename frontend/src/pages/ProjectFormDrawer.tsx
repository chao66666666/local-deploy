// Author: zhangmengchao

import React, { useEffect, useState } from "react";
import {
  App,
  Alert,
  AutoComplete,
  Button,
  Card,
  Col,
  Drawer,
  Input,
  Row,
  Select,
  Space,
  Switch,
  Tabs,
  Tooltip,
} from "antd";
import {
  CheckCircleFilled,
  FolderOpenOutlined,
  InfoCircleOutlined,
  PlusOutlined,
  RocketOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { PresetInput, ProjectDTO, ServerDTO, Step } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { PRESET_META } from "../utils/stepFactory";
import { StepFields } from "../components/StepFields";
import { StepEditor } from "../components/StepEditor";
import { RemoteDirPickerModal } from "../components/RemoteDirPickerModal";
import { ServerFormDrawer } from "../components/ServerFormDrawer";
import { HelpTip } from "../components/HelpTip";

interface ProjectFormDrawerProps {
  open: boolean;
  project?: ProjectDTO | null;
  initialPreset?: string;
  onClose: () => void;
  onSaved: (project: ProjectDTO) => void;
}

function defaultPresetInput(): PresetInput {
  return {
    localPath: "",
    targetDir: "",
    logFile: "",
    buildCommand: "",
    artifactPattern: "",
    remoteScript: "",
    tailDurationSec: 60,
    keepBackups: 5,
    useSudo: false,
  };
}

export const ProjectFormDrawer: React.FC<ProjectFormDrawerProps> = ({ open, project, initialPreset, onClose, onSaved }) => {
  const { message, modal } = App.useApp();
  const navigate = useNavigate();

  const [name, setName] = useState("");
  const [type, setType] = useState("springboot");
  const [tag, setTag] = useState("");
  const [localPath, setLocalPath] = useState("");
  const [serverId, setServerId] = useState("");
  const [targetDir, setTargetDir] = useState("");
  const [logFile, setLogFile] = useState("");
  const [autoGitPull, setAutoGitPull] = useState(false);
  const [steps, setSteps] = useState<Step[]>([]);

  const [servers, setServers] = useState<ServerDTO[]>([]);
  const [packageScripts, setPackageScripts] = useState<string[]>([]);
  const [hintMsg, setHintMsg] = useState("");
  const [analyzing, setAnalyzing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [activeTab, setActiveTab] = useState("simple");

  const [serverDrawerOpen, setServerDrawerOpen] = useState(false);
  const [remotePicker, setRemotePicker] = useState<{ open: boolean; mode: "dir" | "file"; field: "targetDir" | "logFile" }>({
    open: false,
    mode: "dir",
    field: "targetDir",
  });

  const refreshServers = async () => {
    try {
      setServers(await api.listServers());
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const generatePreset = async (projectType: string): Promise<Step[]> => {
    try {
      return await api.buildPresetSteps(projectType, defaultPresetInput());
    } catch (e) {
      message.error((e as Error).message);
      return [];
    }
  };

  useEffect(() => {
    if (!open) return;
    void refreshServers();
    setActiveTab("simple");
    setTag("");
    setHintMsg("");
    setPackageScripts([]);

    if (project) {
      setName(project.name);
      setType(project.type);
      setTag(project.tag);
      setLocalPath(project.localPath);
      setServerId(project.serverId);
      setTargetDir(project.targetDir);
      setLogFile(project.logFile);
      setAutoGitPull(!!project.autoGitPull);
      setSteps(JSON.parse(JSON.stringify(project.steps || [])));
      if (project.localPath) {
        void api.analyzeLocalDir(project.localPath).then((res) => {
          setPackageScripts(res.packageScripts || []);
          setHintMsg(res.hintMessage || "");
        }).catch(() => {});
      }
    } else {
      const t = initialPreset || "springboot";
      setName("");
      setType(t);
      setLocalPath("");
      setServerId("");
      setTargetDir("");
      setLogFile("");
      setAutoGitPull(false);
      void generatePreset(t).then(setSteps);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, project, initialPreset]);

  const analyzeDir = async (dir: string, promptTypeChange: boolean) => {
    if (!dir) return;
    setAnalyzing(true);
    try {
      const res = await api.analyzeLocalDir(dir);
      setPackageScripts(res.packageScripts || []);
      setHintMsg(res.hintMessage || "");

      // 自动填目录名（若名称为空）
      if (!name.trim() && res.suggestedName) {
        setName(res.suggestedName);
      }

      const scripts = res.packageScripts || [];
      if (res.detectedType === "web_dist" && scripts.length > 0) {
        const preferred = scripts[0];
        setSteps((prev) =>
          prev.map((s) => (s.type === "local_cmd" && s.local ? { ...s, local: { ...s.local, command: preferred } } : s))
        );
      }

      if (promptTypeChange && res.detectedType && res.detectedType !== type) {
        const detectedName = PRESET_META[res.detectedType]?.name || res.detectedType;
        modal.confirm({
          title: `检测到这是「${detectedName}」`,
          content: `是否自动切换为「${detectedName}」模板并生成对应的默认流水线？（取消则保留当前模板）`,
          okText: "切换并应用模板",
          cancelText: "保留当前模板",
          onOk: async () => {
            setType(res.detectedType);
            const newSteps = await generatePreset(res.detectedType);
            // 前端项目自动选中 package.json 主构建脚本
            if (res.detectedType === "web_dist" && scripts.length > 0) {
              const cmd = scripts[0];
              for (const s of newSteps) {
                if (s.type === "local_cmd" && s.local) s.local.command = cmd;
              }
            }
            setSteps(newSteps);
          },
        });
      }
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setAnalyzing(false);
    }
  };

  const handlePickLocalDir = async () => {
    try {
      const dir = await api.pickDirectory("选择本地项目目录", localPath);
      if (!dir) return;
      setLocalPath(dir);
      await analyzeDir(dir, true);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleChangeType = (nextType: string) => {
    if (nextType === type) return;
    if (steps.length === 0) {
      setType(nextType);
      void generatePreset(nextType).then(setSteps);
      return;
    }
    modal.confirm({
      title: "切换项目类型模板？",
      content: "切换后将按新类型的默认模板重新生成流水线步骤（原步骤会被替换）。",
      okText: "切换模板",
      cancelText: "取消",
      onOk: async () => {
        setType(nextType);
        const s = await generatePreset(nextType);
        setSteps(s);
      },
    });
  };

  // 按稳定语义 ID 优先定位模板步骤，找不到时按类型兜底
  const findStep = (presetId: string, fallbackType: string) => {
    let idx = steps.findIndex((s) => s.id === presetId);
    if (idx === -1) idx = steps.findIndex((s) => s.type === fallbackType);
    if (idx === -1) return { step: null as Step | null, index: -1 };
    return { step: steps[idx], index: idx };
  };

  const updateStepAt = (idx: number, next: Step) => {
    const copy = [...steps];
    copy[idx] = next;
    setSteps(copy);
  };

  const restoreStep = async (stepId: string, fallbackIndex: number) => {
    const presetSteps = await generatePreset(type);
    if (presetSteps.length === 0) return;
    let toAdd = presetSteps.find((s) => s.id === stepId);
    if (!toAdd) toAdd = presetSteps[Math.min(fallbackIndex, presetSteps.length - 1)];
    const copy: Step = JSON.parse(JSON.stringify(toAdd));
    // 放回合理的位置（追加到末尾或按 ID 位置）
    const targetPos = presetSteps.findIndex((s) => s.id === toAdd!.id);
    setSteps((prev) => {
      const next = [...prev];
      const insertAt = Math.min(Math.max(targetPos, 0), next.length);
      next.splice(insertAt, 0, copy);
      return next;
    });
    message.success(`已恢复步骤「${copy.name}」`);
  };

  const renderStepCard = (title: string, desc: string, presetId: string, fallbackType: string, fallbackIndex: number) => {
    const { step, index } = findStep(presetId, fallbackType);
    return (
      <Card
        key={presetId}
        size="small"
        className="apple-card"
        style={{ marginBottom: 14, borderRadius: 14 }}
        title={
          <Space size={6}>
            <span style={{ fontSize: 14, fontWeight: 600 }}>{title}</span>
            <HelpTip title={desc} />
          </Space>
        }
        extra={
          step ? (
            <Space size={8}>
              <span style={{ fontSize: 12, color: "var(--apple-text-secondary)" }}>启用此步骤</span>
              <Switch size="small" checked={step.enabled} onChange={(v) => updateStepAt(index, { ...step, enabled: v })} />
            </Space>
          ) : null
        }
      >
        {step ? (
          <div>
            {!step.enabled && (
              <Alert type="warning" showIcon message="该步骤当前已关闭，部署时会自动跳过；上方开关可重新开启。" style={{ marginBottom: 12, borderRadius: 10, padding: "5px 12px" }} />
            )}
            <StepFields step={step} onChange={(next) => updateStepAt(index, next)} packageScripts={packageScripts} defaultServerId={serverId} />
          </div>
        ) : (
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "6px 0" }}>
            <span style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13, color: "var(--apple-text-tertiary)" }}>
              <span>流水线中暂未包含此步骤</span>
              <HelpTip title="可在「流水线编排」中查看当前步骤，或点击右侧按钮恢复此步骤" />
            </span>
            <Button size="small" type="primary" ghost onClick={() => void restoreStep(presetId, fallbackIndex)}>恢复此步骤</Button>
          </div>
        )}
      </Card>
    );
  };

  const renderSimpleTab = () => {
    if (type === "custom") {
      return (
        <div>
          <div style={{ display: "flex", alignItems: "center", gap: 6, marginBottom: 12, fontSize: 13, fontWeight: 600 }}>
            <span>自定义流水线步骤</span>
            <HelpTip title="自定义项目建议直接在「流水线编排」中增删步骤" />
          </div>
          <StepEditor steps={steps} onChange={setSteps} packageScripts={packageScripts} onResetByPreset={undefined} />
        </div>
      );
    }

    const packageTip = type === "python"
      ? "选择要上传的文件、目录，自动排除干扰项。Python 默认采用「合并覆盖 + 备份原文件」（不清空目录），保护线上 venv/.venv 虚拟环境；若只想发布部分文件，可在「打包项 items」中添加。"
      : "选择要上传哪些文件、目录，自动排除干扰项";
    const remoteScriptTip = type === "springboot"
      ? "执行服务器上的重启/部署脚本。若服务器已有现成的 restart.sh，可将脚本内容改为 sh /path/to/restart.sh。"
      : type === "web_html"
        ? "如 nginx -s reload，可保持关闭"
        : "执行服务器上的重启/部署脚本";

    return (
      <div>
        {renderStepCard("① 本地打包构建", "在本地电脑执行编译/构建命令", "preset-local-build", "local_cmd", 0)}
        {renderStepCard("② 收集与打包产物", packageTip, "preset-package", "package", 1)}
        {renderStepCard("③ 上传并安全落位到服务器", "自动备份、原子替换或远端解压", "preset-upload", "upload", 2)}
        {renderStepCard(type === "web_html" ? "④ 执行部署后命令（可选）" : "④ 执行远程脚本 / 重启命令", remoteScriptTip, "preset-remote-script", "remote_cmd", 3)}
        {(type === "springboot" || type === "python") &&
          renderStepCard("⑤ 观察启动/运行日志", "部署后自动 tail 日志，确认应用正常启动", "preset-tail", "tail_log", 4)}
      </div>
    );
  };

  const handleSave = async (deployAfter: boolean) => {
    if (!name.trim()) return message.warning("请填写项目名称");
    if (!localPath.trim()) return message.warning("请选择本地项目目录");
    if (!serverId) return message.warning("请选择目标服务器");
    if (!targetDir.trim().startsWith("/")) return message.warning("远程目标目录必须是以 / 开头的绝对路径");

    setSaving(true);
    try {
      const saved = await api.saveProject({
        id: project?.id ?? "",
        name: name.trim(),
        type,
        tag: tag.trim(),
        localPath: localPath.trim(),
        serverId,
        targetDir: targetDir.trim(),
        logFile: logFile.trim(),
        autoGitPull,
        steps,
        sortOrder: project?.sortOrder ?? 0,
      });
      onSaved(saved);

      if (deployAfter) {
        try {
          const taskId = await api.startDeploy(saved.id, false);
          onClose();
          navigate(`/console?taskId=${encodeURIComponent(taskId)}`);
          return;
        } catch (deployErr) {
          message.error("项目已保存，但启动部署失败：" + (deployErr as Error).message);
          onClose();
          return;
        }
      }

      message.success(`项目「${saved.name}」已保存`);
      onClose();
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const enabledCount = steps.filter((s) => s.enabled).length;

  return (
    <>
      <Drawer
        title={
          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            <span>{project ? `编辑项目：${project.name}` : "新建部署项目"}</span>
            {PRESET_META[type] && (
              <span className="soft-tag" style={{ color: PRESET_META[type].color, background: PRESET_META[type].bg }}>
                {PRESET_META[type].name}
              </span>
            )}
          </div>
        }
        open={open}
        width={1000}
        onClose={onClose}
        destroyOnClose
        styles={{ body: { paddingBottom: 24 } }}
        footer={
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
            <span style={{ fontSize: 12.5, color: "var(--apple-text-secondary)" }}>
              共 {steps.length} 个步骤 · 启用 {enabledCount} 个
            </span>
            <Space>
              <Button onClick={onClose}>取消</Button>
              <Button loading={saving} onClick={() => void handleSave(false)}>仅保存</Button>
              <Button type="primary" icon={<RocketOutlined />} loading={saving} onClick={() => void handleSave(true)}>
                保存并立即部署
              </Button>
            </Space>
          </div>
        }
      >
        <div style={{ background: "var(--lg-inset-bg)", borderRadius: 16, padding: "16px 18px", border: "1px solid var(--apple-inset-border)", marginBottom: 18 }}>
          <Row gutter={[16, 12]}>
            <Col span={12}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6 }}>项目名称 <span style={{ color: "var(--apple-red-text)" }}>*</span></div>
              <Input size="large" value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：genomic-admin 后端" />
            </Col>
            <Col span={12}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6 }}>项目类型模板</div>
              <Select
                size="large"
                style={{ width: "100%" }}
                value={type}
                onChange={handleChangeType}
                options={Object.keys(PRESET_META).map((k) => ({ value: k, label: PRESET_META[k].name }))}
              />
            </Col>
            <Col span={7}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6, display: "flex", alignItems: "center", gap: 6 }}>
                <span>环境标签</span>
                <HelpTip title="可选：测试 / 预发 / 生产" />
              </div>
              <AutoComplete
                size="large"
                value={tag}
                onChange={setTag}
                options={[{ value: "测试" }, { value: "预发" }, { value: "生产" }].map((o) => ({ ...o, label: o.value }))}
                placeholder="可选"
                style={{ width: "100%" }}
              />
            </Col>
            <Col span={17}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6 }}>目标服务器 <span style={{ color: "var(--apple-red-text)" }}>*</span></div>
              <Space.Compact style={{ width: "100%" }}>
                <Select
                  size="large"
                  style={{ width: "calc(100% - 118px)" }}
                  placeholder="选择要部署到的服务器"
                  value={serverId || undefined}
                  onChange={setServerId}
                  showSearch
                  optionFilterProp="label"
                  options={servers.map((s) => ({ value: s.id, label: `${s.name} (${s.username}@${s.host}:${s.port})` }))}
                />
                <Button size="large" icon={<PlusOutlined />} style={{ width: 118 }} onClick={() => setServerDrawerOpen(true)}>新建服务器</Button>
              </Space.Compact>
            </Col>
            <Col span={24}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6, display: "flex", alignItems: "center", gap: 6 }}>
                <span>本地项目目录 <span style={{ color: "var(--apple-red-text)" }}>*</span></span>
                <HelpTip title="SpringBoot 的 pom.xml、前端 package.json 所在目录。选择后会自动识别项目类型与构建脚本。" />
                {hintMsg && (
                  <Tooltip title={analyzing ? "正在分析目录..." : hintMsg}>
                    <InfoCircleOutlined style={{ color: "var(--apple-blue)" }} />
                  </Tooltip>
                )}
              </div>
              <Space.Compact style={{ width: "100%" }}>
                <Input
                  size="large"
                  value={localPath}
                  onChange={(e) => setLocalPath(e.target.value)}
                  onBlur={() => {
                    if (localPath && packageScripts.length === 0 && !project) void analyzeDir(localPath, false);
                  }}
                  placeholder="选择或输入本地项目目录"
                />
                <Button size="large" icon={<FolderOpenOutlined />} style={{ width: 110 }} onClick={handlePickLocalDir}>浏览...</Button>
              </Space.Compact>
            </Col>
            <Col span={24}>
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "10px 14px",
                  background: "var(--lg-subcard-bg)",
                  borderRadius: 14,
                  border: "1px solid var(--apple-subcard-border)",
                }}
              >
                <Switch checked={autoGitPull} onChange={setAutoGitPull} />
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <span style={{ fontSize: 13, fontWeight: 600, color: "var(--apple-text)" }}>打包前自动执行 git pull</span>
                  <HelpTip title="部署开始时在本地项目目录执行 git pull 拉取最新代码；无论成功还是失败都不会影响后续流水线执行（仅记录日志）。" />
                </div>
              </div>
            </Col>
            <Col span={12}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6, display: "flex", alignItems: "center", gap: 6 }}>
                <span>远程目标目录 <span style={{ color: "var(--apple-red-text)" }}>*</span></span>
                <HelpTip title="填写 Linux 绝对路径，需以 / 开头" />
              </div>
              <Space.Compact style={{ width: "100%" }}>
                <Input size="large" value={targetDir} onChange={(e) => setTargetDir(e.target.value)} placeholder="如 /opt/app 或 /usr/share/nginx/html" />
                <Tooltip title={!serverId ? "请先选择上方目标服务器" : "浏览服务器目录"}>
                  <Button
                    size="large"
                    icon={<SearchOutlined />}
                    style={{ width: 108 }}
                    onClick={() => {
                      if (!serverId) return message.warning("请先选择上方目标服务器，再浏览远程目录");
                      setRemotePicker({ open: true, mode: "dir", field: "targetDir" });
                    }}
                  >
                    浏览
                  </Button>
                </Tooltip>
              </Space.Compact>
            </Col>
            <Col span={12}>
              <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 6, display: "flex", alignItems: "center", gap: 6 }}>
                <span>远程日志路径</span>
                <HelpTip title="填目录（如 /app/logs/genomic-admin）会自动追踪目录下最新修改的 .log 文件，跨天滚动出新文件时自动切换；填具体 .log 文件路径则固定追踪该文件。" />
              </div>
              <Space.Compact style={{ width: "100%" }}>
                <Input
                  size="large"
                  value={logFile}
                  onChange={(e) => setLogFile(e.target.value)}
                  placeholder="目录如 /app/logs/genomic-admin；文件如 app.log"
                  title={logFile}
                />
                <Button
                  size="large"
                  icon={<SearchOutlined />}
                  onClick={() => {
                    if (!serverId) return message.warning("请先选择上方目标服务器");
                    setRemotePicker({ open: true, mode: "dir", field: "logFile" });
                  }}
                >
                  选目录
                </Button>
                <Button
                  size="large"
                  onClick={() => {
                    if (!serverId) return message.warning("请先选择上方目标服务器");
                    setRemotePicker({ open: true, mode: "file", field: "logFile" });
                  }}
                >
                  选文件
                </Button>
              </Space.Compact>
            </Col>
          </Row>
        </div>

        <Tabs
          activeKey={activeTab}
          onChange={setActiveTab}
          items={[
            {
              key: "simple",
              label: (
                <Space size={6}>
                  <CheckCircleFilled style={{ color: activeTab === "simple" ? "var(--apple-blue)" : undefined }} />
                  <span>模板参数配置</span>
                </Space>
              ),
              children: renderSimpleTab(),
            },
            {
              key: "advanced",
              label: (
                <Space size={6}>
                  <span>流水线编排</span>
                  <HelpTip title="高级流水线编排，与模板参数实时同步。" />
                </Space>
              ),
              children: (
                <StepEditor
                  steps={steps}
                  onChange={setSteps}
                  packageScripts={packageScripts}
                  onResetByPreset={() => {
                    modal.confirm({
                      title: "按当前模板重置步骤？",
                      content: "将覆盖当前全部流水线步骤为默认模板配置。",
                      onOk: async () => {
                        const s = await generatePreset(type);
                        setSteps(s);
                        message.success("已按模板重新生成步骤");
                      },
                    });
                  }}
                />
              ),
            },
          ]}
        />
      </Drawer>

      {/* 内嵌新建服务器抽屉（不离开当前项目表单） */}
      <ServerFormDrawer
        open={serverDrawerOpen}
        server={null}
        onClose={() => setServerDrawerOpen(false)}
        onSaved={(srv) => {
          void refreshServers();
          setServerId(srv.id);
        }}
      />

      {/* 远程目录/文件选择弹窗 */}
      <RemoteDirPickerModal
        open={remotePicker.open}
        serverId={serverId}
        mode={remotePicker.mode}
        initialPath={remotePicker.field === "targetDir" ? targetDir : ""}
        onCancel={() => setRemotePicker((prev) => ({ ...prev, open: false }))}
        onSelect={(p) => {
          if (remotePicker.field === "targetDir") setTargetDir(p);
          else setLogFile(p);
          setRemotePicker((prev) => ({ ...prev, open: false }));
        }}
      />
    </>
  );
};
