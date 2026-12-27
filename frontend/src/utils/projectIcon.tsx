// Author: zhangmengchao

import React from "react";
import { CoffeeOutlined, CodeOutlined, FileOutlined, GlobalOutlined, NodeIndexOutlined } from "@ant-design/icons";
import { PRESET_META } from "./stepFactory";

export function projectIconNode(type: string, fontSize = 20): React.ReactNode {
  const style = { fontSize };
  switch (type) {
    case "springboot": return <CoffeeOutlined style={style} />;
    case "web_dist": return <GlobalOutlined style={style} />;
    case "web_html": return <FileOutlined style={style} />;
    case "python": return <CodeOutlined style={style} />;
    default: return <NodeIndexOutlined style={style} />;
  }
}

export const ProjectTypeBadge: React.FC<{ type: string; size?: number }> = ({ type, size = 42 }) => {
  const meta = PRESET_META[type] || PRESET_META.custom;
  return (
    <span
      className="icon-badge"
      style={{
        width: size,
        height: size,
        background: meta.bg,
        color: meta.color,
        borderRadius: Math.round(size * 0.28),
      }}
    >
      {projectIconNode(type, Math.round(size * 0.52))}
    </span>
  );
};

export const PresetTypeTag: React.FC<{ type: string }> = ({ type }) => {
  const meta = PRESET_META[type] || PRESET_META.custom;
  return (
    <span className="soft-tag" style={{ color: meta.color, background: meta.bg }}>
      {meta.name}
    </span>
  );
};
