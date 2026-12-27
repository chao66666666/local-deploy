// Author: zhangmengchao

package remote

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"local-deploy/internal/model"
	"local-deploy/internal/security"
)

// ResolveSecrets 解密服务器凭据（优先使用内存中已设置的新密码/明文）
func ResolveSecrets(srv model.Server) (password string, passphrase string, sudoPassword string, err error) {
	password = srv.PlainPassword
	if password == "" && srv.PasswordEnc != "" {
		password, err = security.DecryptString(srv.PasswordEnc)
		if err != nil {
			return "", "", "", fmt.Errorf("解密服务器密码失败: %w", err)
		}
	}

	passphrase = srv.PlainPassphrase
	if passphrase == "" && srv.PassphraseEnc != "" {
		passphrase, err = security.DecryptString(srv.PassphraseEnc)
		if err != nil {
			return "", "", "", fmt.Errorf("解密密钥口令失败: %w", err)
		}
	}

	sudoPassword = srv.PlainSudoPassword
	if sudoPassword == "" && srv.SudoPasswordEnc != "" {
		sudoPassword, err = security.DecryptString(srv.SudoPasswordEnc)
		if err != nil {
			return "", "", "", fmt.Errorf("解密 sudo 密码失败: %w", err)
		}
	}
	if sudoPassword == "" {
		sudoPassword = password
	}
	return password, passphrase, sudoPassword, nil
}

// Dial 建立 SSH 连接，支持 ctx 取消与超时控制
func Dial(ctx context.Context, srv model.Server) (*ssh.Client, error) {
	password, passphrase, _, err := ResolveSecrets(srv)
	if err != nil {
		return nil, err
	}

	authMethods := make([]ssh.AuthMethod, 0)
	if srv.AuthType == "key" && srv.PrivateKeyPath != "" {
		keyBytes, err := os.ReadFile(srv.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("读取私钥文件失败 (%s): %w", srv.PrivateKeyPath, err)
		}
		var signer ssh.Signer
		if passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
		if password != "" {
			authMethods = append(authMethods, ssh.Password(password))
		}
	} else if password != "" {
		authMethods = append(authMethods, ssh.Password(password))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("未配置登录凭据，请填写密码或选择私钥文件")
	}

	port := srv.Port
	if port <= 0 {
		port = 22
	}
	addr := net.JoinHostPort(srv.Host, strconv.Itoa(port))

	config := &ssh.ClientConfig{
		User:            srv.Username,
		Auth:            authMethods,
		Timeout:         10 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 内网可信环境开箱即用
	}

	var d net.Dialer
	netConn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("连接服务器 %s 失败: %w", addr, err)
	}

	// 握手期间设置 deadline，并监听 ctx 取消立即关闭底层 socket
	_ = netConn.SetDeadline(time.Now().Add(15 * time.Second))
	handshakeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = netConn.Close()
		case <-handshakeDone:
		}
	}()

	sshConn, chans, reqs, err := ssh.NewClientConn(netConn, addr, config)
	close(handshakeDone)
	if err != nil {
		_ = netConn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("SSH 认证/握手失败 (%s): %w", addr, err)
	}
	_ = netConn.SetDeadline(time.Time{})

	client := ssh.NewClient(sshConn, chans, reqs)
	return client, nil
}

// runQuick 执行简单远程命令并收集标准输出（用于测试连接探测系统信息）
func runQuick(client *ssh.Client, cmd string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	var out bytes.Buffer
	session.Stdout = &out
	err = session.Run(cmd)
	return strings.TrimSpace(out.String()), err
}

// TestConnection 测试 SSH 连接与 SFTP 可用性
func TestConnection(ctx context.Context, srv model.Server) *model.TestConnResult {
	start := time.Now()
	client, err := Dial(ctx, srv)
	if err != nil {
		return &model.TestConnResult{
			Success: false,
			Message: err.Error(),
		}
	}
	defer client.Close()

	latency := time.Since(start).Milliseconds()
	osInfo, _ := runQuick(client, "uname -srm 2>/dev/null || uname -a")
	currentUser, _ := runQuick(client, "whoami 2>/dev/null || id -un")

	sftpOK := false
	sftpMsg := ""
	sc, err := NewSFTPClient(client)
	if err != nil {
		sftpMsg = "（注意：SFTP 子系统不可用，后续文件上传将失败：" + err.Error() + "）"
	} else {
		sftpOK = true
		_ = sc.Close()
	}

	msg := fmt.Sprintf("连接成功！耗时 %dms · %s · 当前用户: %s", latency, osInfo, currentUser)
	if !sftpOK {
		msg += sftpMsg
	}

	return &model.TestConnResult{
		Success:     true,
		Message:     msg,
		LatencyMs:   latency,
		OSInfo:      osInfo,
		CurrentUser: currentUser,
		SftpOK:      sftpOK,
	}
}
