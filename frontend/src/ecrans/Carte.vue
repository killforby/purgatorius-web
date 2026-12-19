<script setup>
// Ecran principal : treemap du compte actif. Barre laterale (comptes,
// metrique, filtres, pile d'axes), carte au centre (liste des messages au
// dernier niveau), detail a droite. Double-clic : entrer dans un bloc ; Echap
// ou fil d'Ariane : remonter. Le bouton Purgatoire ouvre sa revue a la place
// de la carte (liste des messages du Purgatoire, bilan a droite).
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { ApercuCorbeilleOutlook, ApercuVidageCorbeilleOutlook, ApercuVidageIndesirablesOutlook, Carte, CorbeilleEnCours, DetailCarte, DossiersOutlook, EnvoyerBlocPurgatoire, EnvoyerPurgatoire, EtatPurgatoire, LancerSynchro, LibellesGmail, MettreALaCorbeille, MettreALaCorbeilleOutlook, PurgatoireMisDeCote, RebutGmail, RetirerPurgatoire, SynchroEnCours, ViderCorbeilleOutlook, ViderPurgatoire } from '../../wailsjs/go/app/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { synchronises } from '../synchroAuto.js';
import Logo from '../composants/Logo.vue';
import CarteCanvas from '../composants/CarteCanvas.vue';
import ListeMessages from '../composants/ListeMessages.vue';
import BoutonPurgatoire from '../composants/BoutonPurgatoire.vue';
import PanneauDetail from '../composants/PanneauDetail.vue';
import BilanPurgatoire from '../composants/BilanPurgatoire.vue';
import PileAxes from '../composants/PileAxes.vue';
import ListeDossiers from '../composants/ListeDossiers.vue';
import ListeLibelles from '../composants/ListeLibelles.vue';
import RechercheMessages from '../composants/RechercheMessages.vue';
import MenuContextuel from '../composants/MenuContextuel.vue';
import ActionsMessages from '../composants/ActionsMessages.vue';
import EcranLettres from '../composants/EcranLettres.vue';
import VidageIndesirables from '../composants/VidageIndesirables.vue';
import SignalementMessages from '../composants/SignalementMessages.vue';
import SectionRepliable from '../composants/SectionRepliable.vue';
import Administration from '../composants/Administration.vue';
import { reglages } from '../reglages.js';
import { horsCorbeille, texteBlocages } from '../blocages.js';
import { DefinirSynchroAuto } from '../../wailsjs/go/app/App';
import MenuCompte from '../composants/MenuCompte.vue';
import { axesPour, libelleDossier, libelleGmail, libelleValeur, regrouper, valeurMetrique } from '../axes.js';
import { texteErreurAction, texteErreurSynchro } from '../erreurs.js';
import { aDesinscription, aDossiers, aIndesirables, definirCourant, ecritOutlook, lectureSeule, tf } from '../fournisseurs.js';
import { couleurBloc, parRang } from '../couleurs.js';
import { t } from '../i18n.js';
import { fmtDate, fmtNombre, fmtTaille } from '../format.js';
import { commande } from '../clavier.js';
import { etroit } from '../ecran.js';
import { declarerRetour } from '../retour.js';
import ListeBlocs from '../composants/ListeBlocs.vue';
import IconePurgatoire from '../composants/IconePurgatoire.vue';
import { noterRebut, vueGmail } from '../vueGmail.js';

const props = defineProps({ etat: { type: Object, required: true }, compte: { type: Object, required: true } });
const emit = defineEmits(['choisir', 'ajouter', 'synchroniser', 'recharger', 'reconnecter']);

const axes = ref(['domaine', 'expediteur']);
// Axes proposes pour ce compte (categories chez Gmail, dossiers chez Outlook).
const axesDisponibles = computed(() => axesPour(props.compte.fournisseur));
// En passant d'un compte a l'autre, un axe propre a l'ancien fournisseur
// quitte la pile.
function ajusterAxes() {
  const gardes = axes.value.filter((a) => axesDisponibles.value.includes(a));
  if (gardes.length !== axes.value.length) axes.value = gardes.length ? gardes : ['domaine', 'expediteur'];
}
const metrique = ref('taille');
const boite = ref(''); // '' : tous ; 'recu' ; 'envoye'
const lecture = ref(''); // '' : tous ; 'nonlu' ; 'lu'
// Recherche par mots : un filtre de plus (RechercheMessages). texte : les
// messages trouves dans le texte des mails (boite Outlook) y sont reunis.
const recherche = ref('');
const texte = ref(false);
// Filtre par libelle (boite Gmail, ListeLibelles) : '' pour aucun. Un filtre
// global de plus, porte par toutes les demandes avec la recherche.
const libelle = ref('');
const versionRecherche = ref(0); // la carte a ete rechargee : le resume de la recherche est recompte
const menuCompte = ref(''); // compte dont le menu est ouvert

// Panneaux repliables (memorises dans ce navigateur integre ; facultatif).
function lirePref(cle, defaut) { try { const v = localStorage.getItem(cle); return v === null ? defaut : v === '1'; } catch (_) { return defaut; } }
function ecrirePref(cle, v) { try { localStorage.setItem(cle, v ? '1' : '0'); } catch (_) { /* facultatif */ } }
const flancVisible = ref(lirePref('purgatorius.flanc', true));
const detailVisible = ref(lirePref('purgatorius.detail', true));
watch(flancVisible, (v) => ecrirePref('purgatorius.flanc', v));
watch(detailVisible, (v) => ecrirePref('purgatorius.detail', v));

// Ecran etroit (telephone ; voir ecran.js) : une seule colonne. La colonne de
// gauche devient un tiroir (tiroir), le panneau de droite s'ouvre en plein
// ecran par-dessus la carte (detailOuvert). Sur ecran large, rien de cela ne
// sert : flancVisible et detailVisible gardent la main.
const tiroir = ref(false);
const detailOuvert = ref(false);
// Les blocs du niveau se lisent en carte ou en liste (ListeBlocs), sur tout
// ecran ; le choix est memorise comme les panneaux.
const listeBlocs = ref(lirePref('purgatorius.listeBlocs', false));
watch(listeBlocs, (v) => ecrirePref('purgatorius.listeBlocs', v));
const blocsEnListe = computed(() => listeBlocs.value);
// Le detail demande : panneau de droite, ou plein ecran sur ecran etroit.
function montrerDetail() {
  if (etroit.value) detailOuvert.value = true;
  else detailVisible.value = true;
}

// Nouveau mot de passe (teste avant d'etre enregistre) : la synchro du compte
// reprend avec lui, ce qui efface l'erreur d'authentification du pied.
function apresMenu(quoi) {
  const id = menuCompte.value;
  menuCompte.value = '';
  emit('recharger');
  if (quoi === 'motdepasse' && id) relancer(id);
}
const chemin = ref([]); // { axe, valeur, exclure, libelle }
const niveau = ref(null);
// Contexte du niveau affiche : le chemin et les filtres avec lesquels il a ete
// demande. Pendant le chargement d'un autre niveau, chemin, boite et lecture
// ont deja change alors que la carte montre encore l'ancien niveau : tout ce
// qui part d'un bloc affiche (entrer, envoyer, detail) s'appuie sur ce
// contexte, pas sur l'etat courant.
let contexte = { chemin: [], boite: '', lecture: '', recherche: '', texte: false, libelle: '' };
// Le niveau affiche est la racine (« Tous les messages ») : il n'est jamais
// envoyable en entier.
const aLaRacine = ref(true);
// Bloc ou message selectionne au clic : le panneau s'y fixe. Un bloc porte sa
// demande d'envoi au Purgatoire, figee au moment de la selection.
const choix = ref(null);
const aire = ref(0); // surface de la carte (px2), pour regrouper les petits blocs
// En liste (ecran etroit), tous les blocs ont leur ligne : rien a regrouper.
const affiche = computed(() => (blocsEnListe.value ? niveau.value : regrouper(niveau.value, aire.value, metrique.value)));
const detail = ref(null);
const erreur = ref('');
let jeton = 0;
let jetonDetail = 0;
let minuterie = null;
const memoire = new Map();

const filtres = (c) => c.map(({ axe, valeur, exclure }) => ({ axe, valeur, exclure: exclure || [] }));

// Liste des dossiers du flanc (boite Outlook) : tous les dossiers avec ce que
// la carte en montre, pour atteindre ceux qui sont trop petits pour s'y voir.
// Rechargee avec la carte (memes filtres) ; vide pour Gmail.
const dossiersOutlook = ref([]);
// Nombre de messages au courrier indesirable, hors filtres de la carte : ce
// que « Vider les indesirables » supprimerait (0 : pas de bouton).
const indesirablesAVider = ref(0);
// Nombre de messages que « Vider la corbeille » supprimerait.
const corbeilleAVider = ref(0);
let jetonDossiers = 0;

