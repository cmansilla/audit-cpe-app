package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"audit_cpe_app/models"
)

// MotorEscaneo orquesta la exploración multihilo y el análisis contable resiliente.
type MotorEscaneo struct {
	extractor           *ExtractorCPE
	clasificador        *ClasificadorGiro
	estado              models.EstadoEscaneo
	mu                  sync.RWMutex
	hashesVistos        map[string]bool
	docsPorCodigo       map[string]int // RUC+Numero -> Conteo de comprobantes
	comprobantesValidos []*models.Comprobante
	incidencias         []*models.IncidenciaArchivo
	cancelChan          chan struct{}
	cancelOnce          sync.Once
}

// NuevoMotorEscaneo inicializa el motor con los núcleos disponibles del sistema.
func NuevoMotorEscaneo(extractor *ExtractorCPE, clasificador *ClasificadorGiro) *MotorEscaneo {
	return &MotorEscaneo{
		extractor:           extractor,
		clasificador:        clasificador,
		hashesVistos:        make(map[string]bool),
		docsPorCodigo:       make(map[string]int),
		comprobantesValidos: make([]*models.Comprobante, 0),
		incidencias:         make([]*models.IncidenciaArchivo, 0),
	}
}

// ObtenerEstado retorna una copia segura del progreso del escaneo.
func (m *MotorEscaneo) ObtenerEstado() models.EstadoEscaneo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.estado
}

// Cancelar aborta el escaneo en progreso conservando los resultados procesados hasta el momento.
func (m *MotorEscaneo) Cancelar() {
	m.cancelOnce.Do(func() {
		if m.cancelChan != nil {
			close(m.cancelChan)
		}
	})
}

// ObtenerResultadosParciales devuelve los comprobantes, incidencias y resúmenes procesados hasta ahora.
func (m *MotorEscaneo) ObtenerResultadosParciales() ([]*models.Comprobante, []*models.IncidenciaArchivo, []*models.ResumenProveedor, []*models.ResumenMateria) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	docs := make([]*models.Comprobante, len(m.comprobantesValidos))
	copy(docs, m.comprobantesValidos)

	incs := make([]*models.IncidenciaArchivo, len(m.incidencias))
	copy(incs, m.incidencias)

	provs := m.consolidarProveedores(docs)
	mats := m.consolidarMaterias(docs)
	return docs, incs, provs, mats
}

// esRutaCloud determina si la ruta pertenece a una unidad virtualizada en la nube o sincronizada.
func esRutaCloud(ruta string) bool {
	r := strings.ToLower(ruta)
	cloudKeywords := []string{
		"box", "onedrive", "google drive", "dropbox",
		"icloud", "clouddrive", "sharepoint", "nextcloud",
		"descargas", "downloads", "desktop", "escritorio", "documentos", "documents",
	}
	for _, kw := range cloudKeywords {
		if strings.Contains(r, kw) {
			return true
		}
	}
	return false
}

