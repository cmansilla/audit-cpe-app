let docsData = [];
let provsData = [];
let matsData = [];
let incidenciasData = [];
let selectedTriageDoc = null;
let filtroRol = 'TODOS'; // 'TODOS' | 'COMPRA' | 'VENTA' | 'ALERTAS'
let paginaActual = 1;
let filasPorPagina = 25;
let pollingInterval = null;
let lastResultsFetchTime = 0;

document.addEventListener('DOMContentLoaded', async () => {
  await cargarConfiguracion();
  await obtenerResultados();
});

async function cargarConfiguracion() {
  try {
    const res = await fetch('/api/config');
    const data = await res.json();
    if (data && data.mi_ruc) {
      document.getElementById('inputMiRUC').value = data.mi_ruc;
    }
  } catch (e) {
    console.error('Error al cargar config:', e);
  }
}

function cambiarPestana(tabId) {
  document.querySelectorAll('.tab-content').forEach(el => el.style.display = 'none');
  document.querySelectorAll('.tab-btn').forEach(el => el.classList.remove('active'));

  document.getElementById(tabId).style.display = 'block';
  if (tabId === 'tab1') document.getElementById('tabBtn1').classList.add('active');
  if (tabId === 'tab2') document.getElementById('tabBtn2').classList.add('active');
  if (tabId === 'tab3') document.getElementById('tabBtn3').classList.add('active');
  if (tabId === 'tab4') document.getElementById('tabBtn4').classList.add('active');
  if (tabId === 'tab5') document.getElementById('tabBtn5').classList.add('active');
}

async function iniciarEscaneo() {
  const ruta = document.getElementById('inputRuta').value.trim();
  const miRUC = document.getElementById('inputMiRUC').value.trim();
  const btn = document.getElementById('btnEscanear');
  const btnDetener = document.getElementById('btnDetener');
  btn.innerText = '⏳ Escaneando...';
  btn.disabled = true;
  if (btnDetener) {
    btnDetener.style.display = 'inline-block';
    btnDetener.disabled = false;
    btnDetener.innerText = '🛑 Detener';
  }

  document.getElementById('progressBar').style.width = '0%';
  document.getElementById('logTickerLine1').innerText = '▶ Iniciando exploración multihilo resiliente...';
  document.getElementById('logTickerLine2').innerText = 'Progreso: 0 / Calculando... | Velocidad: 0.0 docs/seg';

  try {
    const res = await fetch('/api/scan', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ruta: ruta, mi_ruc: miRUC })
    });
    const data = await res.json();
    if (data.error) {
      alert('Error en escaneo: ' + data.error);
      btn.innerText = '⚡ Iniciar Escaneo';
      btn.disabled = false;
      if (btnDetener) btnDetener.style.display = 'none';
      return;
    }

    // Polling en tiempo real del progreso cada 150ms
    if (pollingInterval) clearInterval(pollingInterval);
    lastResultsFetchTime = Date.now();
    pollingInterval = setInterval(monitorearProgreso, 150);

  } catch (e) {
    alert('Fallo de conexión local: ' + e);
    btn.innerText = '⚡ Iniciar Escaneo';
    btn.disabled = false;
    if (btnDetener) btnDetener.style.display = 'none';
  }
}

async function detenerEscaneo() {
  const btnDetener = document.getElementById('btnDetener');
  if (btnDetener) {
    btnDetener.innerText = '⏳ Deteniendo...';
    btnDetener.disabled = true;
  }
  try {
    await fetch('/api/cancel', { method: 'POST' });
  } catch (e) {
    console.error('Error solicitando cancelación:', e);
  }
}

