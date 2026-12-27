// Author: zhangmengchao

package service

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// isDialogCancelErr 识别用户在原生对话框点击取消/Esc 时底层返回的 HRESULT 取消错误
func isDialogCancelErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") ||
		strings.Contains(msg, "cancelled") ||
		strings.Contains(msg, "canceled") ||
		strings.Contains(msg, "0x800704c7")
}

type DialogService struct {
	dataDir string
}

func NewDialogService(dataDir string) *DialogService {
	return &DialogService{dataDir: dataDir}
}

// PickDirectory 弹出目录选择框，取消时返回 ("", nil)
func (s *DialogService) PickDirectory(title string, defaultDir string) (string, error) {
	dlg := application.Get().Dialog.OpenFile().SetTitle(title)
	if defaultDir != "" {
		dlg = dlg.SetDirectory(defaultDir)
	}
	selected, err := dlg.CanChooseFiles(false).CanChooseDirectories(true).PromptForSingleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return "", nil
		}
		return "", fmt.Errorf("打开目录选择框失败: %w", err)
	}
	if selected == "." {
		return "", nil
	}
	return selected, nil
}

// PickFiles 弹出文件多选框（Windows 原生对话框不支持文件与目录混选，UI 分开提供按钮）
func (s *DialogService) PickFiles(title string, defaultDir string, filterName string, filterPattern string) ([]string, error) {
	dlg := application.Get().Dialog.OpenFile().SetTitle(title)
	if defaultDir != "" {
		dlg = dlg.SetDirectory(defaultDir)
	}
	if filterName != "" && filterPattern != "" {
		dlg = dlg.AddFilter(filterName, filterPattern)
	}
	selected, err := dlg.CanChooseFiles(true).CanChooseDirectories(false).PromptForMultipleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("打开文件选择框失败: %w", err)
	}
	if selected == nil {
		return []string{}, nil
	}
	return selected, nil
}

// SaveExportFile 弹出文件保存框，取消时返回 ("", nil)
func (s *DialogService) SaveExportFile(title string, defaultName string, filterName string, filterPattern string) (string, error) {
	dlg := application.Get().Dialog.SaveFile().SetButtonText("保存")
	_ = title
	if defaultName != "" {
		dlg = dlg.SetFilename(defaultName)
	}
	if filterName != "" && filterPattern != "" {
		dlg = dlg.AddFilter(filterName, filterPattern)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return "", nil
		}
		return "", fmt.Errorf("打开保存对话框失败: %w", err)
	}
	if path == "." {
		return "", nil
	}
	return path, nil
}

// OpenDataDir 在资源管理器中打开数据目录
func (s *DialogService) OpenDataDir() error {
	cmd := exec.Command("explorer", s.dataDir)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("打开数据目录失败: %w", err)
	}
	return nil
}
