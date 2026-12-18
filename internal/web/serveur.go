// Package web sert Purgatorius a un navigateur : l'interface (les fichiers du
// front compile), les appels de l'interface vers le moteur et les evenements
// du moteur vers l'interface.
//
// Rien n'est servi sans connexion, hormis la page de connexion elle-meme. La
// connexion demande l'identifiant et le mot de passe donnes au demarrage ;
// les essais sont limites ; la session tient dans un cookie que le navigateur
// ne renvoie qu'a ce serveur, en HTTPS. Un appel au moteur doit en plus venir
// de la page elle-meme (en-tete propre, origine verifiee) : un autre site
// ouvert dans le meme navigateur ne peut rien declencher. Seules les methodes
// inscrites a la construction sont joignables.
package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed statique/connexion.html statique/connexion.css statique/connexion.js statique/icone.png
var statique embed.FS

const (
	// MotDePasseMin : longueur minimale du mot de passe, en caracteres.
	MotDePasseMin = 8
	// enTeteAppel : en-tete que la page joint a chaque demande. Un formulaire
	// ou une image d'un autre site ne peuvent pas le poser.
	enTeteAppel = "X-Purgatorius"
	// delaiEchec : attente avant de repondre a un essai refuse.
	delaiEchec = 400 * time.Millisecond
	// tailleMaxConnexion borne le corps d'une demande de connexion.
	tailleMaxConnexion = 4 << 10
	// delaiCorps : temps laisse au navigateur pour envoyer le corps d'une
	// demande (le serveur n'a pas de delai de lecture d'ensemble, a cause des
	// flux d'evenements et des appels longs).
	delaiCorps = 30 * time.Second
	// delaiEcritureFlux : un navigateur qui ne lit plus son flux
	// d'evenements est abandonne au bout de ce temps.
	delaiEcritureFlux = 30 * time.Second
)

// politique : ce que le navigateur a le droit de charger et de faire dans les
// pages servies. Scripts et polices du serveur seulement, aucune page
// d'ailleurs, pas d'affichage dans un cadre.
const politique = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

var (
	// ErrIdentifiants : identifiant ou mot de passe absents au demarrage.
	ErrIdentifiants = errors.New("identifiant et mot de passe obligatoires")
	// ErrMotDePasseCourt : mot de passe de moins de MotDePasseMin caracteres.
	ErrMotDePasseCourt = fmt.Errorf("mot de passe trop court (%d caracteres au moins)", MotDePasseMin)
)

// ValiderIdentifiants dit si le serveur peut demarrer avec cet identifiant
// et ce mot de passe.
func ValiderIdentifiants(utilisateur, motDePasse string) error {
	if strings.TrimSpace(utilisateur) == "" || motDePasse == "" {
		return ErrIdentifiants
	}
	if utf8.RuneCountInString(motDePasse) < MotDePasseMin {
		return ErrMotDePasseCourt
	}
	return nil
}

// Options du serveur.
type Options struct {
	// Utilisateur et MotDePasse : ceux de l'administrateur. Les autres
	// personnes sont dans le registre, creees par lui.
	Utilisateur, MotDePasse string
	// Moteurs : le moteur de chaque personne.
	Moteurs Moteurs
	// Interface : le front compile (index.html, assets/).
	Interface fs.FS
	// Dossier : ou garder les sessions et le registre des personnes.
	Dossier string
	// Maintenant et Pause : l'horloge et l'attente (remplacees dans les
	// tests).
	Maintenant func() time.Time
	Pause      func(time.Duration)
}

// personne : qui fait la demande.
type personne struct {
	// id : identifiant interne (IDAdmin, ou celui du registre). identifiant :
	// celui que la personne saisit pour se connecter.
	id, identifiant string
	admin           bool
}

