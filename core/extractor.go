package core

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"audit_cpe_app/models"
	"github.com/ledongthuc/pdf"
)

var (
	// Expresiones regulares precompiladas para alta velocidad
	regexRUC       = regexp.MustCompile(`\b(20\d{9}|10\d{9})\b`)
	regexSerieCPE  = regexp.MustCompile(`\b([FEBEG0-9]{3,4}\s*-\s*[0-9A-Z]+)\b`)
	regexGroqNum   = regexp.MustCompile(`(GROQ-TAAS-\d+-\d+)`)
	regexFecha     = regexp.MustCompile(`\b(\d{2}[/-]\d{2}[/-]\d{4}|\d{4}[/-]\d{2}[/-]\d{2}|[A-Za-z]{3}\s+\d{1,2},\s+\d{4})\b`)
	regexTotalUSD  = regexp.MustCompile(`(?i)(?:TOTAL USD|Total USD\$|USD\$|USD)\s*[:.]?\s*([0-9,]+\.[0-9]{2})`)
	regexTotalPEN  = regexp.MustCompile(`(?i)(?:Importe Total|Total a Pagar|TOTAL|Total Venta|Monto Total)\s*[:.]?\s*S/?\.?\s*([0-9,]+\.[0-9]{2})`)
	regexSubtotal  = regexp.MustCompile(`(?i)(?:Sub Total|SubTotal|Op\. Gravada|Valor Venta|Valor de Venta)\s*[:.]?\s*([$S/.\s]*[0-9,]+\.[0-9]{2})`)
	regexIGV       = regexp.MustCompile(`(?i)(?:I\.G\.V\.|IGV \(18%\)|IGV)\s*[:.]?\s*([$S/.\s]*[0-9,]+\.[0-9]{2})`)
)

// ExtractorCPE analiza documentos PDF y extrae metadatos contables.
type ExtractorCPE struct {
	clasificador *ClasificadorGiro
}

// NuevoExtractorCPE crea una nueva instancia del motor de extracción.
func NuevoExtractorCPE(clasificador *ClasificadorGiro) *ExtractorCPE {
	return &ExtractorCPE{clasificador: clasificador}
}

// ExtraerDesdePDF lee el archivo en la ruta dada y devuelve un modelo Comprobante enriquecido.
func (e *ExtractorCPE) ExtraerDesdePDF(ruta string) (*models.Comprobante, error) {
	texto, err := extraerTextoPDF(ruta)
	if err != nil {
		return nil, err
	}

	infoArchivo, _ := os.Stat(ruta)
	nombreArchivo := ""
	if infoArchivo != nil {
		nombreArchivo = infoArchivo.Name()
	}

	doc := &models.Comprobante{
		RutaArchivo:   ruta,
		NombreArchivo: nombreArchivo,
		Moneda:        "PEN",
		TextoPreview:  obtenerPreview(texto, 250),
	}

	tUpper := strings.ToUpper(texto)

	// 1. FILTRO ESTRICTO: Descartar inmediatamente resoluciones judiciales, doctrina SUNAT y no contables
	if esDocumentoNoContable(tUpper, nombreArchivo) {
		doc.Tipo = models.TipoNoContable
		return doc, nil
	}

	// 2. Extraer RUC del Emisor
	if m := regexRUC.FindString(texto); m != "" {
		doc.RUCEmisor = m
	}

	// 3. Extraer Serie y Número Correlativo
	if m := regexGroqNum.FindString(texto); m != "" {
		doc.Numero = m
		doc.Serie = "GROQ"
	} else if m := regexSerieCPE.FindString(texto); m != "" {
		doc.Numero = strings.ReplaceAll(m, " ", "")
		partes := strings.Split(doc.Numero, "-")
		if len(partes) > 0 {
			doc.Serie = partes[0]
		}
	}

	// 4. Extraer Razón Social del Emisor
	doc.RazonSocial = extraerRazonSocial(texto)

	// 5. Extraer Fecha de Emisión
	if m := regexFecha.FindString(texto); m != "" {
		doc.FechaEmision = m
	}

	// 6. Extraer Importes Monetarios y Moneda
	extraerMontosYMoneda(texto, tUpper, doc)

	// 7. CLASIFICACIÓN FORMAL DEL COMPROBANTE
	doc.Tipo = clasificarTipoEstricto(tUpper, doc)

	// Si no es un comprobante reconocido y carece de evidencia financiera mínima, descartar
	if doc.Tipo == models.TipoNoContable {
		return doc, nil
	}

	// 8. Determinar Giro Comercial y Materia de Gasto (con base local SUNAT)
	giro, materia, rzOficial, estadoSUNAT, condSUNAT := e.clasificador.DeterminarGiroYMateria(doc.RUCEmisor, doc.RazonSocial, texto)
	doc.GiroComercial = giro
	doc.MateriaGasto = materia
	doc.EstadoSUNAT = estadoSUNAT
	doc.CondicionSUNAT = condSUNAT

	// Si SUNAT nos da la razón social oficial y la extraída es deficiente o vacía, enriquecer
	if rzOficial != "" && (doc.RazonSocial == "" || len(doc.RazonSocial) < 4 || strings.HasPrefix(doc.RazonSocial, "GROQ-")) {
		doc.RazonSocial = rzOficial
	}

	// 9. Extraer Datos del Receptor / Cliente
	extraerReceptor(texto, tUpper, doc)

	// 10. Auditoría Aritmética y Alertas Tributarias SUNAT
	if doc.Subtotal > 0 && doc.IGV > 0 && doc.Total > 0 {
		calculado := doc.Subtotal + doc.IGV
		if math.Abs(calculado-doc.Total) > 0.15 {
			doc.AlertaAritm = true
		}
	}
	// Alerta Bancarización (Ley 28194: > S/ 3,500 o > $ 1,000)
	if (doc.Moneda == "PEN" && doc.Total >= 3500) || (doc.Moneda == "USD" && doc.Total >= 1000) {
		doc.AlertaBancariz = true
	}
	// Alerta Detracción (SPOT SUNAT: > S/ 700 en servicios o metales)
	if doc.Total > 700 && (doc.GiroComercial == "Minería & Metales Preciosos" || strings.Contains(doc.MateriaGasto, "Servicios")) {
		doc.AlertaDetracc = true
	}

	return doc, nil
}

