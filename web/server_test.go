package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHandleServePDF_SecurityValidations(t *testing.T) {
	s := &ServidorWeb{
		miRUC: "10088894443",
	}

	// Caso 1: Ruta vacía
	req := httptest.NewRequest(http.MethodGet, "/api/pdf", nil)
	w := httptest.NewRecorder()
	s.handleServePDF(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Esperaba 400 para ruta vacía, obtuvo %d", w.Code)
	}

	// Caso 2: Extensión no permitida (CWE-22 / intento de lectura de archivo arbitrario)
	req = httptest.NewRequest(http.MethodGet, "/api/pdf?path=/etc/passwd", nil)
	w = httptest.NewRecorder()
	s.handleServePDF(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Esperaba 400 para archivo no-PDF (/etc/passwd), obtuvo %d", w.Code)
	}

	// Caso 3: Path traversal fuera del directorio de trabajo activo (CWE-22)
	tmpDir := t.TempDir()
	s.rutaActual = filepath.Join(tmpDir, "trabajo")
	os.MkdirAll(s.rutaActual, 0755)

	// Archivo fuera de rutaActual
	fueraPDF := filepath.Join(tmpDir, "secreto.pdf")
	os.WriteFile(fueraPDF, []byte("%PDF-1.4 test"), 0644)

	req = httptest.NewRequest(http.MethodGet, "/api/pdf?path="+fueraPDF, nil)
	w = httptest.NewRecorder()
	s.handleServePDF(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Esperaba 403 Forbidden para archivo fuera de rutaActual, obtuvo %d", w.Code)
	}

	// Caso 4: Archivo válido dentro del directorio de trabajo
	dentroPDF := filepath.Join(s.rutaActual, "valido.pdf")
	os.WriteFile(dentroPDF, []byte("%PDF-1.4 valido"), 0644)

	req = httptest.NewRequest(http.MethodGet, "/api/pdf?path="+dentroPDF, nil)
	w = httptest.NewRecorder()
	s.handleServePDF(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Esperaba 200 OK para PDF dentro de rutaActual, obtuvo %d", w.Code)
	}
}

func TestHandleScan_SecurityExclusions(t *testing.T) {
	s := &ServidorWeb{
		miRUC: "10088894443",
	}

	// Caso 1: Intento de escaneo de raíz / (CWE-400 DoS)
	body := bytes.NewBufferString(`{"ruta": "/"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/scan", body)
	w := httptest.NewRecorder()
	s.handleScan(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Esperaba 403 Forbidden al intentar escanear '/', obtuvo %d", w.Code)
	}

	// Caso 2: Intento de escaneo de /etc
	body = bytes.NewBufferString(`{"ruta": "/etc"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/scan", body)
	w = httptest.NewRecorder()
	s.handleScan(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Esperaba 403 Forbidden al intentar escanear '/etc', obtuvo %d", w.Code)
	}

	// Caso 3: Ruta inexistente
	body = bytes.NewBufferString(`{"ruta": "/directorio_que_no_existe_12345"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/scan", body)
	w = httptest.NewRecorder()
	s.handleScan(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Esperaba 400 Bad Request para ruta inexistente, obtuvo %d", w.Code)
	}
}
