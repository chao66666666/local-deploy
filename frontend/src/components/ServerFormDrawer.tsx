// Author: zhangmengchao

import React, { useEffect, useState } from "react";
import {
  App,
  Alert,
  Button,
  Collapse,
  Drawer,
  Form,
  Input,
  InputNumber,
  Radio,
  Space,
  Tag,
} from "antd";
import { FolderOpenOutlined, ThunderboltOutlined } from "@ant-design/icons";
import type { ServerDTO, ServerInput, TestConnResult } from "../../bindings/local-deploy/internal/model";
import { api } from "../api";
import { HelpTip } from "./HelpTip";

interface ServerFormDrawerProps {
  open: boolean;
  server?: ServerDTO | null;
  onClose: () => void;
  onSaved: (s: ServerDTO) => void;
}

function emptyInput(): ServerInput {
  return {
    id: "",
    name: "",
    host: "",
    port: 22,
    username: "root",
    authType: "password",
    password: "",
    privateKeyPath: "",
    passphrase: "",
    sudoPassword: "",
    remark: "",
  };
}

export const ServerFormDrawer: React.FC<ServerFormDrawerProps> = ({ open, server, onClose, onSaved }) => {
  const { message } = App.useApp();
  const [form, setForm] = useState<ServerInput>(emptyInput());
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<TestConnResult | null>(null);

  useEffect(() => {
    if (open) {
      setTestResult(null);
      if (server) {
        setForm({
          id: server.id,
          name: server.name,
          host: server.host,
          port: server.port,
          username: server.username,
          authType: server.authType,
          password: "",
          privateKeyPath: server.privateKeyPath,
          passphrase: "",
          sudoPassword: "",
          remark: server.remark,
        });
      } else {
        setForm(emptyInput());
      }
    }
  }, [open, server]);

  const setField = <K extends keyof ServerInput>(key: K, value: ServerInput[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
    setTestResult(null);
  };

  const handlePickKeyFile = async () => {
    try {
      const files = await api.pickFiles("选择 SSH 私钥文件", "", "私钥文件 (*.pem;*.key;id_rsa;*)", "*.pem;*.key;id_rsa;*");
      if (files.length > 0) setField("privateKeyPath", files[0]);
    } catch (e) {
      message.error((e as Error).message);
    }
  };

  const handleTest = async () => {
    if (!form.host.trim()) {
      message.warning("请填写服务器 IP 或域名");
      return;
    }
    if (!form.username.trim()) {
      message.warning("请填写登录用户名");
      return;
    }
    setTesting(true);
    try {
      const res = await api.testServerConnection(form);
      setTestResult(res);
    } catch (e) {
      setTestResult({ success: false, message: (e as Error).message, latencyMs: 0, osInfo: "", currentUser: "", sftpOk: false });
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    if (!form.host.trim()) return message.warning("请填写服务器地址");
    if (!form.username.trim()) return message.warning("请填写登录用户名");
    if (form.authType === "key" && !form.privateKeyPath.trim()) return message.warning("私钥认证模式下请选择私钥文件");

    setSaving(true);
    try {
      const saved = await api.saveServer(form);
      message.success(`服务器「${saved.name}」已保存`);
      onSaved(saved);
      onClose();
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Drawer
      title={
        <Space size={8}>
          <span>{server ? `编辑服务器：${server.name}` : "新建服务器"}</span>
          <HelpTip title="安全说明：所有密码与口令均通过 Windows DPAPI（当前用户维度）加密后存入本机 SQLite 数据库，界面不回显明文。点击「测试连接」无需先保存，留空密码会自动使用已保存的密码测试。" />
        </Space>
      }
      open={open}
      width={520}
      onClose={onClose}
      destroyOnClose
      footer={
        <div style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
          <Button icon={<ThunderboltOutlined />} loading={testing} onClick={handleTest}>测试连接</Button>
          <Space>
            <Button onClick={onClose}>取消</Button>
            <Button type="primary" loading={saving} onClick={handleSave}>保存</Button>
          </Space>
        </div>
      }
    >
      <Form layout="vertical" size="middle">
        <Form.Item label="服务器名称" tooltip="留空默认使用 IP">
          <Input value={form.name} onChange={(e) => setField("name", e.target.value)} placeholder="例如：测试环境-后端机" />
        </Form.Item>
        <Form.Item label="主机地址 IP / 域名" required>
          <Input value={form.host} onChange={(e) => setField("host", e.target.value)} placeholder="如 192.168.1.100" />
        </Form.Item>
        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 14 }}>
          <Form.Item label="SSH 端口">
            <InputNumber min={1} max={65535} value={form.port} onChange={(v) => setField("port", v ?? 22)} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label="登录用户名" required>
            <Input value={form.username} onChange={(e) => setField("username", e.target.value)} placeholder="root / ubuntu" />
          </Form.Item>
        </div>

        <Form.Item label="认证方式">
          <Radio.Group
            value={form.authType}
            onChange={(e) => setField("authType", e.target.value)}
            optionType="button"
            buttonStyle="solid"
            style={{ width: "100%" }}
            options={[
              { value: "password", label: "密码登录" },
              { value: "key", label: "私钥登录" },
            ]}
          />
        </Form.Item>

        <Form.Item
          label={
            <Space size={6}>
              <span>登录密码</span>
              {server?.hasPassword && <Tag color="success" style={{ borderRadius: 6, marginInlineEnd: 0 }}>已加密保存</Tag>}
            </Space>
          }
        >
          <Input.Password
            value={form.password}
            onChange={(e) => setField("password", e.target.value)}
            placeholder={server?.hasPassword ? "已保存密码（留空则不修改）" : "请输入 SSH 登录密码"}
            autoComplete="new-password"
          />
        </Form.Item>

        {form.authType === "key" && (
          <>
            <Form.Item label="私钥文件路径" tooltip="如 id_rsa、*.pem 等私钥文件" required>
              <Space.Compact style={{ width: "100%" }}>
                <Input value={form.privateKeyPath} onChange={(e) => setField("privateKeyPath", e.target.value)} placeholder="C:\Users\xxx\.ssh\id_rsa" />
                <Button icon={<FolderOpenOutlined />} onClick={handlePickKeyFile}>浏览</Button>
              </Space.Compact>
            </Form.Item>
            <Form.Item label="私钥口令 Passphrase">
              <Input.Password
                value={form.passphrase}
                onChange={(e) => setField("passphrase", e.target.value)}
                placeholder={server?.hasPassphrase ? "已保存口令（留空则不修改）" : "若私钥未设口令可留空"}
                autoComplete="new-password"
              />
            </Form.Item>
          </>
        )}

        <Collapse
          ghost
          style={{ padding: 0, marginBottom: 12 }}
          items={[
            {
              key: "advanced",
              label: (
                <Space size={6} style={{ color: "var(--apple-text-secondary)", fontSize: 13 }}>
                  <span>高级：sudo 提权密码</span>
                  <HelpTip title="目标目录需要 root 权限时使用；留空则默认使用登录密码进行 sudo。" />
                </Space>
              ),
              children: (
                <Form.Item label="sudo 密码" style={{ marginBottom: 4 }}>
                  <Input.Password
                    value={form.sudoPassword}
                    onChange={(e) => setField("sudoPassword", e.target.value)}
                    placeholder={server?.hasSudoPassword ? "已保存 sudo 密码（留空则不修改）" : "留空则默认使用登录密码进行 sudo"}
                    autoComplete="new-password"
                  />
                </Form.Item>
              ),
            },
          ]}
        />

        <Form.Item label="备注说明">
          <Input.TextArea rows={2} value={form.remark} onChange={(e) => setField("remark", e.target.value)} placeholder="例如：内网测试机 / 生产环境，注意发布时段" />
        </Form.Item>

        {testResult && (
          <Alert
            type={testResult.success ? (testResult.sftpOk ? "success" : "warning") : "error"}
            showIcon
            style={{ borderRadius: 12 }}
            message={testResult.success ? (testResult.sftpOk ? "连接测试通过" : "SSH 连通但 SFTP 异常") : "连接测试失败"}
            description={<div style={{ wordBreak: "break-word" }}>{testResult.message}</div>}
          />
        )}

      </Form>
    </Drawer>
  );
};
