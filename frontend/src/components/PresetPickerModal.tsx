// Author: zhangmengchao

import React from "react";
import { Col, Modal, Row } from "antd";
import {
  CoffeeOutlined,
  CodeOutlined,
  FileOutlined,
  GlobalOutlined,
  NodeIndexOutlined,
  RightOutlined,
} from "@ant-design/icons";
import { PRESET_META } from "../utils/stepFactory";
import { HelpTip } from "./HelpTip";

interface PresetPickerModalProps {
  open: boolean;
  onCancel: () => void;
  onPick: (presetId: string) => void;
}

const ICON_MAP: Record<string, React.ReactNode> = {
  java: <CoffeeOutlined />,
  web: <GlobalOutlined />,
  html: <FileOutlined />,
  python: <CodeOutlined />,
  custom: <NodeIndexOutlined />,
};

const ORDER = ["springboot", "web_dist", "web_html", "python", "custom"];

export const PresetPickerModal: React.FC<PresetPickerModalProps> = ({ open, onCancel, onPick }) => {
  return (
    <Modal
      title={
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <span style={{ fontSize: 20, fontWeight: 700, letterSpacing: "-0.02em" }}>新建部署项目</span>
          <HelpTip title="选择一个场景模板，后续只需填目录与服务器即可一键部署。" />
        </div>
      }
      open={open}
      onCancel={onCancel}
      footer={null}
      width={840}
    >
      <Row gutter={[14, 14]} style={{ marginTop: 18 }}>
        {ORDER.map((id) => {
          const meta = PRESET_META[id];
          return (
            <Col xs={24} sm={12} md={8} key={id} style={{ display: "flex" }}>
              <div
                className="preset-card-select"
                onClick={() => onPick(id)}
                style={{
                  flex: 1,
                  display: "flex",
                  flexDirection: "column",
                  "--preset-color": meta.color,
                  "--preset-tint": meta.bg,
                } as React.CSSProperties}
              >
                <div className="icon-badge" style={{ background: meta.bg, color: meta.color, marginBottom: 12 }}>
                  {ICON_MAP[meta.iconKey]}
                </div>
                <div style={{ fontSize: 15, fontWeight: 700, letterSpacing: "-0.012em", color: "var(--apple-text)", marginBottom: 6 }}>{meta.name}</div>
                <div style={{ fontSize: 12.5, color: "var(--apple-text-secondary)", lineHeight: 1.5, flex: 1 }}>{meta.tagline}</div>
                <div style={{ marginTop: 12, fontSize: 12.5, color: "var(--apple-blue)", fontWeight: 600, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <span>选择此模板</span>
                  <RightOutlined style={{ fontSize: 11 }} />
                </div>
              </div>
            </Col>
          );
        })}
      </Row>
    </Modal>
  );
};
