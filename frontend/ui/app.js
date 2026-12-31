// SPDX-License-Identifier: MIT
'use strict';

const go = () => window.go.main.App;
const $ = (id) => document.getElementById(id);

let voci = [];
let scelta = 0;            // id del file mostrato a destra
const salvati = new Map(); // id → testo salvato (quello del programma)
const bozze = new Map();   // id → testo modificato non ancora salvato

const ICONE = {
  play: '<svg viewBox="0 0 24 24" class="pieno"><path d="M7 5l12 7-12 7z"/></svg>',
  stop: '<svg viewBox="0 0 24 24" class="pieno"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>',
  esporta: '<svg viewBox="0 0 24 24"><path d="M12 3v12M7 10l5 5 5-5M5 21h14"/></svg>',
  togli: '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18"/></svg>',
};

function avviso(msg, errore) {
  const a = $('avviso');
  $('avviso-testo').textContent = errore ? `${tr('erroreOperazione')}: ${msg}` : msg;
  $('avviso-copia').hidden = !errore;
  $('avviso-copia').onclick = () => go().Copia(String(msg));
  a.className = 'avviso' + (errore ? ' errore' : '');
  a.hidden = false;
  clearTimeout(avviso.t);
  avviso.t = setTimeout(() => { a.hidden = true; }, errore ? 12000 : 3500);
}

async function prova(fn, successo = null) {
  try {
    const m = await fn();
    if (m) avviso(successo ? tr(successo) : m);
  } catch (e) {
    avviso(String(e), true);
  }
}

function classePallino(s) {
  return { 'fatto': 'fatto', 'in lettura': 'lettura', 'in coda': 'coda', 'errore': 'errore', 'fermato': 'fermato' }[s] || '';
}

function descrizione(v) {
  if (v.stato === 'fatto') {
    let s = `${tr('fatto')} · ${v.fatte} ${tr(v.fatte === 1 ? 'pagina' : 'pagine')} · ${v.righe} ${tr(v.righe === 1 ? 'riga' : 'righe')} · ${v.secondi.toFixed(1)} s`;
    if (v.lingue) s += ' · ' + tr('linguaFile') + ' ' + v.lingue;
    if (v.modificato) s += ' · ' + tr('modificato');
    if (v.esportato) s += ' · ' + tr('esportato');
    return s;
  }
  if (v.stato === 'in lettura') {
    const p = /^pagina (\d+) di (\d+)$/.exec(v.messaggio || '');
    return p ? `${tr('pagina')} ${p[1]} ${tr('di')} ${p[2]}` : tr('in lettura');
  }
  return tr(v.stato);
}

function rendiElenco() {
  const el = $('elenco');
  $('conta').textContent = voci.length;
  $('vuoto').hidden = voci.length > 0;
  el.textContent = '';
  for (const v of voci) {
    const d = document.createElement('div');
    d.className = 'voce' + (v.id === scelta ? ' scelta' : '');
    d.title = v.percorso;
    const occupato = v.stato === 'in lettura' || v.stato === 'in coda';
    const bozza = bozze.has(v.id) ? ' · ' + tr('bozza') : '';
    d.innerHTML = `
      <div class="nome"></div>
      <div class="tasti">
        <button class="ico play" title="${tr('leggi')}" aria-label="${tr('leggi')}" ${occupato ? 'disabled' : ''}>${ICONE.play}</button>
        <button class="ico stop" title="${tr('ferma')}" aria-label="${tr('ferma')}" ${occupato ? '' : 'disabled'}>${ICONE.stop}</button>
        <button class="ico" title="${tr('esporta')}" aria-label="${tr('esporta')}" ${v.stato === 'fatto' ? '' : 'disabled'}>${ICONE.esporta}</button>
        <button class="ico" title="${tr('togli')}" aria-label="${tr('togli')}">${ICONE.togli}</button>
      </div>
      <div class="stato"><span class="pallino ${classePallino(v.stato)}"></span><span class="desc"></span></div>`;
    d.querySelector('.nome').textContent = v.nome;
    d.querySelector('.desc').textContent = descrizione(v) + bozza;
    const [bPlay, bStop, bEsp, bTogli] = d.querySelectorAll('button');
    bPlay.onclick = (e) => { e.stopPropagation(); go().Avvia(v.id); };
    bStop.onclick = (e) => { e.stopPropagation(); go().Ferma(v.id); };
    bEsp.onclick = (e) => { e.stopPropagation(); esporta(v.id); };
    bTogli.onclick = (e) => {
      e.stopPropagation();
      bozze.delete(v.id); salvati.delete(v.id);
      if (scelta === v.id) { scelta = 0; mostra(); }
      go().Togli(v.id);
    };
    d.tabIndex = 0;
    d.setAttribute('aria-label', v.nome + ' — ' + descrizione(v));
    d.onclick = () => scegli(v.id);
    d.onkeydown = (e) => { if (e.target === d && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); scegli(v.id); } };
    el.appendChild(d);
  }
}

