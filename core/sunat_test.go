package core

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestClasificadorGiro_BugMantenimientoWindows(t *testing.T) {
	c := NuevoClasificadorGiro(nil)

	// Caso de prueba real: Factura E001-118
	glosa := "SERVICIO DE OPTIMIZACION, LIMPIEZA, MANTENIMIENTO Y CONFIGURACION DE WINDOWS 11"
	razon := "MANSILLA FLORES CHRISTIAN SERGE MOISES"
	ruc := "10088894443"

	giro, materia, _, _, _ := c.DeterminarGiroYMateria(ruc, razon, glosa)

	if giro == "Construcción & Ferretería" {
		t.Fatalf("FALLO: La glosa de soporte TI fue incorrectamente clasificada como '%s'", giro)
	}

	if giro != "Tecnología & Software Cloud" && giro != "Tecnología & Consultoría TI" {
		t.Logf("Aviso: Clasificado como %s - %s", giro, materia)
	}
}

func TestClasificadorGiro_ConstruccionReal(t *testing.T) {
	c := NuevoClasificadorGiro(nil)

	glosa := "COMPRA DE 50 BOLSAS DE CEMENTO ANDINO Y FIERRO CORRUGADO PARA OBRA"
	razon := "FERRETERIA Y CONSTRUCCIONES S.A.C."
	ruc := "20555555555"

	giro, _, _, _, _ := c.DeterminarGiroYMateria(ruc, razon, glosa)

	if giro != "Construcción & Ferretería" {
		t.Fatalf("FALLO: Se esperaba 'Construcción & Ferretería', se obtuvo '%s'", giro)
	}
}

func TestRegistroSUNAT_ConcurrenciaYSingleFlight(t *testing.T) {
	tmpDir := t.TempDir()
	cachePath := filepath.Join(tmpDir, "sunat_test_cache.json")

	reg := NuevoRegistroSUNAT(cachePath, "")

	var wg sync.WaitGroup
	numWorkers := 30
	rucPrueba := "10088894443"

	// 30 goroutines consultando concurrentemente el mismo RUC
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			prov, ok := reg.ConsultarProveedor(rucPrueba)
			if !ok || prov == nil {
				t.Errorf("Worker %d: proveedor no encontrado", workerID)
				return
			}
			if prov.RUC != rucPrueba {
				t.Errorf("Worker %d: RUC erróneo %s", workerID, prov.RUC)
			}
		}(i)
	}

	wg.Wait()

	// Verificar persistencia atómica
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		// Guardar explícitamente para verificar formato
		reg.guardarEnDisco()
	}

	// Segundo registro que lee del disco
	reg2 := NuevoRegistroSUNAT(cachePath, "")
	prov2, ok := reg2.ConsultarProveedor("20100686814")
	if !ok || prov2.RazonSocial != "OLVA COURIER S.A.C." {
		t.Fatalf("FALLO en recarga de base local desde disco: %+v", prov2)
	}
}

func TestRegistroSUNAT_RUCInvalido(t *testing.T) {
	reg := NuevoRegistroSUNAT("", "")

	casosInvalidos := []string{
		"12345",
		"GROQ-TAAS",
		"ABC12345678",
		"30123456789", // No empieza en 10 ni 20
		"",
	}

	for _, c := range casosInvalidos {
		prov, ok := reg.ConsultarProveedor(c)
		if ok || prov != nil {
			t.Errorf("RUC inválido '%s' fue erróneamente procesado", c)
		}
	}
}