async function chargerDossiers() {
  const n = ++jetonDossiers;
  if (!aDossiers(props.compte) || props.compte.rebut) { dossiersOutlook.value = []; indesirablesAVider.value = 0; corbeilleAVider.value = 0; return; }
  try {
    const l = await DossiersOutlook(props.compte.id, boite.value, lecture.value, { recherche: recherche.value, texte: texte.value });
    // Les vidages sont des ecritures : seulement pour une boite ou elles
    // sont ouvertes.
    const ecrit = ecritOutlook(props.compte);
    const ap = ecrit ? await ApercuVidageIndesirablesOutlook(props.compte.id) : null;
    const ac = ecrit ? await ApercuVidageCorbeilleOutlook(props.compte.id) : null;
    if (n === jetonDossiers) { dossiersOutlook.value = l || []; indesirablesAVider.value = ap?.nombre || 0; corbeilleAVider.value = ac?.nombre || 0; }
  } catch (_) { /* la liste est un raccourci : la carte signale deja ses erreurs */ }
}
// La pile d'axes est la derniere section de la colonne : quand ses choix se
// deplient, la colonne defile jusqu'en bas pour les montrer au-dessus du pied.
const flancEl = ref(null);
function montrerBasDuFlanc() {
  const f = flancEl.value;
  if (f) f.scrollTop = f.scrollHeight;
}
// Ecran Administration (historique des actions et reglages), ouvert par le
// bouton en haut a droite de la fenetre.
const administration = ref(false);
const ongletAdmin = ref('historique'); // onglet ouvert a l'arrivee dans l'ecran Administration
function ouvrirAdministration(onglet) { ongletAdmin.value = onglet || 'historique'; administration.value = true; }
// Fenetre « Vider les indesirables » ou « Vider la corbeille », ouverte depuis
// la liste des dossiers : '' | 'indesirables' | 'corbeille'.
const vidage = ref('');
function ouvrirVidage(role) {
  tiroir.value = false;
  if (corbeille.value) { avis.value = t('erreur.en_cours'); return; }
  avis.value = '';
  vidage.value = role === 'corbeille' ? 'corbeille' : 'indesirables';
}
// Vider le spam ou la corbeille d'un compte Gmail (bouton de leur ligne, dans
// la liste des libelles). Le vidage se fait dans leur vue : la carte y entre
// d'abord, pour montrer ce qui va etre supprime derriere la fenetre.
function viderRebut(role) {
  tiroir.value = false;
  if (corbeille.value) { avis.value = t('erreur.en_cours'); return; }
  const voulu = role === 'corbeille' ? 'corbeille' : 'indesirables';
  if (enRebut.value) {
    vueGmail.role = voulu;
    ouvrirRebut();
    ouvrirVidage(voulu);
    return;
  }
  // Le compte montre change (App.vue) : l'observateur du compte ouvre le
  // dossier puis la fenetre.
  vueGmail.vidageSuivant = voulu;
  vueGmail.role = voulu;
}
// Liste des libelles du flanc (boite Gmail) : chaque libelle avec ce que la
// carte en montre sous les autres filtres. Rechargee avec la carte ; vide
// pour une boite a dossiers.
const libellesGmail = ref([]);
// Spam et corbeille du compte Gmail (RebutGmail) : Gmail ne les range pas dans
// « Tous les messages ». Ils ont leur propre carte, la vue « spam et
// corbeille » (vueGmail.js) : le compte recu est alors cette vue (rebut), et
// idGmail reste l'identifiant du compte Gmail lui-meme.
const rebut = ref(null);
const enRebut = computed(() => !!props.compte.rebut);
const idGmail = computed(() => props.compte.parent || (props.compte.fournisseur === 'gmail' ? props.compte.id : ''));
// Identifiant du compte enregistre (celui de la liste des comptes).
const idCompte = computed(() => props.compte.parent || props.compte.id);
let jetonLibelles = 0;
async function chargerLibelles() {
  const n = ++jetonLibelles;
  const id = idGmail.value;
  if (!id) { libellesGmail.value = []; rebut.value = null; noterRebut(null); return; }
  try {
    // Dans la vue, les filtres en place sont ceux du spam et de la
    // corbeille : les libelles sont comptes sans filtre.
    const l = enRebut.value
      ? await LibellesGmail(id, '', '', { recherche: '', texte: false })
      : await LibellesGmail(id, boite.value, lecture.value, { recherche: recherche.value, texte: texte.value });
    const r = await RebutGmail(id).catch(() => null);
    if (n !== jetonLibelles) return;
    libellesGmail.value = l || [];
    noterRebut(r);
    rebut.value = r;
  } catch (_) { /* la liste est un raccourci : la carte signale deja ses erreurs */ }
}
// Celui des deux dossiers que la carte montre ('' a la racine de la vue, ou
// les deux sont reunis).
const roleRebutActif = computed(() => {
  if (!enRebut.value || !dossierActif.value || !rebut.value) return '';
  if (dossierActif.value === rebut.value.indesirables?.dossier) return 'indesirables';
  return dossierActif.value === rebut.value.corbeille?.dossier ? 'corbeille' : '';
});
// ouvrirRebut : la carte de la vue entre dans le dossier voulu. Son nom sur
// le serveur n'est connu qu'apres une premiere synchronisation de la vue :
// d'ici la, la demande attend (rebutAOuvrir).
let rebutAOuvrir = false;
function ouvrirRebut() {
  if (!enRebut.value) { rebutAOuvrir = false; return; }
  const nom = rebut.value?.[vueGmail.role]?.dossier || '';
  rebutAOuvrir = !nom;
  if (nom) allerAuDossier(nom);
}
watch(rebut, () => { if (rebutAOuvrir) ouvrirRebut(); });
// quitterRebut : retour a la carte du compte, sous le libelle voulu ('' pour
// tous les messages). App.vue rend alors le compte lui-meme a la carte.
function quitterRebut(libelleVoulu) {
  vueGmail.libelleSuivant = libelleVoulu || '';
  vueGmail.role = '';
}
// Clic sur « Spam » ou « Corbeille » de la liste des libelles. Un second clic
// sur celui que la carte montre revient a tous les messages.
function choisirRebut(role) {
  tiroir.value = false;
  if (enRebut.value && roleRebutActif.value === role) { quitterRebut(''); return; }
  vueGmail.role = role;
  // Deja dans la vue : seul le dossier change. Sinon le compte montre change
  // (App.vue), et l'observateur du compte ouvre le dossier.
  if (enRebut.value) ouvrirRebut();
}
// Nom de la racine de la carte : « Tous les messages », ou le libelle qui la
// filtre (fil d'Ariane, titre du panneau et de la bande).
const nomRacine = computed(() => {
  if (enRebut.value) return t('rebut.racine');
  return libelle.value ? t('libelles.filtre', { nom: libelleGmail(libelle.value) }) : t('carte.tous');
});
// Clic sur un libelle de la liste : la carte revient a la racine et ne garde
// que ses messages ; '' (ou le libelle deja en place) retire le filtre.
function choisirLibelle(nom) {
  tiroir.value = false;
  // Depuis le spam ou la corbeille : retour a la carte du compte.
  if (enRebut.value) { quitterRebut(nom); return; }
  const voulu = nom === libelle.value ? '' : nom;
  chemin.value = [];
  if (voulu === libelle.value) { charger(); return; }
  libelle.value = voulu; // l'observateur des filtres recharge la carte
}

// Dossier dans lequel la carte est entree (axe Dossier en tete de pile).
const dossierActif = computed(() => (chemin.value[0]?.axe === 'dossier' && chemin.value[0].valeur) || '');

// Clic sur un dossier de la liste : l'axe Dossier passe en tete de la pile,
// puis la carte entre dans ce dossier.
async function allerAuDossier(nom) {
  tiroir.value = false;
  const voulus = ['dossier', ...axes.value.filter((a) => a !== 'dossier')];
  if (voulus.join() !== axes.value.join()) {
    axes.value = voulus;
    // L'observateur de la pile remet le chemin a zero : on le laisse passer.
    await nextTick();
  }
  chemin.value = [{ axe: 'dossier', valeur: nom, exclure: [], libelle: libelleDossier(nom), teinte: '' }];
  charger();
}

// Tout changement de niveau ou de filtre passe par ici : la selection est
// videe tout de suite (un bloc de l'ancien niveau ne doit pas rester
// envoyable pendant le chargement), puis de nouveau a la reponse (un clic sur
// l'ancienne carte pendant le chargement).
async function charger() {
  const n = ++jeton;
  versionRecherche.value++;
  chargerDossiers();
  chargerLibelles();
  erreur.value = '';
  choix.value = null;
  memoire.clear();
  const demande = { chemin: chemin.value, boite: boite.value, lecture: lecture.value, recherche: recherche.value, texte: texte.value, libelle: libelle.value };
  try {
    const r = await Carte(props.compte.id, { axes: axes.value, chemin: filtres(demande.chemin), metrique: metrique.value, boite: demande.boite, lecture: demande.lecture, recherche: demande.recherche, texte: demande.texte, libelle: demande.libelle });
    if (n !== jeton) return;
    niveau.value = r;
    contexte = demande;
    aLaRacine.value = !demande.chemin.length;
    choix.value = null;
    chargerDetail();
  } catch (e) {
    erreur.value = String(e);
  }
}

// selectionner : un bloc du niveau affiche, un message, ou rien. ajouter
// (Maj+clic ou Cmd+clic) : le bloc entre dans la selection multiple, ou en
// sort s'il y etait deja ; le panneau montre le dernier bloc ajoute.
function selectionner(n, ajouter = false) {
  if (!n) { choix.value = null; return; }
  const entree = n.message ? n : { ...n, demande: { chemin: [...filtres(contexte.chemin), filtreDe(n)], boite: contexte.boite, lecture: contexte.lecture, recherche: contexte.recherche, texte: contexte.texte, libelle: contexte.libelle } };
  if (!ajouter || !estEnvoyable(entree)) { choix.value = entree; return; }
  const base = selection.value.length ? selection.value : (choix.value && estEnvoyable(choix.value) ? [choix.value] : []);
  const reste = base.filter((e) => e.cle !== n.cle);
  const liste = reste.length < base.length ? reste : [...base, entree];
  selection.value = liste;
  choix.value = liste.length ? liste[liste.length - 1] : null;
}

// Selection multiple (Maj+clic) : entrees choisies, dans l'ordre des clics.
// Elle suit choix : tout ce qui change choix sans passer par l'ajout (clic
// simple, Echap, changement de niveau) la ramene au seul bloc choisi.
const selection = ref([]);
const clesSelection = computed(() => (selection.value.length > 1 ? selection.value.map((e) => e.cle) : []));
// Cumul de la selection multiple, pour le panneau (null pour un seul bloc).
const cumulSelection = computed(() => (selection.value.length > 1
  ? selection.value.reduce((c, e) => ({ blocs: c.blocs + 1, nombre: c.nombre + (e.nombre || 0), taille: c.taille + (e.taille || 0) }), { blocs: 0, nombre: 0, taille: 0 })
  : null));
watch(choix, (c) => {
  if (c && selection.value.includes(c)) return;
  selection.value = c && estEnvoyable(c) ? [c] : [];
});
function estEnvoyable(e) { return e.message || !(e.autres && !e.exclure?.length); }

function filtreDe(noeud) {
  return noeud.autres
    ? { axe: niveau.value.axe, valeur: '', exclure: noeud.exclure || [] }
    : { axe: niveau.value.axe, valeur: noeud.cle, exclure: [] };
}

