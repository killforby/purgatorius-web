// Version web. Dans la fenetre de l'application, le moteur est joint par ce
// que la fenetre fournit (window.go pour les appels, window.runtime pour les
// evenements, le presse-papiers et l'ouverture d'un lien). Dans un navigateur
// servi par purgatorius-web, rien de cela n'existe : ce module le pose, par
// dessus le serveur (/api/appel, /api/evenements), sans que le reste de
// l'interface ait a le savoir.
//
// A importer avant tout autre module de l'interface (voir main.js).
import { reactive, ref } from 'vue';
import { t } from './i18n.js';

// modeWeb : l'interface tourne dans un navigateur, hors de la fenetre.
export const modeWeb = typeof window !== 'undefined' && !window.go && !window.runtime;

// lienPerdu : le serveur ne repond plus (arrete, en cours de redemarrage, ou
// reseau coupe). L'interface l'affiche ; le lien se retablit seul.
export const lienPerdu = ref(false);

// qui : la personne connectee. admin : elle gere les autres personnes
// (Administration, onglet Utilisateurs).
export const qui = reactive({ identifiant: '', admin: false });

const EN_TETES = { 'Content-Type': 'application/json', 'X-Purgatorius': '1' };

// Session finie : retour a la page de connexion (une seule fois). La promesse
// rendue ne se regle jamais : la page s'en va.
let depart = null;
function versConnexion() {
  if (!depart) {
    depart = new Promise(() => {});
    window.location.replace('/connexion');
  }
  return depart;
}

// appeler joint une methode du moteur. Comme dans la fenetre : la promesse
// rend le resultat, ou echoue avec le texte de l'erreur du moteur.
async function appeler(methode, args) {
  let rep;
  try {
    rep = await fetch('/api/appel', {
      method: 'POST', credentials: 'same-origin', cache: 'no-store', headers: EN_TETES, body: JSON.stringify({ methode, args }),
    });
  } catch (_) {
    lienPerdu.value = true;
    throw t('web.injoignable');
  }
  if (rep.status === 401) return versConnexion();
  let corps = null;
  try { corps = await rep.json(); } catch (_) { /* reponse illisible : traitee ci-dessous */ }
  // Le moteur de la personne redemarre : l'appel n'a pas eu lieu.
  if (rep.status === 503 && corps && corps.code === 'moteur') throw t('web.moteur');
  if (!rep.ok || !corps) throw t('web.reponse', { detail: (corps && corps.erreur) || rep.status });
  lienPerdu.value = false;
  if (typeof corps.erreur === 'string') throw corps.erreur;
  return corps.resultat;
}

// demander : une demande au serveur lui-meme (session, mot de passe, gestion
// des personnes), et non au moteur. Rend le corps de la reponse, avec ok
// (acceptee) ; refusee, code dit pourquoi (voir texteRefus).
async function demander(chemin, corps) {
  let rep;
  try {
    rep = await fetch(chemin, corps === undefined
      ? { credentials: 'same-origin', cache: 'no-store' }
      : { method: 'POST', credentials: 'same-origin', cache: 'no-store', headers: EN_TETES, body: JSON.stringify(corps) });
  } catch (_) {
    lienPerdu.value = true;
    return { ok: false, code: 'injoignable' };
  }
  let j = null;
  try { j = await rep.json(); } catch (_) { /* reponse illisible : traitee ci-dessous */ }
  if (rep.status === 401 && j && j.code === 'session') return versConnexion();
  if (!j) return { ok: false, code: 'autre' };
  return { ...j, ok: rep.ok };
}

// texteRefus : la phrase a montrer pour une demande refusee par le serveur.
export function texteRefus(rep) {
  const cle = 'web.refus.' + (rep && rep.code);
  const texte = t(cle, { n: (rep && rep.secondes) || 0 });
  return texte === cle ? t('web.refus.autre') : texte;
}

// serveur : ce que la personne connectee peut demander au serveur.
export const serveur = {
  changerMotDePasse: (actuel, nouveau) => demander('/api/motdepasse', { actuel, nouveau }),
  // Reserve a l'administrateur.
  personnes: () => demander('/api/utilisateurs'),
  creer: (identifiant, motDePasse) => demander('/api/utilisateurs/creer', { identifiant, motDePasse }),
  redonnerMotDePasse: (id, motDePasse) => demander('/api/utilisateurs/motdepasse', { id, motDePasse }),
  activer: (id, actif) => demander('/api/utilisateurs/actif', { id, actif }),
  supprimer: (id, identifiant) => demander('/api/utilisateurs/supprimer', { id, identifiant }),
};