// Serveur : le gestionnaire HTTP de la version web.
type Serveur struct {
	// L'administrateur : son identifiant, et l'empreinte de son mot de passe
	// calculee au demarrage (le mot de passe lui-meme n'est pas garde). Son
	// sceau porte sur cette empreinte.
	adminNom             string
	adminCondense        [sha256.Size]byte
	adminSel, adminHache []byte
	adminIterations      int
	adminSceau           string
	// selFactice : pour qu'un essai sur un identifiant inconnu coute autant
	// qu'un essai sur un identifiant connu.
	selFactice []byte
	// hachage borne les calculs d'empreinte simultanes.
	hachage  chan struct{}
	registre *registre
	moteurs  Moteurs
	// suspendus : personnes desactivees ou retirees, dont le moteur ne doit
	// plus etre lance (sous verrou : voir moteurDe).
	verrouMoteurs sync.RWMutex
	suspendus     map[string]bool
	fichiers      fs.FS
	sessions      *sessions
	garde         *garde
	maintenant    func() time.Time
	pause         func(time.Duration)
	arret         chan struct{}
	fermeture     sync.Once
}

// Nouveau prepare le serveur. Erreur si les identifiants de l'administrateur
// manquent, si le front n'est pas compile, ou si le registre des personnes ne
// se lit pas.
func Nouveau(opt Options) (*Serveur, error) {
	if err := ValiderIdentifiants(opt.Utilisateur, opt.MotDePasse); err != nil {
		return nil, err
	}
	if opt.Interface == nil || opt.Moteurs == nil || opt.Dossier == "" {
		return nil, errors.New("web : options incompletes")
	}
	if _, err := fs.Stat(opt.Interface, "index.html"); err != nil {
		return nil, errors.New("web : interface absente (front non compile)")
	}
	if opt.Maintenant == nil {
		opt.Maintenant = time.Now
	}
	if opt.Pause == nil {
		opt.Pause = time.Sleep
	}
	ss, err := ouvrirSessions(opt.Dossier, opt.Maintenant)
	if err != nil {
		return nil, fmt.Errorf("web : sessions : %w", err)
	}
	reg, err := ouvrirRegistre(opt.Dossier, opt.Utilisateur, opt.Maintenant)
	if err != nil {
		return nil, fmt.Errorf("web : utilisateurs : %w", err)
	}
	s := &Serveur{
		adminNom: opt.Utilisateur, adminCondense: sha256.Sum256([]byte(opt.Utilisateur)), adminIterations: iterationsMotDePasse,
		adminSel: ss.selAdmin(), hachage: make(chan struct{}, 2),
		registre: reg, moteurs: opt.Moteurs, suspendus: map[string]bool{}, fichiers: opt.Interface, sessions: ss,
		garde: nouvelleGarde(opt.Maintenant), maintenant: opt.Maintenant, pause: opt.Pause, arret: make(chan struct{}),
	}
	if s.selFactice, err = nouveauSel(); err != nil {
		return nil, err
	}
	s.adminHache = hacher(opt.MotDePasse, s.adminSel, s.adminIterations)
	// Le sceau de l'administrateur porte sur l'empreinte de son mot de passe,
	// comme celui des autres personnes : qui lirait le fichier des sessions
	// n'y trouve rien de plus rapide a essayer que cette empreinte.
	s.adminSceau = ss.sceller("a", opt.Utilisateur, hex.EncodeToString(s.adminHache))
	// Jusqu'a la version 1.0.0, il portait sur le mot de passe lui-meme. Les
	// sessions ouvertes alors sont gardees, sous le nouveau sceau : l'ancien
	// disparait du fichier.
	ss.remplacerSceau(IDAdmin, ss.sceller(opt.Utilisateur, opt.MotDePasse), s.adminSceau)
	ss.elaguer(s.sceauDe)
	for _, u := range reg.lister() {
		if strings.EqualFold(u.Identifiant, opt.Utilisateur) {
			log.Printf("web : un utilisateur porte l'identifiant de l'administrateur ; il ne pourra pas se connecter tant que l'un des deux n'aura pas change")
		}
	}
	return s, nil
}

