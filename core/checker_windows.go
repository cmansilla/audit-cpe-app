//go:build windows

package core

import (
	"syscall"
)

const (
	fileAttributeReparsePoint = 0x00000400
	fileAttributeOffline      = 0x00001000
	invalidFileAttributes     = 0xFFFFFFFF
)

// EsArchivoSoloNube verifica si el archivo tiene los atributos de Windows de archivo deshidratado / solo en la nube.
func EsArchivoSoloNube(ruta string) bool {
	pUTF16, err := syscall.UTF16PtrFromString(ruta)
	if err != nil {
		return false
	}
	attrs, err := syscall.GetFileAttributes(pUTF16)
	if err != nil || attrs == invalidFileAttributes {
		return false
	}
	return (attrs & fileAttributeOffline) != 0
}
