// Author: zhangmengchao

package service

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
	"local-deploy/internal/store"
)

type tailSession struct {
	sessionID string
	cancel    context.CancelFunc
	seq       atomic.Int64
}

type LogTailService struct {
	servers  *store.ServerRepo
	mu       sync.Mutex
	sessions map[string]*tailSession
}

func NewLogTailService(servers *store.ServerRepo) *LogTailService {
	return &LogTailService{
		servers:  servers,
		sessions: make(map[string]*tailSession),
	}
}

func emitEvent(name string, payload any) {
	app := application.Get()
	if app != nil {
		app.Event.Emit(name, payload)
	}
}

func (s *LogTailService) emitStatus(sessionID string, running bool, message string) {
	emitEvent("tail:status", model.TailStatusEvent{
		SessionID: sessionID,
		Running:   running,
		Message:   message,
	})
}

// StartTail 启动一个独立的远程日志追踪会话（幂等：同 sessionID 先停旧再启新）
func (s *LogTailService) StartTail(serverID string, sessionID string, command string) error {
	if strings.TrimSpace(sessionID) == "" {
		return &simpleError{msg: "会话 ID 不能为空"}
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return &simpleError{msg: "请输入要执行的日志追踪命令"}
	}
	srv, err := s.servers.GetByID(serverID)
	if err != nil || srv == nil {
		return &simpleError{msg: "所选服务器不存在，请重新选择"}
	}

	_ = s.StopTail(sessionID)

	ctx, cancel := context.WithCancel(context.Background())
	sess := &tailSession{sessionID: sessionID, cancel: cancel}

	s.mu.Lock()
	s.sessions[sessionID] = sess
	s.mu.Unlock()

	s.emitStatus(sessionID, true, "正在连接服务器...")

	go func() {
		defer func() {
			s.mu.Lock()
			if cur, ok := s.sessions[sessionID]; ok && cur == sess {
				delete(s.sessions, sessionID)
			}
			s.mu.Unlock()
		}()

		dialCtx, dialCancel := context.WithTimeout(ctx, 20*time.Second)
		client, err := remote.Dial(dialCtx, *srv)
		dialCancel()
		if err != nil {
			if ctx.Err() != nil {
				s.emitStatus(sessionID, false, "已停止追踪")
			} else {
				s.emitStatus(sessionID, false, "连接服务器失败："+err.Error())
			}
			return
		}
		defer client.Close()

		if ctx.Err() != nil {
			s.emitStatus(sessionID, false, "已停止追踪")
			return
		}
		s.emitStatus(sessionID, true, "实时追踪中")

		runErr := remote.RunTail(ctx, client, command, func(stream string, line string) {
			if len(line) > 8000 {
				line = line[:8000] + " ...(超长行已截断)"
			}
			seq := sess.seq.Add(1)
			emitEvent("tail:log", model.TailLogEvent{
				SessionID: sessionID,
				Seq:       seq,
				Line:      line,
				Time:      time.Now().Format("15:04:05"),
			})
		})

		if ctx.Err() != nil {
			s.emitStatus(sessionID, false, "已停止追踪")
			return
		}
		msg := "远程日志追踪已结束"
		if runErr != nil {
			msg = "远程日志连接断开：" + runErr.Error()
		}
		s.emitStatus(sessionID, false, msg)
	}()

	return nil
}

func (s *LogTailService) StopTail(sessionID string) error {
	s.mu.Lock()
	sess, ok := s.sessions[sessionID]
	if ok {
		delete(s.sessions, sessionID)
	}
	s.mu.Unlock()

	if ok {
		sess.cancel()
		s.emitStatus(sessionID, false, "已停止追踪")
	}
	return nil
}

func (s *LogTailService) ServiceShutdown() error {
	s.mu.Lock()
	list := make([]*tailSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		list = append(list, sess)
	}
	s.sessions = make(map[string]*tailSession)
	s.mu.Unlock()

	for _, sess := range list {
		sess.cancel()
	}
	return nil
}

type simpleError struct {
	msg string
}

func (e *simpleError) Error() string {
	return e.msg
}