async function monitorearProgreso() {
  try {
    const res = await fetch('/api/progress');
    const estado = await res.json();
    if (!estado) return;

    // Actualizar barra de progreso
    const pct = Math.min(Math.max(estado.porcentaje || 0, 0), 100);
    document.getElementById('progressBar').style.width = pct.toFixed(1) + '%';

    // Línea 1: Archivo que se está procesando actualmente
    const archivoAct = estado.archivo_actual || 'Buscando archivos PDF en disco...';
    document.getElementById('logTickerLine1').innerText = `▶ [LEYENDO] ${archivoAct}`;

    // Línea 2: Métricas de progreso y velocidad en vivo
    const proc = (estado.archivos_procesados || 0).toLocaleString();
    const total = (estado.total_archivos || 0).toLocaleString();
    const speed = (estado.velocidad_docs_seg || 0).toFixed(1);
    const validos = estado.total_comprobantes || 0;
    const triage = estado.total_desconocidos || 0;
    const omitidos = estado.total_omitidos || 0;
    document.getElementById('logTickerLine2').innerText =
      `Progreso: ${proc} / ${total} (${pct.toFixed(1)}%) | Velocidad: ${speed} docs/seg | CPE Válidos: ${validos} | Omitidos/Nube: ${omitidos} | Triaje: ${triage}`;

    // Actualizar resultados en vivo periódicamente (cada 1s) para visualización progresiva
    const now = Date.now();
    if (now - lastResultsFetchTime > 1000) {
      lastResultsFetchTime = now;
      await obtenerResultados();
    }

    // Si terminó el escaneo
    if (!estado.en_progreso) {
      clearInterval(pollingInterval);
      pollingInterval = null;
      document.getElementById('progressBar').style.width = '100%';
      document.getElementById('logTickerLine1').innerText = `✔ [FINALIZADO] ${estado.mensaje}`;

      const btn = document.getElementById('btnEscanear');
      btn.innerText = '⚡ Iniciar Escaneo';
      btn.disabled = false;
      const btnDetener = document.getElementById('btnDetener');
      if (btnDetener) btnDetener.style.display = 'none';

      // Cargar y pintar resultados finales
      await obtenerResultados();
    }
  } catch (e) {
    console.error('Error al monitorear progreso:', e);
  }
}

async function obtenerResultados() {
  try {
    const res = await fetch('/api/results');
    const data = await res.json();
    if (!data.comprobantes) return;

    docsData = data.comprobantes || [];
    provsData = data.proveedores || [];
    matsData = data.materias || [];
    incidenciasData = data.incidencias || [];

    if (data.ruta_actual) {
      document.getElementById('inputRuta').value = data.ruta_actual;
    }
    if (data.mi_ruc) {
      document.getElementById('inputMiRUC').value = data.mi_ruc;
    }

    renderizarKPIs(data.estado, provsData.length, docsData);
    renderizarInventarioPaginado();
    renderizarProveedores(provsData);
    renderizarMaterias(matsData);
    renderizarTriaje(docsData);
    renderizarOmitidos(incidenciasData);
  } catch (e) {
    console.error('Error cargando resultados:', e);
  }
}

function renderizarKPIs(estado, totalProvs, docs) {
  if (!estado) return;

  // KPI 1: Total CPEs
  document.getElementById('kpiTotalDocs').innerText = estado.total_comprobantes || 0;
  document.getElementById('kpiArchivosLeidos').innerText = `${estado.total_archivos || 0} archivos leídos`;

  // KPI 2: Compras (Gastos)
  document.getElementById('kpiTotalCompras').innerText = estado.total_compras || 0;
  const gastoPen = (estado.total_gasto_pen || 0).toLocaleString('es-PE', { minimumFractionDigits: 2 });
  const gastoUsd = (estado.total_gasto_usd || 0).toLocaleString('en-US', { minimumFractionDigits: 2 });
  document.getElementById('kpiGastoSub').innerText = `S/ ${gastoPen} | $ ${gastoUsd}`;

  // KPI 3: Ventas (Ingresos)
  document.getElementById('kpiTotalVentas').innerText = estado.total_ventas || 0;
  const ingPen = (estado.total_ingreso_pen || 0).toLocaleString('es-PE', { minimumFractionDigits: 2 });
  const ingUsd = (estado.total_ingreso_usd || 0).toLocaleString('en-US', { minimumFractionDigits: 2 });
  document.getElementById('kpiIngresoSub').innerText = `S/ ${ingPen} | $ ${ingUsd}`;

  // KPI 4: Proveedores Únicos
  document.getElementById('kpiProveedores').innerText = totalProvs || 0;

  // KPI 5: Alertas Fiscales (SPOT / Bancarización)
  let conteoAlertas = 0;
  let conteoSPOT = 0;
  let conteoBanc = 0;
  docs.forEach(d => {
    if (d.alerta_detraccion || d.alerta_bancarizacion) {
      conteoAlertas++;
      if (d.alerta_detraccion) conteoSPOT++;
      if (d.alerta_bancarizacion) conteoBanc++;
    }
  });
  document.getElementById('kpiAlertasTotal').innerText = conteoAlertas;
  document.getElementById('kpiAlertasSub').innerText = `SPOT: ${conteoSPOT} | Bancariz: ${conteoBanc}`;

  // KPI 6: Triaje
  document.getElementById('kpiTriage').innerText = estado.total_desconocidos || 0;
  document.getElementById('badgeTriageCount').innerText = `(${estado.total_desconocidos || 0})`;

  // KPI 7: Omitidos / Nube
  const totalOmitidos = estado.total_omitidos || (incidenciasData ? incidenciasData.length : 0);
  const elKpiOmitidos = document.getElementById('kpiOmitidos');
  if (elKpiOmitidos) elKpiOmitidos.innerText = totalOmitidos;
  const elBadgeOmitidos = document.getElementById('badgeOmitidosCount');
  if (elBadgeOmitidos) elBadgeOmitidos.innerText = `(${totalOmitidos})`;
}

