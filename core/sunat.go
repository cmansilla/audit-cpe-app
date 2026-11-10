package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var regexRUCValido = regexp.MustCompile(`^(10|20)\d{9}$`)

// ProveedorSUNAT representa los datos oficiales de un contribuyente según SUNAT.
type ProveedorSUNAT struct {
	RUC             string    `json:"ruc"`
	RazonSocial     string    `json:"razon_social"`
	Estado          string    `json:"estado"`          // "ACTIVO", "BAJA", etc.
	Condicion       string    `json:"condicion"`       // "HABIDO", "NO HABIDO", etc.
	CIIUPrincipal   string    `json:"ciiu_principal"`   // Ej: "6202"
	CIIUDescripcion string    `json:"ciiu_descripcion"` // Ej: "Consultoría informática y soporte TI"
	GiroComercial   string    `json:"giro_comercial"`
	MateriaGasto    string    `json:"materia_gasto"`
	Direccion       string    `json:"direccion"`
	Fuente          string    `json:"fuente"` // "LOCAL_CACHE", "SUNAT_API", "MANUAL"
	FechaConsulta   time.Time `json:"fecha_consulta"`
}

// RegistroSUNAT administra la base local persistente de proveedores y las consultas externas.
type RegistroSUNAT struct {
	mu                sync.RWMutex
	proveedores       map[string]*ProveedorSUNAT
	rutaPersistencia  string
	enVuelo           map[string]chan struct{}
	enVueloMu         sync.Mutex
	clienteHTTP       *http.Client
	apiToken          string
}

// NuevoRegistroSUNAT inicializa el registro local y carga datos previos de disco.
func NuevoRegistroSUNAT(rutaPersistencia string, apiToken string) *RegistroSUNAT {
	reg := &RegistroSUNAT{
		proveedores:      make(map[string]*ProveedorSUNAT),
		rutaPersistencia: rutaPersistencia,
		enVuelo:          make(map[string]chan struct{}),
		clienteHTTP: &http.Client{
			Timeout: 4 * time.Second,
		},
		apiToken: apiToken,
	}

	// Cargar datos previos desde archivo si existe
	reg.cargarDeDisco()

	// Proveedores base conocidos del sistema para resolución local instantánea (0ms)
	reg.inicializarProveedoresBase()

	return reg
}

// inicializarProveedoresBase precarga contribuyentes frecuentes para garantizar respuesta offline inmediata.
func (r *RegistroSUNAT) inicializarProveedoresBase() {
	r.mu.Lock()
	defer r.mu.Unlock()

	base := map[string]*ProveedorSUNAT{
		"10088894443": {
			RUC:             "10088894443",
			RazonSocial:     "MANSILLA FLORES CHRISTIAN SERGE MOISES",
			Estado:          "ACTIVO",
			Condicion:       "HABIDO",
			CIIUPrincipal:   "6202",
			CIIUDescripcion: "Consultoría de informática y soporte TI",
			GiroComercial:   "Tecnología & Consultoría TI",
			MateriaGasto:    "Servicios de TI, Mantenimiento y Consultoría",
			Fuente:          "LOCAL_CACHE",
			FechaConsulta:   time.Now(),
		},
		"20100686814": {
			RUC:             "20100686814",
			RazonSocial:     "OLVA COURIER S.A.C.",
			Estado:          "ACTIVO",
			Condicion:       "HABIDO",
			CIIUPrincipal:   "5320",
			CIIUDescripcion: "Actividades de mensajería y courier",
			GiroComercial:   "Transporte & Logística",
			MateriaGasto:    "Fletes, Aduanas y Mensajería",
			Fuente:          "LOCAL_CACHE",
			FechaConsulta:   time.Now(),
		},
		"20606134305": {
			RUC:             "20606134305",
			RazonSocial:     "EMPRESA TORIYOEL & HONYER E.I.R.L.",
			Estado:          "ACTIVO",
			Condicion:       "HABIDO",
			CIIUPrincipal:   "0729",
			CIIUDescripcion: "Extracción de otros minerales metalíferos no ferrosos",
			GiroComercial:   "Minería & Metales Preciosos",
			MateriaGasto:    "Compra de Minerales y Metales",
			Fuente:          "LOCAL_CACHE",
			FechaConsulta:   time.Now(),
		},
		"20605918213": {
			RUC:             "20605918213",
			RazonSocial:     "CORPORACION GAFAMEN S.A.C.",
			Estado:          "ACTIVO",
			Condicion:       "HABIDO",
			CIIUPrincipal:   "0729",
			CIIUDescripcion: "Extracción de otros minerales metalíferos no ferrosos",
			GiroComercial:   "Minería & Metales Preciosos",
			MateriaGasto:    "Compra de Minerales y Metales",
			Fuente:          "LOCAL_CACHE",
			FechaConsulta:   time.Now(),
		},
		"10255745617": {
			RUC:             "10255745617",
			RazonSocial:     "ICUMINA PALLA HELI",
			Estado:          "ACTIVO",
			Condicion:       "NO HABIDO",
			CIIUPrincipal:   "0729",
			CIIUDescripcion: "Extracción de minerales metalíferos",
			GiroComercial:   "Minería & Metales Preciosos",
			MateriaGasto:    "Compra de Minerales y Metales",
			Fuente:          "LOCAL_CACHE",
			FechaConsulta:   time.Now(),
		},
	}

	for ruc, prov := range base {
		if _, existe := r.proveedores[ruc]; !existe {
			r.proveedores[ruc] = prov
		}
	}
}