// DemarrerMoteurs lance le moteur de l'administrateur et de chaque personne
// active, l'un apres l'autre : leur synchro automatique tourne sans attendre
// qu'elles se connectent. Finit aussi d'effacer les personnes retirees.
func (s *Serveur) DemarrerMoteurs() {
	s.finirSuppressions()
	ids := []string{IDAdmin}
	for _, u := range s.registre.lister() {
		if u.Actif && !u.Supprime {
			ids = append(ids, u.ID)
		}
	}
	for _, id := range ids {
		select {
		case <-s.arret:
			return
		default:
		}
		if _, err := s.moteurDe(id); err != nil {
			log.Printf("web : moteur %s non demarre (%v)", id, err)
		}
		s.pause(time.Second)
	}
}

// moteurDe rend le moteur de la personne, lance au besoin. Celui d'une
// personne desactivee ou retiree n'est jamais relance, meme par une demande
// arrivee juste avant.
func (s *Serveur) moteurDe(id string) (Moteur, error) {
	s.verrouMoteurs.RLock()
	defer s.verrouMoteurs.RUnlock()
	if s.suspendus[id] {
		return nil, ErrMoteurIndisponible
	}
	return s.moteurs.Moteur(id)
}

// suspendre note que le moteur de la personne ne doit plus etre lance (ou
// peut l'etre de nouveau). A faire avant de l'arreter.
func (s *Serveur) suspendre(id string, oui bool) {
	s.verrouMoteurs.Lock()
	defer s.verrouMoteurs.Unlock()
	if oui {
		s.suspendus[id] = true
	} else {
		delete(s.suspendus, id)
	}
}

// Fermer met fin aux flux d'evenements ouverts (arret du serveur).
func (s *Serveur) Fermer() { s.fermeture.Do(func() { close(s.arret) }) }

// ServeHTTP aiguille chaque demande.
func (s *Serveur) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	e := w.Header()
	e.Set("Content-Security-Policy", politique)
	e.Set("X-Content-Type-Options", "nosniff")
	e.Set("X-Frame-Options", "DENY")
	e.Set("Referrer-Policy", "no-referrer")
	e.Set("Cross-Origin-Opener-Policy", "same-origin")
	e.Set("Cross-Origin-Resource-Policy", "same-origin")
	e.Set("Cache-Control", "no-store")
	switch p := r.URL.Path; {
	case p == "/api/sante":
		if lecture(w, r) {
			_, _ = io.WriteString(w, "ok\n")
		}
	case p == "/api/connexion":
		s.connexion(w, r)
	case p == "/api/deconnexion":
		s.deconnexion(w, r)
	case p == "/api/session":
		// Question de la page (suis-je connecte, et qui suis-je ?) : toujours
		// 200, pour que la page de connexion n'inscrive pas une erreur a
		// chaque affichage.
		if lecture(w, r) {
			_, qui, ok := s.session(w, r)
			repondre(w, http.StatusOK, struct {
				Ouverte     bool   `json:"ouverte"`
				Identifiant string `json:"identifiant,omitempty"`
				Admin       bool   `json:"admin,omitempty"`
			}{ok, qui.identifiant, qui.admin})
		}
	case p == "/api/motdepasse":
		s.changerMotDePasse(w, r)
	case p == "/api/utilisateurs":
		s.listerUtilisateurs(w, r)
	case p == "/api/utilisateurs/creer":
		s.creerUtilisateur(w, r)
	case p == "/api/utilisateurs/motdepasse":
		s.reinitialiserMotDePasse(w, r)
	case p == "/api/utilisateurs/actif":
		s.activerUtilisateur(w, r)
	case p == "/api/utilisateurs/supprimer":
		s.supprimerUtilisateur(w, r)
	case p == "/api/appel":
		s.appel(w, r)
	case p == "/api/evenements":
		s.evenements(w, r)
	case strings.HasPrefix(p, "/api/"):
		repondre(w, http.StatusNotFound, reponse{Code: "inconnu"})
	case p == "/connexion":
		if lecture(w, r) {
			servir(w, r, statique, "statique/connexion.html")
		}
	case p == "/connexion.css" || p == "/connexion.js":
		if lecture(w, r) {
			servir(w, r, statique, "statique"+p)
		}
	case p == "/icone.png" || p == "/favicon.ico":
		// L'icone de l'onglet, que le navigateur demande meme sans session.
		if lecture(w, r) {
			e.Set("Cache-Control", "public, max-age=86400")
			servir(w, r, statique, "statique/icone.png")
		}
	default:
		s.servirInterface(w, r)
	}
}