const eImmagine = (v) => !/\.pdf$/i.test(v.nome);

// Per le immagini si chiede cosa salvare (PDF, testo o entrambi); un PDF si risalva solo come PDF.
// Risolve con 'pdf', 'txt', 'entrambi' oppure null se l'utente annulla.
function chiediCosa() {
  return new Promise((ok) => {
    const dlg = $('dlg-cosa');
    const fine = (v) => { dlg.hidden = true; ok(v); };
    for (const b of dlg.querySelectorAll('button[data-cosa]')) b.onclick = () => fine(b.dataset.cosa || null);
    dlg.hidden = false;
  });
}

async function esporta(id) {
  if (bozze.has(id)) {
    avviso(tr('salvaPrima'));
    return;
  }
  const v = voci.find((x) => x.id === id);
  const cosa = v && eImmagine(v) ? await chiediCosa() : 'pdf';
  if (cosa) await prova(() => go().Esporta(id, cosa));
}

function chiediConferma() {
  return new Promise((ok) => {
    const fine = (v) => { $('dlg-conferma').hidden = true; ok(v); };
    $('conf-si').onclick = () => fine(true);
    $('conf-no').onclick = () => fine(false);
    $('dlg-conferma').hidden = false;
  });
}

function numeri() {
  const n = $('testo').value.split('\n').length;
  let s = '';
  for (let i = 1; i <= n; i++) s += i + '\n';
  $('numeri').textContent = s;
  $('numeri').scrollTop = $('testo').scrollTop;
}

function aggiornaPulsanti() {
  const v = voci.find((x) => x.id === scelta);
  const pronto = !!v && v.stato === 'fatto';
  $('testo').disabled = !pronto;
  $('btn-salva').disabled = !(pronto && bozze.has(scelta));
  $('btn-copia').disabled = !(pronto && $('testo').value.length > 0);
  $('btn-salva-tutti').disabled = !voci.some((x) => x.stato === 'fatto');
  $('nota').textContent = bozze.has(scelta) ? tr('modificato') : '';
}

async function mostra() {
  const v = voci.find((x) => x.id === scelta);
  const t = $('testo');
  if (!v) {
    $('titolo-testo').textContent = tr('testoLetto');
    t.value = '';
    t.placeholder = tr('scegli');
    $('piede').textContent = ''; $('piede').title = '';
  } else {
    $('titolo-testo').textContent = v.nome;
    if (bozze.has(v.id)) {
      t.value = bozze.get(v.id);
    } else if (v.stato === 'fatto') {
      const s = await go().Testo(v.id);
      salvati.set(v.id, s);
      if (scelta !== v.id) return;
      t.value = s;
    } else {
      t.value = '';
    }
    t.placeholder = v.stato === 'fatto' ? tr('noTesto') : (v.stato === 'errore' ? tr('erroreLettura') : tr('avvia'));
    if (v.stato === 'errore') avviso(v.messaggio, true);
    aggiornaPiede(v);
  }
  t.scrollTop = 0;
  numeri();
  aggiornaPulsanti();
}