// Detail du panneau : le bloc ou le message choisi, sinon le niveau. Seule la
// reponse de la derniere demande s'affiche (une demande lente sur un grand
// niveau ne doit pas ecraser celle d'un niveau plus petit, arrivee avant).
function chargerDetail() {
  clearTimeout(minuterie);
  const n = ++jetonDetail;
  minuterie = setTimeout(async () => {
    const ch = choix.value;
    let q = { chemin: filtres(chemin.value), boite: boite.value, lecture: lecture.value, recherche: recherche.value, texte: texte.value, libelle: libelle.value };
    let uid = 0;
    if (ch && ch.message) uid = ch.uid;
    else if (ch?.demande && !(ch.autres && niveau.value.axe === 'message')) q = ch.demande;
    const cle = JSON.stringify([q, uid, metrique.value]);
    if (!memoire.has(cle)) {
      const p = DetailCarte(props.compte.id, { ...q, uid, metrique: metrique.value });
      memoire.set(cle, p);
      p.catch(() => { if (memoire.get(cle) === p) memoire.delete(cle); }); // un echec n'est pas garde
    }
    try {
      const d = await memoire.get(cle);
      if (n === jetonDetail) detail.value = d;
    } catch (e) {
      if (n === jetonDetail) erreur.value = String(e);
    }
  }, 30);
}

function entrer(noeud) {
  if (!noeud) return;
  // Double-clic sur un message : rien a ouvrir dans la carte, on montre son
  // detail (et le panneau s'il etait masque).
  if (noeud.message) { selectionner(noeud); montrerDetail(); return; }
  if (niveau.value.axe === 'message') return;
  if (noeud.autres && !noeud.exclure?.length) return;
  // Depuis le chemin du niveau affiche, pas depuis l'etat courant.
  chemin.value = [...contexte.chemin, { ...filtreDe(noeud), libelle: libelleValeur(niveau.value.axe, noeud), teinte: teinteDe(noeud) }];
  charger();
}

// Clic sur une ligne de la liste : son detail a droite (panneau affiche).
function choisirMessage(l) {
  choix.value = { message: true, uid: l.uid, cle: String(l.uid), libelle: l.objet || t('carte.sansObjet'), taille: l.taille, nombre: 1 };
  montrerDetail();
}

// Ecran etroit : pas de double-clic. Un appui choisit le bloc (la bande sous
// la carte le decrit), un second appui sur le meme bloc y entre.
function toucher(n, ajouter = false) {
  if (etroit.value && n && !ajouter && selection.value.length <= 1 && choix.value && choix.value.cle === n.cle) { entrer(n); return; }
  selectionner(n, ajouter);
}
// Le bloc choisi s'ouvre (bouton « Ouvrir » de la bande) : il n'est ni un
// message, ni le reste « autres » sans contenu a detailler.
const ouvrable = computed(() => {
  const c = choix.value;
  return !!c && !c.message && niveau.value?.axe !== 'message' && !(c.autres && !c.exclure?.length);
});
// Ce que la bande decrit : le bloc choisi, sinon le niveau affiche.
const bande = computed(() => {
  const c = choix.value || niveau.value;
  return c ? { taille: c.taille || 0, nombre: c.nombre || 0 } : null;
});

// Actions sur des messages d'une boite Outlook (clic droit sur une ligne ou
// bouton « Actions » de la selection) : le menu, puis la fenetre de l'action
// choisie (courrier indesirable, desinscription, blocage des expediteurs).
const menu = ref(null); // { uids, x, y, ligne }
const actions = ref(null); // { type, uids }
// Fenetre « Signaler a Signal Spam » : { uids } (null : fermee).
const signalement = ref(null);
// Ecran Newsletters : '' (ferme), 'expediteurs' ou 'bloques' (onglet ouvert).
const lettres = ref('');
// avisBlocages : texte de l'avis « des messages attendent une confirmation » ;
// tant que c'est lui qui est affiche, il propose d'ouvrir l'onglet Bloques.
const avisBlocages = ref('');
function reglerSynchroAuto(active) {
  DefinirSynchroAuto(active).then(() => emit('recharger')).catch((e) => { avis.value = String(e); });
}
const demandeApercu = ref(0);
const entreesMenu = computed(() => {
  const m = menu.value;
  if (!m) return [];
  const e = [];
  if (m.ligne) e.push({ cle: 'apercu', libelle: t('apercu.afficher') });
  // Spam et corbeille d'un compte Gmail : lecture seule, rien ne part au
  // Purgatoire.
  if (!enRebut.value) e.push({ cle: 'purgatoire', libelle: t('purgatoire.envoyer') });
  // Ce qui ecrit dans la boite : seulement pour une boite ou ces ecritures
  // sont ouvertes (Outlook, boite IMAP dont le serveur designe sa corbeille,
  // Gmail vers son spam).
  if (indesirables.value) e.push({ cle: 'indesirables', libelle: tf('actions.indesirables.menu') });
  // Se desinscrire ne fait que lire la boite.
  if (desinscription.value) e.push({ cle: 'desinscription', libelle: t('actions.desinscription.menu') });
  if (indesirables.value) e.push({ cle: 'blocage', libelle: t(m.ligne ? 'blocages.menu1' : 'blocages.menu') });
  // Signaler ne fait que lire la boite : propose a toute boite.
  e.push({ cle: 'signalement', libelle: t('signalement.menu') });
  return e;
});
const titreMenu = computed(() => {
  const m = menu.value;
  if (!m) return '';
  return m.ligne ? (m.ligne.objet || t('carte.sansObjet')) : t(m.uids.length > 1 ? 'liste.selection' : 'liste.selection1', { n: fmtNombre(m.uids.length) });
});
function ouvrirMenu(m) {
  if (revue.value || !m.uids.length) return;
  menu.value = m;
}
// Raccourcis de la barre du bas (ecran etroit, lignes cochees) : les actions
// du menu les plus courantes, lancees sans passer par lui.
const raccourcis = computed(() => {
  const r = [];
  if (indesirables.value) r.push({ cle: 'indesirables', libelle: tf('tel.barre.indesirables') });
  r.push({ cle: 'signalement', libelle: t('tel.barre.signalement') });
  return r;
});
function agirDirect(cle, uids) {
  if (revue.value || !uids?.length) return;
  menu.value = { uids, x: 0, y: 0, ligne: null };
  choisirAction(cle);
}
async function choisirAction(cle) {
  const m = menu.value;
  menu.value = null;
  if (!m) return;
  if (cle === 'apercu') {
    // Comme un clic sur « Afficher le message » du panneau : la preference
    // d'abord, pour un apercu qui n'est pas encore affiche (il la lit en
    // arrivant) ; la demande ensuite, pour celui qui l'est deja.
    ecrirePref('purgatorius.apercu', true);
    choisirMessage(m.ligne);
    await nextTick();
    demandeApercu.value++;
  } else if (cle === 'purgatoire') {
    envoyerUids(m.uids);
  } else if (corbeille.value) {
    avis.value = t('erreur.en_cours');
  } else if (cle === 'signalement') {
    avis.value = '';
    signalement.value = { uids: m.uids };
  } else {
    avis.value = '';
    actions.value = { type: cle, uids: m.uids };
  }
}
// La fenetre des actions a change la boite (messages partis au courrier
// indesirable : la synchro lancee cote Go les y retrouve) ou le Purgatoire.
function apresActions(deplaces) {
  apresChangement();
  if (deplaces) relancer(props.compte.id);
}

// Purgatoire : jauges, envoi (lignes, message ou bloc entier) et annulation du
// dernier envoi. Ce qui y part disparait de la carte et de la liste.
const etatPurgatoire = ref(null);
const envoi = ref(null); // dernier lot envoye { uids, nombre, taille }
const versionListe = ref(0);
const enListe = computed(() => niveau.value?.axe === 'message');
// Envoyable : le bloc ou le message choisi ; sans choix, le niveau affiche
// (le bloc dans lequel on est entre), sauf a la racine.
const envoyable = computed(() => {
  if (enRebut.value) return false; // spam et corbeille d'un compte Gmail : lecture seule
  if (choix.value) return estEnvoyable(choix.value);
  return !aLaRacine.value && niveau.value?.nombre > 0;
});

// Boite Outlook : le Purgatoire par dossier et le contenu de la corbeille,
// pour la mise a la corbeille a cocher et le vidage (null pour Gmail).
const apercuOutlook = ref(null);
// microsoft : boite a dossiers dans laquelle on ecrit (Outlook, ou boite IMAP
// dont le serveur le permet). desinscription : desinscription et ecran
// Newsletters proposes (ces boites-la, et Gmail).
const microsoft = computed(() => ecritOutlook(props.compte));
const desinscription = computed(() => aDesinscription(props.compte));
// indesirables : mise en indesirables et expediteurs bloques proposes (ces
// boites a dossiers, et Gmail vers son spam).
const indesirables = computed(() => aIndesirables(props.compte));
// Les composants qui ne recoivent que l'identifiant du compte choisissent
// leurs textes d'apres le compte affiche.
watch(() => props.compte, (c) => definirCourant(c), { immediate: true });

async function chargerPurgatoire() {
  const id = props.compte.id;
  try {
    const etat = await EtatPurgatoire(id);
    const apercu = microsoft.value ? await ApercuCorbeilleOutlook(id) : null;
    if (props.compte.id !== id) return;
    etatPurgatoire.value = etat;
    apercuOutlook.value = apercu;
  } catch (e) { erreur.value = String(e); }
}

// Avis (une information, pas une erreur), ferme a la main : bloc change avant
// son envoi, Purgatoire illisible mis de cote.
const avis = ref('');

// Purgatoire illisible mis de cote a l'ouverture du cache (souvent au
// demarrage, avant l'affichage : l'avis est garde cote Go et rendu une fois).
async function verifierMisDeCote() {
  const id = props.compte.id;
  try {
    const fichier = await PurgatoireMisDeCote(id);
    if (!fichier || props.compte.id !== id) return;
    avis.value = t('purgatoire.misDeCote', { fichier });
    apresChangement(); // le Purgatoire neuf est vide : ses messages reviennent dans la carte
  } catch (_) { /* l'avis n'est qu'une information */ }
}

