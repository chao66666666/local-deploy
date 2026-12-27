// Author: zhangmengchao

// Package testutil 仅供集成测试使用（不被任何非测试代码引用，不会编译进正式 exe）。
package testutil

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SSHTestServer 回环 SSH+SFTP 测试服务器：exec 桥接真实 MSYS bash/sh，SFTP 映射到本机临时目录
type SSHTestServer struct {
	Addr         string
	Password     string
	BashPath     string
	ShPath       string
	TmpWinDir    string // MSYS /tmp 对应的真实 Windows 目录
	RootLocalDir string // 非 /tmp、非盘符开头的虚拟路径映射根目录

	listener net.Listener
	stopCh   chan struct{}
	once     sync.Once
	wg       sync.WaitGroup
}

// StartSSHTestServer 启动回环测试服务器；若找不到 MSYS bash 则 t.Skip
func StartSSHTestServer(t *testing.T) *SSHTestServer {
	t.Helper()
	bashPath, shPath := findGitBash(t)
	out, err := exec.Command(bashPath, "-c", "cygpath -w /tmp").CombinedOutput()
	if err != nil {
		t.Fatalf("cygpath /tmp failed: %v (%s)", err, string(out))
	}
	tmpWin := strings.TrimSpace(string(out))

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}

	password := "test-pass-123"
	config := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if string(pass) == password {
				return nil, nil
			}
			return nil, fmt.Errorf("password rejected")
		},
	}
	config.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &SSHTestServer{
		Addr:         ln.Addr().String(),
		Password:     password,
		BashPath:     bashPath,
		ShPath:       shPath,
		TmpWinDir:    tmpWin,
		RootLocalDir: t.TempDir(),
		listener:     ln,
		stopCh:       make(chan struct{}),
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func(c net.Conn) {
				defer s.wg.Done()
				s.handleConn(c, config)
			}(conn)
		}
	}()

	t.Cleanup(s.Close)
	return s
}

func (s *SSHTestServer) Close() {
	s.once.Do(func() {
		close(s.stopCh)
		_ = s.listener.Close()
	})
	s.wg.Wait()
}

func (s *SSHTestServer) HostPort() (string, int) {
	host, portStr, _ := net.SplitHostPort(s.Addr)
	port := 0
	_, _ = fmt.Sscanf(portStr, "%d", &port)
	return host, port
}

// ToMSYSPath 把 Windows 路径转换为 MSYS 的 /c/... 形式（同时以 / 开头满足远端绝对路径校验）
func (s *SSHTestServer) ToMSYSPath(t *testing.T, winPath string) string {
	t.Helper()
	out, err := exec.Command(s.BashPath, "-c", "cygpath -u \"$1\"", "_", winPath).CombinedOutput()
	if err != nil {
		t.Fatalf("cygpath -u failed for %s: %v (%s)", winPath, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func findGitBash(t *testing.T) (string, string) {
	t.Helper()
	candidates := make([]string, 0)
	if env := os.Getenv("GIT_BASH"); env != "" {
		candidates = append(candidates, env)
	}
	if gitExe, err := exec.LookPath("git"); err == nil {
		dir := filepath.Dir(gitExe)
		candidates = append(candidates,
			filepath.Join(dir, "bash.exe"),
			filepath.Join(dir, "..", "bin", "bash.exe"),
		)
	}
	candidates = append(candidates,
		`D:\user\app_install\git\Git\bin\bash.exe`,
		`C:\Program Files\Git\bin\bash.exe`,
		`C:\Program Files (x86)\Git\bin\bash.exe`,
	)
	for _, bash := range candidates {
		if _, err := os.Stat(bash); err == nil {
			sh := filepath.Join(filepath.Dir(bash), "sh.exe")
			if _, err := os.Stat(sh); err == nil {
				return bash, sh
			}
			return bash, bash
		}
	}
	t.Skip("未找到 MSYS bash.exe，跳过真实 shell 集成测试")
	return "", ""
}

func (s *SSHTestServer) handleConn(netConn net.Conn, config *ssh.ServerConfig) {
	defer netConn.Close()
	serverConn, chans, reqs, err := ssh.NewServerConn(netConn, config)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go ssh.DiscardRequests(reqs)

	go func() {
		<-s.stopCh
		_ = serverConn.Close()
	}()

	for newCh := range chans {
		if newCh.ChannelType() == "session" {
			ch, chReqs, err := newCh.Accept()
			if err != nil {
				continue
			}
			go s.handleSession(ch, chReqs)
		} else {
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
		}
	}
}

func readSSHString(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	l := binary.BigEndian.Uint32(payload[:4])
	if uint32(len(payload[4:])) < l {
		return ""
	}
	return string(payload[4 : 4+l])
}

func (s *SSHTestServer) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	sessionClosed := make(chan struct{})
	var closeOnce sync.Once
	defer closeOnce.Do(func() { close(sessionClosed) })

	for req := range reqs {
		switch req.Type {
		case "exec":
			command := readSSHString(req.Payload)
			_ = req.Reply(true, nil)
			go s.runExec(ch, command, sessionClosed)
		case "subsystem":
			name := readSSHString(req.Payload)
			if name == "sftp" {
				_ = req.Reply(true, nil)
				srv := sftp.NewRequestServer(ch, s.handlers())
				go func() {
					_ = srv.Serve()
					_ = ch.Close()
				}()
			} else {
				_ = req.Reply(false, nil)
			}
		case "env":
			_ = req.Reply(true, nil)
		default:
			_ = req.Reply(false, nil)
		}
	}
	// reqs channel 关闭表示客户端已关闭 channel 连接（区别于正常 stdin EOF）
	closeOnce.Do(func() { close(sessionClosed) })
}

func (s *SSHTestServer) runExec(ch ssh.Channel, command string, sessionClosed <-chan struct{}) {
	defer func() {
		_ = ch.Close()
	}()

	shellExe := s.BashPath
	if strings.Contains(command, "sh -s") && !strings.Contains(command, "bash -s") {
		shellExe = s.ShPath
	}

	var stdinSrc io.Reader = ch
	if strings.Contains(command, "sudo -S") {
		br := bufio.NewReader(ch)
		line, err := br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) != s.Password {
			_, _ = ch.Stderr().Write([]byte("sudo: authentication failure\n"))
			sendExitStatus(ch, 1)
			return
		}
		stdinSrc = br
	}

	// 把 /tmp 开头映射为 MSYS 原生 /tmp（与 SFTP 映射到 TmpWinDir 一致）
	scriptReader := io.Reader(stdinSrc)
	_ = scriptReader

	// 普通命令（如 uname -srm、whoami）使用 bash -c 执行；含 -s 的使用 -s 从 stdin 读脚本
	isStdinScript := strings.Contains(command, "-s")
	var cmd *exec.Cmd
	if isStdinScript {
		cmd = exec.Command(shellExe, "-s")
	} else {
		cmd = exec.Command(shellExe, "-c", command)
	}
	cmd.Env = append(os.Environ(), "MSYS=winsymlinks:nativestrict")
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		sendExitStatus(ch, 1)
		return
	}
	cmd.Stdout = ch
	cmd.Stderr = ch.Stderr()

	if err := cmd.Start(); err != nil {
		_, _ = ch.Stderr().Write([]byte(err.Error()))
		sendExitStatus(ch, 1)
		return
	}

	go func() {
		if isStdinScript {
			_, _ = io.Copy(stdinPipe, stdinSrc)
		}
		_ = stdinPipe.Close()
	}()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var code int
	select {
	case err := <-waitCh:
		code = 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			} else {
				code = 1
			}
		}
	case <-sessionClosed:
		_ = cmd.Process.Kill()
		<-waitCh
		code = 130
	case <-s.stopCh:
		_ = cmd.Process.Kill()
		<-waitCh
		code = 130
	}
	sendExitStatus(ch, code)
}

