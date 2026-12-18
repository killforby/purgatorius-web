package web

// Limite des essais de connexion.
//
// Un essai est reserve avant d'etre examine, et un essai en cours d'examen
// compte autant qu'un echec deja retenu : une rafale d'essais simultanes ne
// passe pas plus nombreuse qu'une suite d'essais. Apres quelques mots de
// passe refuses, les essais suivants du meme poste sont refuses sans etre
// examines, pendant une attente qui double a chaque nouvel echec. Une limite
// d'ensemble couvre le cas ou les essais viennent de nombreux postes.
//
// Chaque echec est retenu avec le compte qu'il visait. Une connexion reussie
// n'efface que les echecs de son poste sur son propre compte : se connecter a
// son compte ne rend pas d'essais sur celui d'un autre.

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

const (
	// essaisLibres : echecs retenus d'un poste avant la premiere attente.
	essaisLibres = 5
	// essaisLibresEnsemble : echecs retenus, tous postes confondus.
	essaisLibresEnsemble = 20
	attenteBase          = 30 * time.Second
	attenteMax           = 15 * time.Minute
	// attenteOccupe : attente annoncee a un essai refuse parce que d'autres
	// sont deja en cours d'examen.
	attenteOccupe = 2 * time.Second
	// postesMax borne la memoire : au-dela, les postes les plus anciens sont
	// oublies.
	postesMax = 4096
	// oubliApres : un echec n'est plus retenu passe ce temps (un poste sans
	// echec depuis repart de zero ; la limite d'ensemble glisse d'autant).
	oubliApres = 24 * time.Hour
	// comptesParPosteMax : comptes vises retenus pour un meme poste. Les
	// echecs sur d'autres comptes vont a une entree commune, qu'aucune
	// reussite n'efface.
	comptesParPosteMax = 32
	// ensembleMax borne la memoire de la limite d'ensemble.
	ensembleMax = 1024
)

// compteDe : la cle du compte vise par un essai (l'identifiant saisi, connu
// ou non du serveur). Une empreinte : la saisie n'est pas gardee.
func compteDe(identifiant string) string {
	h := sha256.Sum256([]byte(identifiant))
	return hex.EncodeToString(h[:12])
}

// palier : l'attente apres le cran-ieme echec au-dela des essais libres
// (30 s, 1, 2, 4, 8 min, puis le plafond).
func palier(cran int) time.Duration {
	if cran < 0 {
		return 0
	}
	if cran < 6 {
		return min(attenteBase<<cran, attenteMax)
	}
	return attenteMax
}

// permis : essais qui peuvent etre en cours d'examen en meme temps, apres
// echecs echecs retenus, quand libres sont permis avant la premiere attente.
func permis(echecs, libres int) int {
	if echecs < libres {
		return libres - echecs
	}
	return 1
}

// suivi : les essais d'un poste.
type suivi struct {
	// echecs : echecs retenus (la somme de par).
	echecs int
	// par : echecs retenus, par compte vise ("" : l'entree commune).
	par map[string]int
	// enCours : essais reserves, pas encore juges.
	enCours int
	jusqua  time.Time // essais refuses jusque-la
	vu      time.Time // dernier echec
}

// echecRetenu : un echec dans la limite d'ensemble.
type echecRetenu struct {
	quand         time.Time
	poste, compte string
}

type garde struct {
	mu       sync.Mutex
	parPoste map[string]*suivi
	// ensemble : les echecs retenus de tous les postes, du plus ancien au
	// plus recent.
	ensemble        []echecRetenu
	ensembleEnCours int
	ensembleJusqua  time.Time
	maintenant      func() time.Time
}

func nouvelleGarde(maintenant func() time.Time) *garde {
	return &garde{parPoste: map[string]*suivi{}, maintenant: maintenant}
}

// rafraichir oublie ce qui est trop ancien : les echecs d'ensemble, et le
// poste s'il n'a rien eu depuis oubliApres (g.mu tenu). Rend le suivi du
// poste, nil s'il n'y en a pas.
func (g *garde) rafraichir(n time.Time, poste string) *suivi {
	debut := 0
	for debut < len(g.ensemble) && n.Sub(g.ensemble[debut].quand) > oubliApres {
		debut++
	}
	if debut > 0 {
		g.ensemble = append(g.ensemble[:0], g.ensemble[debut:]...)
	}
	v := g.parPoste[poste]
	if v != nil && v.enCours == 0 && n.Sub(v.vu) > oubliApres {
		delete(g.parPoste, poste)
		v = nil
	}
	return v
}

// attente : temps pendant lequel les essais de ce poste sont encore refuses
// (0 : un essai peut etre presente).
func (g *garde) attente(poste string) time.Duration {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reste(n, g.rafraichir(n, poste))
}