// ----------------------------------------------------------------------------
// CONTROL DE FILTROS Y PAGINACIÓN
// ----------------------------------------------------------------------------
function setFiltroRol(rol) {
  filtroRol = rol;

  // Actualizar botones de filtro
  document.getElementById('btnFiltroTodos').classList.toggle('active', rol === 'TODOS');
  document.getElementById('btnFiltroCompras').classList.toggle('active', rol === 'COMPRA');
  document.getElementById('btnFiltroVentas').classList.toggle('active', rol === 'VENTA');
  document.getElementById('btnFiltroAlertas').classList.toggle('active', rol === 'ALERTAS');

  cambiarPestana('tab1');
  paginaActual = 1;
  renderizarInventarioPaginado();
}

function onCambioFiltroTexto() {
  paginaActual = 1;
  renderizarInventarioPaginado();
}

function onCambioFilasPorPagina() {
  const sel = document.getElementById('selectPaginacion');
  filasPorPagina = parseInt(sel.value, 10);
  paginaActual = 1;
  renderizarInventarioPaginado();
}

function irAPagina(pag) {
  paginaActual = pag;
  renderizarInventarioPaginado();
}

function irAUltimaPagina() {
  const filtrados = obtenerDocsFiltrados();
  const totalPaginas = filasPorPagina === 0 ? 1 : Math.ceil(filtrados.length / filasPorPagina) || 1;
  paginaActual = totalPaginas;
  renderizarInventarioPaginado();
}

function cambiarPaginaRelativa(delta) {
  const filtrados = obtenerDocsFiltrados();
  const totalPaginas = filasPorPagina === 0 ? 1 : Math.ceil(filtrados.length / filasPorPagina) || 1;
  const nuevaPag = paginaActual + delta;
  if (nuevaPag >= 1 && nuevaPag <= totalPaginas) {
    paginaActual = nuevaPag;
    renderizarInventarioPaginado();
  }
}

function obtenerDocsFiltrados() {
  const query = (document.getElementById('filtroTexto').value || '').toLowerCase().trim();

  return docsData.filter(d => {
    // 1. Filtro por Rol / Alertas
    if (filtroRol === 'COMPRA' && d.rol_operacion !== 'COMPRA') return false;
    if (filtroRol === 'VENTA' && d.rol_operacion !== 'VENTA') return false;
    if (filtroRol === 'ALERTAS' && !d.alerta_detraccion && !d.alerta_bancarizacion) return false;

    // 2. Filtro por búsqueda de texto
    if (query !== '') {
      const matchRazon = d.razon_social && d.razon_social.toLowerCase().includes(query);
      const matchRUC = d.ruc_emisor && d.ruc_emisor.includes(query);
      const matchReceptor = d.nombre_receptor && d.nombre_receptor.toLowerCase().includes(query);
      const matchRucRec = d.ruc_receptor && d.ruc_receptor.includes(query);
      const matchNum = d.numero && d.numero.toLowerCase().includes(query);
      const matchTipo = d.tipo && d.tipo.toLowerCase().includes(query);
      const matchGiro = d.giro_comercial && d.giro_comercial.toLowerCase().includes(query);
      const matchMateria = d.materia_gasto && d.materia_gasto.toLowerCase().includes(query);
      return matchRazon || matchRUC || matchReceptor || matchRucRec || matchNum || matchTipo || matchGiro || matchMateria;
    }
    return true;
  });
}