func sendExitStatus(ch ssh.Channel, code int) {
	_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: uint32(code)}))
}

// mapPath 把客户端发来的虚拟 SFTP 路径映射到本机物理目录
func (s *SSHTestServer) mapPath(v string) string {
	v = strings.ReplaceAll(v, "\\", "/")
	p := path.Clean("/" + strings.TrimLeft(v, "/"))

	if p == "/tmp" || strings.HasPrefix(p, "/tmp/") {
		sub := strings.TrimPrefix(p, "/tmp")
		return filepath.Join(s.TmpWinDir, filepath.FromSlash(sub))
	}
	// MSYS 盘符路径 /c/foo/bar -> C:\foo\bar
	if len(p) >= 2 {
		c := p[1]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if isAlpha && (len(p) == 2 || p[2] == '/') {
			drive := strings.ToUpper(string(c))
			rest := ""
			if len(p) > 3 {
				rest = filepath.FromSlash(p[3:])
			}
			return drive + `:\` + rest
		}
	}
	return filepath.Join(s.RootLocalDir, filepath.FromSlash(strings.TrimPrefix(p, "/")))
}

func (s *SSHTestServer) handlers() sftp.Handlers {
	h := &diskHandlers{srv: s}
	return sftp.Handlers{
		FileGet:  h,
		FilePut:  h,
		FileCmd:  h,
		FileList: h,
	}
}

type diskHandlers struct {
	srv *SSHTestServer
}

func (h *diskHandlers) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return os.Open(h.srv.mapPath(r.Filepath))
}

func (h *diskHandlers) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	local := h.srv.mapPath(r.Filepath)
	if err := os.MkdirAll(filepath.Dir(local), 0755); err != nil {
		return nil, err
	}
	flags := os.O_CREATE | os.O_RDWR
	if r.Pflags().Trunc {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(local, flags, 0644)
}

func (h *diskHandlers) Filecmd(r *sftp.Request) error {
	p := h.srv.mapPath(r.Filepath)
	switch r.Method {
	case "Mkdir":
		return os.MkdirAll(p, 0755)
	case "Remove", "Rmdir":
		return os.Remove(p)
	case "Rename", "PosixRename":
		return os.Rename(p, h.srv.mapPath(r.Target))
	case "Setstat":
		if r.AttrFlags().Permissions {
			_ = os.Chmod(p, os.FileMode(r.Attributes().Mode))
		}
		return nil
	case "StatVFS":
		return nil
	default:
		return nil
	}
}

func (h *diskHandlers) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	p := h.srv.mapPath(r.Filepath)
	if r.Method == "Stat" || r.Method == "Lstat" {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		return &sliceLister{items: []os.FileInfo{info}}, nil
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	infos := make([]os.FileInfo, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err == nil {
			infos = append(infos, info)
		}
	}
	return &sliceLister{items: infos}, nil
}

type sliceLister struct {
	items []os.FileInfo
}

func (l *sliceLister) ListAt(p []os.FileInfo, off int64) (int, error) {
	if off >= int64(len(l.items)) {
		return 0, io.EOF
	}
	n := copy(p, l.items[off:])
	if off+int64(n) >= int64(len(l.items)) {
		return n, io.EOF
	}
	return n, nil
}
