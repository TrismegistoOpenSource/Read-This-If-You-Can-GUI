// SPDX-License-Identifier: MIT
'use strict';
const testiUI = {
  file:['File','Files','Archivos'], lingua:['Lingua','Language','Idioma'], tema:['Cambia tema','Change theme','Cambiar tema'],
  aggiungi:['Aggiungi','Add','Añadir'], aggiungiTitle:['Aggiungi PDF o immagini','Add PDFs or images','Añadir PDF o imágenes'],
  leggiTutti:['Leggi tutti','Read all','Leer todo'], svuota:['Svuota','Clear','Vaciar'],
  svuotaTitle:['Svuota l’elenco, senza cancellare i file','Clear the list without deleting files','Vaciar la lista sin borrar archivos'],
  trascina:['Trascina PDF, immagini o cartelle','Drop PDFs, images or folders','Arrastra PDF, imágenes o carpetas'],
  testoLetto:['Testo letto','Recognized text','Texto reconocido'], correzione:['Correzione','Correction','Corrección'],
  correzioneTitle:['Correzione con il lessico delle prossime letture','Use dictionary correction for subsequent reads','Corregir con el léxico las próximas lecturas'],
  correzioneOn:['Correzione attiva','Correction on','Corrección activada'], correzioneOff:['Correzione disattivata','Correction off','Corrección desactivada'],
  copia:['Copia','Copy','Copiar'], copiaTitle:['Copia il testo','Copy text','Copiar texto'],
  salva:['Salva','Save','Guardar'], salvaTitle:['Salva le correzioni','Save corrections','Guardar correcciones'],
  salvaTutti:['Salva tutti','Save all','Guardar todo'], salvaTuttiTitle:['Salva tutti i file letti in una cartella','Save all recognized files to a folder','Guardar todos los archivos leídos en una carpeta'],
  licenze:['Licenze','Licenses','Licencias'], indietro:['Indietro','Back','Atrás'], chiudi:['Chiudi','Close','Cerrar'], leggi:['Leggi','Read','Leer'],
  cosa:['Cosa vuoi salvare?','What do you want to save?','¿Qué quieres guardar?'], pdfInfo:['I PDF sono salvati come PDF ricercabili.','PDFs are saved as searchable PDFs.','Los PDF se guardan como PDF con búsqueda.'],
  annulla:['Annulla','Cancel','Cancelar'], soloTesto:['Solo testo','Text only','Solo texto'], soloPdf:['Solo PDF','PDF only','Solo PDF'], entrambi:['PDF e testo','PDF and text','PDF y texto'],
  pronto:['Pronto','Ready','Listo'], 'in coda':['In coda','Queued','En cola'], 'in lettura':['In lettura','Reading','Leyendo'], fatto:['Letto','Read','Leído'], fermato:['Fermato','Stopped','Detenido'], errore:['Errore','Error','Error'],
  pagine:['pag.','pages','pág.'], righe:['righe','lines','líneas'], riga:['riga','line','línea'], linguaFile:['lingua','language','idioma'], modificato:['Modificato','Edited','Modificado'], esportato:['Esportato','Exported','Exportado'],
  bozza:['Modifiche non salvate','Unsaved changes','Cambios sin guardar'], ferma:['Ferma','Stop','Detener'], esporta:['Esporta','Export','Exportar'], togli:['Togli dall’elenco','Remove from list','Quitar de la lista'],
  scegli:['Seleziona un file e avvia la lettura','Select a file and start reading','Selecciona un archivo e inicia la lectura'], noTesto:['Nessun testo trovato','No text found','No se encontró texto'], avvia:['Avvia la lettura','Start reading','Iniciar lectura'],
  salvaPrima:['Salva le correzioni prima di esportare.','Save corrections before exporting.','Guarda las correcciones antes de exportar.'],
  confermaSvuota:['Ci sono modifiche non salvate. Svuotare l’elenco?','Unsaved changes. Clear the list?','Hay cambios sin guardar. ¿Vaciar la lista?'],
  copiaFatto:['Testo copiato','Text copied','Texto copiado'], salvato:['Salvato','Saved','Guardado'], correzioniSalvate:['Correzioni salvate','Corrections saved','Correcciones guardadas'],
  erroreOperazione:['Operazione non riuscita','Operation failed','La operación falló'],
  erroreLettura:['Lettura non riuscita','Reading failed','Error de lectura'], modello:['Modello','Model','Modelo'], modelloNonDisp:['Modello non disponibile','Model unavailable','Modelo no disponible'],
  modelloSenzaVer:['Modello senza versione','Unversioned model','Modelo sin versión'], passo:['passo','step','paso'], pagina:['pagina','page','página'], di:['di','of','de'],
  licInfo:['Licenze dei componenti e dei dati inclusi.','Licenses of included components and data.','Licencias de los componentes y datos incluidos.'],
  licParziali:['Questa build mostra una parte delle licenze.','This build shows only some licenses.','Esta compilación muestra solo algunas licencias.'],
  'Il programma':['Programma','Application','Aplicación'], 'Motore OCR':['Motore OCR','OCR engine','Motor OCR'], 'Dati del modello e del lessico':['Dati del modello e del lessico','Model and dictionary data','Datos del modelo y del léxico'],
  'Elenchi ragionati dei componenti':['Elenchi dei componenti','Component lists','Listas de componentes'], 'Librerie Go incorporate':['Librerie Go incorporate','Embedded Go libraries','Bibliotecas Go integradas'],
  'Librerie JavaScript incorporate':['Librerie JavaScript incorporate','Embedded JavaScript libraries','Bibliotecas JavaScript integradas'], 'Altri componenti':['Altri componenti','Other components','Otros componentes'],
};
function leggiPref(k) { try { return localStorage.getItem('rtiyc-'+k); } catch { return null; } }
function salvaPref(k,v) { try { localStorage.setItem('rtiyc-'+k,v); } catch {} }
let linguaUI = ['it','en','es'].includes(leggiPref('lingua')) ? leggiPref('lingua') : 'it';
const mediaTema = matchMedia('(prefers-color-scheme: dark)');
let temaUI = leggiPref('tema');
function tr(k) { return testiUI[k]?.[['it','en','es'].indexOf(linguaUI)] || k; }
function applicaTema() { document.documentElement.dataset.tema = temaUI || (mediaTema.matches ? 'scuro' : 'chiaro'); }
applicaTema(); mediaTema.addEventListener('change',applicaTema);
if (/Macintosh|Mac OS X/.test(navigator.userAgent)) document.documentElement.dataset.mac='';
function traduciUI() {
  document.documentElement.lang=linguaUI;
  document.querySelectorAll('[data-i18n]').forEach(el => { el.textContent=tr(el.dataset.i18n); });
  document.querySelectorAll('[data-title]').forEach(el => { el.title=tr(el.dataset.title); });
  document.getElementById('lingua').value=linguaUI;
  const tema=document.getElementById('tema'); tema.title=tr('tema'); tema.setAttribute('aria-label',tr('tema'));
  const scuro=document.documentElement.dataset.tema==='scuro';
  tema.innerHTML=scuro?'<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M19 5l-1.5 1.5m-11 11L5 19"/></svg>':'<svg viewBox="0 0 24 24"><path d="M20 15a9 9 0 0 1-11-11 9 9 0 1 0 11 11Z"/></svg>';
  document.getElementById('lingua').setAttribute('aria-label',tr('lingua'));
}