function apresChangement() {
  // Ecran etroit : ce que le detail montrait vient de changer (envoi au
  // Purgatoire, retrait) ; on revient a la carte ou a la liste.
  if (!revue.value) detailOuvert.value = false;
  versionListe.value++;
  charger();
  chargerPurgatoire();
}

async function envoyerUids(uids) {
  if (!uids?.length || enRebut.value) return;
  try {
    const lot = await EnvoyerPurgatoire(props.compte.id, uids);
    if (!lot.nombre) return;
    envoi.value = lot;
    apresChangement();
  } catch (e) { erreur.value = String(e); }
}

// Envoi du bloc choisi (exactement la demande figee a sa selection) ou, sans
// choix, du niveau affiche (son contexte, jamais la racine).
async function envoyerChoix() {
  if (enRebut.value) return;
  if (selection.value.length > 1) { envoyerSelection(); return; }
  const n = choix.value;
  if (!n) {
    if (aLaRacine.value || !niveau.value) return;
    envoyerBloc({ chemin: filtres(contexte.chemin), boite: contexte.boite, lecture: contexte.lecture, recherche: contexte.recherche, texte: contexte.texte, libelle: contexte.libelle }, niveau.value);
    return;
  }
  if (n.message) { envoyerUids([n.uid]); return; }
  if (n.demande) envoyerBloc(n.demande, n);
}

// envoyerBloc : demande et chiffres affiches ({ nombre, taille }).
async function envoyerBloc(demande, affiche) {
  try {
    // Chiffres affiches : un bloc qui ne leur correspond plus n'est pas envoye.
    const lot = await EnvoyerBlocPurgatoire(props.compte.id, { ...demande, nombre: affiche.nombre, taille: affiche.taille });
    if (lot.ecart) {
      // La synchro en arriere-plan a change ce bloc depuis son affichage :
      // rien n'est parti, la carte est rechargee pour montrer l'etat reel.
      avis.value = t('purgatoire.ecart');
      charger();
      chargerPurgatoire();
      return;
    }
    if (!lot.nombre) return;
    envoi.value = lot;
    apresChangement();
  } catch (e) { erreur.value = String(e); }
}

// Envoi de la selection multiple : chaque bloc avec sa demande figee, les
// messages en un lot. Les lots partis sont reunis en un seul envoi, annulable
// d'un coup. Un bloc change depuis son affichage arrete l'envoi (avis).
async function envoyerSelection() {
  const entrees = [...selection.value];
  const total = { uids: [], nombre: 0, taille: 0 };
  const ajouter = (lot) => { total.uids.push(...(lot.uids || [])); total.nombre += lot.nombre || 0; total.taille += lot.taille || 0; };
  let ecart = false;
  try {
    const uids = entrees.filter((e) => e.message).map((e) => e.uid);
    if (uids.length) ajouter(await EnvoyerPurgatoire(props.compte.id, uids));
    for (const e of entrees) {
      if (e.message || !e.demande) continue;
      const lot = await EnvoyerBlocPurgatoire(props.compte.id, { ...e.demande, nombre: e.nombre, taille: e.taille });
      if (lot.ecart) { ecart = true; break; }
      ajouter(lot);
    }
  } catch (e) { erreur.value = String(e); }
  if (total.nombre) envoi.value = total;
  apresChangement();
  if (ecart) avis.value = t('purgatoire.ecart');
}

async function annulerEnvoi() {
  if (!envoi.value) return;
  try {
    await RetirerPurgatoire(props.compte.id, envoi.value.uids);
    envoi.value = null;
    apresChangement();
  } catch (e) { erreur.value = String(e); }
}

// Revue du Purgatoire : retrait de lignes ou de tout, annulation du dernier
// retrait, et mise a la corbeille de Gmail de tout le Purgatoire.
const revue = ref(false);
const retrait = ref(null); // dernier lot retire { uids, nombre, taille }

function basculerRevue() {
  detailOuvert.value = false;
  revue.value = !revue.value;
  envoi.value = null;
  retrait.value = null;
}

async function retirer(appel) {
  if (corbeille.value) return; // pas de retrait pendant la mise a la corbeille
  try {
    const lot = await appel();
    if (!lot.nombre) return;
    retrait.value = lot;
    detailOuvert.value = false; // ecran etroit : l'annonce du retrait est dans la liste
    apresChangement();
  } catch (e) { erreur.value = String(e); }
}
const retirerUids = (uids) => uids?.length && retirer(() => RetirerPurgatoire(props.compte.id, uids));
const viderPurgatoire = () => retirer(() => ViderPurgatoire(props.compte.id));

async function annulerRetrait() {
  if (!retrait.value) return;
  try {
    await EnvoyerPurgatoire(props.compte.id, retrait.value.uids);
    retrait.value = null;
    apresChangement();
  } catch (e) { erreur.value = String(e); }
}

// Mise a la corbeille de Gmail de tout ce que la revue affiche (le nombre
// affiche est transmis : un Purgatoire qui a change n'est pas envoye). Les
// messages partis sortent de la carte ; ce qui reste apres une interruption
// est toujours au Purgatoire.
// Boite Outlook : seuls les dossiers coches partent (choix : { dossiers,
// attendu }, voir CorbeilleOutlook).
const corbeille = ref(null); // avancement { etape, faits, total } pendant l'operation

async function mettreALaCorbeille(choix) {
  const id = props.compte.id;
  const ms = microsoft.value;
  const attendu = ms ? (choix?.attendu || 0) : (etatPurgatoire.value?.nombre || 0);
  if (!attendu || corbeille.value || lectureSeule(props.compte)) return;
  corbeille.value = { etape: 'verification', faits: 0, total: attendu };
  avis.value = '';
  retrait.value = null;
  let r = null;
  let echec = '';
  try { r = ms ? await MettreALaCorbeilleOutlook(id, choix.dossiers, attendu) : await MettreALaCorbeille(id, attendu); } catch (e) { echec = String(e); }
  // Deja lancee (depuis un ecran precedent) : on suit celle-la.
  if (r?.code === 'en_cours') { reprendreCorbeille(); return; }
  terminerCorbeille(id, r, echec, false);
}

// Vidage de la corbeille d'une boite Outlook : suppression definitive de ce
// que la corbeille contenait a la derniere synchro (le nombre confirme est
// transmis : une corbeille qui a change n'est pas videe).
async function viderCorbeille(choix) {
  const id = props.compte.id;
  const attendu = choix?.attendu || 0;
  if (!microsoft.value || !attendu || corbeille.value) return;
  corbeille.value = { etape: 'verification', faits: 0, total: attendu };
  avis.value = '';
  retrait.value = null;
  let r = null;
  let echec = '';
  try { r = await ViderCorbeilleOutlook(id, attendu); } catch (e) { echec = String(e); }
  if (r?.code === 'en_cours') { reprendreCorbeille(); return; }
  terminerCorbeille(id, r, echec, true);
}

// L'operation continue cote Go si l'ecran est quitte. Un ecran recree (ou
// un retour sur le compte) reaffiche son avancement ; son issue arrive par
// l'evenement corbeille:fin, qui double le retour de l'appel.
async function reprendreCorbeille() {
  const id = props.compte.id;
  try {
    const p = await CorbeilleEnCours(id);
    if (props.compte.id !== id) return;
    // Un deplacement au courrier indesirable n'est pas une mise a la corbeille.
    corbeille.value = p.etape && !horsCorbeille(p.action) ? { etape: p.etape, faits: p.faits, total: p.total } : null;
  } catch (_) { /* l'avancement n'est qu'une information */ }
}

// terminerCorbeille : une seule fois par operation (retour de l'appel ou
// evenement de fin, le premier arrive), et seulement pour le compte affiche.
// vidage : c'etait le vidage de la corbeille d'une boite Outlook.
function terminerCorbeille(id, r, echec, vidage) {
  if (props.compte.id !== id || !corbeille.value) return;
  corbeille.value = null;
  // Rechargement d'abord : il efface l'erreur affichee, pas celle qui suit.
  apresChangement();
  if (echec) { erreur.value = echec; return; }
  if (r.code === 'ecart') { avis.value = t(vidage ? 'corbeille.ecartVidage' : 'corbeille.ecart'); return; }
  const ms = microsoft.value;
  // Les messages deplaces reapparaissent dans la corbeille a la synchro, deja
  // lancee cote Go : on l'affiche au pied du flanc.
  if (ms && (r.deplaces || r.absents)) relancer(id);
  // (Compte Gmail : l'application relit sa vue « spam et corbeille », ou les
  // messages partis sont maintenant ; la liste des libelles suit a sa fin.)
  const morceaux = [];
  const fait = vidage ? 'corbeille.videe' : ms ? 'corbeille.faiteMs' : 'corbeille.faite';
  if (r.deplaces) morceaux.push(tf(r.deplaces > 1 ? fait : fait + '1', { n: fmtNombre(r.deplaces), taille: fmtTaille(r.taille) }));
  if (r.absents) morceaux.push(t('corbeille.absents', { n: fmtNombre(r.absents) }));
  if (r.ambigus) morceaux.push(t(ms ? 'corbeille.ambigusMs' : 'corbeille.ambigus', { n: fmtNombre(r.ambigus) }));
  if (r.refuses) morceaux.push(tf(ms ? 'corbeille.refusesMs' : 'corbeille.refuses', { n: fmtNombre(r.refuses) }));
  avis.value = morceaux.join(' ');
  if (r.code) {
    const message = texteErreurSynchro(props.compte, r.code, r.detail);
    erreur.value = t(vidage ? 'corbeille.vidageInterrompu' : 'corbeille.interrompue', { message });
  }
}

// remonter(i) : revient au niveau i du fil d'Ariane. Sur le niveau courant,
// deselectionne le bloc choisi pour que le panneau montre de nouveau le niveau.
function remonter(i) {
  if (i >= chemin.value.length) { choix.value = null; return; }
  chemin.value = chemin.value.slice(0, i);
  charger();
}

