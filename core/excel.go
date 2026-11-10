package core

import (
	"fmt"

	"audit_cpe_app/models"
	"github.com/xuri/excelize/v2"
)

// GeneradorExcel construye libros de cálculo corporativos multi-hoja.
type GeneradorExcel struct{}

// NuevoGeneradorExcel inicializa el generador de reportes.
func NuevoGeneradorExcel() *GeneradorExcel {
	return &GeneradorExcel{}
}

// ExportarAExcel compila las hojas estructuradas (Compras, Ventas, Proveedores, Materias).
func (g *GeneradorExcel) ExportarAExcel(rutaSalida string, docs []*models.Comprobante, provs []*models.ResumenProveedor, mats []*models.ResumenMateria) error {
	f := excelize.NewFile()
	defer f.Close()

	// Crear estilos corporativos
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Size: 10},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1F4E79"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	currencyStyle, _ := f.NewStyle(&excelize.Style{
		CustomNumFmt: &[]string{"\"S/ \"#,##0.00"}[0],
	})

	currencyUSDStyle, _ := f.NewStyle(&excelize.Style{
		CustomNumFmt: &[]string{"\"$ \"#,##0.00"}[0],
	})

	// ------------------------------------------------------------------------
	// HOJA 1: Registro_Compras (Gastos)
	// ------------------------------------------------------------------------
	hojaCompras := "Registro_Compras"
	f.SetSheetName("Sheet1", hojaCompras)

	headersCompras := []string{"#", "ID", "Tipo Documento", "Serie", "Número", "Fecha Emisión", "RUC Proveedor", "Proveedor / Razón Social", "Giro Comercial", "Materia de Gasto", "Estado SUNAT", "Condición SUNAT", "Moneda", "Subtotal", "IGV (18%)", "Total a Pagar", "Bancarización", "Detracción", "Ruta Archivo"}
	for colIdx, h := range headersCompras {
		celda, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		f.SetCellValue(hojaCompras, celda, h)
	}
	f.SetRowStyle(hojaCompras, 1, 1, headerStyle)

	comprasIdx := 1
	for _, d := range docs {
		if d.RolOperacion == "VENTA" || d.EsDuplicado {
			continue
		}
		r := comprasIdx + 1
		f.SetCellValue(hojaCompras, fmt.Sprintf("A%d", r), comprasIdx)
		f.SetCellValue(hojaCompras, fmt.Sprintf("B%d", r), d.ID)
		f.SetCellValue(hojaCompras, fmt.Sprintf("C%d", r), string(d.Tipo))
		f.SetCellValue(hojaCompras, fmt.Sprintf("D%d", r), d.Serie)
		f.SetCellValue(hojaCompras, fmt.Sprintf("E%d", r), d.Numero)
		f.SetCellValue(hojaCompras, fmt.Sprintf("F%d", r), d.FechaEmision)
		f.SetCellValue(hojaCompras, fmt.Sprintf("G%d", r), d.RUCEmisor)
		f.SetCellValue(hojaCompras, fmt.Sprintf("H%d", r), d.RazonSocial)
		f.SetCellValue(hojaCompras, fmt.Sprintf("I%d", r), d.GiroComercial)
		f.SetCellValue(hojaCompras, fmt.Sprintf("J%d", r), d.MateriaGasto)
		f.SetCellValue(hojaCompras, fmt.Sprintf("K%d", r), d.EstadoSUNAT)
		f.SetCellValue(hojaCompras, fmt.Sprintf("L%d", r), d.CondicionSUNAT)
		f.SetCellValue(hojaCompras, fmt.Sprintf("M%d", r), d.Moneda)
		f.SetCellValue(hojaCompras, fmt.Sprintf("N%d", r), d.Subtotal)
		f.SetCellValue(hojaCompras, fmt.Sprintf("O%d", r), d.IGV)
		f.SetCellValue(hojaCompras, fmt.Sprintf("P%d", r), d.Total)
		if d.AlertaBancariz {
			f.SetCellValue(hojaCompras, fmt.Sprintf("Q%d", r), "OBLIGATORIA (>S/3.5k o $1k)")
		} else {
			f.SetCellValue(hojaCompras, fmt.Sprintf("Q%d", r), "NO")
		}
		if d.AlertaDetracc {
			f.SetCellValue(hojaCompras, fmt.Sprintf("R%d", r), "SUJETO A SPOT (>S/700)")
		} else {
			f.SetCellValue(hojaCompras, fmt.Sprintf("R%d", r), "NO")
		}
		f.SetCellValue(hojaCompras, fmt.Sprintf("S%d", r), d.RutaArchivo)

		if d.Moneda == "USD" {
			f.SetCellStyle(hojaCompras, fmt.Sprintf("P%d", r), fmt.Sprintf("P%d", r), currencyUSDStyle)
		} else {
			f.SetCellStyle(hojaCompras, fmt.Sprintf("P%d", r), fmt.Sprintf("P%d", r), currencyStyle)
		}
		comprasIdx++
	}

	// ------------------------------------------------------------------------
	// HOJA 2: Registro_Ventas (Ingresos)
	// ------------------------------------------------------------------------
	hojaVentas := "Registro_Ventas"
	f.NewSheet(hojaVentas)

	headersVentas := []string{"#", "ID", "Tipo Documento", "Serie", "Número", "Fecha Emisión", "RUC / DNI Cliente", "Cliente / Adquirente", "Moneda", "Subtotal", "IGV (18%)", "Total Facturado", "Ruta Archivo"}
	for colIdx, h := range headersVentas {
		celda, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		f.SetCellValue(hojaVentas, celda, h)
	}
	f.SetRowStyle(hojaVentas, 1, 1, headerStyle)

	ventasIdx := 1
	for _, d := range docs {
		if d.RolOperacion != "VENTA" || d.EsDuplicado {
			continue
		}
		r := ventasIdx + 1
		f.SetCellValue(hojaVentas, fmt.Sprintf("A%d", r), ventasIdx)
		f.SetCellValue(hojaVentas, fmt.Sprintf("B%d", r), d.ID)
		f.SetCellValue(hojaVentas, fmt.Sprintf("C%d", r), string(d.Tipo))
		f.SetCellValue(hojaVentas, fmt.Sprintf("D%d", r), d.Serie)
		f.SetCellValue(hojaVentas, fmt.Sprintf("E%d", r), d.Numero)
		f.SetCellValue(hojaVentas, fmt.Sprintf("F%d", r), d.FechaEmision)
		f.SetCellValue(hojaVentas, fmt.Sprintf("G%d", r), d.RUCReceptor)
		f.SetCellValue(hojaVentas, fmt.Sprintf("H%d", r), d.NombreReceptor)
		f.SetCellValue(hojaVentas, fmt.Sprintf("I%d", r), d.Moneda)
		f.SetCellValue(hojaVentas, fmt.Sprintf("J%d", r), d.Subtotal)
		f.SetCellValue(hojaVentas, fmt.Sprintf("K%d", r), d.IGV)
		f.SetCellValue(hojaVentas, fmt.Sprintf("L%d", r), d.Total)
		f.SetCellValue(hojaVentas, fmt.Sprintf("M%d", r), d.RutaArchivo)

		if d.Moneda == "USD" {
			f.SetCellStyle(hojaVentas, fmt.Sprintf("L%d", r), fmt.Sprintf("L%d", r), currencyUSDStyle)
		} else {
			f.SetCellStyle(hojaVentas, fmt.Sprintf("L%d", r), fmt.Sprintf("L%d", r), currencyStyle)
		}
		ventasIdx++
	}

	// ------------------------------------------------------------------------
	// HOJA 3: Resumen_Proveedores
	// ------------------------------------------------------------------------
	hoja3 := "Resumen_Proveedores"
	f.NewSheet(hoja3)

	headers3 := []string{"#", "RUC / ID", "Razón Social / Proveedor", "Giro Principal", "Materias Contratadas", "Cant. Comprobantes", "Total Acumulado (PEN)", "Total Acumulado (USD)"}
	for colIdx, h := range headers3 {
		celda, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		f.SetCellValue(hoja3, celda, h)
	}
	f.SetRowStyle(hoja3, 1, 1, headerStyle)

	for rowIdx, p := range provs {
		r := rowIdx + 2
		f.SetCellValue(hoja3, fmt.Sprintf("A%d", r), rowIdx+1)
		f.SetCellValue(hoja3, fmt.Sprintf("B%d", r), p.RUC)
		f.SetCellValue(hoja3, fmt.Sprintf("C%d", r), p.RazonSocial)
		f.SetCellValue(hoja3, fmt.Sprintf("D%d", r), p.GiroPrincipal)
		f.SetCellValue(hoja3, fmt.Sprintf("E%d", r), fmt.Sprintf("%v", p.Materias))
		f.SetCellValue(hoja3, fmt.Sprintf("F%d", r), p.CantidadDocs)
		f.SetCellValue(hoja3, fmt.Sprintf("G%d", r), p.TotalPEN)
		f.SetCellValue(hoja3, fmt.Sprintf("H%d", r), p.TotalUSD)

		f.SetCellStyle(hoja3, fmt.Sprintf("G%d", r), fmt.Sprintf("G%d", r), currencyStyle)
		f.SetCellStyle(hoja3, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), currencyUSDStyle)
	}

	// ------------------------------------------------------------------------
	// HOJA 4: Resumen_Materias
	// ------------------------------------------------------------------------
	hoja4 := "Resumen_Materias"
	f.NewSheet(hoja4)

	headers4 := []string{"#", "Materia / Rubro de Gasto", "Cantidad de Comprobantes", "Gasto Acumulado (PEN)", "Gasto Acumulado (USD)", "% de Participación"}
	for colIdx, h := range headers4 {
		celda, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		f.SetCellValue(hoja4, celda, h)
	}
	f.SetRowStyle(hoja4, 1, 1, headerStyle)

	for rowIdx, m := range mats {
		r := rowIdx + 2
		f.SetCellValue(hoja4, fmt.Sprintf("A%d", r), rowIdx+1)
		f.SetCellValue(hoja4, fmt.Sprintf("B%d", r), m.Materia)
		f.SetCellValue(hoja4, fmt.Sprintf("C%d", r), m.CantidadDocs)
		f.SetCellValue(hoja4, fmt.Sprintf("D%d", r), m.TotalPEN)
		f.SetCellValue(hoja4, fmt.Sprintf("E%d", r), m.TotalUSD)
		f.SetCellValue(hoja4, fmt.Sprintf("F%d", r), fmt.Sprintf("%.2f %%", m.Porcentaje))

		f.SetCellStyle(hoja4, fmt.Sprintf("D%d", r), fmt.Sprintf("D%d", r), currencyStyle)
		f.SetCellStyle(hoja4, fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r), currencyUSDStyle)
	}

	// Ajustar anchos automáticos
	for _, sheet := range []string{hojaCompras, hojaVentas, hoja3, hoja4} {
		f.SetColWidth(sheet, "A", "Z", 20)
	}

	return f.SaveAs(rutaSalida)
}