function renderizarInventarioPaginado() {
  const tbody = document.getElementById('tbodyInventario');
  tbody.innerHTML = '';

  const filtrados = obtenerDocsFiltrados();
  const totalFiltrados = filtrados.length;

  if (totalFiltrados === 0) {
    tbody.innerHTML = '<tr><td colspan="12" style="text-align: center; color: #64748b; padding: 30px;">No se encontraron comprobantes con los criterios seleccionados.</td></tr>';
    document.getElementById('lblInfoPaginacion').innerText = 'Mostrando 0 registros';
    document.getElementById('lblPaginaActual').innerText = 'Página 0 de 0';
    document.getElementById('btnPageFirst').disabled = true;
    document.getElementById('btnPagePrev').disabled = true;
    document.getElementById('btnPageNext').disabled = true;
    document.getElementById('btnPageLast').disabled = true;
    return;
  }

  // Cálculo de cortes de página
  let inicio = 0;
  let fin = totalFiltrados;
  let totalPaginas = 1;

  if (filasPorPagina > 0) {
    totalPaginas = Math.ceil(totalFiltrados / filasPorPagina);
    if (paginaActual > totalPaginas) paginaActual = totalPaginas;
    if (paginaActual < 1) paginaActual = 1;
    inicio = (paginaActual - 1) * filasPorPagina;
    fin = Math.min(inicio + filasPorPagina, totalFiltrados);
  } else {
    paginaActual = 1;
  }

  const slice = filtrados.slice(inicio, fin);

  slice.forEach((d, idx) => {
    const numCorrelativo = inicio + idx + 1;
    const tr = document.createElement('tr');

    // Badge Rol Operación
    const rolBadge = d.rol_operacion === 'VENTA'
      ? `<span class="badge-rol badge-venta">💰 VENTA</span>`
      : `<span class="badge-rol badge-compra">🛒 COMPRA</span>`;

    // Badge Tipo Comprobante
    let badgeClass = 'b-factura';
    if (d.tipo === 'Boleta de Venta') badgeClass = 'b-boleta';
    else if (d.tipo === 'Recibo por Honorarios') badgeClass = 'b-rhe';
    else if (d.tipo === 'Nota de Crédito') badgeClass = 'b-nc';
    else if (d.tipo === 'Commercial Invoice') badgeClass = 'b-invoice';
    else if (d.tipo === 'Guía de Remisión') badgeClass = 'b-guia';
    else if (d.tipo.includes('Desconocido')) badgeClass = 'b-triage';

    // Alertas Fiscales
    let alertasHTML = '';
    if (d.alerta_detraccion) {
      alertasHTML += `<span class="badge-alert badge-spot" title="Sujeto a SPOT SUNAT (>S/ 700)">⚠️ SPOT > S/700</span>`;
    }
    if (d.alerta_bancarizacion) {
      alertasHTML += `<span class="badge-alert badge-bancariz" title="Bancarización obligatoria (>S/ 3,500 o >$ 1,000)">🏦 Bancariz.</span>`;
    }
    if (!alertasHTML) {
      alertasHTML = `<span style="color:#64748b; font-size:11px;">-</span>`;
    }

    const monedaSym = d.moneda === 'USD' ? '$' : 'S/';
    const totalFmt = d.total > 0 ? `${monedaSym} ${d.total.toLocaleString('es-PE', { minimumFractionDigits: 2 })}` : '-';

    tr.innerHTML = `
      <td style="text-align: center; color: #94a3b8; font-family: monospace; font-weight: 600;">${numCorrelativo}</td>
      <td>${rolBadge}</td>
      <td><span class="badge-doc ${badgeClass}">${d.tipo}</span></td>
      <td style="font-family: monospace; font-weight: 600; color: #38bdf8;">${d.numero || '-'}</td>
      <td style="font-weight: 600; max-width: 220px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;" title="${d.razon_social || ''}">${d.razon_social || '-'}</td>
      <td style="font-family: monospace; color: #94a3b8;">${d.ruc_emisor || '-'}</td>
      <td style="font-size: 11px; color: #cbd5e1;">${d.giro_comercial || '-'}</td>
      <td style="font-size: 11px; color: #cbd5e1;">${d.materia_gasto || '-'}</td>
      <td style="white-space: nowrap; font-size: 11px;">${d.fecha_emision || '-'}</td>
      <td style="text-align: right; font-family: monospace; font-weight: 700; color: #f8fafc;">${totalFmt}</td>
      <td>${alertasHTML}</td>
      <td style="text-align: center;">
        <button class="btn btn-secondary" style="padding: 3px 8px; font-size: 11px;" onclick="verPDF('${encodeURIComponent(d.ruta_archivo)}')">👁 Ver</button>
      </td>
    `;
    tbody.appendChild(tr);
  });

  // Actualizar controles de paginación
  document.getElementById('lblInfoPaginacion').innerText = `Mostrando ${inicio + 1} a ${fin} de ${totalFiltrados} registros`;
  document.getElementById('lblPaginaActual').innerText = `Página ${paginaActual} de ${totalPaginas}`;
  document.getElementById('btnPageFirst').disabled = paginaActual <= 1;
  document.getElementById('btnPagePrev').disabled = paginaActual <= 1;
  document.getElementById('btnPageNext').disabled = paginaActual >= totalPaginas;
  document.getElementById('btnPageLast').disabled = paginaActual >= totalPaginas;
}