// extraerReceptor busca identificar la contraparte adquirente de la transacción.
func extraerReceptor(texto, tUpper string, doc *models.Comprobante) {
	reCli := regexp.MustCompile(`(?i)(?:Señor\(es\)|Cliente\s*:|Recibí\s*de\s*:|Bill\s*To\s*:|Ship\s*To\s*:)\s*[:.]?\s*([^\n\r]+)`)
	if m := reCli.FindStringSubmatch(texto); len(m) > 1 {
		doc.NombreReceptor = strings.TrimSpace(m[1])
	}
	reRucs := regexRUC.FindAllString(texto, -1)
	for _, r := range reRucs {
		if r != doc.RUCEmisor {
			doc.RUCReceptor = r
			break
		}
	}
	if doc.RUCReceptor == "" {
		reDNI := regexp.MustCompile(`(?i)(?:DNI|Doc|R\.U\.C\.)\s*[:.]?\s*([0-9]{8,11})`)
		if m := reDNI.FindStringSubmatch(texto); len(m) > 1 {
			if m[1] != doc.RUCEmisor {
				doc.RUCReceptor = m[1]
			}
		}
	}
}

// extraerTextoPDF utiliza la librería nativa en Go para volcar la capa de texto del PDF.
func extraerTextoPDF(ruta string) (string, error) {
	f, r, err := pdf.Open(ruta)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var buf bytes.Buffer
	b, err := r.GetPlainText()
	if err != nil {
		return "", err
	}
	buf.ReadFrom(b)
	return buf.String(), nil
}

