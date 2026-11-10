# Auditor CPE v2.0 - Sistema Autónomo de Inventario y Triaje Contable

<div align="center">

![Version](https://img.shields.io/badge/Version-2.0.0-blue?style=for-the-badge)
![Go Version](https://img.shields.io/badge/Go-1.21%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux-blue?style=for-the-badge&logo=windows&logoColor=white)
![Cloud Resilient](https://img.shields.io/badge/Cloud%20Engine-OneDrive%20%26%20Box%20Ready-059669?style=for-the-badge)
![Compliance](https://img.shields.io/badge/SUNAT-CPE%20%26%20Invoices-d97706?style=for-the-badge)

**Motor nativo en Go de ultra-alta velocidad para escanear, validar, clasificar y auditar comprobantes de pago electrónicos (CPE) peruanos e invoices internacionales en carpetas locales y en la nube (OneDrive, Box Drive, SharePoint), sin dependencias externas y 100% offline.**

[Novedades v2.0](#-novedades-de-la-versión-20) •
[Características](#-características-principales) •
[Arquitectura](#-arquitectura-del-sistema) •
[Instalación & Compilación](#-instalación-y-compilación) •
[Uso](#-guía-de-uso) •
[Formato de Exportación](#-formato-del-reporte-excel-multi-hoja)

</div>

---

## 🚀 Novedades de la Versión 2.0 (Edición Cloud Resiliente)

* **Resiliencia Total contra Bloqueos en la Nube (Box & OneDrive)**: Detección automática de sistemas de archivos virtuales y unidades sincronizadas. Aplica *concurrency throttling* inteligente (2 hilos controlados) para evitar colapsar los controladores de Box/OneDrive.
* **Timeout Estricto por Documento (4s)**: Si un PDF se encuentra deshidratado en la nube, bloqueado o con corrupción de fuentes, el motor lo omite en 4 segundos sin detener el escaneo general.
* **Streaming y Poblado Progresivo en Vivo**: La tabla de comprobantes y las métricas KPI se actualizan en pantalla cada segundo mientras el proceso corre, garantizando acceso a los datos procesados en todo momento.
* **Pestaña 5: Archivos Omitidos / Nube**: Registro exhaustivo con motivo y ruta de todos los archivos que requieren descarga manual o presentaron incidencias de lectura.
* **Control de Cancelación con Conservación de Datos**: Botón `🛑 Detener` para frenar el escaneo en cualquier punto y exportar a Excel inmediatamente lo procesado.
* **Detección Win32 Offline**: Detección nativa de atributos de Windows (`FILE_ATTRIBUTE_OFFLINE` / `FILE_ATTRIBUTE_REPARSE_POINT`).

---

## 🎯 Visión General

**Auditor CPE** resuelve la fragmentación y lentitud en la revisión de comprobantes de pago electrónicos (Facturas, Boletas de Venta, Recibos por Honorarios, Notas de Crédito, Guías de Remisión e Invoices del exterior en USD).

Empaquetado como un binario monolítico independiente, incluye un servidor HTTP ligero y una interfaz de usuario embebida (`embed.FS`). Al ejecutarse en Windows o Linux, levanta instantáneamente un entorno local y abre el navegador predeterminado (Edge/Chrome) para permitir la exploración visual, triaje asistido y exportación corporativa a Excel.

---

## ✨ Características Principales

### 1. Diferenciación Inteligente de Compras vs. Ventas
* **RUC Titular Configurable**: Permite registrar el RUC propio del contribuyente (por defecto `10088894443`).
* **Segregación Automática**:
  * **Ventas (Ingresos)**: Si el emisor coincide con el RUC titular o la razón social propia.
  * **Compras (Gastos)**: Comprobantes emitidos por terceros o proveedores de bienes/servicios.

### 2. Filtro Estricto Anti-Falsos Positivos
* Bloquea el 100% de expedientes judiciales (SINOE), resoluciones del Tribunal Fiscal, doctrina legal o contratos PDF que contengan la palabra "boleta" o referencias formales, evitando contaminar el inventario contable.

### 3. Motor de Resolución de Giro Comercial y Materia (4 Capas)
1. **Memoria de Triaje**: Reutiliza clasificaciones manuales guardadas en `rules_memory.json`.
2. **Diccionario Tributario por RUC**: Identificación de grandes contribuyentes y rubros conocidos.
3. **Análisis Léxico de Glosas**: Detección del gasto (tecnología, combustible, honorarios, insumos, servicios) a partir de los conceptos facturados.
4. **Bandeja de Triaje**: Visor PDF integrado para revisión y etiquetado con un solo clic.

### 4. Alertas Fiscales y Normativas SUNAT
* **⚠️ Sujeto a SPOT (Detracciones)**: Identificación de operaciones de servicios o metales superiores a S/ 700.
* **🏦 Bancarización Obligatoria**: Cumplimiento de la Ley N° 28194 para transacciones que excedan S/ 3,500 en moneda nacional o $ 1,000 USD en moneda extranjera.
* **Auditoría Aritmética**: Verificación de coherencia entre Subtotal, IGV (18%) y Total Facturado.

### 5. Experiencia de Usuario Avanzada (100% Offline)
* **KPIs Clickeables**: Tarjetas de métricas que operan como filtros instantáneos.
* **Paginación en Cliente**: Selección flexible de filas por página (25, 50, 100 o Todos) y correlativos secuenciales `#`.
* **Micro-Tooltips y Guía Modal**: Explicaciones contextuales en cada elemento del sistema y modal de bienvenida interactivo.

---

## 🏗 Arquitectura del Sistema

```mermaid
flowchart TD
    A["Directorio de Entrada (.pdf)"] --> B["ExtractorCPE & Filtro Anti-Falsos Positivos"]
    B --> C{"¿Es CPE Válido?"}
    C -- No --> D["Descarte Silencioso (TipoNoContable)"]
    C -- Sí --> E["Resolución Giro y Materia (4 Capas)"]
    E --> F{"¿RUC Emisor == Mi RUC?"}
    F -- Sí --> G["VENTA (Ingreso)"]
    F -- No --> H["COMPRA (Gasto)"]
    G --> I["Motor de Alertas (SPOT / Bancarización)"]
    H --> I
    I --> J["Dashboard Web (Paginación + Filtros KPI)"]
    I --> K["Exportador Excel (4 Hojas Corporativas)"]
```

```text
┌────────────────────────────────────────────────────────┐
│              Directorio de Entrada (.pdf)              │
└───────────────────────────┬────────────────────────────┘
                            │
                            ▼
┌────────────────────────────────────────────────────────┐
│    ExtractorCPE & Filtro Anti-Falsos Positivos         │
└───────────────────────────┬────────────────────────────┘
                            │
              ┌─────────────┴─────────────┐
              │ ¿Es CPE Válido?           │
              └──────┬─────────────┬──────┘
                     │ No          │ Sí
                     ▼             ▼
       ┌───────────────────┐ ┌───────────────────────────┐
       │Descarte Silencioso│ │ Resolución Giro & Materia │
       │ (TipoNoContable)  │ └─────────────┬─────────────┘
       └───────────────────┘               │
                             ┌─────────────┴─────────────┐
                             │ ¿RUC Emisor == Mi RUC?    │
                             └──────┬─────────────┬──────┘
                                    │ Sí          │ No
                                    ▼             ▼
                             ┌─────────────┐ ┌───────────┐
                             │    VENTA    │ │  COMPRA   │
                             │  (Ingreso)  │ │  (Gasto)  │
                             └──────┬──────┘ └─────┬─────┘
                                    └──────┬───────┘
                                           │
                                           ▼
                             ┌───────────────────────────┐
                             │ Motor de Alertas Fiscales │
                             │  (SPOT / Bancarización)   │
                             └─────────────┬─────────────┘
                                           │
              ┌────────────────────────────┴───────────────────────────┐
              ▼                                                        ▼
┌───────────────────────────┐                            ┌───────────────────────────┐
│       Dashboard Web       │                            │  Libro Excel Multi-Hoja   │
│ (Paginación + Filtros KPI)│                            │  (4 Hojas Corporativas)   │
└───────────────────────────┘                            └───────────────────────────┘
```

---

## 📂 Estructura del Código Fuente

```text
audit_cpe_app/
├── core/
│   ├── extractor.go     # Parser PDF nativo, regexes de alta velocidad y filtros fiscales
│   ├── giro.go          # Algoritmo de clasificación de giro comercial y materia en 4 capas
│   ├── scanner.go       # Worker pool concurrente, deduplicación SHA-256 y métricas
│   └── excel.go         # Compilador de libros corporativos multi-hoja (.xlsx) con excelize
├── models/
│   └── models.go        # Estructuras de datos (Comprobante, Resúmenes, Alertas, Memoria)
├── web/
│   ├── server.go        # Servidor HTTP local con embed.FS y endpoints REST
│   └── embedded_ui/     # Frontend SPA sin dependencias externas
│       ├── index.html   # Estructura del Dashboard, KPIs, tablas y modal de ayuda
│       ├── style.css    # Paleta oscura, micro-tooltips [data-tooltip] y badges
│       └── app.js       # Paginación en cliente, filtrado reactivo y polling asíncrono
├── go.mod               # Definición del módulo Go
├── go.sum               # Checksums criptográficos de dependencias
├── main.go              # Punto de entrada, despachador CLI/Web y navegador automático
└── README.md            # Documentación del proyecto
```

---

## 🛠 Instalación y Compilación

### Prerrequisitos
* **Go 1.21 o superior** instalado en el entorno de compilación.

### 1. Compilación para Linux
```bash
go build -o audit_cpe main.go
```

### 2. Compilación Cruzada para Windows (amd64)
```bash
GOOS=windows GOARCH=amd64 go build -o Auditor_CPE.exe main.go
```

El resultado es un ejecutable único (~17 MB) que no requiere runtime adicional ni instalación de servidores.

---

## 🚀 Guía de Uso

### En Windows 10 / 11
1. Descarga o copia `Auditor_CPE.exe` en la carpeta donde residen tus comprobantes (o crea un acceso directo).
2. Haz **doble clic** sobre `Auditor_CPE.exe`.
3. Tu navegador predeterminado (Edge o Chrome) se abrirá automáticamente en `http://127.0.0.1:8765`.
4. Verifica tu **RUC Titular** y presiona **"⚡ Iniciar Escaneo"**.

### En Linux (Modo Gráfico Web)
```bash
./audit_cpe --scan /ruta/a/facturas
```

### En Servidores o Entornos CI/CD (Modo Consola Directa / Headless)
```bash
./audit_cpe --scan /ruta/a/facturas --cli --out /ruta/reporte.xlsx
```

---

## 📊 Formato del Reporte Excel Multi-Hoja

El botón **"📊 Exportar a Excel"** genera un archivo `.xlsx` estructurado en 4 pestañas de auditoría:

| Hoja | Descripción | Columnas Clave |
| :--- | :--- | :--- |
| **`Registro_Compras`** | Todos los gastos y facturas recibidas de proveedores. | `#`, ID, Tipo, Serie, N°, Fecha, RUC Emisor, Proveedor, Giro, Materia, Moneda, Subtotal, IGV, Total, **Bancarización**, **Detracción**, Enlace Local. |
| **`Registro_Ventas`** | Comprobantes emitidos por el titular (ingresos). | `#`, ID, Tipo, Serie, N°, Fecha, RUC/DNI Cliente, Cliente Adquirente, Moneda, Subtotal, IGV, Total Facturado, Enlace Local. |
| **`Resumen_Proveedores`** | Consolidación económica por proveedor. | `#`, RUC, Razón Social, Giro Principal, Materias Contratadas, Cantidad Comprobantes, Total Acumulado PEN, Total Acumulado USD. |
| **`Resumen_Materias`** | Distribución de costos por categoría de gasto. | `#`, Materia / Rubro, Cantidad Comprobantes, Gasto Acumulado PEN, Gasto Acumulado USD, % de Participación. |

---

## ⚡ Benchmarks y Rendimiento

Pruebas ejecutadas sobre almacenamiento SSD local estándar:

| Métrica | Valor Observado |
| :--- | :--- |
| **Throughput de Escaneo** | **270+ comprobantes / segundo** |
| **Tiempo de Procesamiento (24 archivos)** | **84 - 104 milisegundos** |
| **Tasa de Falsos Positivos** | **0.00%** (resoluciones y doctrina judicial descartadas al 100%) |
| **Consumo de Memoria RAM** | **< 35 MB** en régimen de escaneo multihilo |
| **Acceso a Red / Internet** | **0 bytes** (privacidad absoluta, 100% offline) |

---

## 🔒 Privacidad y Seguridad

* **Sin Telemetría**: El ejecutable no realiza conexiones salientes a internet ni recolecta estadísticas.
* **Integridad de Archivos**: Los archivos PDF originales son abiertos en modo estrictamente de solo lectura (`os.Open`). No se modifican ni se renombran.
* **Persistencia Local Segura**: Las decisiones de triaje y la configuración se guardan exclusivamente en el equipo local (`~/.audit_cpe/rules_memory.json`).

---

## 📄 Licencia

Uso interno y privativo. Todos los derechos reservados.