// reponse : corps JSON d'une reponse du serveur lui-meme.
type reponse struct {
	OK bool `json:"ok,omitempty"`
	// Code : « session » (connexion requise), « refus » (identifiants
	// refuses), « attente » (trop d'essais), « origine » (demande venue
	// d'ailleurs que de la page), « demande » (mal formee), « inconnu »,
	// « changer » (mot de passe provisoire a remplacer), « court » et
	// « identique » (nouveau mot de passe refuse), « moteur » (moteur de la
	// personne indisponible), « admin » (reserve a l'administrateur), et
	// ceux de la gestion des personnes (voir personnes.go).
	Code string `json:"code,omitempty"`
	// Secondes d'attente avant un nouvel essai.
	Secondes int `json:"secondes,omitempty"`
	// Erreur : ce qui cloche dans un appel mal forme.
	Erreur string `json:"erreur,omitempty"`
}

func repondre(w http.ResponseWriter, statut int, corps any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statut)
	_ = json.NewEncoder(w).Encode(corps)
}

// lecture : la demande est une lecture (GET ou HEAD) ; sinon 405.
func lecture(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	repondre(w, http.StatusMethodNotAllowed, reponse{Code: "demande"})
	return false
}

// types : type des fichiers servis, par extension. Fixes ici : l'image du
// serveur n'a pas forcement la table du systeme, et le navigateur ne devine
// rien (nosniff).
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".json": "application/json; charset=utf-8", ".map": "application/json; charset=utf-8", ".svg": "image/svg+xml",
	".png": "image/png", ".jpg": "image/jpeg", ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2",
}