// Cmd+Suppr (Cmd+retour arriere ; Ctrl hors Mac, voir clavier.js) : envoie
// au Purgatoire la selection (blocs de la carte, ou lignes cochees de la
// liste, sinon le message choisi). Sans selection, rien ne part : le niveau
// entier ne s'envoie qu'au bouton.
const refListe = ref(null);
function raccourciEnvoi(ev) {
  if (!commande(ev) || (ev.key !== 'Backspace' && ev.key !== 'Delete')) return false;
  const cible = ev.target;
  if (cible && (cible.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(cible.tagName))) return false;
  ev.preventDefault();
  if (revue.value || corbeille.value) return true;
  if (enListe.value && refListe.value?.envoyerCoches()) return true;
  if (choix.value && envoyable.value) envoyerChoix();
  return true;
}

function touche(ev) {
  // Fenetre des actions, ecran Newsletters ou menu ouverts : ils ont le clavier.
  if (actions.value || lettres.value || vidage.value || administration.value || signalement.value) return;
  if (menu.value) { if (ev.key === 'Escape') menu.value = null; return; }
  if (raccourciEnvoi(ev)) return;
  if (ev.key !== 'Escape') return;
  if (detailOuvert.value) detailOuvert.value = false;
  else if (tiroir.value) tiroir.value = false;
  else if (revue.value) basculerRevue();
  else if (choix.value) choix.value = null;
  else if (chemin.value.length) remonter(chemin.value.length - 1);
}

watch(choix, chargerDetail);
watch(axes, () => { chemin.value = []; charger(); });
watch([metrique, boite, lecture, recherche, texte, libelle], charger);
watch(() => props.compte.id, () => { tiroir.value = false; detailOuvert.value = false; menu.value = null; actions.value = null; signalement.value = null; lettres.value = ''; vidage.value = enRebut.value ? vueGmail.vidageSuivant : ''; vueGmail.vidageSuivant = ''; administration.value = false; ajusterAxes(); chemin.value = []; recherche.value = ''; texte.value = false; libelle.value = enRebut.value ? '' : vueGmail.libelleSuivant; vueGmail.libelleSuivant = ''; revue.value = revue.value && !enRebut.value; envoi.value = null; retrait.value = null; avis.value = ''; corbeille.value = null; charger(); chargerPurgatoire(); verifierMisDeCote(); reprendreCorbeille(); ouvrirRebut(); });
watch(chemin, () => { envoi.value = null; });
// Ecran etroit : un avis ou une erreur s'affiche au-dessus de la carte ; le
// detail en plein ecran s'efface pour le laisser voir.
watch([erreur, avis], ([e, a]) => { if (e || a) detailOuvert.value = false; });

// Synchro en arriere-plan (voir synchroAuto.js) : la carte reste affichee,
// le pied du flanc montre l'avancement ; a la fin, la carte n'est rechargee
// que si quelque chose a change. Cache vide (UIDVALIDITY changee) : retour a
// l'ecran de synchro.
const fond = ref(null); // { etat: 'encours' | 'erreur', faits, total, code, detail }
const desabonnements = [];

function synchroAuto() {
  const id = props.compte.id;
  if (synchronises.has(id)) {
    // Retour a la carte pendant une synchro lancee ailleurs : on la montre.
    SynchroEnCours(id).then((v) => { if (v && props.compte.id === id && !fond.value) fond.value = { etat: 'encours', faits: 0, total: 0 }; });
    return;
  }
  relancer(id);
}

// relancer : synchro en arriere-plan du compte id ; l'indicateur du pied ne
// concerne que le compte affiche.
function relancer(id) {
  synchronises.add(id);
  if (id === props.compte.id) fond.value = { etat: 'encours', faits: 0, total: 0 };
  LancerSynchro(id).catch((e) => { if (id === props.compte.id) fond.value = { etat: 'erreur', code: 'autre', detail: String(e) }; });
}

const messageFond = computed(() => {
  const f = fond.value;
  if (!f) return '';
  if (f.etat === 'encours') return f.total ? t('synchro.fondNouveaux', { n: fmtNombre(f.faits), total: fmtNombre(f.total) }) : t('synchro.fond');
  return t('synchro.fondErreur', { message: texteErreurSynchro(props.compte, f.code, f.detail) });
});

function ecouterSynchro() {
  const pourMoi = (ev) => ev.compte === props.compte.id;
  desabonnements.push(EventsOn('synchro:progression', (ev) => {
    if (!pourMoi(ev)) return;
    // Synchro lancee ailleurs (automatique, toutes les heures) : on la montre.
    if (!fond.value || fond.value.etat === 'erreur') fond.value = { etat: 'encours', faits: 0, total: 0 };
    if (fond.value.etat === 'encours' && ev.etape === 'entetes') fond.value = { ...fond.value, faits: ev.faits, total: ev.total };
  }));
  // Les expediteurs bloques viennent d'etre appliques (apres une synchro).
  // L'ecran Newsletters, s'il est ouvert, l'annonce lui-meme.
  desabonnements.push(EventsOn('blocages:fin', (ev) => {
    if (!pourMoi(ev)) return;
    const texte = texteBlocages(ev, texteErreurAction);
    if (ev.enAttente && !ev.code) avisBlocages.value = texte;
    if (texte && (!lettres.value || ev.enAttente)) avis.value = texte;
  }));
  desabonnements.push(EventsOn('synchro:terminee', (ev) => {
    // Le spam et la corbeille du compte Gmail affiche viennent d'etre relus
    // (a la suite de sa synchro) : leurs nombres, dans la liste des libelles.
    if (!enRebut.value && idGmail.value && ev.compte === idGmail.value + '-rebut') { chargerLibelles(); return; }
    if (!pourMoi(ev)) return;
    fond.value = null;
    if (ev.lus || ev.supprimes || ev.actualises) apresChangement();
    // Premiere lecture d'un spam et d'une corbeille vides : rien n'a change,
    // mais leurs noms sont maintenant connus.
    else if (enRebut.value) chargerLibelles();
    emit('recharger'); // date de derniere synchro
  }));
  desabonnements.push(EventsOn('synchro:erreur', (ev) => {
    if (!pourMoi(ev)) return;
    fond.value = ev.code === 'annulee' ? null : { etat: 'erreur', code: ev.code, detail: ev.detail };
  }));
  desabonnements.push(EventsOn('synchro:vidage', (ev) => { if (pourMoi(ev)) emit('recharger'); }));
  desabonnements.push(EventsOn('purgatoire:misdecote', (ev) => { if (pourMoi(ev)) verifierMisDeCote(); }));
  desabonnements.push(EventsOn('corbeille:progression', (ev) => { if (pourMoi(ev) && corbeille.value) corbeille.value = { etape: ev.etape, faits: ev.faits, total: ev.total }; }));
  desabonnements.push(EventsOn('corbeille:fin', (ev) => {
    if (!pourMoi(ev)) return;
    // Courrier indesirable : la fenetre des actions rend compte ; si elle
    // n'est plus la (ecran quitte puis retrouve), la carte se met a jour.
    if (ev.action === 'indesirables') { if (!actions.value) apresActions(ev.resultat?.deplaces || ev.resultat?.absents); return; }
    // Expediteurs bloques : l'evenement blocages:fin en rend compte, et la
    // synchro de rattrapage met la carte a jour.
    if (horsCorbeille(ev.action)) return;
    terminerCorbeille(ev.compte, ev.resultat, '', !!ev.vidage);
  }));
}

watch(() => props.compte.id, () => { fond.value = null; synchroAuto(); });

// Retour a un ecran large (telephone tourne, fenetre agrandie) : le tiroir et
// le detail en plein ecran n'existent plus.
watch(etroit, (v) => { if (!v) { tiroir.value = false; detailOuvert.value = false; } });

// Bouton Retour du telephone (version web sur ecran etroit, voir retour.js) :
// il referme ce qui est ouvert, du plus recent au plus ancien, puis remonte
// dans la carte. Une fenetre se ferme par sa propre touche Echap : elle seule
// sait si une operation en cours l'en empeche.
const fenetreOuverte = computed(() => !!(actions.value || signalement.value || lettres.value || vidage.value || administration.value));
function profondeurRetour() {
  return (menu.value ? 1 : 0) + (fenetreOuverte.value ? 1 : 0) + (menuCompte.value ? 1 : 0) + (detailOuvert.value ? 1 : 0)
    + (tiroir.value ? 1 : 0) + (revue.value ? 1 : 0) + chemin.value.length;
}
function reculer() {
  if (menu.value) menu.value = null;
  else if (fenetreOuverte.value) document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
  else if (menuCompte.value) menuCompte.value = '';
  else if (detailOuvert.value) detailOuvert.value = false;
  else if (tiroir.value) tiroir.value = false;
  else if (revue.value) basculerRevue();
  else if (chemin.value.length) remonter(chemin.value.length - 1);
}
const oublierRetour = declarerRetour(profondeurRetour, reculer);

onMounted(() => {
  charger();
  chargerPurgatoire();
  verifierMisDeCote();
  reprendreCorbeille();
  ouvrirRebut(); // ecran retrouve alors que la vue « spam et corbeille » est ouverte
  window.addEventListener('keydown', touche);
  ecouterSynchro();
  synchroAuto();
});
onUnmounted(() => {
  window.removeEventListener('keydown', touche);
  oublierRetour();
  desabonnements.forEach((f) => f());
});

// Teinte d'un bloc du niveau affiche (meme regle que la carte).
function teinteDe(noeud) {
  if (!noeud || noeud.message) return '';
  const rang = parRang(chemin.value.length > 0) ? (affiche.value?.noeuds || []).findIndex((n) => n.cle === noeud.cle) : -1;
  return couleurBloc(noeud, rang);
}
// Teinte du panneau : le bloc choisi, sinon le bloc dans lequel on est entre.
const teinteDetail = computed(() => {
  if (choix.value) return teinteDe(choix.value);
  return chemin.value.length ? chemin.value[chemin.value.length - 1].teinte || '' : '';
});

