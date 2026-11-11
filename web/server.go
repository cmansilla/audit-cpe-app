package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"audit_cpe_app/core"
	"audit_cpe_app/models"
)

//go:embed embedded_ui/*
var archivosEstaticos embed.FS

// ServidorWeb administra la interfaz de usuario local y los endpoints REST.
type ServidorWeb struct {
	motorEscaneo   *core.MotorEscaneo
	extractor      *core.ExtractorCPE
	clasificador   *core.ClasificadorGiro
	generadorExcel *core.GeneradorExcel
	rutaActual     string
	miRUC          string
	comprobantes   []*models.Comprobante
	proveedores    []*models.ResumenProveedor
	materias       []*models.ResumenMateria
	mu             sync.RWMutex
	reglasPath     string
}

// NuevoServidorWeb inicializa las rutas y dependencias del servidor embebido.
func NuevoServidorWeb(motor *core.MotorEscaneo, ext *core.ExtractorCPE, clasif *core.ClasificadorGiro, excelGen *core.GeneradorExcel, reglasPath string) *ServidorWeb {
	return &ServidorWeb{
		motorEscaneo:   motor,
		extractor:      ext,
		clasificador:   clasif,
		generadorExcel: excelGen,
		reglasPath:     reglasPath,
		miRUC:          "10088894443", // Default: Christian Mansilla
	}
}

// SetMiRUC configura el RUC del contribuyente titular.
func (s *ServidorWeb) SetMiRUC(ruc string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ruc != "" {
		s.miRUC = ruc
	}
}

// Iniciar arranca el servidor HTTP local en el puerto especificado.
func (s *ServidorWeb) Iniciar(puerto int) error {
	mux := http.NewServeMux()

	// Endpoints REST de la API local
	mux.HandleFunc("/api/scan", s.handleScan)
	mux.HandleFunc("/api/cancel", s.handleCancel)
	mux.HandleFunc("/api/progress", s.handleProgress)
	mux.HandleFunc("/api/results", s.handleResults)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/pdf", s.handleServePDF)
	mux.HandleFunc("/api/triage", s.handleTriage)
	mux.HandleFunc("/api/export", s.handleExport)

	// Servir archivos estáticos embebidos
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			path = "/index.html"
		}
		contenido, err := archivosEstaticos.ReadFile("embedded_ui" + path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(path, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else if strings.HasSuffix(path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		} else if strings.HasSuffix(path, ".html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.Write(contenido)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", puerto)
	return http.ListenAndServe(addr, mux)
}

func (s *ServidorWeb) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		s.mu.RLock()
		ruc := s.miRUC
		s.mu.RUnlock()
		json.NewEncoder(w).Encode(map[string]interface{}{"mi_ruc": ruc})
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			MiRUC string `json:"mi_ruc"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		if req.MiRUC != "" {
			s.miRUC = strings.TrimSpace(req.MiRUC)
		}
		ruc := s.miRUC
		s.mu.Unlock()

		s.guardarMiRUC(ruc)
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "mi_ruc": ruc})
		return
	}
	http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
}

func (s *ServidorWeb) handleProgress(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.motorEscaneo.ObtenerEstado())
}

func (s *ServidorWeb) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Ruta  string `json:"ruta"`
		MiRUC string `json:"mi_ruc"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ruta := req.Ruta
	if ruta == "" {
		var errWd error
		ruta, errWd = os.Getwd()
		if errWd != nil {
			http.Error(w, "No se pudo determinar directorio actual: "+errWd.Error(), http.StatusInternalServerError)
			return
		}
	}

	cleanRuta := filepath.Clean(ruta)
	// Prevenir escaneo de directorios raíz y pseudoficheros de sistema (CWE-400)
	rutasProhibidas := []string{"/", "/etc", "/proc", "/sys", "/dev", "/boot", "/root"}
	for _, rp := range rutasProhibidas {
		if cleanRuta == rp {
			http.Error(w, fmt.Sprintf("Acceso denegado: no se permite escanear directorios de sistema (%s)", cleanRuta), http.StatusForbidden)
			return
		}
	}

	info, errStat := os.Stat(cleanRuta)
	if errStat != nil || !info.IsDir() {
		http.Error(w, "La ruta especificada no existe o no es un directorio válido", http.StatusBadRequest)
		return
	}
	ruta = cleanRuta

	s.mu.Lock()
	if req.MiRUC != "" {
		s.miRUC = strings.TrimSpace(req.MiRUC)
	}
	miRUC := s.miRUC
	s.mu.Unlock()

	// Guardar el RUC en memoria persistente
	s.guardarMiRUC(miRUC)

	// Ejecución asíncrona para no bloquear el navegador y permitir polling en vivo
	go func() {
		docs, provs, mats, err := s.motorEscaneo.EscanearDirectorio(ruta, miRUC)
		if err == nil {
			s.mu.Lock()
			s.rutaActual = ruta
			s.comprobantes = docs
			s.proveedores = provs
			s.materias = mats
			s.mu.Unlock()
		}
	}()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "iniciado": true, "mi_ruc": miRUC})
}

func (s *ServidorWeb) handleCancel(w http.ResponseWriter, r *http.Request) {
	s.motorEscaneo.Cancelar()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "mensaje": "Cancelación solicitada"})
}

