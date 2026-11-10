package core

import (
	"strings"
	"sync"
)

// InfoGiroMateria almacena el resultado de la clasificación de rubro y centro de costo.
type InfoGiroMateria struct {
	Giro    string
	Materia string
}

// ClasificadorGiro implementa las capas de resolución: Registro SUNAT local/web + minería semántica.
type ClasificadorGiro struct {
	mu                 sync.RWMutex
	memoriaProveedores map[string]InfoGiroMateria
	registroSUNAT      *RegistroSUNAT
}

// NuevoClasificadorGiro instancia el analizador de rubros comerciales con soporte de base local SUNAT.
func NuevoClasificadorGiro(memoria map[string]InfoGiroMateria) *ClasificadorGiro {
	if memoria == nil {
		memoria = make(map[string]InfoGiroMateria)
	}
	return &ClasificadorGiro{
		memoriaProveedores: memoria,
	}
}

// SetRegistroSUNAT asocia el registro local-first para resolución oficial de RUC.
func (c *ClasificadorGiro) SetRegistroSUNAT(reg *RegistroSUNAT) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.registroSUNAT = reg
}

// DeterminarGiroYMateria analiza el RUC en registro local SUNAT, memoria y glosas.
// Retorna (giro, materia, razonSocialOficial, estadoSUNAT, condicionSUNAT).
func (c *ClasificadorGiro) DeterminarGiroYMateria(ruc, razonSocial, textoCompleto string) (string, string, string, string, string) {
	ruc = strings.TrimSpace(ruc)
	razonSocialOficial := ""
	estadoSUNAT := ""
	condicionSUNAT := ""

	// CAPA 1: Consulta en Base Local / Registro SUNAT (Thread-Safe con 0ms en HIT)
	c.mu.RLock()
	reg := c.registroSUNAT
	c.mu.RUnlock()

	if reg != nil && ruc != "" && regexRUCValido.MatchString(ruc) {
		if prov, ok := reg.ConsultarProveedor(ruc); ok && prov != nil {
			razonSocialOficial = prov.RazonSocial
			estadoSUNAT = prov.Estado
			condicionSUNAT = prov.Condicion
			if prov.GiroComercial != "" && prov.MateriaGasto != "" {
				return prov.GiroComercial, prov.MateriaGasto, razonSocialOficial, estadoSUNAT, condicionSUNAT
			}
		}
	}

	// CAPA 2: Consulta en memoria del usuario (Prioridad de decisiones manuales)
	c.mu.RLock()
	if ruc != "" {
		if info, ok := c.memoriaProveedores[ruc]; ok {
			c.mu.RUnlock()
			return info.Giro, info.Materia, razonSocialOficial, estadoSUNAT, condicionSUNAT
		}
	}
	nombreNorm := strings.ToUpper(razonSocial)
	if info, ok := c.memoriaProveedores[nombreNorm]; ok {
		c.mu.RUnlock()
		return info.Giro, info.Materia, razonSocialOficial, estadoSUNAT, condicionSUNAT
	}
	c.mu.RUnlock()

	// CAPA 3: Minería de texto semántica refinada (Anti-Falsos Positivos)
	textoNorm := strings.ToUpper(textoCompleto)

	// A. Minería / Metales Preciosos
	if contengaAlguno(textoNorm, []string{"BARRA DE ORO", "CONCENTRADOS DE MINERAL", "MINERAL EN BRUTO", "LEY APROX", "MINERA", "METAL RADIANTE", "ORO EN BRUTO", "MINAS", "CARABAYA", "PUNO", "MINERIA"}) {
		return "Minería & Metales Preciosos", "Compra de Minerales y Metales", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// B. Tecnología, Software, Servidores y Soporte TI (PREVIENE BUG DE MANTENIMIENTO TI)
	if contengaAlguno(textoNorm, []string{
		"GROQ", "CLOUD", "INFERENCE", "TOKENS", "SOFTWARE", "HOSTING", "LICENCIA",
		"API", "COMPUTING", "AWS", "AZURE", "SERVER", "WINDOWS 11", "WINDOWS 10",
		"CONFIGURACION DE WINDOWS", "OPTIMIZACION", "SOPORTE TECNICO", "LAPTOP",
		"COMPUTADORA", "REDES", "SISTEMAS", "INFORMATICA", "TI",
	}) {
		return "Tecnología & Software Cloud", "Servicios de IA, TI y Mantenimiento de Software", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// C. Transporte, Logística & Courier
	if contengaAlguno(textoNorm, []string{"COURIER", "FLETE", "TRANSPORTE DE CARGA", "NACIONALIZACION", "GUIA HIJA", "DESPACHO", "ENVIO", "ALMACENAMIENTO", "OLVA"}) {
		return "Transporte & Logística", "Fletes, Aduanas y Mensajería", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// D. Restaurantes & Alimentos
	if contengaAlguno(textoNorm, []string{"GASTRONOMICO", "RESTAURANTE", "ROCOTO RELLENO", "ALIMENTOS", "CONSUMO", "PLATO", "CHICHA", "COMIDA", "BEBIDAS"}) {
		return "Gastronomía & Alimentos", "Refrigerios y Consumo Personal", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// E. Servicios Profesionales (Legal, Contable, Asesoría)
	if contengaAlguno(textoNorm, []string{"HONORARIOS", "INGENIERO", "ABOGADO", "ASESORIA", "CONSULTORIA", "AUDITORIA", "PERITAJE", "SERVICIOS PROFESIONALES"}) {
		return "Servicios Profesionales", "Honorarios Técnicos y Legales", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// F. Útiles de Oficina, Librería & Suministros
	if contengaAlguno(textoNorm, []string{"LIBRERIA", "CUADERNO", "PAPEL BOND", "BOLIGRAFO", "UTILES", "SUMINISTROS DE OFICINA", "IMPRESION", "TINTA"}) {
		return "Librería & Suministros", "Materiales y Útiles de Oficina", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// G. Construcción, Ferretería & Obras Civiles (Requiere contexto explícito de construcción)
	if contengaAlguno(textoNorm, []string{"CEMENTO", "FERRETERIA", "CONSTRUCCION", "FIERRO", "LADRILLO", "OBRA CIVIL", "ALBAÑILERIA", "PLOMERIA"}) ||
		(strings.Contains(textoNorm, "MANTENIMIENTO") && contengaAlguno(textoNorm, []string{"EDIFICIO", "INMUEBLE", "LOCAL", "PINTURA", "ESTRUCTURA", "OBRA"})) {
		return "Construcción & Ferretería", "Mantenimiento y Materiales de Obra", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// Pistas en razón social
	if strings.Contains(nombreNorm, "INVERSIONES") || strings.Contains(nombreNorm, "HOLDING") {
		return "Inversiones & Comercio General", "Operaciones Comerciales Diversas", razonSocialOficial, estadoSUNAT, condicionSUNAT
	}

	// Valor por defecto cuando no hay suficientes indicios
	return "Comercio & Servicios Generales", "Gastos Operativos Varios", razonSocialOficial, estadoSUNAT, condicionSUNAT
}

// ActualizarMemoria agrega o sobreescribe una decisión en memoria de forma segura.
func (c *ClasificadorGiro) ActualizarMemoria(clave string, info InfoGiroMateria) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.memoriaProveedores[clave] = info
}

// contengaAlguno verifica si el texto contiene al menos una de las palabras clave especificadas.
func contengaAlguno(texto string, palabras []string) bool {
	for _, p := range palabras {
		if strings.Contains(texto, p) {
			return true
		}
	}
	return false
}