// ConsultarProveedor busca en caché local con RLock. Si no existe, usa SingleFlight para evitar llamadas web duplicadas.
func (r *RegistroSUNAT) ConsultarProveedor(ruc string) (*ProveedorSUNAT, bool) {
	ruc = strings.TrimSpace(ruc)
	if !regexRUCValido.MatchString(ruc) {
		return nil, false
	}

	// 1. Verificación en Caché Local (0.001 ms)
	r.mu.RLock()
	if prov, ok := r.proveedores[ruc]; ok {
		r.mu.RUnlock()
		return prov, true
	}
	r.mu.RUnlock()

	// 2. Coordinación SingleFlight (Thundering Herd Protection)
	r.enVueloMu.Lock()
	chEspera, enProgreso := r.enVuelo[ruc]
	if enProgreso {
		// Ya hay un hilo consultando este mismo RUC; esperar su terminación
		r.enVueloMu.Unlock()
		<-chEspera

		r.mu.RLock()
		prov, ok := r.proveedores[ruc]
		r.mu.RUnlock()
		return prov, ok
	}

	// Primer hilo: crear canal de bloqueo
	chNuevo := make(chan struct{})
	r.enVuelo[ruc] = chNuevo
	r.enVueloMu.Unlock()

	defer func() {
		r.enVueloMu.Lock()
		delete(r.enVuelo, ruc)
		close(chNuevo)
		r.enVueloMu.Unlock()
	}()

	// 3. Consulta Externa a API SUNAT (con timeout estricto)
	provExt, err := r.consultarAPISunat(ruc)
	if err == nil && provExt != nil {
		r.mu.Lock()
		r.proveedores[ruc] = provExt
		r.mu.Unlock()
		r.guardarEnDisco()
		return provExt, true
	}

	return nil, false
}

// RegistrarProveedorManual inserta o actualiza una decisión del usuario de forma thread-safe.
func (r *RegistroSUNAT) RegistrarProveedorManual(prov *ProveedorSUNAT) {
	if prov == nil || prov.RUC == "" {
		return
	}
	r.mu.Lock()
	prov.Fuente = "MANUAL"
	prov.FechaConsulta = time.Now()
	r.proveedores[prov.RUC] = prov
	r.mu.Unlock()
	r.guardarEnDisco()
}