// reste : l'attente en cours pour ce poste (g.mu tenu).
func (g *garde) reste(n time.Time, v *suivi) time.Duration {
	d := g.ensembleJusqua.Sub(n)
	if v != nil {
		d = max(d, v.jusqua.Sub(n))
	}
	return max(d, 0)
}

// entrer reserve un essai de ce poste. ok : l'essai peut etre examine, et son
// issue doit etre rendue par echec, succes ou abandon. Sinon d est l'attente avant
// un nouvel essai : le poste ou l'ensemble attendent, ou assez d'essais sont
// deja en cours d'examen.
func (g *garde) entrer(poste string) (d time.Duration, ok bool) {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.rafraichir(n, poste)
	if d := g.reste(n, v); d > 0 {
		return d, false
	}
	echecs, enCours := 0, 0
	if v != nil {
		echecs, enCours = v.echecs, v.enCours
	}
	if enCours >= permis(echecs, essaisLibres) || g.ensembleEnCours >= permis(len(g.ensemble), essaisLibresEnsemble) {
		return attenteOccupe, false
	}
	if v == nil {
		v = g.nouveau(n, poste)
	}
	v.enCours++
	g.ensembleEnCours++
	return 0, true
}

// nouveau ouvre le suivi d'un poste (g.mu tenu).
func (g *garde) nouveau(n time.Time, poste string) *suivi {
	if len(g.parPoste) >= postesMax {
		g.elaguer(n)
	}
	v := &suivi{par: map[string]int{}}
	g.parPoste[poste] = v
	return v
}

// sortir rend la reservation prise par entrer (g.mu tenu). Rend le suivi du
// poste, rouvert s'il a ete oublie entre-temps.
func (g *garde) sortir(n time.Time, poste string) *suivi {
	if g.ensembleEnCours > 0 {
		g.ensembleEnCours--
	}
	v := g.parPoste[poste]
	if v == nil {
		v = g.nouveau(n, poste)
	}
	if v.enCours > 0 {
		v.enCours--
	}
	return v
}

// abandon : l'essai reserve n'a pas ete juge (demande interrompue). Rien
// n'est retenu.
func (g *garde) abandon(poste string) {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	if v := g.sortir(n, poste); v.echecs == 0 && v.enCours == 0 {
		delete(g.parPoste, poste)
	}
}

// echec : l'essai reserve a ete refuse.
func (g *garde) echec(poste, compte string) {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.sortir(n, poste)
	if _, connu := v.par[compte]; !connu && len(v.par) >= comptesParPosteMax {
		compte = ""
	}
	v.par[compte]++
	v.echecs++
	v.vu = n
	if v.echecs >= essaisLibres {
		v.jusqua = n.Add(palier(v.echecs - essaisLibres))
	}
	if len(g.ensemble) >= ensembleMax {
		g.ensemble = append(g.ensemble[:0], g.ensemble[1:]...)
	}
	g.ensemble = append(g.ensemble, echecRetenu{n, poste, compte})
	if k := len(g.ensemble); k >= essaisLibresEnsemble {
		g.ensembleJusqua = n.Add(palier(k - essaisLibresEnsemble))
	}
}

// succes : l'essai reserve a reussi. Les echecs de ce poste sur ce compte ne
// sont plus retenus ; ceux qui visaient un autre compte le restent.
func (g *garde) succes(poste, compte string) {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.sortir(n, poste)
	if k := v.par[compte]; k > 0 && compte != "" {
		v.echecs -= k
		delete(v.par, compte)
		autres := g.ensemble[:0]
		for _, e := range g.ensemble {
			if e.poste != poste || e.compte != compte {
				autres = append(autres, e)
			}
		}
		g.ensemble = autres
	}
	if v.echecs < essaisLibres {
		v.jusqua = time.Time{}
	}
	if v.echecs == 0 && v.enCours == 0 {
		delete(g.parPoste, poste)
	}
	if len(g.ensemble) < essaisLibresEnsemble {
		g.ensembleJusqua = time.Time{}
	}
}

// elaguer oublie les postes qui n'attendent plus rien, puis au besoin les
// plus anciens (g.mu tenu). Un poste dont un essai est en cours est garde.
func (g *garde) elaguer(n time.Time) {
	for p, v := range g.parPoste {
		if v.enCours == 0 && n.After(v.jusqua) && n.Sub(v.vu) > time.Hour {
			delete(g.parPoste, p)
		}
	}
	for len(g.parPoste) >= postesMax {
		var ancien string
		var quand time.Time
		trouve := false
		for p, v := range g.parPoste {
			if v.enCours == 0 && (!trouve || v.vu.Before(quand)) {
				ancien, quand, trouve = p, v.vu, true
			}
		}
		if !trouve {
			return
		}
		delete(g.parPoste, ancien)
	}
}
