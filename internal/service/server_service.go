// Author: zhangmengchao

package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
	"local-deploy/internal/security"
	"local-deploy/internal/store"
)

type ServerService struct {
	servers  *store.ServerRepo
	projects *store.ProjectRepo
}

func NewServerService(servers *store.ServerRepo, projects *store.ProjectRepo) *ServerService {
	return &ServerService{servers: servers, projects: projects}
}

func (s *ServerService) ListServers() ([]model.ServerDTO, error) {
	return s.servers.ListDTOs()
}

// normalizeServerInput 校验并组装 Server 实体（处理密码留空不修改逻辑）
func (s *ServerService) buildServerFromInput(input model.ServerInput, existing *model.Server) (*model.Server, error) {
	host := strings.TrimSpace(input.Host)
	username := strings.TrimSpace(input.Username)
	if host == "" {
		return nil, fmt.Errorf("请填写服务器地址（IP 或域名）")
	}
	if username == "" {
		return nil, fmt.Errorf("请填写 SSH 登录用户名")
	}
	port := input.Port
	if port <= 0 {
		port = 22
	}
	if port > 65535 {
		return nil, fmt.Errorf("SSH 端口无效: %d", port)
	}
	authType := input.AuthType
	if authType == "" {
		authType = "password"
	}
	if authType != "password" && authType != "key" {
		return nil, fmt.Errorf("不支持的认证方式: %s", authType)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = host
	}

	srv := &model.Server{
		ID:             input.ID,
		Name:           name,
		Host:           host,
		Port:           port,
		Username:       username,
		AuthType:       authType,
		PrivateKeyPath: strings.TrimSpace(input.PrivateKeyPath),
		Remark:         strings.TrimSpace(input.Remark),
	}

	if authType == "key" {
		if srv.PrivateKeyPath == "" {
			return nil, fmt.Errorf("选择了私钥认证，请选择私钥文件路径")
		}
		if _, err := os.Stat(srv.PrivateKeyPath); err != nil {
			return nil, fmt.Errorf("私钥文件不存在: %s", srv.PrivateKeyPath)
		}
	}

	// 密码：新填的加密保存；留空则沿用旧密文
	if input.Password != "" {
		enc, err := security.EncryptString(input.Password)
		if err != nil {
			return nil, err
		}
		srv.PasswordEnc = enc
	} else if existing != nil {
		srv.PasswordEnc = existing.PasswordEnc
	}

	if input.Passphrase != "" {
		enc, err := security.EncryptString(input.Passphrase)
		if err != nil {
			return nil, err
		}
		srv.PassphraseEnc = enc
	} else if existing != nil {
		srv.PassphraseEnc = existing.PassphraseEnc
	}

	if input.SudoPassword != "" {
		enc, err := security.EncryptString(input.SudoPassword)
		if err != nil {
			return nil, err
		}
		srv.SudoPasswordEnc = enc
	} else if existing != nil {
		srv.SudoPasswordEnc = existing.SudoPasswordEnc
	}

	if authType == "password" && srv.PasswordEnc == "" {
		// 允许保存但连接时会提示无凭据；如果是 key 认证无密码则允许
	}
	return srv, nil
}

func (s *ServerService) SaveServer(input model.ServerInput) (*model.ServerDTO, error) {
	now := time.Now().Format(time.RFC3339Nano)
	if input.ID != "" {
		existing, err := s.servers.GetByID(input.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, fmt.Errorf("要编辑的服务器不存在")
		}
		srv, err := s.buildServerFromInput(input, existing)
		if err != nil {
			return nil, err
		}
		srv.CreatedAt = existing.CreatedAt
		srv.UpdatedAt = now
		if err := s.servers.Update(srv); err != nil {
			return nil, fmt.Errorf("保存服务器失败: %w", err)
		}
		names, _ := s.servers.GetProjectNamesByServer(srv.ID)
		dto := store.ToServerDTO(srv)
		dto.ProjectCount = len(names)
		return &dto, nil
	}

	srv, err := s.buildServerFromInput(input, nil)
	if err != nil {
		return nil, err
	}
	srv.ID = uuid.NewString()
	srv.CreatedAt = now
	srv.UpdatedAt = now
	if err := s.servers.Create(srv); err != nil {
		return nil, fmt.Errorf("创建服务器失败: %w", err)
	}
	dto := store.ToServerDTO(srv)
	return &dto, nil
}

func (s *ServerService) DeleteServer(id string) error {
	names, err := s.servers.GetProjectNamesByServer(id)
	if err != nil {
		return err
	}
	if len(names) > 0 {
		shown := names
		if len(shown) > 6 {
			shown = shown[:6]
		}
		return fmt.Errorf("该服务器正被 %d 个项目使用（%s 等），请先将这些项目修改到其他服务器或删除后再操作", len(names), strings.Join(shown, "、"))
	}
	return s.servers.Delete(id)
}

func (s *ServerService) TestServerConnection(input model.ServerInput) (*model.TestConnResult, error) {
	var existing *model.Server
	if input.ID != "" {
		ex, err := s.servers.GetByID(input.ID)
		if err != nil {
			return nil, err
		}
		existing = ex
	}
	srv, err := s.buildServerFromInput(input, existing)
	if err != nil {
		return &model.TestConnResult{Success: false, Message: err.Error()}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return remote.TestConnection(ctx, *srv), nil
}

func (s *ServerService) dialServer(ctx context.Context, serverID string) (*model.Server, error) {
	srv, err := s.servers.GetByID(serverID)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("服务器不存在")
	}
	return srv, nil
}

func (s *ServerService) ListRemoteDir(serverID string, remotePath string) (*model.RemoteDirListing, error) {
	srv, err := s.dialServer(context.Background(), serverID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := remote.Dial(ctx, *srv)
	if err != nil {
		return nil, fmt.Errorf("连接服务器失败: %w", err)
	}
	defer client.Close()

	listing, err := remote.ListDir(ctx, client, remotePath)
	if err != nil {
		return nil, err
	}
	return listing, nil
}

func (s *ServerService) CreateRemoteDir(serverID string, remotePath string) error {
	remotePath = strings.TrimSpace(remotePath)
	if remotePath == "" || !strings.HasPrefix(remotePath, "/") {
		return fmt.Errorf("请输入以 / 开头的完整目录路径")
	}
	srv, err := s.dialServer(context.Background(), serverID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := remote.Dial(ctx, *srv)
	if err != nil {
		return fmt.Errorf("连接服务器失败: %w", err)
	}
	defer client.Close()

	return remote.MkdirAll(ctx, client, remotePath)
}
