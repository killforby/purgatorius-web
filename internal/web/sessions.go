package web

// Sessions ouvertes par une connexion reussie. Le navigateur garde un jeton
// tire au hasard (cookie) ; le serveur n'en garde que le hache. Chaque
// session appartient a une personne et porte le sceau de ses identifiants au
// moment de la connexion : elle tombe des que la personne change de mot de
// passe, est desactivee ou retiree. Les sessions survivent au redemarrage du
// serveur (fichier lisible par son seul proprietaire).
//
// Un sceau porte sur l'empreinte du mot de passe (PBKDF2), jamais sur le mot
// de passe lui-meme : ce fichier n'offre rien de plus rapide a essayer, pour
// retrouver un mot de passe, que le registre des personnes.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	// nomCookie : le prefixe __Host- impose au navigateur un cookie pose en
	// HTTPS, pour ce seul hote, sur tout le site.
	nomCookie = "__Host-purgatorius"
	// dureeSession : une session inutilisee pendant ce temps expire.
	dureeSession = 30 * 24 * time.Hour
	// prolongation : une session utilisee est prolongee au plus a ce rythme
	// (une ecriture du fichier par heure et par session, pas par requete).
	prolongation = time.Hour
	// sessionsMax : sessions d'une meme personne (appareils, navigateurs).
	// Au-dela, sa session la moins recemment utilisee tombe.
	sessionsMax     = 16
	fichierSessions = "sessions.json"
)

type session struct {
	Hache string `json:"h"` // SHA-256 du jeton, en hexadecimal
	// Qui : identifiant interne de la personne. Sceau : celui de ses
	// identifiants a la connexion.
	Qui    string `json:"u,omitempty"`
	Sceau  string `json:"e,omitempty"`
	Creee  int64  `json:"creee"`
	Vue    int64  `json:"vue"`
	Expire int64  `json:"expire"`
}

// contenuSessions : le fichier des sessions.
type contenuSessions struct {
	// Cle : propre a cette installation, pour les sceaux.
	Cle string `json:"cle"`
	// Empreinte : ancien format (une seule personne), le sceau commun a
	// toutes les sessions du fichier. Lu, plus jamais ecrit.
	Empreinte string    `json:"empreinte,omitempty"`
	Sessions  []session `json:"sessions"`
}

type sessions struct {
	mu         sync.Mutex
	chemin     string
	cle        []byte
	parHache   map[string]*session
	maintenant func() time.Time
}

func hacheJeton(jeton string) string {
	h := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(h[:])
}

// ouvrirSessions relit les sessions gardees dans dossier. Elles sont
// oubliees si le fichier ne se lit pas.
func ouvrirSessions(dossier string, maintenant func() time.Time) (*sessions, error) {
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return nil, err
	}
	s := &sessions{chemin: filepath.Join(dossier, fichierSessions), parHache: map[string]*session{}, maintenant: maintenant}
	var lu contenuSessions
	if brut, err := os.ReadFile(s.chemin); err == nil {
		_ = json.Unmarshal(brut, &lu)
	}
	if cle, err := base64.StdEncoding.DecodeString(lu.Cle); err == nil && len(cle) == 32 {
		s.cle = cle
	} else {
		s.cle = make([]byte, 32)
		if _, err := rand.Read(s.cle); err != nil {
			return nil, err
		}
		lu.Sessions = nil
	}
	n := maintenant().Unix()
	for _, x := range lu.Sessions {
		if x.Qui == "" {
			// Ancien format : les sessions etaient celles de l'administrateur.
			x.Qui, x.Sceau = IDAdmin, lu.Empreinte
		}
		if len(x.Hache) == 64 && x.Sceau != "" && x.Expire > n {
			s.parHache[x.Hache] = &x
		}
	}
	return s, s.ecrire()
}

// elaguer oublie les sessions dont la personne n'existe plus, ne peut plus se
// connecter, ou a change d'identifiants depuis (au demarrage du serveur).
func (s *sessions) elaguer(sceauDe func(qui string) (string, bool)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change := false
	for h, x := range s.parHache {
		if sceau, existe := sceauDe(x.Qui); !existe || !hmac.Equal([]byte(sceau), []byte(x.Sceau)) {
			delete(s.parHache, h)
			change = true
		}
	}
	if change {
		s.garder()
	}
}

