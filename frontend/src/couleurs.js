// Teintes des blocs : palette « Bonbon » (E), vive et claire, choisie par
// l'utilisateur parmi huit candidates (contre l'avis d'unslop, qui preferait des
// teintes douces). La meme en clair et en sombre ; le texte passe en blanc ou
// en noir selon le contraste.
//
// A la racine, une teinte par domaine, stable (hachage du nom). Dans un
// sous-niveau, les teintes suivent le rang des blocs (du plus gros au plus
// petit) : les douze plus gros ont des teintes toutes differentes, au lieu
// d'heriter tous de celle du domaine parent.
//
// Mode daltonien (ecran Administration) : la palette d'Okabe et Ito, faite
// pour rester distincte sans la perception du rouge et du vert. Elle n'a que
// sept teintes : au-dela, elles reviennent, et le libelle de chaque bloc fait
// le reste.
import { apparence, estSombre } from './apparence.js';

const bonbon = ['#60A5FA', '#34D399', '#FBBF24', '#F87171', '#A78BFA', '#F472B6', '#2DD4BF', '#FB923C', '#818CF8', '#A3E635', '#22D3EE', '#FACC15'];
const okabeIto = ['#56B4E9', '#E69F00', '#009E73', '#F0E442', '#0072B2', '#D55E00', '#CC79A7'];

export { estSombre };

// parRang : les teintes d'un niveau suivent-elles le rang de ses blocs ? Oui
// dans un sous-niveau ; partout en mode daltonien, ou des voisins de meme
// teinte se distinguent mal (la palette n'a que sept teintes, et le hachage
// des noms en donne souvent la meme a deux blocs qui se touchent).
export function parRang(sousNiveau) {
  return sousNiveau || apparence.daltonien;
}

// teintes : la palette en vigueur.
export function teintes() {
  return apparence.daltonien ? okabeIto : bonbon;
}

function hachage(s) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619); }
  return h >>> 0;
}

// rang : position du bloc dans son niveau, ou -1 a la racine.
export function couleurBloc(noeud, rang = -1) {
  if (noeud.autres) return estSombre() ? '#3A3A3E' : '#C9CED6';
  const palette = teintes();
  if (rang >= 0) return palette[rang % palette.length];
  return palette[hachage(noeud.domaine || noeud.cle) % palette.length];
}

// encreSur : texte lisible sur une couleur de fond (contraste WCAG le plus fort).
export function encreSur(hex) {
  const n = parseInt(hex.slice(1), 16);
  const lin = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
  const L = 0.2126 * lin(n >> 16) + 0.7152 * lin((n >> 8) & 255) + 0.0722 * lin(n & 255);
  return 1.05 / (L + 0.05) >= (L + 0.05) / 0.05 ? '#FFFFFF' : '#171717';
}

// Pastilles proposees pour la couleur d'un compte (palette « Bonbon »).
export const COULEURS_COMPTE = [
  { cle: 'bleu', hex: '#60A5FA' }, { cle: 'vert', hex: '#34D399' }, { cle: 'ambre', hex: '#FBBF24' },
  { cle: 'rouge', hex: '#F87171' }, { cle: 'violet', hex: '#A78BFA' }, { cle: 'rose', hex: '#F472B6' },
];
