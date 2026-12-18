package web

// Limite des essais de connexion. Apres quelques mots de passe refuses de
// suite, les essais suivants du meme poste sont refuses sans meme etre
// examines, pendant une attente qui double a chaque nouvel echec. Une limite
// d'ensemble couvre le cas ou les essais viennent de nombreux postes.

import (
	"sync"
	"time"
)

const (
	// essaisLibres : echecs de suite d'un poste avant la premiere attente.
	essaisLibres = 5
	// essaisLibresEnsemble : echecs de suite, tous postes confondus.
	essaisLibresEnsemble = 20
	attenteBase          = 30 * time.Second
	attenteMax           = 15 * time.Minute
	// postesMax borne la memoire : au-dela, les postes les plus anciens sont
	// oublies.
	postesMax = 4096
	// oubliApres : un poste sans essai depuis ce temps repart de zero.
	oubliApres = 24 * time.Hour
)

type verrou struct {
	echecs int
	jusqua time.Time // essais refuses jusque-la
	vu     time.Time // dernier essai
}

// compter note un echec ; libres : echecs permis avant la premiere attente.
func (v *verrou) compter(n time.Time, libres int) {
	v.echecs++
	v.vu = n
	if v.echecs < libres {
		return
	}
	attente := attenteMax
	if cran := v.echecs - libres; cran < 6 { // 30 s, 1, 2, 4, 8 min, puis le plafond
		attente = min(attenteBase<<cran, attenteMax)
	}
	v.jusqua = n.Add(attente)
}

type garde struct {
	mu         sync.Mutex
	parPoste   map[string]*verrou
	ensemble   verrou
	maintenant func() time.Time
}

func nouvelleGarde(maintenant func() time.Time) *garde {
	return &garde{parPoste: map[string]*verrou{}, maintenant: maintenant}
}

// attente : temps pendant lequel les essais de ce poste sont encore refuses
// (0 : un essai peut etre examine).
func (g *garde) attente(poste string) time.Duration {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	d := g.ensemble.jusqua.Sub(n)
	if v := g.parPoste[poste]; v != nil {
		d = max(d, v.jusqua.Sub(n))
	}
	return max(d, 0)
}

// echec note un essai refuse de ce poste.
func (g *garde) echec(poste string) {
	n := g.maintenant()
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.parPoste[poste]
	if v == nil || n.Sub(v.vu) > oubliApres {
		if len(g.parPoste) >= postesMax {
			g.elaguer(n)
		}
		v = &verrou{}
		g.parPoste[poste] = v
	}
	v.compter(n, essaisLibres)
	if n.Sub(g.ensemble.vu) > oubliApres {
		g.ensemble = verrou{}
	}
	g.ensemble.compter(n, essaisLibresEnsemble)
}

// succes : la connexion a reussi, les compteurs repartent de zero.
func (g *garde) succes(poste string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.parPoste, poste)
	g.ensemble = verrou{}
}

// elaguer oublie les postes qui n'attendent plus rien, puis au besoin les
// plus anciens (g.mu tenu).
func (g *garde) elaguer(n time.Time) {
	for p, v := range g.parPoste {
		if n.After(v.jusqua) && n.Sub(v.vu) > time.Hour {
			delete(g.parPoste, p)
		}
	}
	for len(g.parPoste) >= postesMax {
		var ancien string
		var quand time.Time
		for p, v := range g.parPoste {
			if ancien == "" || v.vu.Before(quand) {
				ancien, quand = p, v.vu
			}
		}
		delete(g.parPoste, ancien)
	}
}