// MapearCIIUAContabilidad convierte un código CIIU Rev. 4 de SUNAT en giro macro y materia contable.
func MapearCIIUAContabilidad(ciiuCodigo string) (string, string) {
	cod := strings.TrimSpace(ciiuCodigo)
	if len(cod) > 4 {
		cod = cod[:4]
	}

	switch {
	// Minería y Metales
	case cod == "0710" || cod == "0729" || cod == "0891" || cod == "2420" || cod == "4662":
		return "Minería & Metales Preciosos", "Compra de Minerales y Metales"

	// Tecnología, Software y Cloud
	case cod == "6201" || cod == "6202" || cod == "6209" || cod == "6311" || cod == "6312" || cod == "5820":
		return "Tecnología & Software Cloud", "Servicios de TI, Mantenimiento y Servidores"

	// Transporte, Logística y Envíos
	case cod == "4923" || cod == "5210" || cod == "5229" || cod == "5320" || cod == "5310":
		return "Transporte & Logística", "Fletes, Aduanas y Mensajería"

	// Servicios Profesionales (Legal, Contable, Consultoría)
	case cod == "6910" || cod == "6920" || cod == "7020" || cod == "7110" || cod == "7490":
		return "Servicios Profesionales", "Honorarios Técnicos, Legales y Contables"

	// Gastronomía y Alimentos
	case cod == "5610" || cod == "5621" || cod == "5629" || cod == "5630" || cod == "1079":
		return "Gastronomía & Alimentos", "Refrigerios y Consumo de Personal"

	// Construcción y Obras
	case cod == "4100" || cod == "4290" || cod == "4321" || cod == "4322" || cod == "4329" || cod == "4330" || cod == "4752":
		return "Construcción & Ferretería", "Mantenimiento y Materiales de Obra"

	// Librería, Suministros e Imprenta
	case cod == "4761" || cod == "1811" || cod == "4649":
		return "Librería & Suministros", "Materiales y Útiles de Oficina"

	default:
		return "Comercio & Servicios Generales", "Gastos Operativos Varios"
	}
}

// consultarAPISunat invoca un endpoint REST con token o fallback seguro.
func (r *RegistroSUNAT) consultarAPISunat(ruc string) (*ProveedorSUNAT, error) {
	url := fmt.Sprintf("https://api.apis.net.pe/v1/ruc?numero=%s", ruc)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AuditorCPE/2.1 (Windows/Linux; Go Pure)")
	if r.apiToken != "" {
		req.Header.Set("Authorization", "Bearer "+r.apiToken)
	}

	resp, err := r.clienteHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("código HTTP %d desde API SUNAT", resp.StatusCode)
	}

	var data struct {
		Nombre      string `json:"nombre"`
		Estado      string `json:"estado"`
		Condicion   string `json:"condicion"`
		Direccion   string `json:"direccion"`
		CIIU        string `json:"ciiu"`
		Actividad   string `json:"actividadEconomica"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}

	if data.Nombre == "" {
		return nil, fmt.Errorf("respuesta vacía para RUC %s", ruc)
	}

	ciiu := data.CIIU
	if ciiu == "" {
		ciiu = "9999"
	}
	giro, materia := MapearCIIUAContabilidad(ciiu)

	return &ProveedorSUNAT{
		RUC:             ruc,
		RazonSocial:     strings.TrimSpace(data.Nombre),
		Estado:          strings.TrimSpace(data.Estado),
		Condicion:       strings.TrimSpace(data.Condicion),
		CIIUPrincipal:   ciiu,
		CIIUDescripcion: strings.TrimSpace(data.Actividad),
		GiroComercial:   giro,
		MateriaGasto:    materia,
		Direccion:       strings.TrimSpace(data.Direccion),
		Fuente:          "SUNAT_API",
		FechaConsulta:   time.Now(),
	}, nil
}

// cargarDeDisco deserializa el registro local persistente.
func (r *RegistroSUNAT) cargarDeDisco() {
	if r.rutaPersistencia == "" {
		return
	}
	data, err := os.ReadFile(r.rutaPersistencia)
	if err != nil {
		return
	}

	var archivo struct {
		Proveedores map[string]*ProveedorSUNAT `json:"proveedores"`
	}
	if err := json.Unmarshal(data, &archivo); err == nil && archivo.Proveedores != nil {
		r.mu.Lock()
		for k, v := range archivo.Proveedores {
			r.proveedores[k] = v
		}
		r.mu.Unlock()
	}
}

// guardarEnDisco escribe atómicamente el caché local a disco usando archivo temporal.
func (r *RegistroSUNAT) guardarEnDisco() {
	if r.rutaPersistencia == "" {
		return
	}

	r.mu.RLock()
	payload := struct {
		Version     int                        `json:"version"`
		Actualizado time.Time                  `json:"actualizado"`
		Proveedores map[string]*ProveedorSUNAT `json:"proveedores"`
	}{
		Version:     1,
		Actualizado: time.Now(),
		Proveedores: r.proveedores,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	r.mu.RUnlock()

	if err != nil {
		return
	}

	dir := filepath.Dir(r.rutaPersistencia)
	_ = os.MkdirAll(dir, 0755)

	tmpPath := r.rutaPersistencia + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err == nil {
		_ = os.Rename(tmpPath, r.rutaPersistencia)
	}
}
