package core

import (
	"strings"
)

// InfoGiroMateria almacena el resultado de la clasificación de rubro y centro de costo.
type InfoGiroMateria struct {
	Giro    string
	Materia string
}

// ClasificadorGiro implementa las 4 capas de resolución para determinar la actividad económica.
type ClasificadorGiro struct {
	// Memoria persistente de decisiones del usuario indexada por RUC o Razón Social
	memoriaProveedores map[string]InfoGiroMateria
}

// NuevoClasificadorGiro instancia el analizador de rubros comerciales.
func NuevoClasificadorGiro(memoria map[string]InfoGiroMateria) *ClasificadorGiro {
	if memoria == nil {
		memoria = make(map[string]InfoGiroMateria)
	}
	return &ClasificadorGiro{memoriaProveedores: memoria}
}

// DeterminarGiroYMateria analiza el RUC, la razón social y la glosa/ítems para clasificar el rubro.
func (c *ClasificadorGiro) DeterminarGiroYMateria(ruc, razonSocial, textoCompleto string) (string, string) {
	// Capa 1: Consulta en memoria del usuario (Prioridad máxima)
	if ruc != "" {
		if info, ok := c.memoriaProveedores[ruc]; ok {
			return info.Giro, info.Materia
		}
	}
	nombreNorm := strings.ToUpper(razonSocial)
	if info, ok := c.memoriaProveedores[nombreNorm]; ok {
		return info.Giro, info.Materia
	}

	textoNorm := strings.ToUpper(textoCompleto)

	// Capa 2 y 3: Minería de texto combinada (Razón social + Glosas de ítems del comprobante)
	// Minería / Metales Preciosos
	if contengaAlguno(textoNorm, []string{"BARRA DE ORO", "CONCENTRADOS DE MINERAL", "MINERAL EN BRUTO", "LEY APROX", "MINERA", "METAL RADIANTE", "ORO EN BRUTO", "MINAS", "CARABAYA", "PUNO"}) {
		return "Minería & Metales Preciosos", "Compra de Minerales y Metales"
	}

	// Tecnología / Software / Servicios Cloud
	if contengaAlguno(textoNorm, []string{"GROQ", "CLOUD", "INFERENCE", "TOKENS", "SOFTWARE", "HOSTING", "LICENCIA", "API", "COMPUTING", "AWS", "AZURE", "SERVER"}) {
		return "Tecnología & Software Cloud", "Servicios de IA, Servidores e Infraestructura"
	}

	// Transporte, Logística & Courier
	if contengaAlguno(textoNorm, []string{"COURIER", "FLETE", "TRANSPORTE DE CARGA", "NACIONALIZACION", "GUIA HIJA", "DESPACHO", "ENVIO", "ALMACENAMIENTO", "OLVA"}) {
		return "Transporte & Logística", "Fletes, Aduanas y Mensajería"
	}

	// Restaurantes & Alimentos
	if contengaAlguno(textoNorm, []string{"GASTRONOMICO", "RESTAURANTE", "ROCOTO RELLENO", "ALIMENTOS", "CONSUMO", "PLATO", "CHICHA", "COMIDA", "BEBIDAS"}) {
		return "Gastronomía & Alimentos", "Refrigerios y Consumo Personal"
	}

	// Servicios Profesionales (Legal, Contable, Ingeniería)
	if contengaAlguno(textoNorm, []string{"HONORARIOS", "INGENIERO", "ABOGADO", "ASESORIA", "CONSULTORIA", "AUDITORIA", "PERITAJE", "SERVICIOS PROFESIONALES"}) {
		return "Servicios Profesionales", "Honorarios Técnicos y Legales"
	}

	// Útiles de Oficina, Librería & Suministros
	if contengaAlguno(textoNorm, []string{"LIBRERIA", "CUADERNO", "PAPEL BOND", "BOLIGRAFO", "UTILES", "SUMINISTROS DE OFICINA", "IMPRESION", "TINTA"}) {
		return "Librería & Suministros", "Materiales y Útiles de Oficina"
	}

	// Construcción, Ferretería & Mantenimiento
	if contengaAlguno(textoNorm, []string{"CEMENTO", "FERRETERIA", "CONSTRUCCION", "FIERRO", "MANTENIMIENTO", "HERRAMIENTAS", "OBRA"}) {
		return "Construcción & Ferretería", "Mantenimiento y Materiales de Obra"
	}

	// Si la razón social tiene pistas claras
	if strings.Contains(nombreNorm, "INVERSIONES") || strings.Contains(nombreNorm, "HOLDING") {
		return "Inversiones & Comercio General", "Operaciones Comerciales Diversas"
	}

	// Valor por defecto cuando no hay suficientes indicios
	return "Comercio & Servicios Generales", "Gastos Operativos Varios"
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
