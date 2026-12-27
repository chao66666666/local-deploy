// Author: zhangmengchao

export interface LogLineView {
  seq: number;
  time: string;
  stepId: string;
  stepIndex: number;
  stream: string;
  line: string;
}

export interface TailSessionItem {
  sessionId: string;
  title: string;
  serverId: string;
  serverName: string;
  command: string;
  running: boolean;
  statusMsg: string;
  started: boolean;
  lines: LogLineView[];
  maxSeq: number;
}
