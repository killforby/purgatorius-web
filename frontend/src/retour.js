// Bouton (ou geste) Retour du telephone, dans la version web sur ecran
// etroit : il referme ce qui est ouvert (menu, fenetre, detail, tiroir) ou
// remonte d'un niveau dans la carte, au lieu de quitter Purgatorius.
//
// Le navigateur ne dit rien du bouton Retour lui-meme : il recule d'une entree
// dans son historique. On y tient donc autant d'entrees que de choses a
// refermer. Chaque ecran declare une source : sa profondeur (combien de choses
// sont ouvertes chez lui) et de quoi reculer d'un cran. A chaque changement,
// l'historique est ajuste : entrees ajoutees quand quelque chose s'ouvre,
// retirees quand cela se referme autrement que par Retour.
//
// Les navigateurs sautent, au bouton Retour, les entrees posees sans geste de
// la personne (pour qu'une page ne puisse pas la retenir). Ici, une entree
// n'est posee qu'a la suite d'un appui, qui ouvre quelque chose.
//
// Hors de la version web ou sur ecran large, la profondeur voulue est nulle :
// l'historique n'est jamais touche.
import { nextTick, watch } from 'vue';
import { etroit } from './ecran.js';
import { modeWeb } from './web.js';

const sources = []; // { profondeur: () => nombre, reculer: () => void }, dans l'ordre de leur declaration
let reel = 0; // entrees posees dans l'historique au-dessus de celle de la page
let enVol = false; // un deplacement demande d'ici est en route (il arrive par popstate)
let garde = 0; // minuterie : le deplacement en route n'est jamais arrive

const actif = () => modeWeb && etroit.value;

function voulu() {
  if (!actif()) return 0;
  return sources.reduce((s, x) => s + Math.max(0, x.profondeur() | 0), 0);
}

// Position dans nos entrees, lue sur l'entree courante (0 : celle de la page).
function position(etat) {
  const n = etat && typeof etat === 'object' ? etat.purgatorius : 0;
  return Number.isInteger(n) && n > 0 ? n : 0;
}

// deplacer : n entrees en arriere (n < 0) ou en avant. Le navigateur le fait
// plus tard et l'annonce par popstate ; si l'annonce ne vient pas, on repart de
// l'entree ou l'on se trouve, pour ne pas rester bloque.
const ATTENTE_DEPLACEMENT = 1500; // ms
function deplacer(n) {
  enVol = true;
  clearTimeout(garde);
  garde = setTimeout(() => {
    if (!enVol) return;
    enVol = false;
    reel = position(window.history.state);
    ajuster();
  }, ATTENTE_DEPLACEMENT);
  window.history.go(n);
}

function ajuster() {
  if (enVol) return; // repris a l'arrivee du deplacement en route
  const v = voulu();
  while (reel < v) {
    reel++;
    window.history.pushState({ purgatorius: reel }, '');
  }
  if (reel > v) {
    const n = reel - v;
    reel = v;
    deplacer(-n);
  }
}

function auRetour(ev) {
  const ici = position(ev.state);
  if (enVol) {
    // Notre propre deplacement : rien a refermer.
    enVol = false;
    clearTimeout(garde);
    reel = ici;
    ajuster();
    return;
  }
  const quittee = reel;
  reel = ici;
  // Retour de la personne (un cran, ou plusieurs par un appui long) : on
  // referme, de la derniere source declaree a la premiere, jusqu'a ce que ce
  // qui reste ouvert tienne dans l'historique. Une source qui refuse de
  // reculer (operation en cours) arrete la boucle.
  for (let garde = 0; garde < 64 && voulu() > reel; garde++) {
    const avant = voulu();
    const s = [...sources].reverse().find((x) => x.profondeur() > 0);
    if (!s) break;
    s.reculer();
    if (voulu() >= avant) break;
  }
  // Refus : on revient a l'entree quittee, qui existe encore devant, plutot
  // que d'en poser une neuve. Une entree posee sans geste de la personne
  // serait sautee par le bouton Retour du navigateur, et les notres avec.
  const v = voulu();
  if (v > reel && quittee > reel) {
    const n = Math.min(v, quittee) - reel;
    reel += n;
    deplacer(n);
    return;
  }
  nextTick(ajuster);
}

let branche = false;
function brancher() {
  if (branche || typeof window === 'undefined') return;
  branche = true;
  // Page rechargee au milieu de nos entrees : on repart de la ou l'on est.
  reel = position(window.history.state);
  window.addEventListener('popstate', auRetour);
  watch(etroit, () => nextTick(ajuster));
}

// declarerRetour : a appeler dans le setup d'un ecran. profondeur est lue a
// chaque changement de ce qu'elle observe ; reculer referme une chose (la
// plus recente). Rend de quoi retirer la source (au demontage de l'ecran).
export function declarerRetour(profondeur, reculer) {
  brancher();
  const source = { profondeur, reculer };
  sources.push(source);
  const arreter = watch(profondeur, () => nextTick(ajuster), { flush: 'post' });
  nextTick(ajuster);
  return () => {
    arreter();
    const i = sources.indexOf(source);
    if (i >= 0) sources.splice(i, 1);
    nextTick(ajuster);
  };
}
