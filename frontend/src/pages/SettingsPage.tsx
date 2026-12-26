import React, { useEffect, useState } from "react";
import {
  App,
  Button,
  Card,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Row,
  Space,
  Typography,
} from "antd";
import {
  CloudDownloadOutlined,
  CloudUploadOutlined,
  FolderOpenOutlined,
  InfoCircleOutlined,
  SettingOutlined,
  SwapOutlined,
} from "@ant-design/icons";
import type { AppSettings, DataInfo } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";

export const SettingsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm<AppSettings>();
  const [dataInfo, setDataInfo] = useState<DataInfo | null>(null);
  const [includePasswords, setIncludePasswords] = useState(false);
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [importing, setImporting] = useState(false);

  const loadSettings = async () => {
    try {
      const s = await api.getSettings();
      form.setFieldsValue({ ...s, recentLogPaths: s.recentLogPaths || [] });
      const info = await api.getDataInfo();
      setDataInfo(info);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  useEffect(() => {
    void loadSettings();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleSave = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      await api.saveSettings(values);
      message.success("设置已保存");
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleExport = async () => {
    const doExport = async () => {
      setExporting(true);
      try {
        const path = await api.exportConfig(includePasswords);
        if (path) message.success(`配置已导出到：${path}`);
      } catch (e) {
        message.error((e as Error).message);
      } finally {
        setExporting(false);
      }
    };
    if (includePasswords) {
      modal.confirm({
        title: "警告：即将导出包含明文密码的配置文件",
        content: "导出文件中的 SSH 密码、sudo 密码与私钥口令将以明文保存，请务必妥善保管并避免发送给他人。是否继续？",
        okText: "我已知晓风险，继续导出",
        okButtonProps: { danger: true },
        cancelText: "取消",
        onOk: doExport,
      });
    } else {
      await doExport();
    }
  };

  const handleImport = async () => {
    setImporting(true);
    try {
      const res = await api.importConfig();
      if (res) {
        Modal.info({
          title: "配置导入完成",
          content: <div style={{ whiteSpace: "pre-line", lineHeight: 1.7 }}>{res.message}</div>,
          okText: "知道了",
        });
      }
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setImporting(false);
    }
  };

  const handleChangeDataDir = async () => {
    try {
      const dir = await api.pickDirectory("选择新的数据目录", dataInfo?.dataDir || "");
      if (!dir) return;
      modal.confirm({
        title: "确认更改数据目录？",
        content: (
          <div style={{ lineHeight: 1.7 }}>
            <div>将把当前全部数据（服务器、项目、部署历史、设置）迁移到：</div>
            <div style={{ fontFamily: "var(--mono-font)", fontSize: 12.5, margin: "4px 0", wordBreak: "break-all" }}>{dir}</div>
            <div>若目标目录已有旧数据文件会被覆盖；正在运行的部署任务会被中断。迁移完成后软件将自动重启。</div>
          </div>
        ),
        okText: "迁移并重启",
        cancelText: "取消",
        onOk: async () => {
          try {
            await api.changeDataDir(dir);
            message.success("数据已迁移，软件正在重启...");
            await api.restartApp();
          } catch (e) {
            message.error((e as Error).message);
          }
        },
      });
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  return (
    <div className="page-wrap" style={{ maxWidth: 1100 }}>
      <div className="page-header">
        <div>
          <h1 className="page-title">设置</h1>
          <p className="page-subtitle">全局默认值、本地数据库位置、配置导入导出与 exe 打包说明。</p>
        </div>
      </div>

      <Card className="apple-card" style={{ marginBottom: 18 }} title={<Space><SettingOutlined style={{ color: "#0071e3" }} /><span>全局默认参数</span></Space>}>
        <Form form={form} layout="vertical" style={{ maxWidth: 640 }}>
          <Form.Item name="mvnArgs" label="默认 Maven 打包参数（新建 SpringBoot 项目时使用）">
            <Input placeholder="-DskipTests" />
          </Form.Item>
          <Row gutter={16}>
            <Col span={8}>
              <Form.Item name="defaultTailDurationSec" label="默认日志观察秒数（0 为持续）">
                <InputNumber min={0} max={3600} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="maxLogLines" label="界面日志最大保留行数">
                <InputNumber min={500} max={100000} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="defaultKeepBackups" label="默认保留备份份数">
                <InputNumber min={1} max={50} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
          </Row>
          <Button type="primary" loading={saving} onClick={handleSave}>保存设置</Button>
        </Form>
      </Card>

      <Card className="apple-card" style={{ marginBottom: 18 }} title="数据存储与配置备份">
        <div style={{ fontSize: 13, color: "#6e6e73", marginBottom: 10 }}>
          <InfoCircleOutlined style={{ marginRight: 6, color: "#0071e3" }} />
          便携版 exe 与安装版共用同一个 SQLite 数据库。移动、替换或覆盖升级 exe 都不会丢失你的项目、服务器与密码；也可以点击「更改数据目录」把数据迁移到其他磁盘（如 D 盘），迁移后软件会自动重启生效。
        </div>
        {dataInfo && (
          <div style={{ background: "#f5f5f7", borderRadius: 12, padding: "12px 16px", marginBottom: 14, fontFamily: "var(--mono-font)", fontSize: 12.5 }}>
            <div>数据库文件：{dataInfo.dbPath}</div>
            <div style={{ color: "#6e6e73", marginTop: 4 }}>版本号：v{dataInfo.version}</div>
          </div>
        )}
        <Space>
          <Button icon={<FolderOpenOutlined />} onClick={() => void api.openDataDir()}>打开数据目录</Button>
          <Button icon={<SwapOutlined />} onClick={() => void handleChangeDataDir()}>更改数据目录</Button>
        </Space>

        <Divider style={{ margin: "20px 0" }} />

        <Row gutter={[24, 20]}>
          <Col xs={24} md={12}>
            <Typography.Title level={5} style={{ marginTop: 0 }}>导出配置</Typography.Title>
            <Radio.Group value={includePasswords} onChange={(e) => setIncludePasswords(e.target.value)}>
              <Radio value={false} style={{ marginBottom: 8 }}>不含密码（推荐，分享或备份配置更安全）</Radio>
              <Radio value={true}>包含密码（明文导出，仅限可信环境自行保管）</Radio>
            </Radio.Group>
            <div style={{ marginTop: 12 }}>
              <Button type="primary" ghost icon={<CloudDownloadOutlined />} loading={exporting} onClick={handleExport}>导出配置 JSON</Button>
            </div>
          </Col>
          <Col xs={24} md={12}>
            <Typography.Title level={5} style={{ marginTop: 0 }}>导入配置</Typography.Title>
            <p style={{ fontSize: 12.5, color: "#6e6e73", lineHeight: 1.6 }}>
              按 (IP, 端口, 用户名) 匹配服务器：已存在则直接复用（不覆盖原密码），不存在则新增。项目会以新记录导入，同名自动加后缀。
            </p>
            <Button icon={<CloudUploadOutlined />} loading={importing} onClick={handleImport}>选择 JSON 文件导入</Button>
          </Col>
        </Row>
      </Card>

      <Card className="apple-card" title="打包为 exe（便携版与 NSIS 安装包）">
        <Typography.Paragraph style={{ fontSize: 13 }}>
          详细打包指南已随项目提供：<code>打包说明.md</code>（位于项目根目录）。
        </Typography.Paragraph>
        <ul style={{ fontSize: 13, color: "#424245", lineHeight: 1.9, paddingLeft: 20 }}>
          <li><strong>便携单文件 exe（当前推荐，免安装双击即用）</strong>：在项目根目录执行 <code>wails3 task build</code> 或 <code>powershell -ExecutionPolicy Bypass -File scripts\build-exe.ps1</code>，产物位于 <code>bin/local-deploy.exe</code>。</li>
          <li><strong>NSIS 安装向导 exe</strong>：NSIS 配置已预置在 <code>build/windows/nsis/</code>。在电脑安装 NSIS（官网下载免费安装）后，执行 <code>powershell -ExecutionPolicy Bypass -File scripts\package-nsis.ps1</code> 即可生成中文安装向导（无需把 makensis 手动加 PATH，脚本会自动查找默认安装目录）。</li>
          <li><strong>目标电脑要求</strong>：Windows 10/11 需装有 WebView2 Runtime（Win11 与大多数 Win10 均已自带；NSIS 配置内置了 WebView2 自动下载引导）。</li>
        </ul>
      </Card>
    </div>
  );
};