// servir envoie un fichier embarque.
func servir(w http.ResponseWriter, r *http.Request, fichiers fs.FS, nom string) {
	brut, err := fs.ReadFile(fichiers, nom)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	t, connu := types[strings.ToLower(path.Ext(nom))]
	if !connu {
		t = "application/octet-stream"
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("Content-Length", strconv.Itoa(len(brut)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(brut)
}

// posteDe : l'adresse du poste qui fait la demande.
func posteDe(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

func secondes(d time.Duration) int { return int((d + time.Second - 1) / time.Second) }

// sceauDe rend le sceau actuel des identifiants d'une personne. Faux : elle
// n'existe plus, ou ne peut plus se connecter.
func (s *Serveur) sceauDe(id string) (string, bool) {
	if id == IDAdmin {
		return s.adminSceau, true
	}
	u, ok := s.registre.parID(id)
	if !ok || !u.Actif || u.Supprime {
		return "", false
	}
	return s.sessions.sceller("u", u.ID, u.Identifiant, u.Hache), true
}

// qui rend la personne de cet identifiant interne.
func (s *Serveur) qui(id string) personne {
	if id == IDAdmin {
		return personne{IDAdmin, s.adminNom, true}
	}
	u, _ := s.registre.parID(id)
	return personne{u.ID, u.Identifiant, false}
}

// session lit le cookie de la demande. ok : il ouvre une session en cours,
// celle de qui. Une session prolongee voit son cookie renouvele.
func (s *Serveur) session(w http.ResponseWriter, r *http.Request) (jeton string, qui personne, ok bool) {
	c, err := r.Cookie(nomCookie)
	if err != nil {
		return "", personne{}, false
	}
	id, ok, prolongee := s.sessions.valide(c.Value, s.sceauDe)
	if !ok {
		return "", personne{}, false
	}
	if prolongee {
		s.poserCookie(w, c.Value, int(dureeSession/time.Second))
	}
	return c.Value, s.qui(id), true
}

// poserCookie : HTTPS seulement, illisible par les scripts de la page, jamais
// joint a une demande lancee par un autre site.
func (s *Serveur) poserCookie(w http.ResponseWriter, jeton string, duree int) {
	http.SetCookie(w, &http.Cookie{Name: nomCookie, Value: jeton, Path: "/", MaxAge: duree, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// deLaPage dit si la demande d'ecriture vient de la page servie par ce
// serveur : POST en JSON, avec l'en-tete que seule la page pose, et sans
// origine etrangere. Sinon la reponse est deja envoyee.
func (s *Serveur) deLaPage(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		repondre(w, http.StatusMethodNotAllowed, reponse{Code: "demande"})
		return false
	}
	if r.Header.Get(enTeteAppel) != "1" {
		repondre(w, http.StatusForbidden, reponse{Code: "origine"})
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		repondre(w, http.StatusForbidden, reponse{Code: "origine"})
		return false
	}
	if origine := r.Header.Get("Origin"); origine != "" {
		u, err := url.Parse(origine)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			repondre(w, http.StatusForbidden, reponse{Code: "origine"})
			return false
		}
	}
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		repondre(w, http.StatusUnsupportedMediaType, reponse{Code: "demande"})
		return false
	}
	return true
}

// lireCorps lit le corps JSON d'une demande, borne en taille et en temps.
// Faux : corps illisible, la reponse est deja envoyee.
func lireCorps(w http.ResponseWriter, r *http.Request, max int64, vers any) bool {
	lecture := http.NewResponseController(w)
	_ = lecture.SetReadDeadline(time.Now().Add(delaiCorps))
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, max)).Decode(vers)
	// L'appel qui suit peut durer plus longtemps que ce delai.
	_ = lecture.SetReadDeadline(time.Time{})
	if err != nil {
		repondre(w, http.StatusBadRequest, reponse{Code: "demande"})
		return false
	}
	return true
}

// authentifier dit qui se connecte avec cet identifiant et ce mot de passe.
// provisoire : son mot de passe vient de l'administrateur et doit etre
// remplace. Un essai coute le meme calcul que l'identifiant existe ou non, et
// le temps de reponse ne dit pas lequel des deux est faux.
func (s *Serveur) authentifier(identifiant, motDePasse string) (qui personne, provisoire, ok bool) {
	condense := sha256.Sum256([]byte(identifiant))
	sel, iterations := s.selFactice, iterationsMotDePasse
	var attendu []byte
	if subtle.ConstantTimeCompare(condense[:], s.adminCondense[:]) == 1 {
		sel, attendu, iterations = s.adminSel, s.adminHache, s.adminIterations
		qui = personne{IDAdmin, s.adminNom, true}
	} else if u, connu := s.registre.parIdentifiant(identifiant); connu && u.Actif {
		selU, errS := base64.StdEncoding.DecodeString(u.Sel)
		hacheU, errH := base64.StdEncoding.DecodeString(u.Hache)
		if errS == nil && errH == nil {
			sel, attendu, iterations = selU, hacheU, u.Iterations
			qui, provisoire = personne{u.ID, u.Identifiant, false}, u.Provisoire
		}
	}
	s.hachage <- struct{}{}
	calcule := hacher(motDePasse, sel, iterations)
	<-s.hachage
	if attendu == nil || subtle.ConstantTimeCompare(calcule, attendu) != 1 {
		return personne{}, false, false
	}
	return qui, provisoire, true
}

// ouvrirSession ouvre une session pour qui et pose son cookie.
func (s *Serveur) ouvrirSession(w http.ResponseWriter, qui personne) bool {
	sceau, ok := s.sceauDe(qui.id)
	if !ok {
		return false
	}
	jeton, err := s.sessions.creer(qui.id, sceau)
	if err != nil {
		return false
	}
	s.poserCookie(w, jeton, int(dureeSession/time.Second))
	return true
}

// refuserMotDePasse repond a un nouveau mot de passe refuse. Faux : err n'en
// est pas un.
func refuserMotDePasse(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrMotDePasseCourt):
		repondre(w, http.StatusBadRequest, reponse{Code: "court"})
	case errors.Is(err, ErrMotDePasseIdentique):
		repondre(w, http.StatusBadRequest, reponse{Code: "identique"})
	default:
		return false
	}
	return true
}

