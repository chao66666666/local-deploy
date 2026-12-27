// Author: zhangmengchao

import React from "react";
import { Tooltip } from "antd";
import type { TooltipProps } from "antd";
import { InfoCircleOutlined } from "@ant-design/icons";

interface HelpTipProps {
  title: React.ReactNode;
  placement?: TooltipProps["placement"];
  maxWidth?: number;
}

export const HelpTip: React.FC<HelpTipProps> = ({ title, placement = "top", maxWidth = 420 }) => {
  return (
    <Tooltip
      title={<div style={{ whiteSpace: "pre-line", lineHeight: 1.65 }}>{title}</div>}
      placement={placement}
      mouseEnterDelay={0.15}
      mouseLeaveDelay={0.2}
      overlayStyle={{ maxWidth }}
      trigger={["hover", "focus"]}
    >
      <span
        className="help-tip-trigger"
        tabIndex={0}
        aria-label="查看提示说明"
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
        }}
      >
        <InfoCircleOutlined />
      </span>
    </Tooltip>
  );
};