function renderizarProveedores(provs) {
  const tbody = document.getElementById('tbodyProveedores');
  tbody.innerHTML = '';
  if (provs.length === 0) {
    tbody.innerHTML = '<tr><td colspan="8" style="text-align: center; color: #64748b; padding: 25px;">Sin proveedores registrados.</td></tr>';
    return;
  }

  provs.forEach((p, idx) => {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td style="text-align: center; color: #94a3b8; font-family: monospace;">${idx + 1}</td>
      <td style="font-family:monospace; color:#38bdf8; font-weight:600;">${p.ruc}</td>
      <td style="font-weight:600;">${p.razon_social}</td>
      <td>${p.giro_principal}</td>
      <td style="font-size:11px; color:#cbd5e1;">${p.materias ? p.materias.join(', ') : '-'}</td>
      <td style="text-align:center; font-weight:700;">${p.cantidad_docs}</td>
      <td style="text-align:right; font-family:monospace;">S/ ${p.total_pen.toLocaleString('es-PE', { minimumFractionDigits: 2 })}</td>
      <td style="text-align:right; font-family:monospace;">$ ${p.total_usd.toLocaleString('en-US', { minimumFractionDigits: 2 })}</td>
    `;
    tbody.appendChild(tr);
  });
}

function renderizarMaterias(mats) {
  const tbody = document.getElementById('tbodyMaterias');
  tbody.innerHTML = '';
  if (mats.length === 0) {
    tbody.innerHTML = '<tr><td colspan="6" style="text-align: center; color: #64748b; padding: 25px;">Sin materias calculadas.</td></tr>';
    return;
  }

  mats.forEach((m, idx) => {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td style="text-align: center; color: #94a3b8; font-family: monospace;">${idx + 1}</td>
      <td><b>${m.materia}</b></td>
      <td style="text-align:center; font-weight:700;">${m.cantidad_docs}</td>
      <td style="text-align:right; font-family:monospace;">S/ ${m.total_pen.toLocaleString('es-PE', { minimumFractionDigits: 2 })}</td>
      <td style="text-align:right; font-family:monospace;">$ ${m.total_usd.toLocaleString('en-US', { minimumFractionDigits: 2 })}</td>
      <td style="text-align:right; font-weight:600; color:#38bdf8;">${m.porcentaje.toFixed(2)} %</td>
    `;
    tbody.appendChild(tr);
  });
}

function renderizarTriaje(docs) {
  const contenedor = document.getElementById('listaTriaje');
  contenedor.innerHTML = '';
  const pendientes = docs.filter(d => d.tipo === 'Desconocido (Pendiente Triaje)');

  if (pendientes.length === 0) {
    contenedor.innerHTML = '<div style="color: #6ee7b7; text-align: center; padding: 30px; font-weight:600;">✨ No hay documentos pendientes de triaje. Todos los archivos fueron clasificados.</div>';
    document.getElementById('panelAccionesTriaje').style.display = 'none';
    document.getElementById('iframePDF').src = 'about:blank';
    document.getElementById('lblVisorDoc').innerText = 'Sin documentos pendientes';
    return;
  }

  pendientes.forEach((d, idx) => {
    const div = document.createElement('div');
    div.className = 'triage-item';
    div.innerHTML = `
      <div style="font-weight:700; color:#fbbf24; font-family:monospace; margin-bottom:2px;">${d.nombre_archivo}</div>
      <div style="color:#94a3b8; font-size:11px; margin-bottom:4px;">${d.ruta_archivo}</div>
      <div style="color:#cbd5e1; font-size:11px; font-style:italic;">"${d.texto_preview || 'Sin texto extraíble'}"</div>
    `;
    div.onclick = () => seleccionarParaTriaje(d, div);
    contenedor.appendChild(div);

    if (idx === 0) {
      seleccionarParaTriaje(d, div);
    }
  });
}