// --- evenements du moteur -----------------------------------------------------

const ecouteurs = new Map(); // nom -> Set de { rappel, reste }

function ecouter(nom, rappel, max) {
  const e = { rappel, reste: max > 0 ? max : -1 };
  if (!ecouteurs.has(nom)) ecouteurs.set(nom, new Set());
  ecouteurs.get(nom).add(e);
  return () => { ecouteurs.get(nom)?.delete(e); };
}

function diffuser(nom, donnees) {
  for (const e of [...(ecouteurs.get(nom) || [])]) {
    if (e.reste > 0 && --e.reste === 0) ecouteurs.get(nom).delete(e);
    try { e.rappel(donnees); } catch (err) { console.error(err); }
  }
}

let flux = null;
let epoque = '';
let relance = 0;

function brancher() {
  clearTimeout(relance);
  flux = new EventSource('/api/evenements');
  flux.addEventListener('bonjour', (ev) => {
    lienPerdu.value = false;
    let e = '';
    try { e = JSON.parse(ev.data).epoque || ''; } catch (_) { /* ignore */ }
    // Le serveur a redemarre (mise a jour) : la page repart de son etat.
    if (epoque && e !== epoque) { window.location.reload(); return; }
    epoque = e;
  });
  // Trop d'evenements manques pour les rejouer : meme remede.
  flux.addEventListener('perdu', () => { flux.close(); window.location.reload(); });
  flux.onmessage = (ev) => {
    let m;
    try { m = JSON.parse(ev.data); } catch (_) { return; }
    if (m && typeof m.nom === 'string') diffuser(m.nom, m.donnees);
  };
  flux.onerror = () => {
    lienPerdu.value = true;
    // Coupure de reseau : le navigateur reessaie seul. Flux refuse (session
    // finie, serveur en cours de demarrage) : il s'arrete, a nous de voir.
    if (flux.readyState !== EventSource.CLOSED) return;
    flux.close();
    relance = setTimeout(verifier, 2000);
  };
}

async function verifier() {
  try {
    const rep = await fetch('/api/session', { credentials: 'same-origin', cache: 'no-store' });
    if (rep.ok && (await rep.json()).ouverte === false) { versConnexion(); return; }
  } catch (_) { /* serveur injoignable : nouvel essai */ }
  brancher();
}

// --- presse-papiers, liens -----------------------------------------------------

// copier met un texte dans le presse-papiers de l'appareil qui affiche la
// page (et non du serveur).
async function copier(texte) {
  texte = String(texte ?? '');
  if (navigator.clipboard && window.isSecureContext) {
    try { await navigator.clipboard.writeText(texte); return true; } catch (_) { /* repli ci-dessous */ }
  }
  const zone = document.createElement('textarea');
  zone.value = texte;
  zone.setAttribute('readonly', '');
  zone.style.position = 'fixed';
  zone.style.top = '0';
  zone.style.opacity = '0';
  document.body.appendChild(zone);
  let ok = false;
  try { zone.select(); ok = document.execCommand('copy'); } catch (_) { ok = false; }
  zone.remove();
  if (!ok) throw new Error('presse-papiers');
  return true;
}

// ouvrir affiche une adresse web dans un nouvel onglet, qui ne recoit ni
// acces a cette page ni son adresse.
function ouvrir(url) {
  let u;
  try { u = new URL(String(url)); } catch (_) { return; }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return;
  window.open(u.href, '_blank', 'noopener,noreferrer');
}

// deconnecter ferme la session de cet appareil et revient a la connexion.
export async function deconnecter() {
  try {
    await fetch('/api/deconnexion', { method: 'POST', credentials: 'same-origin', cache: 'no-store', headers: EN_TETES, body: '{}' });
  } catch (_) { /* la page de connexion dira si la session tient encore */ }
  versConnexion();
}

if (modeWeb) {
  const moteur = new Proxy({}, {
    get: (_, methode) => (typeof methode === 'string' ? (...args) => appeler(methode, args) : undefined),
  });
  window.go = { app: { App: moteur } };
  window.runtime = {
    EventsOnMultiple: ecouter,
    EventsOff: (...noms) => noms.forEach((n) => ecouteurs.delete(n)),
    EventsOffAll: () => ecouteurs.clear(),
    ClipboardSetText: copier,
    BrowserOpenURL: ouvrir,
  };
  brancher();
  demander('/api/session').then((j) => {
    qui.identifiant = (j && j.identifiant) || '';
    qui.admin = !!(j && j.admin);
  });
}