// EscanearDirectorio recorre la ruta dada y procesa los PDFs concurrentemente de forma resiliente.
func (m *MotorEscaneo) EscanearDirectorio(rutaBase string, miRUC string) ([]*models.Comprobante, []*models.ResumenProveedor, []*models.ResumenMateria, error) {
	esCloud := esRutaCloud(rutaBase)

	m.mu.Lock()
	m.cancelChan = make(chan struct{})
	m.cancelOnce = sync.Once{}
	m.comprobantesValidos = make([]*models.Comprobante, 0)
	m.incidencias = make([]*models.IncidenciaArchivo, 0)
	m.estado = models.EstadoEscaneo{
		EnProgreso:  true,
		Mensaje:     "Buscando archivos PDF en el directorio...",
		MiRUC:       miRUC,
		EsModoCloud: esCloud,
	}
	m.hashesVistos = make(map[string]bool)
	m.docsPorCodigo = make(map[string]int)
	m.mu.Unlock()

	// 1. Recolección de rutas de archivos PDF
	var rutasPDF []string
	err := filepath.WalkDir(rutaBase, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // Omitir carpetas con permisos denegados sin abortar
		}
		if d.IsDir() {
			nombre := d.Name()
			if strings.HasPrefix(nombre, ".") || nombre == "node_modules" || nombre == "vendor" || nombre == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			rutasPDF = append(rutasPDF, path)
		}
		return nil
	})

	if err != nil {
		m.mu.Lock()
		m.estado.EnProgreso = false
		m.estado.Mensaje = "Error accediendo al directorio: " + err.Error()
		m.mu.Unlock()
		return nil, nil, nil, err
	}

	tInicio := time.Now()
	m.mu.Lock()
	m.estado.TotalArchivos = len(rutasPDF)
	if esCloud {
		m.estado.Mensaje = "Modo Nube Activo (Box/OneDrive): procesamiento controlado para prevenir bloqueos..."
	} else {
		m.estado.Mensaje = "Procesando documentos con motor multihilo optimizado..."
	}
	m.mu.Unlock()

	// 2. Procesamiento concurrente resiliente (2 hilos en nube para no colapsar Box, 4 en local)
	numWorkers := 4
	if esCloud {
		numWorkers = 2
	}

	jobs := make(chan string, len(rutasPDF))
	var wg sync.WaitGroup

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-m.cancelChan:
					return
				case r, ok := <-jobs:
					if !ok {
						return
					}

					m.mu.Lock()
					m.estado.ArchivoActual = r
					m.mu.Unlock()

					// Detección de archivos solo-nube en Windows (offline)
					if EsArchivoSoloNube(r) {
						m.mu.Lock()
						m.incidencias = append(m.incidencias, &models.IncidenciaArchivo{
							Ruta:          r,
							NombreArchivo: filepath.Base(r),
							Motivo:        "Archivo en la nube no descargado (Offline / Box / OneDrive). Requiere 'Make Available Offline' o descargar en ZIP.",
							TipoError:     "CLOUD_OFFLINE",
						})
						m.estado.TotalOmitidos++
						m.estado.ArchivosProcesados++
						if m.estado.TotalArchivos > 0 {
							m.estado.Porcentaje = (float64(m.estado.ArchivosProcesados) / float64(m.estado.TotalArchivos)) * 100.0
						}
						m.mu.Unlock()
						continue
					}

					// Timeout estricto de 4 segundos (5 segundos en cloud) y protección contra panics
					timeoutDur := 4 * time.Second
					if esCloud {
						timeoutDur = 5 * time.Second
					}

					type resArchivo struct {
						doc *models.Comprobante
						err error
					}
					chRes := make(chan resArchivo, 1)

					go func(rutaDoc string) {
						defer func() {
							if rec := recover(); rec != nil {
								chRes <- resArchivo{nil, fmt.Errorf("error crítico en estructura PDF: %v", rec)}
							}
						}()
						d, e := m.procesarArchivo(rutaDoc)
						chRes <- resArchivo{d, e}
					}(r)

					var doc *models.Comprobante
					var errProc error
					var omitido bool

					select {
					case <-m.cancelChan:
						return
					case res := <-chRes:
						doc = res.doc
						errProc = res.err
					case <-time.After(timeoutDur):
						omitido = true
						m.mu.Lock()
						m.incidencias = append(m.incidencias, &models.IncidenciaArchivo{
							Ruta:          r,
							NombreArchivo: filepath.Base(r),
							Motivo:        "Tiempo de lectura agotado (>4s). Archivo retenido por Box/OneDrive o bloqueado por sincronización.",
							TipoError:     "CLOUD_TIMEOUT",
						})
						m.estado.TotalOmitidos++
						m.mu.Unlock()
					}

					m.mu.Lock()
					m.estado.ArchivosProcesados++
					if m.estado.TotalArchivos > 0 {
						m.estado.Porcentaje = (float64(m.estado.ArchivosProcesados) / float64(m.estado.TotalArchivos)) * 100.0
					}
					secs := time.Since(tInicio).Seconds()
					if secs > 0 {
						m.estado.VelocidadDocsSeg = float64(m.estado.ArchivosProcesados) / secs
					}
					m.mu.Unlock()

					if omitido {
						continue
					}

					if errProc != nil {
						m.mu.Lock()
						m.incidencias = append(m.incidencias, &models.IncidenciaArchivo{
							Ruta:          r,
							NombreArchivo: filepath.Base(r),
							Motivo:        "Error al leer PDF: " + errProc.Error(),
							TipoError:     "READ_ERROR",
						})
						m.mu.Unlock()
						continue
					}

					if doc != nil && doc.Tipo != models.TipoNoContable {
						m.mu.Lock()
						doc.ID = len(m.comprobantesValidos) + 1

						// Rol Operación
						if miRUC != "" && (doc.RUCEmisor == miRUC || strings.Contains(strings.ToUpper(doc.RazonSocial), "MANSILLA")) {
							doc.RolOperacion = "VENTA"
						} else {
							doc.RolOperacion = "COMPRA"
						}

						m.comprobantesValidos = append(m.comprobantesValidos, doc)

						if doc.Tipo == models.TipoDesconocido {
							m.estado.TotalDesconocidos++
						} else {
							m.estado.TotalComprobantes++
						}
						if doc.EsDuplicado {
							m.estado.TotalDuplicados++
						} else {
							if doc.RolOperacion == "VENTA" {
								m.estado.TotalVentas++
								if doc.Moneda == "USD" {
									m.estado.TotalIngresoUSD += doc.Total
								} else {
									m.estado.TotalIngresoPEN += doc.Total
								}
							} else {
								m.estado.TotalCompras++
								if doc.Moneda == "USD" {
									m.estado.TotalGastoUSD += doc.Total
								} else {
									m.estado.TotalGastoPEN += doc.Total
								}
							}
						}
						m.mu.Unlock()
					}
				}
			}
		}()
	}

	for _, r := range rutasPDF {
		select {
		case <-m.cancelChan:
			break
		case jobs <- r:
		}
	}
	close(jobs)

	wg.Wait()

	m.mu.Lock()
	m.estado.EnProgreso = false
	select {
	case <-m.cancelChan:
		m.estado.Mensaje = "Escaneo detenido por el usuario. Resultados conservados."
	default:
		m.estado.Mensaje = "Escaneo completado satisfactoriamente."
	}
	docs := make([]*models.Comprobante, len(m.comprobantesValidos))
	copy(docs, m.comprobantesValidos)
	m.mu.Unlock()

	proveedores := m.consolidarProveedores(docs)
	materias := m.consolidarMaterias(docs)

	return docs, proveedores, materias, nil
}

