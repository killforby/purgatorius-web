package web

// Evenements du moteur vers l'interface (avancement d'une synchro, fin d'une
// ecriture...), pousses au navigateur par un flux « server-sent events ».
// Les derniers evenements sont gardes : un navigateur qui se reconnecte
// reprend ou il en etait, au lieu de rester sur un avancement fige.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// tamponEvenements : evenements gardes pour les reconnexions.
	tamponEvenements = 2048
	// abonnesMax : flux ouverts en meme temps (onglets, appareils).
	abonnesMax = 32
	// battement : un flux sans evenement recoit un signe de vie a ce rythme.
	battement = 20 * time.Second
)

// Diffuseur recoit les evenements du moteur et les sert aux navigateurs.
type Diffuseur struct {
	mu sync.Mutex
	// epoque : propre a ce demarrage du serveur. Un navigateur qui se
	// reconnecte apres un redemarrage le voit changer et recharge la page.
	epoque string
	// tampon[i] : evenement numero premier+i, deja en JSON.
	tampon  [][]byte
	premier uint64
	// reveil est ferme a chaque publication, puis remplace.
	reveil  chan struct{}
	abonnes int
	// fin est ferme par Fermer : les flux ouverts sur ce diffuseur
	// s'arretent (moteur arrete ou relance).
	fin       chan struct{}
	fermeture sync.Once
}

// NouveauDiffuseur rend un diffuseur vide.
func NouveauDiffuseur() *Diffuseur {
	brut := make([]byte, 8)
	_, _ = rand.Read(brut)
	return &Diffuseur{epoque: hex.EncodeToString(brut), premier: 1, reveil: make(chan struct{}), fin: make(chan struct{})}
}

// Fermer met fin aux flux ouverts sur ce diffuseur. Sans effet la seconde
// fois ; publier apres coup ne casse rien.
func (d *Diffuseur) Fermer() { d.fermeture.Do(func() { close(d.fin) }) }

// Publier diffuse un evenement. Peut etre appele de plusieurs goroutines.
func (d *Diffuseur) Publier(nom string, donnees any) {
	brut, err := json.Marshal(struct {
		Nom     string `json:"nom"`
		Donnees any    `json:"donnees"`
	}{nom, donnees})
	if err != nil {
		log.Printf("web : evenement %s non diffuse (%v)", nom, err)
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.tampon = append(d.tampon, brut)
	if trop := len(d.tampon) - tamponEvenements; trop > 0 {
		d.tampon = append([][]byte(nil), d.tampon[trop:]...)
		d.premier += uint64(trop)
	}
	close(d.reveil)
	d.reveil = make(chan struct{})
}

// suivant : numero que portera le prochain evenement.
func (d *Diffuseur) suivant() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.premier + uint64(len(d.tampon))
}

// depuis rend les evenements de numero n et suivants. perdu : certains ne
// sont plus gardes (le navigateur doit repartir de l'etat du moteur). reveil
// est ferme a la prochaine publication.
func (d *Diffuseur) depuis(n uint64) (evenements [][]byte, perdu bool, reveil <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if n < d.premier {
		return nil, true, d.reveil
	}
	if i := n - d.premier; i < uint64(len(d.tampon)) {
		evenements = append(evenements, d.tampon[i:]...)
	}
	return evenements, false, d.reveil
}

// reprise lit l'en-tete Last-Event-ID (« epoque:numero ») : le numero du
// premier evenement a renvoyer. Sans en-tete, ou d'une autre epoque : le
// flux part de maintenant.
func (d *Diffuseur) reprise(dernier string) uint64 {
	if epoque, numero, ok := strings.Cut(dernier, ":"); ok && epoque == d.epoque {
		if n, err := strconv.ParseUint(numero, 10, 64); err == nil && n < d.suivant() {
			return n + 1
		}
	}
	return d.suivant()
}

func (d *Diffuseur) abonner() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.abonnes >= abonnesMax {
		return false
	}
	d.abonnes++
	return true
}

func (d *Diffuseur) desabonner() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.abonnes--
}