function seleccionarParaTriaje(doc, el) {
  selectedTriageDoc = doc;
  document.querySelectorAll('.triage-item').forEach(i => i.classList.remove('selected'));
  if (el) el.classList.add('selected');

  document.getElementById('lblVisorDoc').innerText = doc.nombre_archivo;
  const pdfUrl = `/api/pdf?path=${encodeURIComponent(doc.ruta_archivo)}`;
  document.getElementById('iframePDF').src = pdfUrl;

  const lnk = document.getElementById('lnkAbrirExterno');
  lnk.href = pdfUrl;
  lnk.style.display = 'inline';

  document.getElementById('panelAccionesTriaje').style.display = 'flex';
}

function verPDF(rutaEnc) {
  cambiarPestana('tab4');
  const ruta = decodeURIComponent(rutaEnc);
  const doc = docsData.find(d => d.ruta_archivo === ruta) || { nombre_archivo: 'Vista previa', ruta_archivo: ruta };
  seleccionarParaTriaje(doc, null);
}

async function resolverTriaje(nuevoTipo) {
  if (!selectedTriageDoc) return;
  try {
    const res = await fetch('/api/triage', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: selectedTriageDoc.id,
        tipo: nuevoTipo
      })
    });
    const result = await res.json();
    if (result.ok) {
      await obtenerResultados();
    } else {
      alert('Error en triaje: ' + result.error);
    }
  } catch (e) {
    alert('Fallo de red: ' + e);
  }
}

async function exportarExcel() {
  const btn = document.getElementById('btnExportar');
  btn.innerText = 'Generando...';
  btn.disabled = true;

  try {
    const res = await fetch('/api/export', { method: 'POST' });
    const data = await res.json();
    if (data.ok) {
      alert('¡Libro Excel Multi-Hoja generado con éxito!\nGuardado en:\n' + data.ruta_archivo);
    } else {
      alert('Error al exportar: ' + data.error);
    }
  } catch (e) {
    alert('Error al conectar: ' + e);
  } finally {
    btn.innerText = '📊 Exportar a Excel';
    btn.disabled = false;
  }
}

// ----------------------------------------------------------------------------
// RENDERIZADO DE ARCHIVOS OMITIDOS / NUBE
// ----------------------------------------------------------------------------
function renderizarOmitidos(incs) {
  const tbody = document.getElementById('tbodyOmitidos');
  if (!tbody) return;
  if (!incs || incs.length === 0) {
    tbody.innerHTML = '<tr><td colspan="5" style="text-align: center; color: #64748b; padding: 30px;">No hay archivos omitidos. Todos los documentos fueron procesados o no requirieron sincronización.</td></tr>';
    return;
  }
  let html = '';
  incs.forEach((item, idx) => {
    let badgeColor = item.tipo_error === 'CLOUD_TIMEOUT' ? '#ef4444' : (item.tipo_error === 'CLOUD_OFFLINE' ? '#a855f7' : '#f59e0b');
    html += `<tr>
      <td style="text-align: center; color: #64748b;">${idx + 1}</td>
      <td style="font-weight: 600; color: #f1f5f9;">${item.nombre_archivo}</td>
      <td><span style="background: ${badgeColor}22; color: ${badgeColor}; border: 1px solid ${badgeColor}55; padding: 2px 8px; border-radius: 4px; font-size: 11px;">${item.tipo_error}</span></td>
      <td style="color: #cbd5e1;">${item.motivo}</td>
      <td style="font-family: monospace; font-size: 11px; color: #94a3b8; word-break: break-all;">${item.ruta}</td>
    </tr>`;
  });
  tbody.innerHTML = html;
}

// ----------------------------------------------------------------------------
// MODAL DE GUÍA & AYUDA
// ----------------------------------------------------------------------------
function abrirGuia() {
  const modal = document.getElementById('modalGuia');
  if (modal) modal.style.display = 'flex';
}

function cerrarGuia() {
  const modal = document.getElementById('modalGuia');
  if (modal) modal.style.display = 'none';
}

function cerrarGuiaSiClickFuera(event) {
  if (event.target.id === 'modalGuia') {
    cerrarGuia();
  }
}

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    cerrarGuia();
  }
});