const titreDetail = computed(() => {
  if (choix.value) return libelleValeur(niveau.value.axe, choix.value);
  return chemin.value.length ? chemin.value[chemin.value.length - 1].libelle : nomRacine.value;
});
const sousTitreDetail = computed(() => {
  if (!choix.value) return t('detail.niveau');
  return niveau.value.axe === 'message' ? t('axe.message') : t('axe.' + niveau.value.axe);
});
const part = computed(() => {
  if (!choix.value || !niveau.value) return 0;
  const total = metrique.value === 'nombre' ? niveau.value.nombre : niveau.value.taille;
  return total ? valeurMetrique(choix.value, metrique.value) / total : 0;
});
</script>

<template>
  <div class="coque">
    <button type="button" class="bascule admin" aria-haspopup="dialog" :aria-label="t('admin.titre')" :title="t('admin.titre')" @click="ouvrirAdministration('historique')">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3" /><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1.03 1.56V21a2 2 0 1 1-4 0v-.09a1.7 1.7 0 0 0-1.11-1.56 1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.7 1.7 0 0 0 .34-1.87 1.7 1.7 0 0 0-1.56-1.03H3a2 2 0 1 1 0-4h.09a1.7 1.7 0 0 0 1.56-1.11 1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.7 1.7 0 0 0 1.87.34h.01a1.7 1.7 0 0 0 1.03-1.56V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1.03 1.56 1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.7 1.7 0 0 0-.34 1.87v.01a1.7 1.7 0 0 0 1.56 1.03H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51 1.03z" /></svg>
    </button>
    <!-- Ecran etroit : la colonne de gauche est un tiroir, ouvert par le bouton
         de la barre du haut et referme par son voile, sa croix ou un choix. -->
    <div v-if="etroit && tiroir" class="voile-tiroir" aria-hidden="true" @click="tiroir = false" />
    <nav v-show="etroit ? tiroir : flancVisible" id="flanc" ref="flancEl" class="flanc" :aria-label="t('compte.comptes')">
      <div class="marque"><Logo :taille="20" /><span>Purgatorius</span>
        <button v-if="etroit" type="button" class="bascule fermer-tiroir" :aria-label="t('tel.fermerMenu')" @click="tiroir = false">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </button>
      </div>
      <section>
        <h2>{{ t('compte.comptes') }}</h2>
        <div v-for="c in etat.comptes" :key="c.id" class="rangee" :class="{ actif: c.id === idCompte }" @contextmenu.prevent="menuCompte = c.id">
          <button type="button" class="ligne-compte" :aria-pressed="c.id === idCompte" @click="tiroir = false; $emit('choisir', c.id)">
            <span class="point" :style="{ background: c.couleur }" aria-hidden="true" />
            <span class="textes"><span class="nom">{{ c.nom }}</span><span class="adresse">{{ c.adresse }}</span></span>
          </button>
          <button type="button" class="plus" :aria-label="t('menuCompte.ouvrir', { nom: c.nom })" :aria-expanded="menuCompte === c.id" @click="menuCompte = menuCompte === c.id ? '' : c.id">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="19" cy="12" r="1.6" /></svg>
          </button>
          <MenuCompte v-if="menuCompte === c.id" :compte="c" @fermer="menuCompte = ''" @modifie="apresMenu" @supprime="apresMenu" />
        </div>
        <button type="button" class="ajouter" @click="tiroir = false; $emit('ajouter')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
          {{ t('compte.ajouter') }}
        </button>
      </section>
      <ListeDossiers v-if="!revue && dossiersOutlook.length" :lignes="dossiersOutlook" :actif="dossierActif" :vidable="indesirablesAVider" :vidable-corbeille="corbeilleAVider" @choisir="allerAuDossier" @vider="ouvrirVidage" />
      <ListeLibelles v-if="!revue && libellesGmail.length" :lignes="libellesGmail" :actif="libelle" :rebut="rebut" :role="roleRebutActif" :ailleurs="enRebut" @choisir="choisirLibelle" @rebut="choisirRebut" @vider="viderRebut" />
      <p v-if="!revue && enRebut" class="lecture-seule">{{ t('rebut.note') }}</p>
      <p v-else-if="!revue && lectureSeule(compte)" class="lecture-seule">{{ t('imap.lectureSeule') }}</p>
      <section v-if="!revue && desinscription">
        <button type="button" class="ajouter" aria-haspopup="dialog" @click="tiroir = false; lettres = 'expediteurs'">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="M3 8l9 6 9-6" /></svg>
          {{ t('lettres.titre') }}
        </button>
      </section>
      <!-- Reglages de la carte : quatre sections repliables, serrees entre elles
           pour que la colonne tienne dans la fenetre une fois repliees. -->
      <div v-if="!revue" class="replis">
      <SectionRepliable cle="surface" :titre="t('carte.surface')" :resume="t(metrique === 'nombre' ? 'carte.nombre' : 'carte.taille')">
        <div class="segments" role="radiogroup" :aria-label="t('carte.surface')">
          <button type="button" role="radio" :aria-checked="metrique === 'taille'" @click="metrique = 'taille'">{{ t('carte.taille') }}</button>
          <button type="button" role="radio" :aria-checked="metrique === 'nombre'" @click="metrique = 'nombre'">{{ t('carte.nombre') }}</button>
        </div>
      </SectionRepliable>
      <SectionRepliable cle="boite" :titre="t('carte.boite')" :resume="t(boite === 'recu' ? 'boite.recus' : boite === 'envoye' ? 'boite.envoyes' : 'boite.tous')">
        <div class="segments trois" role="radiogroup" :aria-label="t('carte.boite')">
          <button type="button" role="radio" :aria-checked="boite === ''" @click="boite = ''">{{ t('boite.tous') }}</button>
          <button type="button" role="radio" :aria-checked="boite === 'recu'" @click="boite = 'recu'">{{ t('boite.recus') }}</button>
          <button type="button" role="radio" :aria-checked="boite === 'envoye'" @click="boite = 'envoye'">{{ t('boite.envoyes') }}</button>
        </div>
      </SectionRepliable>
      <SectionRepliable cle="lecture" :titre="t('lecture.titre')" :resume="t(lecture === 'nonlu' ? 'lecture.nonlus' : lecture === 'lu' ? 'lecture.lus' : 'lecture.tous')">
        <div class="segments trois" role="radiogroup" :aria-label="t('lecture.titre')">
          <button type="button" role="radio" :aria-checked="lecture === ''" @click="lecture = ''">{{ t('lecture.tous') }}</button>
          <button type="button" role="radio" :aria-checked="lecture === 'nonlu'" @click="lecture = 'nonlu'">{{ t('lecture.nonlus') }}</button>
          <button type="button" role="radio" :aria-checked="lecture === 'lu'" @click="lecture = 'lu'">{{ t('lecture.lus') }}</button>
        </div>
      </SectionRepliable>
      <SectionRepliable cle="axes" :titre="t('axes.titre')" :resume="axes.map((a) => t('axe.' + a)).join(' › ')">
        <PileAxes v-model="axes" :disponibles="axesDisponibles" sans-titre @deplie="montrerBasDuFlanc" />
      </SectionRepliable>
      </div>
      <div class="pied">
        <span v-if="fond?.etat === 'encours'" class="aide fond" role="status">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="var(--acc)" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="8" stroke-dasharray="32 18" /></svg>
          {{ messageFond }}
        </span>
        <span v-else-if="fond?.etat === 'erreur'" class="aide fond-erreur" role="alert">{{ messageFond }}</span>
        <span v-else class="aide">{{ t('compte.derniere', { date: fmtDate(compte.derniereSynchro) }) }}</span>
        <!-- Acces Microsoft expire : resynchroniser ne servirait a rien, le
             bouton mene a la reconnexion du compte, deja remplie. -->
        <button v-if="fond?.etat === 'erreur' && fond.code === 'ms_reconnexion'" type="button" class="btn btn-principal"
          @click="tiroir = false; $emit('reconnecter')">{{ t('ms.reconnecter') }}</button>
        <button v-else type="button" class="btn btn-secondaire" @click="tiroir = false; $emit('synchroniser')">{{ t('compte.resynchroniser') }}</button>
        <label class="auto"><input type="checkbox" :checked="etat.synchroAuto" @change="reglerSynchroAuto($event.target.checked)"> {{ t('compte.synchroAuto.' + reglages.periodeSynchro) }}</label>
      </div>
    </nav>
    <main :class="{ 'sans-detail': !detailVisible }">
      <div class="entete">
        <span v-if="!flancVisible && !etroit" class="marque marque-entete"><Logo :taille="20" /><span>Purgatorius</span></span>
        <button v-if="etroit" type="button" class="bascule menu-tel" aria-controls="flanc" :aria-expanded="tiroir" :aria-label="t('tel.menu')" @click="tiroir = true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
        </button>
        <button v-else type="button" class="bascule" aria-controls="flanc" :aria-expanded="flancVisible" :aria-label="t(flancVisible ? 'panneaux.masquerFlanc' : 'panneaux.afficherFlanc')" :title="t(flancVisible ? 'panneaux.masquerFlanc' : 'panneaux.afficherFlanc')" @click="flancVisible = !flancVisible">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16" /><path v-if="flancVisible" d="M5.5 8h1M5.5 11h1M5.5 14h1" stroke-linecap="round" /></svg>
        </button>
        <!-- Ecran etroit : les memes blocs, en carte ou en liste. -->
        <div v-if="etroit && !revue && niveau && !enListe" class="segments vue-blocs" role="radiogroup" :aria-label="t('tel.vue')">
          <button type="button" role="radio" :aria-checked="!listeBlocs" @click="listeBlocs = false">{{ t('tel.vue.carte') }}</button>
          <button type="button" role="radio" :aria-checked="listeBlocs" @click="listeBlocs = true">{{ t('tel.vue.liste') }}</button>
        </div>
        <div class="titre">
          <div v-if="revue" class="ligne-titre">
            <button type="button" class="retour" :aria-label="t('revue.retourCarte')" @click="basculerRevue">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>{{ t('revue.carte') }}
            </button>
            <h1>{{ t('purgatoire.titre') }}</h1>
          </div>
          <nav v-else class="ariane" :aria-label="t('carte.ariane')">
            <button type="button" :class="{ courant: !chemin.length }" :aria-current="chemin.length ? undefined : 'location'" :disabled="!chemin.length && !choix" @click="remonter(0)">{{ nomRacine }}</button>
            <button v-if="libelle || enRebut" type="button" class="retirer-libelle" :aria-label="t(enRebut ? 'rebut.quitter' : 'libelles.retirer')" :title="t(enRebut ? 'rebut.quitter' : 'libelles.retirer')" @click="choisirLibelle('')">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
            </button>
            <template v-for="(f, i) in chemin" :key="i">
              <span aria-hidden="true" class="sep">›</span>
              <button type="button" :class="{ courant: i === chemin.length - 1 }" :aria-current="i === chemin.length - 1 ? 'location' : undefined" :disabled="i === chemin.length - 1 && !choix" @click="remonter(i + 1)">{{ f.libelle }}</button>
            </template>
            <template v-if="niveau && niveau.axe !== 'message'">
              <span aria-hidden="true" class="sep">›</span>
              <span class="axe">{{ t('axe.' + niveau.axe) }}</span>
            </template>
          </nav>
          <span v-if="niveau && !enListe && !revue" class="mono total">{{ fmtTaille(niveau.taille) }} {{ t('carte.estimes') }} · {{ t('carte.nbMessages', { n: fmtNombre(niveau.nombre) }) }}</span>
        </div>
        <span v-if="envoi && !enListe && !revue" role="status" class="envoi">
          {{ t(envoi.nombre > 1 ? 'purgatoire.envoyes' : 'purgatoire.envoyes1', { n: fmtNombre(envoi.nombre), taille: fmtTaille(envoi.taille) }) }}
          <button type="button" class="annuler" @click="annulerEnvoi">{{ t('purgatoire.annuler') }}</button>
        </span>
        <span class="droite">
          <BoutonPurgatoire v-if="!enRebut" :etat="etatPurgatoire" :actif="revue" @deposer="envoyerUids" @ouvrir="basculerRevue" />
          <button v-if="!etroit" type="button" class="bascule" aria-controls="detail" :aria-expanded="detailVisible" :aria-label="t(detailVisible ? 'panneaux.masquerDetail' : 'panneaux.afficherDetail')" :title="t(detailVisible ? 'panneaux.masquerDetail' : 'panneaux.afficherDetail')" @click="detailVisible = !detailVisible">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3" /><path d="M15 4v16" /><path v-if="detailVisible" d="M17.5 8h1M17.5 11h1M17.5 14h1" stroke-linecap="round" /></svg>
          </button>
        </span>
      </div>
      <div v-if="!revue" class="rang-recherche">
        <RechercheMessages v-model="recherche" v-model:texte="texte" :compte-id="compte.id" microsoft :boite="boite" :lecture="lecture" :libelle="libelle"
          :version="versionRecherche" :ailleurs="chemin.length > 0" @racine="remonter(0)" />
        <!-- Ecran large : les memes blocs, en carte ou en liste. Ici plutot que
             dans la barre du haut, qui n'a pas la place dans une fenetre etroite. -->
        <div v-if="!etroit && niveau && !enListe" class="segments vue-blocs" role="radiogroup" :aria-label="t('tel.vue')">
          <button type="button" role="radio" :aria-checked="!listeBlocs" @click="listeBlocs = false">{{ t('tel.vue.carte') }}</button>
          <button type="button" role="radio" :aria-checked="listeBlocs" @click="listeBlocs = true">{{ t('tel.vue.liste') }}</button>
        </div>
      </div>
      <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
      <div v-if="avis" class="avis" role="status">
        <span>{{ avis }}</span>
        <button v-if="avis === avisBlocages" type="button" class="annuler" @click="lettres = 'bloques'; avis = ''">{{ t('blocages.voir') }}</button>
        <button type="button" class="annuler" @click="avis = ''">{{ t('commun.compris') }}</button>
      </div>
      <div class="carte">
        <ListeMessages v-if="revue" key="revue" purgatoire :compte-id="compte.id" :fournisseur="compte.fournisseur" :chemin="[]"
          :version="versionListe" :envoi="retrait" @retirer="retirerUids" @annuler="annulerRetrait" />
        <ListeMessages v-else-if="niveau && niveau.axe === 'message'" ref="refListe" key="liste" :compte-id="compte.id" :fournisseur="compte.fournisseur" :chemin="filtres(chemin)" :boite="boite" :lecture="lecture" :recherche="recherche" :texte="texte" :libelle="libelle"
          :choisi="choix?.uid || 0" :version="versionListe" :envoi="envoi" :raccourcis="raccourcis" :sans-envoi="enRebut" @choisir="choisirMessage" @envoyer="envoyerUids" @annuler="annulerEnvoi" @actions="ouvrirMenu" @action="agirDirect" />
        <ListeBlocs v-else-if="affiche && blocsEnListe" :sans-envoi="enRebut" :par-rang="chemin.length > 0" :niveau="affiche" :metrique="metrique" :choisi="choix?.cle || ''" :choisis="clesSelection" @choisir="toucher" @entrer="entrer" />
        <CarteCanvas v-else-if="affiche" :sans-envoi="enRebut" :par-rang="chemin.length > 0" :niveau="affiche" :metrique="metrique" :choisi="choix?.cle || ''" :choisis="clesSelection" @choisir="toucher" @entrer="entrer" @taille="aire = $event" />
      </div>
      <!-- Ecran etroit : la bande decrit le bloc choisi (ou le niveau) et porte
           ce que le panneau de droite offre sur un ecran large. -->
      <div v-if="etroit && revue" class="bande">
        <div class="bande-texte">
          <span class="bande-nom">{{ t('purgatoire.titre') }}</span>
          <span v-if="etatPurgatoire" class="mono bande-valeurs">{{ fmtTaille(etatPurgatoire.taille) }} · {{ t('carte.nbMessages', { n: fmtNombre(etatPurgatoire.nombre) }) }}</span>
        </div>
        <div class="bande-boutons">
          <button type="button" class="btn btn-principal" aria-controls="detail" @click="detailOuvert = true">{{ t('tel.bilan') }}</button>
        </div>
      </div>
      <div v-else-if="etroit && niveau && !enListe && bande" class="bande">
        <div class="bande-texte">
          <span class="bande-nom"><span v-if="teinteDetail" class="pastille" :style="{ background: teinteDetail }" aria-hidden="true" />{{ titreDetail }}</span>
          <span class="mono bande-valeurs">{{ fmtTaille(bande.taille) }} · {{ t('carte.nbMessages', { n: fmtNombre(bande.nombre) }) }}</span>
          <span v-if="!choix" class="aide bande-aide">{{ t('tel.aide') }}</span>
        </div>
        <div class="bande-boutons">
          <button v-if="ouvrable" type="button" class="btn btn-secondaire" @click="entrer(choix)">{{ t('tel.ouvrir') }}</button>
          <button type="button" class="btn btn-secondaire" aria-controls="detail" @click="detailOuvert = true">{{ t('tel.detail') }}</button>
          <button v-if="envoyable" type="button" class="btn btn-principal" :aria-label="t('purgatoire.envoyer')" @click="envoyerChoix"><IconePurgatoire />{{ t('purgatoire.titre') }}</button>
        </div>
      </div>
    </main>
    <BilanPurgatoire v-if="revue" v-show="etroit ? detailOuvert : detailVisible" id="detail" :plein="etroit" @fermer="detailOuvert = false" :etat="etatPurgatoire" :avancement="corbeille" :outlook="microsoft ? apercuOutlook : null" :lecture-seule="lectureSeule(compte)" :occupe="fond?.etat === 'encours'"
      @vider="viderPurgatoire" @corbeille="mettreALaCorbeille" @vidage="viderCorbeille" />
    <PanneauDetail v-else v-show="etroit ? detailOuvert : detailVisible" id="detail" :plein="etroit" @fermer="detailOuvert = false" :detail="detail" :titre="titreDetail" :sous-titre="sousTitreDetail" :part="part"
      :adresse="compte.adresse" :fournisseur="compte.fournisseur" :compte-id="compte.id" :uid="choix?.message ? choix.uid : 0" :demande-apercu="demandeApercu" :teinte="teinteDetail" :envoyable="envoyable" :cumul="cumulSelection" @envoyer="envoyerChoix" />
    <MenuContextuel v-if="menu" :x="menu.x" :y="menu.y" :titre="titreMenu" :entrees="entreesMenu" @choisir="choisirAction" @fermer="menu = null" />
    <ActionsMessages v-if="actions" :key="actions.type + actions.uids.length + ':' + actions.uids[0]" :compte-id="compte.id" :type="actions.type" :uids="actions.uids" @fermer="actions = null" @change="apresActions" />
    <SignalementMessages v-if="signalement" :key="'sig' + signalement.uids.length + ':' + signalement.uids[0]" :compte-id="compte.id" :uids="signalement.uids" :ecrit="indesirables"
      @fermer="signalement = null" @change="apresActions" @reglages="signalement = null; ouvrirAdministration('signalspam')" />
    <Administration v-if="administration" :synchro-auto="etat.synchroAuto" :onglet="ongletAdmin" @fermer="administration = false" @change="emit('recharger')" />
    <VidageIndesirables v-if="vidage" :key="vidage" :compte-id="compte.id" :role="vidage" @fermer="vidage = ''" @change="apresActions" />
    <EcranLettres v-if="lettres" :compte-id="compte.id" :onglet="lettres" :ecrit="indesirables" @fermer="lettres = ''" @change="apresActions" />
  </div>