function aggiornaPiede(v) {
  if (!v) return;
  $('piede').textContent = `${descrizione(v)} — ${v.percorso}`;
  $('piede').title = v.percorso;
}

function scegli(id) {
  scelta = id;
  rendiElenco();
  mostra();
}

async function salva() {
  if (!bozze.has(scelta)) return;
  const id = scelta;
  const testo = $('testo').value;
  try {
    const m = await go().SalvaTesto(id, testo);
    bozze.delete(id);
    salvati.set(id, testo);
    avviso(m);
  } catch (e) {
    avviso(String(e), true);
  }
  aggiornaPulsanti();
  rendiElenco();
}

function aggiornaModello() {
  go().InfoModello().then((s) => {
    const m = /^modello rtiyc (.+)$/.exec(s);
    const passo = /^modello senza versione \(passo (\d+)\)$/.exec(s);
    $('modello').textContent = m ? `${tr('modello')} rtiyc ${m[1]}` : passo ? `${tr('modelloSenzaVer')} (${tr('passo')} ${passo[1]})` : tr('modelloNonDisp');
    $('modello').title = s;
  });
}

// ---- licenze: clic sul numero di versione o menù «Informazioni» su Mac; testi dentro il programma ----
const licenze = { aperti: new Set(), catalogo: null };

function disegnaLicenze() {
  const box = $('lic-elenco');
  box.textContent = '';
  licenze.catalogo.gruppi.forEach((g, i) => {
    const gr = document.createElement('div'); gr.className = 'lic-gruppo';
    const aperto = licenze.aperti.has(i);
    const t = document.createElement('button'); t.type = 'button'; t.className = 'lic-testa';
    const fr = document.createElement('span'); fr.className = 'freccia'; fr.textContent = aperto ? '▼' : '▶';
    const ti = document.createElement('span'); ti.textContent = tr(g.titolo);
    const n = document.createElement('span'); n.className = 'conta'; n.textContent = g.voci.length;
    t.append(fr, ti, n);
    t.onclick = () => { if (aperto) licenze.aperti.delete(i); else licenze.aperti.add(i); disegnaLicenze(); };
    gr.append(t);
    if (aperto) g.voci.forEach((v) => {
      const r = document.createElement('div'); r.className = 'lic-riga'; if (linguaUI === 'it') r.title = v.come || '';
      const nome = document.createElement('span'); nome.className = 'nome'; nome.textContent = v.nome;
      const tipo = document.createElement('span'); tipo.className = 'tipo'; tipo.textContent = v.licenza;
      const b = document.createElement('button'); b.type = 'button'; b.className = 'btn small'; b.textContent = tr('leggi');
      b.onclick = () => leggiLicenza(v);
      r.append(nome, tipo, b); gr.append(r);
    });
    box.append(gr);
  });
}

async function leggiLicenza(v) {
  try {
    $('lic-testo').textContent = await go().TestoLicenza(v.k);
    $('lic-voce').textContent = v.nome + ' · ' + v.licenza;
    $('lic-elenco').hidden = true; $('lic-nota').hidden = true; $('lic-lettura').hidden = false;
  } catch (e) { avviso(String(e), true); }
}

async function apriLicenze() {
  try {
    licenze.catalogo = await go().Licenze();
    $('lic-titolo').textContent = 'Read This If You Can GUI ' + licenze.catalogo.versione + ' · ' + tr('licenze');
    $('lic-nota').textContent = licenze.catalogo.raccolta
      ? tr('licInfo') : tr('licParziali');
    $('lic-nota').hidden = false; $('lic-elenco').hidden = false; $('lic-lettura').hidden = true;
    disegnaLicenze();
    $('dlg-licenze').hidden = false;
  } catch (e) { avviso(String(e), true); }
}

