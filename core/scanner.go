package core

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"audit_cpe_app/models"
)

// MotorEscaneo orquesta la exploración multihilo y el análisis contable.
type MotorEscaneo struct {
	extractor     *ExtractorCPE
	clasificador  *ClasificadorGiro
	estado        models.EstadoEscaneo
	mu            sync.RWMutex
	hashesVistos  map[string]bool
	docsPorCodigo map[string]int // RUC+Numero -> Conteo de comprobantes
}

// NuevoMotorEscaneo inicializa el motor con los núcleos disponibles del sistema.
func NuevoMotorEscaneo(extractor *ExtractorCPE, clasificador *ClasificadorGiro) *MotorEscaneo {
	return &MotorEscaneo{
		extractor:     extractor,
		clasificador:  clasificador,
		hashesVistos:  make(map[string]bool),
		docsPorCodigo: make(map[string]int),
	}
}

// ObtenerEstado retorna una copia segura del progreso del escaneo.
func (m *MotorEscaneo) ObtenerEstado() models.EstadoEscaneo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.estado
}

// EscanearDirectorio recorre la ruta dada y procesa los PDFs concurrentemente.
func (m *MotorEscaneo) EscanearDirectorio(rutaBase string, miRUC string) ([]*models.Comprobante, []*models.ResumenProveedor, []*models.ResumenMateria, error) {
	m.mu.Lock()
	m.estado = models.EstadoEscaneo{
		EnProgreso: true,
		Mensaje:    "Buscando archivos PDF en el directorio...",
		MiRUC:      miRUC,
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
	m.estado.Mensaje = "Procesando documentos con motor multihilo..."
	m.mu.Unlock()

	// 2. Procesamiento concurrente con Worker Pool en Go
	numWorkers := runtime.NumCPU() * 2
	if numWorkers < 4 {
		numWorkers = 4
	}

	jobs := make(chan string, len(rutasPDF))
	results := make(chan *models.Comprobante, len(rutasPDF))

	var wg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				m.mu.Lock()
				m.estado.ArchivoActual = r
				m.mu.Unlock()

				doc, err := m.procesarArchivo(r)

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

				if err == nil && doc != nil {
					results <- doc
				} else {
					results <- nil
				}
			}
		}()
	}

	for _, r := range rutasPDF {
		jobs <- r
	}
	close(jobs)

	wg.Wait()
	close(results)

	// 3. Recopilar y consolidar resultados
	var comprobantesValidos []*models.Comprobante
	idSeq := 1

	for doc := range results {
		if doc == nil || doc.Tipo == models.TipoNoContable {
			continue
		}

		doc.ID = idSeq
		idSeq++
		comprobantesValidos = append(comprobantesValidos, doc)

		// Diferenciación de rol: Venta (si soy emisor) vs Compra (gasto)
		if miRUC != "" && (doc.RUCEmisor == miRUC || strings.Contains(strings.ToUpper(doc.RazonSocial), "MANSILLA")) {
			doc.RolOperacion = "VENTA"
		} else {
			doc.RolOperacion = "COMPRA"
		}

		m.mu.Lock()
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

	// 4. Generar Consolidados por Proveedor y Materia
	proveedores := m.consolidarProveedores(comprobantesValidos)
	materias := m.consolidarMaterias(comprobantesValidos)

	m.mu.Lock()
	m.estado.EnProgreso = false
	m.estado.Mensaje = "Escaneo completado satisfactoriamente."
	m.mu.Unlock()

	return comprobantesValidos, proveedores, materias, nil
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
