// Author: zhangmengchao

package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local-deploy/internal/model"
	"local-deploy/internal/pipeline"
	"local-deploy/internal/service"
	"local-deploy/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// 注册类型化事件，生成前端强类型事件 API
	application.RegisterEvent[model.LogEvent]("deploy:log")
	application.RegisterEvent[model.StepEvent]("deploy:step")
	application.RegisterEvent[model.ProgressEvent]("deploy:progress")
	application.RegisterEvent[model.TaskStatusEvent]("deploy:status")
	application.RegisterEvent[model.BatchStatusEvent]("batch:status")
	application.RegisterEvent[model.TailLogEvent]("tail:log")
	application.RegisterEvent[model.TailStatusEvent]("tail:status")
}

func main() {
	dataDir, err := store.ResolveDataDir()
	if err != nil {
		showFatalStartupError(err)
		return
	}
	db, err := store.Open(dataDir)
	if err != nil {
		showFatalStartupError(err)
		return
	}

	emit := func(name string, payload any) {
		app := application.Get()
		if app != nil {
			app.Event.Emit(name, payload)
		}
	}

	// 仓储层
	serverRepo := store.NewServerRepo(db)
	projectRepo := store.NewProjectRepo(db)
	historyRepo := store.NewHistoryRepo(db)
	settingRepo := store.NewSettingRepo(db)

	maxLogLinesFn := func() int {
		cfg := model.AppSettings{MaxLogLines: 10000}
		if err := settingRepo.GetJSON("app_settings", &cfg); err == nil && cfg.MaxLogLines > 0 {
			return cfg.MaxLogLines
		}
		return 10000
	}

	// 流水线引擎与调度器
	engine := pipeline.NewEngine(projectRepo, historyRepo, emit, nil, maxLogLinesFn)
	manager := pipeline.NewManager(engine, projectRepo, serverRepo, historyRepo, emit, maxLogLinesFn)

	// 组装对外暴露的 Services
	dialogService := service.NewDialogService(dataDir)
	serverService := service.NewServerService(serverRepo, projectRepo)
	projectService := service.NewProjectService(projectRepo, serverRepo, settingRepo)
	logTailService := service.NewLogTailService(serverRepo)
	settingService := service.NewSettingService(db, dataDir, serverRepo, projectRepo, settingRepo)
	deployService := service.NewDeployService(manager, historyRepo, db.Close)

	app := application.New(application.Options{
		Name:        "LocalDeploy",
		Description: "本地 SpringBoot / 前端 / Python 一键部署工具",
		Services: []application.Service{
			application.NewService(dialogService),
			application.NewService(serverService),
			application.NewService(projectService),
			application.NewService(logTailService),
			application.NewService(settingService),
			application.NewService(deployService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "LocalDeploy - 本地一键部署工具",
		Width:     1360,
		Height:    860,
		MinWidth:  1100,
		MinHeight: 720,
		URL:       "/",
		StartState: application.WindowStateMaximised,
	})

	if err := app.Run(); err != nil {
		_ = os.Stderr
		log.Printf("应用退出异常: %v", err)
	}
}
