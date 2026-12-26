# LocalDeploy — 本地项目一键部署工具

把本地 SpringBoot / 前端 / Python 项目的「打包 → 上传 Linux → 执行部署/重启脚本 → tail 观察日志」全流程自动化为一次点击。

## 核心特性

- **三种核心场景开箱即用模板 + 通用自定义流水线**：统一抽象为 5 类原子步骤（本地命令、打包收集、上传落位、远程 Shell、日志观察），支持在「模板参数配置」与「流水线编排（高级）」两个视图间无缝切换。
- **安全可靠的上传与回滚**：SFTP 先传服务器暂存目录 → 远端预解压验证 → 站点目录之外安全备份 → 原子替换/解压落位 → 历史记录一键回滚。
- **智能本地识别**：选择本地项目目录自动识别 `pom.xml`（SpringBoot）、`package.json`（自动列出 `npm run build` 等脚本供选择）、`requirements.txt`/`main.py`（Python 默认排除 venv/.git 并保护线上虚拟环境）。
- **效率功能**：跳过构建快速发布、批量勾选串行部署、多标签远程日志中心（跨页面切换不中断）、部署历史完整日志导出、配置 JSON 导入导出。
- **本地持久化与安全**：所有项目、服务器、脚本配置存入 `%APPDATA%\LocalDeploy\deploy.db`（SQLite），密码使用 Windows DPAPI 加密。

## 技术栈

- 后端：Go 1.27 + Wails v3.2.0 + `golang.org/x/crypto/ssh` + `github.com/pkg/sftp` + `modernc.org/sqlite`（纯 Go，CGO=0 可编译）
- 前端：React 18 + TypeScript + Vite + Ant Design 5 + react-router-dom（Apple Design 视觉与材质风格）

## 开发与打包

- **开发热更新**：`wails3 task dev`（或 `wails3 dev`）
- **打包便携单文件 exe（双击即用）**：`wails3 task build` 或 `powershell -ExecutionPolicy Bypass -File scripts\build-exe.ps1`（产物：`bin/local-deploy.exe`）
- **打包 NSIS 安装包**：安装 NSIS 后执行 `powershell -ExecutionPolicy Bypass -File scripts\package-nsis.ps1`

完整的打包步骤、参数说明、NSIS 安装指引与常见问题请参阅根目录的 **[《打包说明.md》](./打包说明.md)**。
