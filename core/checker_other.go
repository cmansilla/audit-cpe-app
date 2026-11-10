//go:build !windows

package core

// EsArchivoSoloNube verifica si el archivo tiene los atributos de archivo deshidratado (stub para no-windows).
func EsArchivoSoloNube(ruta string) bool {
	return false
}