</template>

<style scoped>
/* dvh : sur telephone, la hauteur reellement visible (barre d'adresse du
   navigateur deduite) ; 100vh sert de repli a qui ne connait pas dvh. */
.coque { position: relative; height: 100vh; height: 100dvh; display: flex; overflow: hidden; }
/* Bouton Administration : dans le coin en haut a droite de la fenetre, sur le
   panneau de droite s'il est affiche ; sinon la barre du haut lui laisse la
   place. */
.replis { display: flex; flex-direction: column; gap: 12px; }
.admin { position: absolute; top: 8px; right: 10px; z-index: 6; width: 30px; height: 30px; }
.sans-detail .entete { padding-right: 34px; }
/* position: relative : la colonne contient tout ce qu'elle porte, y compris
   ce qui est place en absolu (textes pour lecteurs d'ecran). Sans cela, un tel
   element situe sous le bas de la fenetre agrandit la page, qui se met a
   defiler tout entiere. */
.flanc { position: relative; flex: 0 0 248px; background: var(--flanc); border-right: 1px solid var(--trait); padding: 16px 12px; box-sizing: border-box; display: flex; flex-direction: column; gap: 24px; overflow-y: auto; }
.marque { display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 8px; font-size: 16px; font-weight: 600; }
section { display: flex; flex-direction: column; gap: 4px; }
h2 { margin: 0 0 4px; padding: 0 8px; font-size: 13px; font-weight: 500; color: var(--muet); }
.rangee { position: relative; display: flex; align-items: center; border-radius: 8px; }
.rangee.actif { background: var(--releve); box-shadow: inset 0 0 0 1px var(--trait); }
.rangee .ligne-compte { flex: 1 1 auto; min-width: 0; }
.plus { display: inline-flex; align-items: center; justify-content: center; width: 28px; height: 28px; margin-right: 4px; border: 0; border-radius: 6px; background: transparent; color: var(--muet); padding: 0; opacity: 0; }
.rangee:hover .plus, .rangee.actif .plus, .plus:focus-visible, .plus[aria-expanded="true"] { opacity: 1; }
.plus:hover { background: var(--carte); color: var(--txt); }
.marque-entete { padding: 0 4px 0 0; }
.bascule { display: inline-flex; align-items: center; justify-content: center; width: 32px; height: 32px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); padding: 0; flex-shrink: 0; }
.bascule:hover { background: var(--releve); color: var(--txt); }
.droite { display: flex; align-items: center; gap: 8px; margin-left: auto; }
.ligne-compte { display: flex; align-items: center; gap: 12px; min-height: 44px; padding: 4px 8px; border-radius: 8px; border: 0; background: transparent; text-align: left; color: var(--txt); }
.ligne-compte[aria-pressed="true"] { background: transparent; }
.point { width: 10px; height: 10px; border-radius: 50%; flex-shrink: 0; }
.textes { display: flex; flex-direction: column; min-width: 0; }
.nom { font-weight: 500; }
.adresse { font-size: 12px; color: var(--sec); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ajouter { display: flex; align-items: center; gap: 12px; min-height: 36px; padding: 0 8px; border-radius: 8px; border: 0; background: transparent; color: var(--sec); }
.segments.trois { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.segments { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px; padding: 4px; border-radius: 10px; background: var(--releve); }
.segments button { min-height: 28px; border: 0; border-radius: 6px; background: transparent; color: var(--sec); font-size: 13px; }
.segments button[aria-checked="true"] { background: var(--carte); color: var(--txt); font-weight: 500; box-shadow: var(--ombre-petite); }
/* Le pied reste visible quand le flanc defile (longue liste de dossiers). */
.pied { margin-top: auto; display: flex; flex-direction: column; gap: 8px; padding: 12px 8px 16px; margin-bottom: -16px; position: sticky; bottom: -16px; background: var(--flanc); }
.fond { display: inline-flex; align-items: center; gap: 8px; }
/* Seule boucle admise (unslop) : elle signale un traitement reellement en cours. */
.fond svg { flex-shrink: 0; animation: tourner 1s linear infinite; }
@keyframes tourner { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) { .fond svg { animation: none; } }
.fond-erreur { color: var(--erreur); }
.auto { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--sec); cursor: pointer; }
.auto input { width: 14px; height: 14px; margin: 0; }
main { flex: 1 1 auto; min-width: 0; padding: 16px 24px 24px; box-sizing: border-box; display: flex; flex-direction: column; gap: 16px; }
.entete { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; min-height: 32px; flex-shrink: 0; }
.titre { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.ligne-titre { display: flex; align-items: center; gap: 12px; }
.ariane { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 14px; min-width: 0; }
.ariane button { border: 0; background: transparent; padding: 0; color: var(--sec); font-size: 14px; max-width: 280px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ariane button.courant { color: var(--txt); font-weight: 500; opacity: 1; }
.ariane button:disabled { cursor: default; }
/* Croix qui retire le filtre par libelle, apres la racine du fil. */
.ariane .retirer-libelle { display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 22px; margin-left: -4px; border-radius: 6px; color: var(--sec); overflow: visible; }
.ariane .retirer-libelle:hover { background: var(--releve); color: var(--txt); }
.sep { color: var(--muet); }
.retour { display: inline-flex; align-items: center; gap: 4px; min-height: 32px; padding: 0 8px 0 4px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); font-size: 14px; }
.retour:hover { background: var(--releve); color: var(--txt); }
h1 { margin: 0; font-size: 16px; font-weight: 500; }
.axe { color: var(--muet); }
.total { font-size: 12px; color: var(--muet); }
.envoi { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; }
.annuler { min-height: 32px; padding: 0 10px; border: 0; border-radius: 8px; background: transparent; color: var(--acc); font-size: 13px; font-weight: 500; box-shadow: inset 0 0 0 1px var(--trait); }
.carte { flex: 1 1 auto; min-height: 0; }
/* La recherche et, sur ecran large, le choix carte ou liste : sur un rang,
   ou sur deux quand la colonne est trop etroite. */
.rang-recherche { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: flex-end; gap: 8px 12px; flex-shrink: 0; min-width: 0; }
.rang-recherche > .recherche { flex: 1 1 240px; }
.rang-recherche .vue-blocs button { min-height: 32px; }
.erreur { margin: 0; padding: 12px; border-radius: 10px; background: var(--erreur-doux); color: var(--erreur); }
.lecture-seule { margin: 0; padding: 8px 10px; border-radius: 8px; background: var(--releve); color: var(--sec); font-size: 12px; line-height: 18px; }
.avis { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 8px 8px 12px; border-radius: 10px; background: var(--releve); color: var(--txt); font-size: 13px; line-height: 20px; }
.avis .annuler { flex-shrink: 0; }

/* ---------- Ecran etroit (telephone ; voir ecran.js) ----------
   Une colonne : la colonne de gauche est un tiroir par-dessus la carte, la
   barre du haut tient sur deux rangs (boutons, puis fil d'Ariane), et une
   bande sous la carte decrit le bloc choisi. */
.voile-tiroir { position: fixed; inset: 0; z-index: 24; background: rgba(0, 0, 0, 0.32); }
.fermer-tiroir { margin-left: auto; width: 40px; height: 40px; }
.vue-blocs { display: inline-grid; grid-template-columns: repeat(2, auto); }
.vue-blocs button { padding: 0 14px; }
.bande { flex: 0 0 auto; display: flex; flex-direction: column; gap: 8px; padding: 10px 12px; border-radius: 12px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait); }
.bande-texte { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.bande-nom { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bande-nom .pastille { display: inline-block; width: 12px; height: 12px; margin-right: 8px; border-radius: 3px; vertical-align: -1px; }
.bande-valeurs { font-size: 12px; color: var(--sec); }
.bande-aide { margin-top: 2px; }
.bande-boutons { display: flex; gap: 8px; }
.bande-boutons .btn { flex: 1 1 0; min-width: 0; min-height: 44px; padding: 0 6px; gap: 6px; }
.bande-boutons .btn-principal { flex-grow: 1.4; }
.bande-boutons .btn svg { flex-shrink: 0; }
:root[data-etroit] .flanc { position: fixed; top: 0; bottom: 0; left: 0; z-index: 25; flex: none; width: min(86vw, 320px); border-right: 0; padding: 12px; gap: 20px; box-shadow: 0 0 32px rgba(0, 0, 0, 0.24); overscroll-behavior: contain; }
:root[data-etroit] .marque { min-height: 40px; }
:root[data-etroit] .ligne-compte { min-height: 48px; }
:root[data-etroit] .ajouter { min-height: 44px; }
:root[data-etroit] .plus { opacity: 1; width: 40px; height: 40px; }
:root[data-etroit] .segments button { min-height: 36px; }
:root[data-etroit] .auto { min-height: 32px; font-size: 13px; }
:root[data-etroit] .auto input { width: 20px; height: 20px; }
:root[data-etroit] .pied { margin-bottom: -12px; bottom: -12px; padding-bottom: 12px; }
:root[data-etroit] main { padding: 8px 10px 10px; gap: 10px; }
:root[data-etroit] .entete { gap: 8px; padding-right: 44px; }
:root[data-etroit] .admin { top: 10px; right: 8px; width: 40px; height: 40px; }
:root[data-etroit] .menu-tel { width: 40px; height: 40px; }
:root[data-etroit] .titre { order: 5; flex: 1 1 100%; }
:root[data-etroit] .envoi { order: 6; flex: 1 1 100%; justify-content: space-between; }
:root[data-etroit] .ariane { gap: 4px 8px; }
:root[data-etroit] .ariane button { max-width: 62vw; min-height: 32px; }
:root[data-etroit] .ariane .retirer-libelle { width: 32px; height: 32px; }
:root[data-etroit] .retour { min-height: 40px; }
:root[data-etroit] .annuler { min-height: 40px; }
:root[data-etroit] .avis { flex-wrap: wrap; }
/* Peu de hauteur (telephone couche) : la carte garde une hauteur utile et la
   colonne defile au besoin ; la bande tient sur un rang. */
:root[data-etroit] main { overflow-y: auto; }
:root[data-etroit] .carte { min-height: 200px; }
@media (max-height: 480px) {
  /* La barre du haut reste en place quand la colonne defile : le bouton
     Administration, pose dans le coin de la fenetre, lui reste aligne. */
  :root[data-etroit] .entete { position: sticky; top: 0; z-index: 5; margin: -8px -10px 0; padding: 8px 54px 4px 10px; background: var(--bg); }
  :root[data-etroit] .bande { flex-direction: row; align-items: center; gap: 12px; padding: 8px 12px; }
  :root[data-etroit] .bande-texte { flex: 1 1 auto; }
  :root[data-etroit] .bande-aide { display: none; }
  :root[data-etroit] .bande-boutons { flex: 0 0 auto; }
  :root[data-etroit] .bande-boutons .btn { flex: 0 0 auto; padding: 0 14px; }
}
</style>
