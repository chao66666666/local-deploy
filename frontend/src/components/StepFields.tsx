// Author: zhangmengchao

import React, { useState } from "react";
import {
  App,
  Button,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Row,
  Select,
  Space,
  Switch,
  Tooltip,
  Typography,
} from "antd";
import {
  FolderOpenOutlined,
  FolderOutlined,
  PlusOutlined,
  RocketOutlined,
  ThunderboltOutlined,
  FunctionOutlined,
} from "@ant-design/icons";
import type { Step } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { buildSpringBootScript, STEP_TYPE_META, TEMPLATE_VARS } from "../utils/stepFactory";
import { RemoteDirPickerModal } from "./RemoteDirPickerModal";
import { HelpTip } from "./HelpTip";

interface StepFieldsProps {
  step: Step;
  onChange: (next: Step) => void;
  packageScripts?: string[];
  defaultServerId?: string;
}

const VarHintBar: React.FC = () => {
  const { message } = App.useApp();
  return (
    <div style={{ background: "var(--apple-blue-tint-bg)", borderRadius: 10, padding: "8px 10px", marginBottom: 12 }}>
      <div style={{ fontSize: 12, color: "var(--apple-text-secondary)", marginBottom: 4, display: "flex", alignItems: "center", gap: 5 }}>
        <FunctionOutlined />
        <span>可用变量</span>
        <HelpTip title="点击变量即可复制，粘贴到命令/路径/脚本中会自动替换；bash 自身变量如 ${HOME} 不受影响。" />
      </div>
      <div>
        {TEMPLATE_VARS.map((v) => (
          <Tooltip key={v.key} title={v.desc}>
            <code
              className="var-pill"
              onClick={() => {
                void navigator.clipboard.writeText(`\${${v.key}}`).then(() => {
                  message.success(`已复制变量 \${${v.key}}`);
                });
              }}
            >
              {`\${${v.key}}`}
            </code>
          </Tooltip>
        ))}
      </div>
    </div>
  );
};

