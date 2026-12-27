//go:build windows

// Author: zhangmengchao

package security

import (
	"encoding/base64"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DATA_BLOB 对应 Windows crypt32.h 中的 DATA_BLOB 结构
type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32           = windows.NewLazySystemDLL("crypt32.dll")
	procCryptProtect  = crypt32.NewProc("CryptProtectData")
	procCryptUnprot   = crypt32.NewProc("CryptUnprotectData")
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procLocalFree     = kernel32.NewProc("LocalFree")
)

// byteSliceToBlob 把 Go 字节切片包装为 DATA_BLOB
func byteSliceToBlob(b []byte) dataBlob {
	var ptr *byte
	if len(b) > 0 {
		ptr = &b[0]
	}
	return dataBlob{
		cbData: uint32(len(b)),
		pbData: ptr,
	}
}

// blobToByteSlice 拷贝 C 侧返回的内存到 Go 切片，并调用 LocalFree 释放
func blobToByteSliceAndFree(b *dataBlob) []byte {
	defer procLocalFree.Call(uintptr(unsafe.Pointer(b.pbData)))
	if b.cbData == 0 || b.pbData == nil {
		return []byte{}
	}
	out := make([]byte, b.cbData)
	src := unsafe.Slice(b.pbData, b.cbData)
	copy(out, src)
	return out
}

// EncryptString 使用当前 Windows 用户维度的 DPAPI 加密字符串，返回 Base64 密文
func EncryptString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	plainBytes := []byte(plain)
	inBlob := byteSliceToBlob(plainBytes)
	outBlob := dataBlob{}

	// 参数：pDataIn, szDataDescr(NULL), pOptionalEntropy(NULL), pvReserved(NULL), pPromptStruct(NULL), dwFlags(0), pDataOut
	r1, _, callErr := procCryptProtect.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(plainBytes)
	runtime.KeepAlive(&inBlob)
	runtime.KeepAlive(&outBlob)

	if r1 == 0 {
		return "", fmt.Errorf("DPAPI 加密失败: %v", callErr)
	}
	cipherBytes := blobToByteSliceAndFree(&outBlob)
	return base64.StdEncoding.EncodeToString(cipherBytes), nil
}

// DecryptString 解密 Base64 编码的 DPAPI 密文
func DecryptString(cipherB64 string) (string, error) {
	if cipherB64 == "" {
		return "", nil
	}
	cipherBytes, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", fmt.Errorf("密文 Base64 格式错误: %w", err)
	}
	inBlob := byteSliceToBlob(cipherBytes)
	outBlob := dataBlob{}

	r1, _, callErr := procCryptUnprot.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(cipherBytes)
	runtime.KeepAlive(&inBlob)
	runtime.KeepAlive(&outBlob)

	if r1 == 0 {
		return "", fmt.Errorf("DPAPI 解密失败（可能更换了 Windows 用户或电脑）: %v", callErr)
	}
	plainBytes := blobToByteSliceAndFree(&outBlob)
	return string(plainBytes), nil
}