window.addEventListener('DOMContentLoaded', async () => {
  traduciUI();
  $('titolo-testo').textContent = tr('testoLetto');
  $('testo').placeholder = tr('scegli');
  $('tema').onclick = () => { temaUI = document.documentElement.dataset.tema === 'scuro' ? 'chiaro' : 'scuro'; salvaPref('tema', temaUI); applicaTema(); traduciUI(); };
  mediaTema.addEventListener('change', traduciUI);
  $('lingua').onchange = async () => { linguaUI = $('lingua').value; salvaPref('lingua', linguaUI); await go().ImpostaLingua(linguaUI); traduciUI(); rendiElenco(); mostra(); aggiornaModello(); };
  $('versione').onclick = apriLicenze;
  $('lic-indietro').onclick = () => { $('lic-lettura').hidden = true; $('lic-elenco').hidden = false; $('lic-nota').hidden = false; };
  $('lic-chiudi').onclick = () => { $('dlg-licenze').hidden = true; };
  window.runtime.EventsOn('apri-licenze', apriLicenze);
  await go().ImpostaLingua(linguaUI);
  $('versione').textContent = 'v' + await go().Versione();
  voci = await go().Elenco();
  rendiElenco();
  aggiornaPulsanti();
  aggiornaModello();
  setInterval(aggiornaModello, 60000);

  window.runtime.EventsOn('elenco', (e) => {
    voci = e || [];
    if (scelta && !voci.some((x) => x.id === scelta)) { scelta = 0; mostra(); }
    rendiElenco();
    aggiornaPulsanti();
    aggiornaPiede(voci.find((x) => x.id === scelta));
  });
  window.runtime.EventsOn('finito', (id) => {
    bozze.delete(id);
    if (id === scelta) mostra();
    aggiornaModello();
  });

  $('btn-aggiungi').onclick = async () => {
    const n = await go().Aggiungi();
    if (n > 0 && !scelta) { voci = await go().Elenco(); scegli(voci[voci.length - n].id); }
  };
  $('btn-tutti').onclick = () => go().AvviaTutti();
  $('btn-svuota').onclick = async () => {
    if (bozze.size > 0 && !await chiediConferma()) return;
    bozze.clear(); salvati.clear(); scelta = 0; mostra();
    go().Svuota();
  };
  $('btn-salva').onclick = salva;
  $('btn-pensa').onclick = async () => {
    const b = $('btn-pensa');
    const si = b.getAttribute('aria-pressed') !== 'true';
    const m = await go().ImpostaPensa(si);
    b.setAttribute('aria-pressed', si ? 'true' : 'false');
    const errore = si && !m.startsWith('correzione col lessico accesa');
    if (errore) { await go().ImpostaPensa(false); b.setAttribute('aria-pressed','false'); }
    avviso(errore ? m : tr(si ? 'correzioneOn' : 'correzioneOff'), errore);
  };
  $('btn-copia').onclick = () => prova(async () => { await go().Copia($('testo').value); return 'ok'; }, 'copiaFatto');
  $('btn-salva-tutti').onclick = () => {
    if (bozze.size > 0) { avviso(tr('salvaPrima')); return; }
    const immagini = voci.some((v) => v.stato === 'fatto' && eImmagine(v));
    (immagini ? chiediCosa() : Promise.resolve('pdf')).then((cosa) => { if (cosa) prova(() => go().SalvaTutti(cosa)); });
  };

  const t = $('testo');
  t.addEventListener('input', () => {
    if (t.value === salvati.get(scelta)) bozze.delete(scelta); else bozze.set(scelta, t.value);
    numeri();
    aggiornaPulsanti();
  });
  t.addEventListener('scroll', () => { $('numeri').scrollTop = t.scrollTop; });
  document.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === 's') { e.preventDefault(); salva(); }
  });
});