// esDocumentoNoContable detecta expedientes judiciales, informes doctrinales, libros o leyes.
func esDocumentoNoContable(tUpper string, nombreArchivo string) bool {
	nUpper := strings.ToUpper(nombreArchivo)

	// Filtrar por nombre de archivo evidente
	if strings.HasPrefix(nUpper, "INFORME_N") ||
		strings.Contains(nUpper, "RESOLUCION") ||
		strings.Contains(nUpper, "RESOLUCIÓN") ||
		strings.Contains(nUpper, "EXPEDIENTE") ||
		strings.Contains(nUpper, "CASACION") ||
		strings.Contains(nUpper, "CASACIÓN") ||
		strings.Contains(nUpper, "SENTENCIA") ||
		strings.Contains(nUpper, "DOCUMENT_") ||
		strings.Contains(nUpper, "DIRECTORIO") ||
		strings.Contains(nUpper, "CONSTITUCION") {
		return true
	}

	// Filtro por firmas del Poder Judicial y Notificaciones Electrónicas (SINOE)
	if strings.Contains(tUpper, "PODER JUDICIAL") ||
		strings.Contains(tUpper, "CORTE SUPERIOR") ||
		strings.Contains(tUpper, "CORTE SUPREMA") ||
		strings.Contains(tUpper, "JUZGADO") ||
		strings.Contains(tUpper, "SINOE") ||
		strings.Contains(tUpper, "NOTIFICACIONES ELECTRONICAS") ||
		strings.Contains(tUpper, "SECRETARIO DE SALA") ||
		strings.Contains(tUpper, "EXPEDIENTE :") ||
		strings.Contains(tUpper, "EXPEDIENTE N°") ||
		strings.Contains(tUpper, "DEMANDANTE :") ||
		strings.Contains(tUpper, "DEMANDADO :") {
		return true
	}

	// Filtro por Informes Institucionales y Consultas Doctrinales SUNAT
	if strings.Contains(tUpper, "INFORME N.°") ||
		strings.Contains(tUpper, "INFORME N.º") ||
		strings.Contains(tUpper, "INFORME N°") ||
		strings.Contains(tUpper, "INTENDENCIA NACIONAL JURÍDICO") ||
		strings.Contains(tUpper, "INTENDENCIA NACIONAL JURIDICO") ||
		strings.Contains(tUpper, "SUNAT/7T0000") ||
		strings.Contains(tUpper, "SUNAT/5D0000") ||
		strings.Contains(tUpper, "RESOLUCIÓN DE SUPERINTENDENCIA") {
		return true
	}

	// Filtro por Tribunales Administrativos y Organismos Estatales
	if strings.Contains(tUpper, "TRIBUNAL FISCAL") ||
		strings.Contains(tUpper, "OSINERGMIN") ||
		strings.Contains(tUpper, "SUNAFIL") ||
		strings.Contains(tUpper, "CONTRALORIA GENERAL") ||
		strings.Contains(tUpper, "SERVIR") ||
		strings.Contains(tUpper, "TASTEM-S1") ||
		strings.Contains(tUpper, "ORGANO RESOLUTIVO DE PROCEDIMIENTOS") {
		return true
	}

	// Filtro por Documentos Académicos, Tesis, Diarios Oficiales y Libros
	if strings.Contains(tUpper, "UNIVERSIDAD") ||
		strings.Contains(tUpper, "FACULTAD DE") ||
		strings.Contains(tUpper, "TESIS PARA OPTAR") ||
		strings.Contains(tUpper, "DIARIO OFICIAL EL PERUANO") ||
		strings.Contains(tUpper, "DICTAMEN PERICIAL") {
		return true
	}

	return false
}

// clasificarTipoEstricto aplica la compuerta de validación para garantizar 0 falsos positivos.
func clasificarTipoEstricto(tUpper string, doc *models.Comprobante) models.TipoDocumento {
	tieneRUC := doc.RUCEmisor != ""
	tieneSerie := doc.Serie != ""
	tieneTotal := doc.Total > 0

	// 1. NOTA DE CRÉDITO ELECTRÓNICA
	if (strings.Contains(tUpper, "NOTA DE CRÉDITO") || strings.Contains(tUpper, "NOTA DE CREDITO")) &&
		(strings.Contains(tUpper, "DOCUMENTO QUE MODIFICA") || tieneSerie || tieneRUC) {
		return models.TipoNotaCredito
	}

	// 2. FACTURA ELECTRÓNICA
	if (strings.Contains(tUpper, "FACTURA ELECTRÓNICA") || strings.Contains(tUpper, "FACTURA ELECTRONICA")) &&
		(tieneRUC || tieneSerie) {
		return models.TipoFacturaElectronica
	}

	// 3. BOLETA DE VENTA ELECTRÓNICA
	if strings.Contains(tUpper, "BOLETA DE VENTA") &&
		(strings.HasPrefix(doc.Serie, "B") || strings.HasPrefix(doc.Serie, "EB") || tieneRUC) {
		return models.TipoBoletaVenta
	}

	// 4. RECIBO POR HONORARIOS ELECTRÓNICO
	if strings.Contains(tUpper, "RECIBO POR HONORARIOS") &&
		(strings.Contains(tUpper, "NRO:") || strings.Contains(tUpper, "E001") || strings.HasPrefix(doc.RUCEmisor, "10")) {
		return models.TipoReciboHonorarios
	}

	// 5. GUÍA DE REMISIÓN ELECTRÓNICA
	if (strings.Contains(tUpper, "GUÍA DE REMISIÓN") || strings.Contains(tUpper, "GUIA DE REMISION")) &&
		(strings.Contains(tUpper, "REMITENTE") || strings.Contains(tUpper, "TRANSPORTISTA") || strings.HasPrefix(doc.Serie, "EG") || strings.HasPrefix(doc.Serie, "T")) {
		return models.TipoGuiaRemision
	}

	// 6. COMMERCIAL INVOICE / EXTERIOR
	if strings.Contains(tUpper, "INVOICE") &&
		(strings.Contains(tUpper, "GROQ") || strings.Contains(tUpper, "COMMERCIAL INVOICE") ||
			(strings.Contains(tUpper, "BILL TO") && tieneTotal) ||
			(strings.Contains(tUpper, "SHIP TO") && tieneTotal)) {
		return models.TipoCommercialInvoice
	}

	// 7. PREFACTURA
	if strings.Contains(tUpper, "PREFACTURA") && (tieneRUC || tieneTotal) {
		return models.TipoPrefactura
	}

	// 8. BANDEJA DE TRIAJE (Solo si tiene evidencia financiera mínima pero tipo no determinable)
	if tieneRUC && tieneTotal && tieneSerie {
		return models.TipoDesconocido
	}

	// Si no cumple los requisitos contables mínimos, se descarta definitivamente
	return models.TipoNoContable
}