// refuserAttente repond a un essai qui n'est pas examine : trop d'essais.
func refuserAttente(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(secondes(d)))
	repondre(w, http.StatusTooManyRequests, reponse{Code: "attente", Secondes: secondes(d)})
}

func (s *Serveur) connexion(w http.ResponseWriter, r *http.Request) {
	if !s.deLaPage(w, r) {
		return
	}
	poste := posteDe(r)
	if d := s.garde.attente(poste); d > 0 {
		// Trop d'essais : celui-ci n'est meme pas lu.
		refuserAttente(w, d)
		return
	}
	var saisie struct {
		Utilisateur string `json:"utilisateur"`
		MotDePasse  string `json:"motDePasse"`
		// Nouveau : le mot de passe que la personne choisit a la place d'un
		// mot de passe provisoire.
		Nouveau string `json:"nouveau"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	// L'essai est reserve avant d'etre examine : des essais envoyes en meme
	// temps ne passent pas plus nombreux que des essais envoyes a la suite.
	compte := compteDe(saisie.Utilisateur)
	if d, ok := s.garde.entrer(poste); !ok {
		refuserAttente(w, d)
		return
	}
	juge := false
	defer func() {
		if !juge {
			s.garde.abandon(poste)
		}
	}()
	qui, provisoire, ok := s.authentifier(saisie.Utilisateur, saisie.MotDePasse)
	juge = true
	if !ok {
		s.garde.echec(poste, compte)
		s.pause(delaiEchec)
		// Ni l'identifiant ni le mot de passe essayes ne vont au journal.
		log.Printf("web : connexion refusee depuis %s", poste)
		repondre(w, http.StatusUnauthorized, reponse{Code: "refus", Secondes: secondes(s.garde.attente(poste))})
		return
	}
	s.garde.succes(poste, compte)
	if provisoire {
		// Le mot de passe vient de l'administrateur : pas de session tant
		// que la personne n'en a pas choisi un autre.
		if saisie.Nouveau == "" {
			repondre(w, http.StatusConflict, reponse{Code: "changer"})
			return
		}
		if err := s.registre.definirMotDePasse(qui.id, saisie.Nouveau, false); err != nil {
			if !refuserMotDePasse(w, err) {
				repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
			}
			return
		}
	}
	if !s.ouvrirSession(w, qui) {
		repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		return
	}
	if !qui.admin {
		n := s.maintenant().Unix()
		_ = s.registre.modifier(qui.id, func(u *utilisateur) { u.Connexion = n })
	}
	log.Printf("web : connexion ouverte depuis %s (%s)", poste, qui.id)
	repondre(w, http.StatusOK, reponse{OK: true})
}

func (s *Serveur) deconnexion(w http.ResponseWriter, r *http.Request) {
	if !s.deLaPage(w, r) {
		return
	}
	if c, err := r.Cookie(nomCookie); err == nil {
		s.sessions.fermer(c.Value)
	}
	s.poserCookie(w, "", -1)
	repondre(w, http.StatusOK, reponse{OK: true})
}

// appel relaie un appel de l'interface au moteur de la personne connectee, et
// a aucun autre.
func (s *Serveur) appel(w http.ResponseWriter, r *http.Request) {
	if !s.deLaPage(w, r) {
		return
	}
	_, qui, ok := s.session(w, r)
	if !ok {
		repondre(w, http.StatusUnauthorized, reponse{Code: "session"})
		return
	}
	var demande struct {
		Methode string            `json:"methode"`
		Args    []json.RawMessage `json:"args"`
	}
	if !lireCorps(w, r, tailleMaxAppel, &demande) {
		return
	}
	moteur, err := s.moteurDe(qui.id)
	if err != nil {
		repondre(w, http.StatusServiceUnavailable, reponse{Code: "moteur"})
		return
	}
	resultat, erreurMoteur, err := moteur.Appeler(demande.Methode, demande.Args)
	var mal *erreurAppel
	switch {
	case errors.As(err, &mal):
		repondre(w, mal.statut, reponse{Code: "demande", Erreur: mal.message})
	case err != nil:
		repondre(w, http.StatusServiceUnavailable, reponse{Code: "moteur"})
	case erreurMoteur != nil:
		// L'erreur du moteur est celle que l'interface affiche, comme dans
		// la version bureau.
		repondre(w, http.StatusOK, struct {
			Erreur string `json:"erreur"`
		}{erreurMoteur.Error()})
	default:
		repondre(w, http.StatusOK, struct {
			Resultat json.RawMessage `json:"resultat"`
		}{resultat})
	}
}

// evenements ouvre le flux des evenements du moteur.
func (s *Serveur) evenements(w http.ResponseWriter, r *http.Request) {
	if !lecture(w, r) {
		return
	}
	jeton, qui, ok := s.session(w, r)
	if !ok {
		repondre(w, http.StatusUnauthorized, reponse{Code: "session"})
		return
	}
	moteur, err := s.moteurDe(qui.id)
	if err != nil {
		repondre(w, http.StatusServiceUnavailable, reponse{Code: "moteur"})
		return
	}
	// Les evenements de son moteur, et d'aucun autre.
	d := moteur.Evenements()
	if !d.abonner() {
		repondre(w, http.StatusServiceUnavailable, reponse{Code: "demande"})
		return
	}
	defer d.desabonner()
	flux := http.NewResponseController(w)
	ecrire := func(texte string) bool {
		_ = flux.SetWriteDeadline(time.Now().Add(delaiEcritureFlux))
		if _, err := io.WriteString(w, texte); err != nil {
			return false
		}
		return flux.Flush() == nil
	}
	curseur := d.reprise(r.Header.Get("Last-Event-ID"))
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if !ecrire("retry: 2000\nevent: bonjour\ndata: {\"epoque\":\"" + d.epoque + "\"}\n\n") {
		return
	}
	tic := time.NewTicker(battement)
	defer tic.Stop()
	for {
		evenements, perdu, reveil := d.depuis(curseur)
		if perdu {
			// Trop de retard : la page repart de l'etat du moteur.
			ecrire("event: perdu\ndata: {}\n\n")
			return
		}
		if len(evenements) > 0 {
			var b strings.Builder
			for _, e := range evenements {
				b.WriteString("id: " + d.epoque + ":" + strconv.FormatUint(curseur, 10) + "\ndata: ")
				b.Write(e)
				b.WriteString("\n\n")
				curseur++
			}
			if !ecrire(b.String()) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.arret:
			return
		case <-d.fin:
			// Moteur arrete ou relance : la page reviendra voir ou elle en est.
			return
		case <-reveil:
		case <-tic.C:
			// La session a pu etre fermee depuis (deconnexion, expiration,
			// personne desactivee).
			if _, ok, _ := s.sessions.valide(jeton, s.sceauDe); !ok {
				return
			}
			if !ecrire(": bat\n\n") {
				return
			}
		}
	}
}

// servirInterface sert le front compile, a une session ouverte seulement.
func (s *Serveur) servirInterface(w http.ResponseWriter, r *http.Request) {
	if !lecture(w, r) {
		return
	}
	nom := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if nom == "" {
		nom = "index.html"
	}
	if _, _, ok := s.session(w, r); !ok {
		if nom == "index.html" {
			http.Redirect(w, r, "/connexion", http.StatusSeeOther)
			return
		}
		repondre(w, http.StatusUnauthorized, reponse{Code: "session"})
		return
	}
	info, err := fs.Stat(s.fichiers, nom)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(nom, "assets/") {
		// Fichiers au nom derive de leur contenu : gardes par le navigateur.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	servir(w, r, s.fichiers, nom)
}
