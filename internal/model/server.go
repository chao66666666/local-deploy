// Author: zhangmengchao

package model

// Server 数据库实体，密码相关字段存 DPAPI 密文。
// Plain* 字段仅在内存中传递已解密或用户新输入的凭据，json:"-" 保证绝不外泄、绝不入库序列化。
type Server struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Username          string `json:"username"`
	AuthType          string `json:"authType"`
	PasswordEnc       string `json:"-"`
	PrivateKeyPath    string `json:"privateKeyPath"`
	PassphraseEnc     string `json:"-"`
	SudoPasswordEnc   string `json:"-"`
	Remark            string `json:"remark"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`

	PlainPassword     string `json:"-"`
	PlainPassphrase   string `json:"-"`
	PlainSudoPassword string `json:"-"`
}

// ServerInput 前端新增/编辑/测试连接的表单入参
type ServerInput struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthType        string `json:"authType"`
	Password        string `json:"password"`
	PrivateKeyPath  string `json:"privateKeyPath"`
	Passphrase      string `json:"passphrase"`
	SudoPassword    string `json:"sudoPassword"`
	Remark          string `json:"remark"`
}

// ServerDTO 返回给前端的安全视图，不含任何密码明文或密文
type ServerDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthType        string `json:"authType"`
	HasPassword     bool   `json:"hasPassword"`
	PrivateKeyPath  string `json:"privateKeyPath"`
	HasPassphrase   bool   `json:"hasPassphrase"`
	HasSudoPassword bool   `json:"hasSudoPassword"`
	Remark          string `json:"remark"`
	ProjectCount    int    `json:"projectCount"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// TestConnResult 连接测试结果
type TestConnResult struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	LatencyMs   int64  `json:"latencyMs"`
	OSInfo      string `json:"osInfo"`
	CurrentUser string `json:"currentUser"`
	SftpOK      bool   `json:"sftpOk"`
}

// RemoteDirEntry 远程目录条目
type RemoteDirEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

// RemoteDirListing 远程目录列表
type RemoteDirListing struct {
	Path    string            `json:"path"`
	Entries []RemoteDirEntry  `json:"entries"`
}
