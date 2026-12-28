// Author: zhangmengchao

import React, { useState } from "react";
import { Button, Dropdown, Input, Popconfirm, Space, Switch, Tag, Tooltip } from "antd";
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  CodeOutlined,
  CloudUploadOutlined,
  DownOutlined,
  FileZipOutlined,
  PlusOutlined,
  RightOutlined,
  RobotOutlined,
  RollbackOutlined,
  SettingOutlined,
  FileTextOutlined,
  DeleteOutlined,
  CopyOutlined,
} from "@ant-design/icons";
import type { Step } from "../../bindings/local-deploy/internal/model";
import { cloneStepWithNewId, createStep, GROUP_LABELS, STEP_TYPE_META } from "../utils/stepFactory";
import { StepFields } from "./StepFields";
import { HelpTip } from "./HelpTip";

interface StepEditorProps {
  steps: Step[];
  onChange: (steps: Step[]) => void;
  packageScripts?: string[];
  onResetByPreset?: () => void;
}

const TYPE_ICON: Record<string, React.ReactNode> = {
  local_cmd: <CodeOutlined />,
  package: <FileZipOutlined />,
  upload: <CloudUploadOutlined />,
  remote_cmd: <RobotOutlined />,
  tail_log: <FileTextOutlined />,
};

export const StepEditor: React.FC<StepEditorProps> = ({ steps, onChange, packageScripts = [], onResetByPreset }) => {
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});

  const enabledSteps = steps.filter((s) => s.enabled);

  const toggleExpand = (id: string) => {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const updateAt = (idx: number, next: Step) => {
    const copy = [...steps];
    copy[idx] = next;
    onChange(copy);
  };

  const move = (idx: number, dir: -1 | 1) => {
    const target = idx + dir;
    if (target < 0 || target >= steps.length) return;
    const copy = [...steps];
    const tmp = copy[idx];
    copy[idx] = copy[target];
    copy[target] = tmp;
    onChange(copy);
  };

  const removeAt = (idx: number) => {
    onChange(steps.filter((_, i) => i !== idx));
  };

  const copyAt = (idx: number) => {
    const cp = cloneStepWithNewId(steps[idx]);
    cp.name = steps[idx].name + "（副本）";
    const copy = [...steps];
    copy.splice(idx + 1, 0, cp);
    onChange(copy);
    setExpandedIds((prev) => ({ ...prev, [cp.id]: true }));
  };

  const addStep = (type: string) => {
    const s = createStep(type);
    onChange([...steps, s]);
    setExpandedIds((prev) => ({ ...prev, [s.id]: true }));
  };

  const addMenuItems = Object.keys(STEP_TYPE_META).map((k) => ({
    key: k,
    label: (
      <Tooltip title={STEP_TYPE_META[k].shortDesc} placement="right">
        <Space>
          <span style={{ color: STEP_TYPE_META[k].color }}>{TYPE_ICON[k]}</span>
          <span style={{ fontWeight: 500 }}>{STEP_TYPE_META[k].label}</span>
        </Space>
      </Tooltip>
    ),
  }));

  return (
    <div>
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          flexWrap: "wrap",
          gap: 10,
          padding: "12px 14px",
          background: "var(--lg-inset-bg)",
          border: "1px solid var(--apple-inset-border)",
          borderRadius: 14,
          marginBottom: 14,
        }}
      >
        <Dropdown menu={{ items: addMenuItems, onClick: ({ key }) => addStep(key) }} trigger={["click"]}>
          <Button type="primary">
            <PlusOutlined /> 添加步骤 <DownOutlined style={{ fontSize: 11 }} />
          </Button>
        </Dropdown>
        {onResetByPreset && (
          <Popconfirm
            title="按模板重新生成步骤？"
            description="这将用当前项目类型的默认模板替换现有全部步骤，确认继续？"
            okText="重新生成"
            cancelText="取消"
            onConfirm={() => onResetByPreset()}
          >
            <Button icon={<RollbackOutlined />}>按预设模板重置步骤</Button>
          </Popconfirm>
        )}
      </div>

      <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", marginBottom: 12, lineHeight: 1.6, padding: "0 2px" }}>
        <span style={{ display: "inline-flex", alignItems: "center", gap: 6, marginRight: 8 }}>
          <strong>执行顺序预览</strong>
          <HelpTip title="「跳过构建快速发布」只会跳过「本地构建」分组的步骤；打包收集（upload 分组）与上传照常执行。" />
        </span>
        {enabledSteps.length === 0 ? "（当前没有启用的步骤，部署将直接提示完成）" : enabledSteps.map((s) => s.name || STEP_TYPE_META[s.type]?.label).join("  →  ")}
      </div>

      {steps.length === 0 ? (
        <div style={{ textAlign: "center", padding: "36px 16px", border: "1.5px dashed var(--apple-divider)", borderRadius: 14, color: "var(--apple-text-tertiary)" }}>
          <RobotOutlined style={{ fontSize: 28, marginBottom: 8, color: "var(--apple-text-muted)" }} />
          <div>流水线为空，点击上方「添加步骤」自由组合本地构建、打包、上传、远程脚本和日志观察</div>
        </div>
      ) : (
        steps.map((step, idx) => {
          const meta = STEP_TYPE_META[step.type] || STEP_TYPE_META.local_cmd;
          const expanded = !!expandedIds[step.id];
          return (
            <div key={step.id} className={`step-card ${step.enabled ? "" : "step-card-disabled"}`}>
              <div style={{ padding: "10px 14px", display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
                <button
                  type="button"
                  onClick={() => toggleExpand(step.id)}
                  style={{ background: "none", border: "none", cursor: "pointer", color: "var(--apple-text-secondary)", padding: 4, width: 22 }}
                >
                  {expanded ? <DownOutlined style={{ fontSize: 11 }} /> : <RightOutlined style={{ fontSize: 11 }} />}
                </button>
                <span
                  style={{
                    width: 24, height: 24, borderRadius: "50%", background: meta.bg, color: meta.color,
                    fontSize: 12, fontWeight: 700, display: "inline-flex", alignItems: "center", justifyContent: "center", flexShrink: 0,
                  }}
                >
                  {idx + 1}
                </span>
                <span style={{ color: meta.color, fontSize: 15 }}>{TYPE_ICON[step.type]}</span>
                <Input
                  size="small"
                  value={step.name}
                  onChange={(e) => updateAt(idx, { ...step, name: e.target.value })}
                  style={{ width: 200, fontWeight: 600, borderColor: "transparent", background: "transparent" }}
                  placeholder="步骤名称"
                />
                <span className="soft-tag" style={{ color: meta.color, background: meta.bg }}>{meta.label}</span>
                <span className="soft-tag" style={{ color: "var(--apple-text-secondary)", background: "var(--apple-neutral-soft)" }}>
                  {GROUP_LABELS[step.group] || step.group}
                </span>

                <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 4 }}>
                  <Tooltip title={step.enabled ? "点击停用此步骤" : "点击启用此步骤"}>
                    <Switch size="small" checked={step.enabled} onChange={(v) => updateAt(idx, { ...step, enabled: v })} />
                  </Tooltip>
                  <Tooltip title={expanded ? "收起参数" : "配置参数"}>
                    <Button size="small" type="text" icon={<SettingOutlined />} onClick={() => toggleExpand(step.id)} />
                  </Tooltip>
                  <Button size="small" type="text" disabled={idx === 0} icon={<ArrowUpOutlined />} onClick={() => move(idx, -1)} />
                  <Button size="small" type="text" disabled={idx === steps.length - 1} icon={<ArrowDownOutlined />} onClick={() => move(idx, 1)} />
                  <Tooltip title="复制步骤">
                    <Button size="small" type="text" icon={<CopyOutlined />} onClick={() => copyAt(idx)} />
                  </Tooltip>
                  <Popconfirm title="删除该步骤？" onConfirm={() => removeAt(idx)} okText="删除" cancelText="取消">
                    <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                  </Popconfirm>
                </div>
              </div>
              {expanded && (
                <div style={{ padding: "4px 18px 16px 52px", borderTop: "1px solid var(--apple-hairline)" }}>
                  <div style={{ margin: "10px 0 12px 0" }}>
                    <Space wrap size={8}>
                      <Tag color={meta.color} style={{ borderRadius: 6 }}>{meta.label}</Tag>
                      <HelpTip title={meta.shortDesc} />
                    </Space>
                  </div>
                  <StepFields step={step} onChange={(next) => updateAt(idx, next)} packageScripts={packageScripts} />
                </div>
              )}
            </div>
          );
        })
      )}

    </div>
  );
};
