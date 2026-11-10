package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"audit_cpe_app/core"
	"audit_cpe_app/models"
	"audit_cpe_app/web"
)

func main() {
	rutaScan := flag.String("scan", "", "Ruta del directorio a escanear")
	modoCLI := flag.Bool("cli", false, "Ejecutar en modo consola directa (sin interfaz web)")
	rutaOut := flag.String("out", "", "Ruta de salida del archivo Excel (.xlsx)")
	puerto := flag.Int("port", 8765, "Puerto HTTP para el servidor web local")
	noBrowser := flag.Bool("no-browser", false, "No abrir el navegador automáticamente")
	flag.Parse()

	// Si no se especifica ruta, usar directorio de trabajo actual
	dirObjetivo := *rutaScan
	if dirObjetivo == "" {
		dirObjetivo, _ = os.Getwd()
	}
	dirObjetivo, _ = filepath.Abs(dirObjetivo)

	fmt.Println("================================================================")
	fmt.Println("       AUDITOR CPE v2.1 - LOCAL-FIRST & SUNAT DEDUPLICATION     ")
	fmt.Println("================================================================")
	fmt.Printf("Directorio objetivo: %s\n", dirObjetivo)

	// Ruta de persistencia de reglas de triaje y registro local SUNAT
	homeDir, _ := os.UserHomeDir()
	appDataDir := filepath.Join(homeDir, ".audit_cpe")
	os.MkdirAll(appDataDir, 0755)
	reglasPath := filepath.Join(appDataDir, "rules_memory.json")
	sunatCachePath := filepath.Join(appDataDir, "sunat_cache.json")

	// Cargar memoria de reglas previas y RUC titular
	memoriaProveedores, miRUC := cargarMemoriaReglas(reglasPath)
	fmt.Printf("RUC Titular configurado: %s\n", miRUC)

	// Inicializar registro local SUNAT y detector de token
	apiToken := os.Getenv("SUNAT_API_TOKEN")
	if apiToken == "" {
		apiToken = os.Getenv("APIS_PERU_TOKEN")
	}
	regSUNAT := core.NuevoRegistroSUNAT(sunatCachePath, apiToken)

	// Inicializar núcleo
	clasificador := core.NuevoClasificadorGiro(memoriaProveedores)
	clasificador.SetRegistroSUNAT(regSUNAT)
	extractor := core.NuevoExtractorCPE(clasificador)
	motor := core.NuevoMotorEscaneo(extractor, clasificador)
	excelGen := core.NuevoGeneradorExcel()

	// MODO 1: CONSOLA DIRECTA (HEADLESS)
	if *modoCLI {
		fmt.Println("\nIniciando escaneo en modo consola...")
		t0 := time.Now()
		docs, provs, mats, err := motor.EscanearDirectorio(dirObjetivo, miRUC)
		if err != nil {
			fmt.Printf("Error durante el escaneo: %v\n", err)
			os.Exit(1)
		}
		duracion := time.Since(t0)

		fmt.Printf("\nEscaneo finalizado en %v\n", duracion)
		estado := motor.ObtenerEstado()
		fmt.Printf("- Archivos analizados: %d\n", estado.TotalArchivos)
		fmt.Printf("- Comprobantes válidos: %d\n", estado.TotalComprobantes)
		fmt.Printf("- Compras (Gastos): %d\n", estado.TotalCompras)
		fmt.Printf("- Ventas (Ingresos): %d\n", estado.TotalVentas)
		fmt.Printf("- Pendientes de triaje: %d\n", estado.TotalDesconocidos)
		fmt.Printf("- Duplicados omitidos: %d\n", estado.TotalDuplicados)
		fmt.Printf("- Gasto Total PEN: S/ %.2f | USD: $ %.2f\n", estado.TotalGastoPEN, estado.TotalGastoUSD)
		fmt.Printf("- Ingreso Total PEN: S/ %.2f | USD: $ %.2f\n", estado.TotalIngresoPEN, estado.TotalIngresoUSD)

		// Generar Excel
		outPath := *rutaOut
		if outPath == "" {
			outPath = filepath.Join(dirObjetivo, fmt.Sprintf("Reporte_CPE_%s.xlsx", time.Now().Format("20060102_150405")))
		}
		if err := excelGen.ExportarAExcel(outPath, docs, provs, mats); err != nil {
			fmt.Printf("Error guardando Excel: %v\n", err)
		} else {
			fmt.Printf("\nExcel generado exitosamente en:\n-> %s\n", outPath)
		}
		return
	}

	// MODO 2: APLICACIÓN WEB STANDALONE (MODALIDAD PREDETERMINADA)
	servidor := web.NuevoServidorWeb(motor, extractor, clasificador, excelGen, reglasPath)
	servidor.SetMiRUC(miRUC)

	// Si el usuario especificó una ruta con --scan, la preconfiguramos
	if *rutaScan != "" {
		fmt.Printf("\nPreconfigurando ruta de escaneo: %s\n", dirObjetivo)
		// Ejecutar en segundo plano para no demorar la apertura del navegador
		go func() {
			docs, provs, mats, _ := motor.EscanearDirectorio(dirObjetivo, miRUC)
			servidor.SetDatosIniciales(dirObjetivo, docs, provs, mats)
		}()
	} else {
		servidor.SetDatosIniciales(dirObjetivo, nil, nil, nil)
	}

	urlApp := fmt.Sprintf("http://127.0.0.1:%d", *puerto)
	fmt.Printf("\nServidor web activo en: %s\n", urlApp)
	fmt.Println("La aplicación abrirá tu navegador automáticamente.")
	fmt.Println("Presione Ctrl+C en esta terminal para finalizar.")

	if !*noBrowser {
		go func() {
			time.Sleep(400 * time.Millisecond)
			abrirNavegador(urlApp)
		}()
	}

	if err := servidor.Iniciar(*puerto); err != nil {
		fmt.Printf("Error en servidor web: %v\n", err)
	}
}

func cargarMemoriaReglas(ruta string) (map[string]core.InfoGiroMateria, string) {
	memoria := make(map[string]core.InfoGiroMateria)
	miRUC := "10088894443" // Default: Christian Mansilla
	data, err := os.ReadFile(ruta)
	if err != nil {
		return memoria, miRUC
	}
	var r models.ReglasMemoria
	if err := json.Unmarshal(data, &r); err != nil {
		return memoria, miRUC
	}
	if r.MiRUC != "" {
		miRUC = r.MiRUC
	}
	for ruc, info := range r.Proveedores {
		memoria[ruc] = core.InfoGiroMateria{
			Giro:    info.Giro,
			Materia: info.Materia,
		}
	}
	return memoria, miRUC
}

func abrirNavegador(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default: // Linux / BSD
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