// extraerRazonSocial localiza la línea del emisor en la cabecera.
func extraerRazonSocial(texto string) string {
	lineas := strings.Split(texto, "\n")
	for _, l := range lineas {
		lTrim := strings.TrimSpace(l)
		lUpper := strings.ToUpper(lTrim)
		if len(lTrim) < 4 {
			continue
		}
		if strings.Contains(lUpper, "S.A.C.") || strings.Contains(lUpper, "E.I.R.L.") ||
			strings.Contains(lUpper, "S.C.R.L.") || strings.Contains(lUpper, "S.A.") ||
			strings.Contains(lUpper, "LLC") || strings.Contains(lUpper, "GROQ") ||
			strings.Contains(lUpper, "MANSILLA FLORES") || strings.Contains(lUpper, "ICUMINA PALLA") ||
			strings.Contains(lUpper, "OLVA COURIER") {
			return lTrim
		}
	}
	for _, l := range lineas {
		lTrim := strings.TrimSpace(l)
		if len(lTrim) > 4 && !strings.Contains(strings.ToUpper(lTrim), "RUC") && !strings.Contains(strings.ToUpper(lTrim), "EXPEDIENTE") {
			return lTrim
		}
	}
	return "Proveedor no identificado"
}

// extraerMontosYMoneda detecta el valor venta, IGV, importe total y la divisa.
func extraerMontosYMoneda(texto, tUpper string, doc *models.Comprobante) {
	if strings.Contains(tUpper, "DOLAR") || strings.Contains(tUpper, "USD") || strings.Contains(tUpper, "GROQ") {
		doc.Moneda = "USD"
	}

	// Buscar Total
	if doc.Moneda == "USD" {
		if m := regexTotalUSD.FindStringSubmatch(texto); len(m) > 1 {
			doc.Total = limpiarMonto(m[1])
		}
	}
	if doc.Total == 0 {
		if m := regexTotalPEN.FindStringSubmatch(texto); len(m) > 1 {
			doc.Total = limpiarMonto(m[1])
		}
	}
	// Fallback para total general
	if doc.Total == 0 {
		reGenTotal := regexp.MustCompile(`(?i)(?:Total|Total a Pagar|Importe Total)\s*[:.]?\s*[$S/.\s]*([0-9,]+\.[0-9]{2})`)
		if m := reGenTotal.FindStringSubmatch(texto); len(m) > 1 {
			doc.Total = limpiarMonto(m[1])
		}
	}

	// Subtotal
	if m := regexSubtotal.FindStringSubmatch(texto); len(m) > 1 {
		doc.Subtotal = limpiarMonto(m[1])
	}
	// IGV
	if m := regexIGV.FindStringSubmatch(texto); len(m) > 1 {
		doc.IGV = limpiarMonto(m[1])
	}
}

func limpiarMonto(str string) float64 {
	limpio := strings.TrimSpace(str)
	limpio = strings.ReplaceAll(limpio, "S/", "")
	limpio = strings.ReplaceAll(limpio, "$", "")
	limpio = strings.ReplaceAll(limpio, " ", "")
	limpio = strings.ReplaceAll(limpio, ",", "")
	val, err := strconv.ParseFloat(limpio, 64)
	if err != nil {
		return 0
	}
	return val
}

func obtenerPreview(texto string, maxChars int) string {
	limpio := strings.ReplaceAll(texto, "\n", " ")
	limpio = strings.Join(strings.Fields(limpio), " ")
	if len(limpio) > maxChars {
		return limpio[:maxChars] + "..."
	}
	return limpio
}