// sceller rend le sceau de ces elements, propre a cette installation.
func (s *sessions) sceller(elements ...string) string {
	mac := hmac.New(sha256.New, s.cle)
	for i, e := range elements {
		if i > 0 {
			mac.Write([]byte{0})
		}
		mac.Write([]byte(e))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// selAdmin : le sel de l'empreinte du mot de passe de l'administrateur. Il
// derive de la cle de l'installation : propre a ce serveur, et le meme d'un
// demarrage a l'autre (le sceau de l'administrateur, donc ses sessions,
// survivent au redemarrage).
func (s *sessions) selAdmin() []byte {
	mac := hmac.New(sha256.New, s.cle)
	mac.Write([]byte("purgatorius : sel de l'administrateur"))
	return mac.Sum(nil)[:tailleSel]
}

// remplacerSceau donne le sceau nouveau aux sessions de la personne qui
// portent encore le sceau ancien (passage d'une version a la suivante).
func (s *sessions) remplacerSceau(qui, ancien, nouveau string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change := false
	for _, x := range s.parHache {
		if x.Qui == qui && hmac.Equal([]byte(x.Sceau), []byte(ancien)) {
			x.Sceau = nouveau
			change = true
		}
	}
	if change {
		s.garder()
	}
}

// ecrire range les sessions (s.mu tenu, ou avant tout partage).
func (s *sessions) ecrire() error {
	c := contenuSessions{Cle: base64.StdEncoding.EncodeToString(s.cle), Sessions: []session{}}
	for _, x := range s.parHache {
		c.Sessions = append(c.Sessions, *x)
	}
	sort.Slice(c.Sessions, func(i, j int) bool { return c.Sessions[i].Hache < c.Sessions[j].Hache })
	brut, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return ecrireAtomique(s.chemin, brut)
}

func (s *sessions) garder() {
	if err := s.ecrire(); err != nil {
		// La session vaut quand meme jusqu'au prochain redemarrage.
		log.Printf("web : sessions non enregistrees (%v)", err)
	}
}

// creer ouvre une session pour la personne qui et rend son jeton, a remettre
// au navigateur. sceau : celui de ses identifiants actuels.
func (s *sessions) creer(qui, sceau string) (string, error) {
	brut := make([]byte, 32)
	if _, err := rand.Read(brut); err != nil {
		return "", err
	}
	jeton := base64.RawURLEncoding.EncodeToString(brut)
	n := s.maintenant()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purger(n)
	for {
		var ancienne *session
		siennes := 0
		for _, x := range s.parHache {
			if x.Qui != qui {
				continue
			}
			siennes++
			if ancienne == nil || x.Vue < ancienne.Vue || x.Vue == ancienne.Vue && x.Hache < ancienne.Hache {
				ancienne = x
			}
		}
		if siennes < sessionsMax {
			break
		}
		delete(s.parHache, ancienne.Hache)
	}
	h := hacheJeton(jeton)
	s.parHache[h] = &session{Hache: h, Qui: qui, Sceau: sceau, Creee: n.Unix(), Vue: n.Unix(), Expire: n.Add(dureeSession).Unix()}
	s.garder()
	return jeton, nil
}

// purger oublie les sessions expirees (s.mu tenu).
func (s *sessions) purger(n time.Time) {
	for h, x := range s.parHache {
		if x.Expire <= n.Unix() {
			delete(s.parHache, h)
		}
	}
}

// valide dit a qui appartient la session du jeton, si elle est en cours.
// sceauDe rend le sceau actuel des identifiants d'une personne (faux : elle
// n'existe plus ou ne peut plus se connecter) : une session au sceau perime
// est oubliee. prolongee : la session vient d'etre prolongee, le cookie du
// navigateur est a renouveler.
func (s *sessions) valide(jeton string, sceauDe func(qui string) (string, bool)) (qui string, ok, prolongee bool) {
	if jeton == "" {
		return "", false, false
	}
	n := s.maintenant()
	h := hacheJeton(jeton)
	s.mu.Lock()
	defer s.mu.Unlock()
	x, connu := s.parHache[h]
	if !connu {
		return "", false, false
	}
	sceau, existe := sceauDe(x.Qui)
	if x.Expire <= n.Unix() || !existe || !hmac.Equal([]byte(sceau), []byte(x.Sceau)) {
		delete(s.parHache, h)
		s.garder()
		return "", false, false
	}
	if n.Unix()-x.Vue >= int64(prolongation/time.Second) {
		x.Vue, x.Expire = n.Unix(), n.Add(dureeSession).Unix()
		s.garder()
		return x.Qui, true, true
	}
	return x.Qui, true, false
}

// fermer oublie la session du jeton.
func (s *sessions) fermer(jeton string) {
	if jeton == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hacheJeton(jeton)
	if _, connu := s.parHache[h]; connu {
		delete(s.parHache, h)
		s.garder()
	}
}

// fermerCellesDe oublie toutes les sessions de la personne.
func (s *sessions) fermerCellesDe(qui string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change := false
	for h, x := range s.parHache {
		if x.Qui == qui {
			delete(s.parHache, h)
			change = true
		}
	}
	if change {
		s.garder()
	}
}

func (s *sessions) nombre() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.parHache)
}
