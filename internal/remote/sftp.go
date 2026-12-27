// Author: zhangmengchao

package remote

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"local-deploy/internal/model"
)

// NewSFTPClient 创建 SFTP 客户端（调用方负责 Close）
func NewSFTPClient(client *ssh.Client) (*sftp.Client, error) {
	sc, err := sftp.NewClient(client)
	if err != nil {
		return nil, err
	}
	return sc, nil
}

type progressReader struct {
	r         io.Reader
	total     int64
	uploaded  int64
	lastEmit  time.Time
	onProg    func(uploaded, total int64)
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	pr.uploaded += int64(n)
	if time.Since(pr.lastEmit) >= 200*time.Millisecond || pr.uploaded == pr.total || err != nil {
		pr.lastEmit = time.Now()
		if pr.onProg != nil {
			pr.onProg(pr.uploaded, pr.total)
		}
	}
	return n, err
}

// UploadWithProgress 通过 SFTP 分块上传本地文件到远端路径，带进度回调与取消支持
func UploadWithProgress(ctx context.Context, client *ssh.Client, localFile string, remoteTmpFile string, onProgress func(uploaded, total int64)) error {
	localFile = filepath.Clean(localFile)
	src, err := os.Open(localFile)
	if err != nil {
		return fmt.Errorf("打开本地产物文件失败 (%s): %w", localFile, err)
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return fmt.Errorf("读取产物文件信息失败: %w", err)
	}
	total := info.Size()

	sc, err := NewSFTPClient(client)
	if err != nil {
		return fmt.Errorf("初始化 SFTP 客户端失败: %w", err)
	}
	defer sc.Close()

	remoteDir := path.Dir(filepath.ToSlash(remoteTmpFile))
	if err := sc.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("创建远端暂存目录失败 (%s): %w", remoteDir, err)
	}

	dst, err := sc.Create(remoteTmpFile)
	if err != nil {
		return fmt.Errorf("创建远端文件失败 (%s): %w", remoteTmpFile, err)
	}

	// 取消时主动关闭文件句柄，立即中断阻塞的读写
	doneCh := make(chan struct{})
	defer close(doneCh)
	go func() {
		select {
		case <-ctx.Done():
			_ = src.Close()
			_ = dst.Close()
		case <-doneCh:
		}
	}()

	buf := make([]byte, 128*1024)
	pr := &progressReader{
		r:      src,
		total:  total,
		onProg: onProgress,
	}
	_, copyErr := io.CopyBuffer(dst, pr, buf)
	// 不调用 dst.Sync()：fsync 属于 OpenSSH 扩展，部分精简 SFTP 服务端不支持会报 fsync not supported。
	// pkg/sftp 的 Close() 会先等待所有未完成的写入包确认完毕再发送 close，数据完整性已保证。
	closeErr := dst.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if copyErr != nil {
		return fmt.Errorf("SFTP 上传中断: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭远端文件失败: %w", closeErr)
	}
	if onProgress != nil {
		onProgress(total, total)
	}
	return nil
}

// ListDir 列出远端目录内容（目录排前，path 为空时定位用户默认目录）
func ListDir(ctx context.Context, client *ssh.Client, remotePath string) (*model.RemoteDirListing, error) {
	sc, err := NewSFTPClient(client)
	if err != nil {
		return nil, fmt.Errorf("打开 SFTP 失败: %w", err)
	}
	defer sc.Close()

	target := strings.TrimSpace(remotePath)
	if target == "" {
		wd, err := sc.Getwd()
		if err != nil {
			wd = "."
		}
		real, err := sc.RealPath(wd)
		if err == nil && real != "" {
			target = real
		} else {
			target = wd
		}
	}

	infos, err := sc.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf("读取远程目录失败 (%s): %w", target, err)
	}

	entries := make([]model.RemoteDirEntry, 0, len(infos))
	baseSlash := filepath.ToSlash(target)
	for _, info := range infos {
		name := info.Name()
		if name == "." || name == ".." {
			continue
		}
		fullPath := path.Join(baseSlash, name)
		entries = append(entries, model.RemoteDirEntry{
			Name:    name,
			Path:    fullPath,
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	return &model.RemoteDirListing{
		Path:    baseSlash,
		Entries: entries,
	}, nil
}

// MkdirAll 创建远端目录（优先 SFTP，权限受限时回退 SSH mkdir -p）
func MkdirAll(ctx context.Context, client *ssh.Client, remotePath string) error {
	sc, err := NewSFTPClient(client)
	if err == nil {
		defer sc.Close()
		if mkErr := sc.MkdirAll(remotePath); mkErr == nil {
			return nil
		}
	}
	script := "mkdir -p " + ShellQuote(remotePath)
	return ExecStream(ctx, client, ExecParams{
		Script:     script,
		TimeoutSec: 30,
	}, nil)
}