func (s *ServidorWeb) handleResults(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	estado := s.motorEscaneo.ObtenerEstado()
	comprobantes := s.comprobantes
	proveedores := s.proveedores
	materias := s.materias
	var incidencias []*models.IncidenciaArchivo

	// Si el escaneo está en curso o terminó, sincronizar con resultados parciales/en vivo del motor
	pDocs, pIncs, pProvs, pMats := s.motorEscaneo.ObtenerResultadosParciales()
	if len(pDocs) > len(comprobantes) || estado.EnProgreso {
		comprobantes = pDocs
		proveedores = pProvs
		materias = pMats
	}
	incidencias = pIncs

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ruta_actual":  s.rutaActual,
		"mi_ruc":       s.miRUC,
		"estado":       estado,
		"comprobantes": comprobantes,
		"proveedores":  proveedores,
		"materias":     materias,
		"incidencias":  incidencias,
	})
}

func (s *ServidorWeb) handleServePDF(w http.ResponseWriter, r *http.Request) {
	ruta := r.URL.Query().Get("path")
	if ruta == "" {
		http.Error(w, "Ruta no provista", http.StatusBadRequest)
		return
	}

	cleanRuta := filepath.Clean(ruta)
	if strings.ToLower(filepath.Ext(cleanRuta)) != ".pdf" {
		http.Error(w, "Solo se permite visualizar archivos con extensión .pdf", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	baseDir := s.rutaActual
	s.mu.RUnlock()

	// Si hay directorio de escaneo activo, restringir el acceso a ese árbol (CWE-22)
	if baseDir != "" {
		cleanBase := filepath.Clean(baseDir)
		rel, err := filepath.Rel(cleanBase, cleanRuta)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			http.Error(w, "Acceso denegado: el archivo se encuentra fuera del directorio de trabajo", http.StatusForbidden)
			return
		}
	}

	// Sanitización y apertura del archivo PDF
	f, err := os.Open(cleanRuta)
	if err != nil {
		http.Error(w, "Archivo no encontrado o inaccesible", http.StatusNotFound)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "inline; filename="+filepath.Base(cleanRuta))
	io.Copy(w, f)
}

func (s *ServidorWeb) handleTriage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID   int                  `json:"id"`
		Tipo models.TipoDocumento `json:"tipo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var docModificado *models.Comprobante
	for _, d := range s.comprobantes {
		if d.ID == req.ID {
			d.Tipo = req.Tipo
			docModificado = d
			break
		}
	}

	if docModificado == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"error": "Documento no encontrado"})
		return
	}

	// Guardar decisión en memoria persistente
	s.guardarRegla(docModificado)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true})
}

func (s *ServidorWeb) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	s.mu.RLock()
	rutaBase := s.rutaActual
	docs := s.comprobantes
	provs := s.proveedores
	mats := s.materias
	s.mu.RUnlock()

	if rutaBase == "" {
		rutaBase, _ = os.Getwd()
	}

	nombreExcel := fmt.Sprintf("Reporte_Inventario_CPE_%s.xlsx", time.Now().Format("20060102_150405"))
	rutaDestino := filepath.Join(rutaBase, nombreExcel)

	err := s.generadorExcel.ExportarAExcel(rutaDestino, docs, provs, mats)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"error": err.Error()})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "ruta_archivo": rutaDestino})
}

func (s *ServidorWeb) SetDatosIniciales(ruta string, docs []*models.Comprobante, provs []*models.ResumenProveedor, mats []*models.ResumenMateria) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rutaActual = ruta
	s.comprobantes = docs
	s.proveedores = provs
	s.materias = mats
}

func (s *ServidorWeb) guardarMiRUC(ruc string) {
	if s.reglasPath == "" || ruc == "" {
		return
	}
	var reglas models.ReglasMemoria
	data, err := os.ReadFile(s.reglasPath)
	if err == nil {
		json.Unmarshal(data, &reglas)
	}
	reglas.MiRUC = ruc
	out, err := json.MarshalIndent(reglas, "", "  ")
	if err == nil {
		os.MkdirAll(filepath.Dir(s.reglasPath), 0755)
		os.WriteFile(s.reglasPath, out, 0644)
	}
}

func (s *ServidorWeb) guardarRegla(doc *models.Comprobante) {
	if s.reglasPath == "" {
		return
	}
	var reglas models.ReglasMemoria
	data, err := os.ReadFile(s.reglasPath)
	if err == nil {
		json.Unmarshal(data, &reglas)
	}
	if reglas.Proveedores == nil {
		reglas.Proveedores = make(map[string]models.InfoProveedorRegla)
	}
	if reglas.ArchivosManuales == nil {
		reglas.ArchivosManuales = make(map[string]string)
	}

	if doc.RUCEmisor != "" {
		reglas.Proveedores[doc.RUCEmisor] = models.InfoProveedorRegla{
			TipoDefecto: doc.Tipo,
			Giro:        doc.GiroComercial,
			Materia:     doc.MateriaGasto,
		}
	}
	reglas.ArchivosManuales[doc.NombreArchivo] = string(doc.Tipo)

	out, err := json.MarshalIndent(reglas, "", "  ")
	if err == nil {
		os.MkdirAll(filepath.Dir(s.reglasPath), 0755)
		os.WriteFile(s.reglasPath, out, 0644)
	}
}
