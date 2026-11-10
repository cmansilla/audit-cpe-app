package models

import "time"

// TipoDocumento representa la categoría contable o tributaria del comprobante.
type TipoDocumento string

const (
	TipoFacturaElectronica     TipoDocumento = "Factura Electrónica"
	TipoBoletaVenta            TipoDocumento = "Boleta de Venta"
	TipoReciboHonorarios       TipoDocumento = "Recibo por Honorarios"
	TipoNotaCredito            TipoDocumento = "Nota de Crédito"
	TipoGuiaRemision           TipoDocumento = "Guía de Remisión"
	TipoCommercialInvoice      TipoDocumento = "Commercial Invoice"
	TipoPrefactura             TipoDocumento = "Prefactura"
	TipoDesconocido            TipoDocumento = "Desconocido (Pendiente Triaje)"
	TipoNoContable             TipoDocumento = "No Contable / Descartado"
)

// Comprobante almacena toda la información tributaria y financiera extraída de un archivo.
type Comprobante struct {
	ID             int           `json:"id"`
	RutaArchivo    string        `json:"ruta_archivo"`
	NombreArchivo  string        `json:"nombre_archivo"`
	Tipo           TipoDocumento `json:"tipo"`
	Serie          string        `json:"serie"`
	Numero         string        `json:"numero"`
	FechaEmision   string        `json:"fecha_emision"`
	RUCEmisor      string        `json:"ruc_emisor"`
	RazonSocial    string        `json:"razon_social"`
	GiroComercial  string        `json:"giro_comercial"`
	MateriaGasto   string        `json:"materia_gasto"`
	RUCReceptor    string        `json:"ruc_receptor"`
	NombreReceptor string        `json:"nombre_receptor"`
	Moneda         string        `json:"moneda"` // "PEN", "USD", etc.
	Subtotal       float64       `json:"subtotal"`
	IGV            float64       `json:"igv"`
	Total          float64       `json:"total"`
	RolOperacion   string        `json:"rol_operacion"` // "COMPRA" (Gasto) o "VENTA" (Ingreso)
	AlertaDetracc  bool          `json:"alerta_detraccion"`
	AlertaBancariz bool          `json:"alerta_bancarizacion"`
	HashSHA256     string        `json:"hash_sha256"`
	EsDuplicado    bool          `json:"es_duplicado"`
	AlertaAritm    bool          `json:"alerta_aritmetica"`
	EstadoSUNAT    string        `json:"estado_sunat"`    // "ACTIVO", "BAJA", etc.
	CondicionSUNAT string        `json:"condicion_sunat"` // "HABIDO", "NO HABIDO", etc.
	TextoPreview   string        `json:"texto_preview"`
	FechaProceso   time.Time     `json:"fecha_proceso"`
}

// ResumenProveedor consolida el volumen económico acumulado por proveedor.
type ResumenProveedor struct {
	RUC           string   `json:"ruc"`
	RazonSocial   string   `json:"razon_social"`
	GiroPrincipal string   `json:"giro_principal"`
	Materias      []string `json:"materias"`
	CantidadDocs  int      `json:"cantidad_docs"`
	TotalPEN      float64  `json:"total_pen"`
	TotalUSD      float64  `json:"total_usd"`
}

// ResumenMateria consolida los montos por rubro o categoría de gasto.
type ResumenMateria struct {
	Materia      string  `json:"materia"`
	CantidadDocs int     `json:"cantidad_docs"`
	TotalPEN     float64 `json:"total_pen"`
	TotalUSD     float64 `json:"total_usd"`
	Porcentaje   float64 `json:"porcentaje"`
}

// EstadoEscaneo reporta el avance global en tiempo real para el frontend.
type EstadoEscaneo struct {
	TotalArchivos      int     `json:"total_archivos"`
	ArchivosProcesados int     `json:"archivos_procesados"`
	TotalComprobantes  int     `json:"total_comprobantes"`
	TotalDesconocidos  int     `json:"total_desconocidos"`
	TotalDuplicados    int     `json:"total_duplicados"`
	TotalOmitidos      int     `json:"total_omitidos"`
	EsModoCloud        bool    `json:"es_modo_cloud"`
	TotalCompras       int     `json:"total_compras"`
	TotalVentas        int     `json:"total_ventas"`
	TotalGastoPEN      float64 `json:"total_gasto_pen"`
	TotalGastoUSD      float64 `json:"total_gasto_usd"`
	TotalIngresoPEN    float64 `json:"total_ingreso_pen"`
	TotalIngresoUSD    float64 `json:"total_ingreso_usd"`
	EnProgreso         bool    `json:"en_progreso"`
	Mensaje            string  `json:"mensaje"`
	ArchivoActual      string  `json:"archivo_actual"`
	Porcentaje         float64 `json:"porcentaje"`
	VelocidadDocsSeg   float64 `json:"velocidad_docs_seg"`
	MiRUC              string  `json:"mi_ruc"`
}

// IncidenciaArchivo reporta problemas de lectura (nube, timeout, corrupto, etc.)
type IncidenciaArchivo struct {
	Ruta          string `json:"ruta"`
	NombreArchivo string `json:"nombre_archivo"`
	Motivo        string `json:"motivo"`
	TipoError     string `json:"tipo_error"` // "CLOUD_TIMEOUT", "CORRUPTO", "ACCESO_DENEGADO"
}

// ReglasMemoria estructura la persistencia de decisiones del usuario.
type ReglasMemoria struct {
	MiRUC              string                       `json:"mi_ruc"`
	Proveedores        map[string]InfoProveedorRegla `json:"proveedores"`
	ArchivosManuales   map[string]string            `json:"archivos_manuales"`
}

type InfoProveedorRegla struct {
	TipoDefecto   TipoDocumento `json:"tipo_defecto"`
	Giro          string        `json:"giro"`
	Materia       string        `json:"materia"`
}