// procesarArchivo extrae datos y calcula el hash criptográfico SHA-256.
func (m *MotorEscaneo) procesarArchivo(ruta string) (*models.Comprobante, error) {
	hash, err := calcularSHA256(ruta)
	if err != nil {
		return nil, err
	}

	doc, err := m.extractor.ExtraerDesdePDF(ruta)
	if err != nil {
		return nil, err
	}

	doc.HashSHA256 = hash
	doc.FechaProceso = time.Now()

	// Detección de duplicado físico por hash
	m.mu.Lock()
	if m.hashesVistos[hash] {
		doc.EsDuplicado = true
	} else {
		m.hashesVistos[hash] = true
	}

	// Detección de duplicado lógico por comprobante (mismo RUC + mismo número)
	if doc.RUCEmisor != "" && doc.Numero != "" {
		clave := doc.RUCEmisor + "_" + doc.Numero
		m.docsPorCodigo[clave]++
		if m.docsPorCodigo[clave] > 1 {
			doc.EsDuplicado = true
		}
	}
	m.mu.Unlock()

	return doc, nil
}

func (m *MotorEscaneo) consolidarProveedores(docs []*models.Comprobante) []*models.ResumenProveedor {
	provMap := make(map[string]*models.ResumenProveedor)

	for _, d := range docs {
		if d.EsDuplicado || d.Tipo == models.TipoDesconocido || d.Tipo == models.TipoNoContable {
			continue
		}
		clave := d.RUCEmisor
		if clave == "" {
			clave = d.RazonSocial
		}
		if clave == "" {
			continue
		}

		p, ok := provMap[clave]
		if !ok {
			p = &models.ResumenProveedor{
				RUC:           d.RUCEmisor,
				RazonSocial:   d.RazonSocial,
				GiroPrincipal: d.GiroComercial,
				Materias:      []string{},
			}
			provMap[clave] = p
		}

		p.CantidadDocs++
		if d.Moneda == "USD" {
			p.TotalUSD += d.Total
		} else {
			p.TotalPEN += d.Total
		}

		if d.MateriaGasto != "" && !contieneString(p.Materias, d.MateriaGasto) {
			p.Materias = append(p.Materias, d.MateriaGasto)
		}
	}

	var res []*models.ResumenProveedor
	for _, p := range provMap {
		res = append(res, p)
	}

	sort.Slice(res, func(i, j int) bool {
		return res[i].TotalPEN+res[i].TotalUSD > res[j].TotalPEN+res[j].TotalUSD
	})
	return res
}

func (m *MotorEscaneo) consolidarMaterias(docs []*models.Comprobante) []*models.ResumenMateria {
	matMap := make(map[string]*models.ResumenMateria)
	var totalGeneralPEN, totalGeneralUSD float64

	for _, d := range docs {
		if d.EsDuplicado || d.Tipo == models.TipoDesconocido || d.Tipo == models.TipoNoContable {
			continue
		}
		materia := d.MateriaGasto
		if materia == "" {
			materia = "Gastos Operativos Varios"
		}

		item, ok := matMap[materia]
		if !ok {
			item = &models.ResumenMateria{Materia: materia}
			matMap[materia] = item
		}

		item.CantidadDocs++
		if d.Moneda == "USD" {
			item.TotalUSD += d.Total
			totalGeneralUSD += d.Total
		} else {
			item.TotalPEN += d.Total
			totalGeneralPEN += d.Total
		}
	}

	var res []*models.ResumenMateria
	for _, it := range matMap {
		if totalGeneralPEN > 0 {
			it.Porcentaje = (it.TotalPEN / totalGeneralPEN) * 100
		}
		res = append(res, it)
	}

	sort.Slice(res, func(i, j int) bool {
		return res[i].TotalPEN+res[i].TotalUSD > res[j].TotalPEN+res[j].TotalUSD
	})
	return res
}

func calcularSHA256(ruta string) (string, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func contieneString(arr []string, val string) bool {
	for _, x := range arr {
		if x == val {
			return true
		}
	}
	return false
}