export const StepFields: React.FC<StepFieldsProps> = ({ step, onChange, packageScripts = [], defaultServerId = "" }) => {
  const { message } = App.useApp();
  const [remotePickerOpen, setRemotePickerOpen] = useState(false);
  const [scriptGenOpen, setScriptGenOpen] = useState(false);
  const [jvmOpts, setJvmOpts] = useState("-Xms512m -Xmx1024m");
  const [profile, setProfile] = useState("prod");
  const [extraArgs, setExtraArgs] = useState("");

  const meta = STEP_TYPE_META[step.type] || STEP_TYPE_META.local_cmd;

  const updateStep = (patch: Partial<Step>) => {
    onChange({ ...step, ...patch });
  };

  const handlePickSourceFile = async () => {
    try {
      const files = await api.pickFiles("选择要直接上传的文件", "", "产物/压缩包 (*.jar;*.zip;*.tar.gz;*.tgz;*.html)", "*.jar;*.zip;*.tar.gz;*.tgz;*.html");
      if (files.length > 0 && step.upload) {
        updateStep({ upload: { ...step.upload, source: files[0] } });
      }
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handlePickPkgItems = async (isDir: boolean) => {
    if (!step.pkg) return;
    try {
      if (isDir) {
        const dir = await api.pickDirectory("选择要上传的文件夹（其内容将平铺到压缩包根目录）");
        if (dir) {
          const items = Array.from(new Set([...(step.pkg.items || []), dir]));
          updateStep({ pkg: { ...step.pkg, items } });
        }
      } else {
        const files = await api.pickFiles("选择一个或多个要上传的文件");
        if (files.length > 0) {
          const items = Array.from(new Set([...(step.pkg.items || []), ...files]));
          updateStep({ pkg: { ...step.pkg, items } });
        }
      }
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const quickExcludeTags = ["venv", ".venv", ".git", "__pycache__", "*.pyc", "node_modules"];

  return (
    <div>
      <VarHintBar />

      {step.type === "local_cmd" && step.local && (
        <Form layout="vertical" size="middle">
          <Form.Item
            label="执行命令"
            tooltip={packageScripts.length > 0 ? "已读取 package.json，可点击下方脚本快速填入，也可直接输入命令" : undefined}
          >
            <Input.TextArea
              rows={3}
              value={step.local.command}
              onChange={(e) => updateStep({ local: { ...step.local!, command: e.target.value } })}
              placeholder="例如：mvn clean package -DskipTests 或 npm run build"
              className="code-textarea"
              style={{ fontFamily: "var(--mono-font)" }}
            />
            {packageScripts.length > 0 && (
              <div style={{ marginTop: 6 }}>
                {packageScripts.map((cmd) => (
                  <Button
                    key={cmd}
                    size="small"
                    type={step.local!.command === cmd ? "primary" : "default"}
                    style={{ marginRight: 6, marginBottom: 4, borderRadius: 999, fontSize: 12 }}
                    onClick={() => updateStep({ local: { ...step.local!, command: cmd } })}
                  >
                    {cmd}
                  </Button>
                ))}
              </div>
            )}
          </Form.Item>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item label="Shell 类型">
                <Select
                  value={step.local.shell}
                  onChange={(val) => updateStep({ local: { ...step.local!, shell: val } })}
                  options={[
                    { value: "cmd", label: "CMD（推荐）" },
                    { value: "powershell", label: "PowerShell" },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label="超时时间（秒）">
                <InputNumber min={1} max={86400} value={step.local.timeoutSec} onChange={(v) => updateStep({ local: { ...step.local!, timeoutSec: v || 1800 } })} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      )}

      {step.type === "package" && step.pkg && (
        <Form layout="vertical" size="middle">
          <Form.Item
            label={
              <div style={{ width: "100%", display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                  <span>打包项 items</span>
                  <HelpTip title="相对项目目录或绝对路径，输入后回车可添加多个。选择文件夹（如 dist 或 .）会把文件夹里面的内容放到压缩包根目录，解压后不会多套一层目录。" />
                </span>
                <Space size={6}>
                  <Button size="small" icon={<PlusOutlined />} onClick={() => handlePickPkgItems(false)}>添加文件</Button>
                  <Button size="small" icon={<FolderOutlined />} onClick={() => handlePickPkgItems(true)}>添加文件夹</Button>
                </Space>
              </div>
            }
          >
            <Select
              mode="tags"
              tokenSeparators={[","]}
              value={step.pkg.items || []}
              onChange={(vals) => updateStep({ pkg: { ...step.pkg!, items: vals } })}
              placeholder="输入后回车，如 target/*.jar、dist、index.html 或 ."
              style={{ width: "100%" }}
            />
          </Form.Item>
          <Form.Item
            label="排除规则 excludes"
            tooltip="排除虚拟环境、缓存等目录，支持通配符"
            extra={
              <div style={{ marginTop: 4 }}>
                <span style={{ fontSize: 12, color: "var(--apple-text-tertiary)", marginRight: 6 }}>快捷添加：</span>
                {quickExcludeTags.map((tag) => (
                  <Button
                    key={tag}
                    size="small"
                    type="link"
                    style={{ padding: "0 4px", fontSize: 12 }}
                    onClick={() => {
                      const cur = step.pkg?.excludes || [];
                      if (!cur.includes(tag)) {
                        updateStep({ pkg: { ...step.pkg!, excludes: [...cur, tag] } });
                      }
                    }}
                  >
                    +{tag}
                  </Button>
                ))}
              </div>
            }
          >
            <Select mode="tags" tokenSeparators={[","]} value={step.pkg.excludes || []} onChange={(vals) => updateStep({ pkg: { ...step.pkg!, excludes: vals } })} placeholder="如 venv, .git, __pycache__, *.pyc" />
          </Form.Item>
          <Row gutter={12}>
            <Col span={13}>
              <Form.Item
                label="打包模式"
                tooltip={
                  step.pkg.mode === "archive"
                    ? "始终打成 .tar.gz 压缩包（适合 dist 目录、Python 项目多文件上传后远端解压）。"
                    : step.pkg.mode === "auto"
                      ? "若只匹配到 1 个文件（如 jar/index.html）则免压缩直接上传；多个文件或目录则自动打 .tar.gz。"
                      : "必须恰好 1 个文件，原样上传绝不压缩。"
                }
              >
                <Radio.Group
                  value={step.pkg.mode}
                  onChange={(e) => updateStep({ pkg: { ...step.pkg!, mode: e.target.value } })}
                  optionType="button"
                  buttonStyle="solid"
                  options={[
                    { value: "auto", label: "auto 智能" },
                    { value: "archive", label: "archive 强制压缩" },
                    { value: "raw", label: "raw 原文件" },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={11}>
              <Form.Item label="压缩包文件名" tooltip="留空自动命名">
                <Input value={step.pkg.archiveName} onChange={(e) => updateStep({ pkg: { ...step.pkg!, archiveName: e.target.value } })} placeholder="${projectName}-${timestamp}.tar.gz" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      )}

      {step.type === "upload" && step.upload && (
        <Form layout="vertical" size="middle">
          <Form.Item label="上传源文件路径 source" tooltip="默认取上一步打包结果 ${artifactPath}">
            <Space.Compact style={{ width: "100%" }}>
              <Input value={step.upload.source} onChange={(e) => updateStep({ upload: { ...step.upload!, source: e.target.value } })} placeholder="${artifactPath}" />
              <Button icon={<FolderOpenOutlined />} onClick={handlePickSourceFile}>选择文件</Button>
            </Space.Compact>
          </Form.Item>
          <Row gutter={12}>
            <Col span={14}>
              <Form.Item
                label="服务器目标目录 remoteDir"
                tooltip="安全落位机制：文件先上传到服务器 /tmp 暂存目录，落位时才原子替换或解压，不会在传输中途损坏线上程序。备份存放在站点目录外的 local-deploy-backups 目录，可在部署历史中一键回滚。"
              >
                <Space.Compact style={{ width: "100%" }}>
                  <Input value={step.upload.remoteDir} onChange={(e) => updateStep({ upload: { ...step.upload!, remoteDir: e.target.value } })} placeholder="${targetDir}" />
                  <Button onClick={() => setRemotePickerOpen(true)}>浏览服务器</Button>
                </Space.Compact>
              </Form.Item>
            </Col>
            <Col span={10}>
              <Form.Item label="目标文件名 remoteName" tooltip="留空保持原名">
                <Input value={step.upload.remoteName} onChange={(e) => updateStep({ upload: { ...step.upload!, remoteName: e.target.value } })} placeholder="如 index.html（可填任意名重命名）" />
              </Form.Item>
            </Col>
          </Row>
          <div style={{ background: "var(--lg-inset-bg)", border: "1px solid var(--apple-inset-border)", borderRadius: 14, padding: "12px 14px", marginBottom: 12 }}>
            <Row gutter={[16, 12]}>
              <Col span={8}>
                <Space direction="vertical" size={2}>
                  <Switch checked={step.upload.extract} onChange={(v) => updateStep({ upload: { ...step.upload!, extract: v } })} />
                  <Typography.Text strong style={{ fontSize: 12.5 }}>自动解压 .tar.gz</Typography.Text>
                </Space>
              </Col>
              <Col span={8}>
                <Space direction="vertical" size={2}>
                  <Switch checked={step.upload.backup} onChange={(v) => updateStep({ upload: { ...step.upload!, backup: v } })} />
                  <Typography.Text strong style={{ fontSize: 12.5 }}>覆盖前自动备份</Typography.Text>
                </Space>
              </Col>
              <Col span={8}>
                <Space direction="vertical" size={2}>
                  <Switch checked={step.upload.cleanTarget} onChange={(v) => updateStep({ upload: { ...step.upload!, cleanTarget: v } })} />
                  <Tooltip title="先把原目录整体移入站点外的安全备份目录，再写入新文件，可自动清理旧 hash 文件并支持完全回滚">
                    <Typography.Text strong style={{ fontSize: 12.5 }}>清空替换</Typography.Text>
                  </Tooltip>
                </Space>
              </Col>
              <Col span={8}>
                <Space direction="vertical" size={2}>
                  <Switch checked={step.upload.useSudo} onChange={(v) => updateStep({ upload: { ...step.upload!, useSudo: v } })} />
                  <Tooltip title="/usr/share/nginx/html 或 /opt 等普通用户无写权限的目录开启此选项，使用 sudo 密码（未单独设置则用登录密码）">
                    <Typography.Text strong style={{ fontSize: 12.5 }}>使用 sudo 提权</Typography.Text>
                  </Tooltip>
                </Space>
              </Col>
              <Col span={16}>
                <div style={{ display: "flex", alignItems: "center", gap: 10, height: "100%" }}>
                  <span style={{ fontSize: 13 }}>保留备份份数：</span>
                  <InputNumber min={1} max={100} value={step.upload.keepBackups} onChange={(v) => updateStep({ upload: { ...step.upload!, keepBackups: v ?? 5 } })} />
                  <HelpTip title="超出设定份数后，自动清理最旧的备份" />
                </div>
              </Col>
            </Row>
          </div>

        </Form>
      )}

      {step.type === "remote_cmd" && step.remote && (
        <Form layout="vertical" size="middle">
          <Form.Item
            label="Shell 脚本内容"
            tooltip="支持多行 bash 命令，或一行 sh /path/to/xxx.sh 调用服务器已有脚本。若本步骤后紧跟已启用的「日志观察」步骤（如重启脚本场景），脚本下发后立即进入日志观察，不阻塞等待脚本结束；脚本输出仍实时归入本步骤，脚本失败会立即中止观察并判定失败。"
            extra={
              <Space style={{ marginTop: 4 }}>
                <Button size="small" icon={<RocketOutlined />} onClick={() => setScriptGenOpen(true)}>SpringBoot 重启脚本生成器</Button>
                <Button
                  size="small"
                  icon={<ThunderboltOutlined />}
                  onClick={() => updateStep({ remote: { ...step.remote!, script: 'sh /opt/app/restart.sh' } })}
                >
                  填入「调用已有脚本」示例
                </Button>
              </Space>
            }
          >
            <Input.TextArea
              rows={10}
              value={step.remote.script}
              onChange={(e) => updateStep({ remote: { ...step.remote!, script: e.target.value } })}
              className="code-textarea"
              placeholder="set -e&#10;# 在此输入要在服务器执行的命令..."
              style={{ fontFamily: "var(--mono-font)" }}
            />
          </Form.Item>
          <Row gutter={12}>
            <Col span={10}>
              <Form.Item label="脚本执行工作目录" tooltip="留空不切换目录">
                <Input value={step.remote.workDir} onChange={(e) => updateStep({ remote: { ...step.remote!, workDir: e.target.value } })} placeholder="如 ${targetDir}" />
              </Form.Item>
            </Col>
            <Col span={7}>
              <Form.Item label="超时时间（秒）">
                <InputNumber min={5} max={3600} value={step.remote.timeoutSec} onChange={(v) => updateStep({ remote: { ...step.remote!, timeoutSec: v || 600 } })} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col span={7}>
              <Form.Item label="使用 sudo 提权执行" tooltip="需要 root 权限时开启">
                <div style={{ height: 32, display: "flex", alignItems: "center" }}>
                  <Switch checked={step.remote.useSudo} onChange={(v) => updateStep({ remote: { ...step.remote!, useSudo: v } })} />
                </div>
              </Form.Item>
            </Col>
          </Row>
        </Form>
      )}

      {step.type === "tail_log" && step.tail && (
        <Form layout="vertical" size="middle">
          <Form.Item
            label="日志观察命令"
            extra={
              <Space size={6} style={{ marginTop: 4 }} wrap>
                <Button size="small" type="link" onClick={() => updateStep({ tail: { ...step.tail!, command: 'tail -F -n 100 "${logFile}"' } })}>tail -F 文件</Button>
                <Button size="small" type="link" onClick={() => updateStep({ tail: { ...step.tail!, command: "journalctl -u myapp -f -n 100" } })}>journalctl -f 服务</Button>
              </Space>
            }
          >
            <Input
              value={step.tail.command}
              onChange={(e) => updateStep({ tail: { ...step.tail!, command: e.target.value } })}
              style={{ fontFamily: "var(--mono-font)" }}
              placeholder='tail -F -n 100 "${logFile}"'
            />
          </Form.Item>
          <Row gutter={12}>
            <Col span={10}>
              <Form.Item
                label="观察时长（秒）"
                tooltip="0 表示持续追踪，直到手动停止"
                extra={
                  <Space size={4} style={{ marginTop: 4 }}>
                    {[30, 60, 120, 0].map((sec) => (
                      <Button key={sec} size="small" type="link" style={{ padding: "0 4px", fontSize: 12 }} onClick={() => updateStep({ tail: { ...step.tail!, durationSec: sec } })}>
                        {sec === 0 ? "持续" : `${sec}s`}
                      </Button>
                    ))}
                  </Space>
                }
              >
                <InputNumber min={0} max={3600} value={step.tail.durationSec} onChange={(v) => updateStep({ tail: { ...step.tail!, durationSec: v ?? 60 } })} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col span={14}>
              <Form.Item label="失败关键字检测" tooltip="观察期内只要日志出现该关键字，立即判定部署失败并结束任务，无需干等时长结束">
                <Input value={step.tail.failOnPattern} onChange={(e) => updateStep({ tail: { ...step.tail!, failOnPattern: e.target.value } })} placeholder="例如：APPLICATION FAILED TO START" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      )}

      <Divider style={{ margin: "4px 0 12px 0" }} />
      <Space size={24}>
        <span style={{ fontSize: 12.5, color: "var(--apple-text-secondary)" }}>
          步骤类型：{meta.label}
        </span>
        <Space size={8}>
          <Switch
            size="small"
            checked={step.continueOnError}
            onChange={(v) => updateStep({ continueOnError: v })}
          />
          <Tooltip title="开启后，该步骤报错不会中断整条流水线，后续步骤仍会继续执行">
            <span style={{ fontSize: 12.5, color: "var(--apple-text-secondary)" }}>失败后继续执行下一步</span>
          </Tooltip>
        </Space>
      </Space>

      {/* 远程目录选择弹窗（浏览服务器按钮） */}
      <RemoteDirPickerModal
        open={remotePickerOpen}
        serverId={defaultServerId}
        mode="dir"
        initialPath=""
        onCancel={() => setRemotePickerOpen(false)}
        onSelect={(p) => {
          setRemotePickerOpen(false);
          if (step.upload) {
            updateStep({ upload: { ...step.upload, remoteDir: p } });
          } else if (step.remote) {
            updateStep({ remote: { ...step.remote, workDir: p } });
          }
        }}
      />

      {/* SpringBoot 重启脚本生成器弹窗 */}
      <Modal
        title={
          <Space size={6}>
            <span>生成 SpringBoot 标准重启脚本</span>
            <HelpTip title="生成脚本包含：读取 PID 文件/pgrep 查旧进程 → 优雅停止并兜底强杀 → nohup 后台启动（重定向全部句柄不占用会话管道） → 写入 PID → 短轮询存活自检后立即进入日志观察。引用 ${targetDir}、${artifactName}、${logFile} 自动适配项目配置。" />
          </Space>
        }
        open={scriptGenOpen}
        width={540}
        onCancel={() => setScriptGenOpen(false)}
        onOk={() => {
          const s = buildSpringBootScript(jvmOpts, profile, extraArgs);
          updateStep({ remote: { ...step.remote!, script: s, workDir: "" } });
          setScriptGenOpen(false);
          message.success("已生成重启脚本并填入编辑器");
        }}
        okText="生成并填入"
        cancelText="取消"
      >
        <Form layout="vertical" style={{ marginTop: 12 }}>
          <Form.Item label="JVM 内存与参数">
            <Input value={jvmOpts} onChange={(e) => setJvmOpts(e.target.value)} placeholder="-Xms512m -Xmx1024m" />
          </Form.Item>
          <Form.Item label="Spring Profile 环境">
            <Input value={profile} onChange={(e) => setProfile(e.target.value)} placeholder="prod" />
          </Form.Item>
          <Form.Item label="应用额外启动参数" tooltip="选填">
            <Input value={extraArgs} onChange={(e) => setExtraArgs(e.target.value)} placeholder="--server.port=8080" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};
