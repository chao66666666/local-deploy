//go:build !windows

// Author: zhangmengchao

package security

import "encoding/base64"

// EncryptString 非 Windows 平台仅作测试兼容的 Base64 编码
func EncryptString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return base64.StdEncoding.EncodeToString([]byte(plain)), nil
}

// DecryptString 非 Windows 平台 Base64 解码
func DecryptString(cipherB64 string) (string, error) {
	if cipherB64 == "" {
		return "", nil
	}
	b, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
