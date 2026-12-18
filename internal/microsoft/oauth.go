// Package microsoft relie les boites Outlook.com (Outlook, Hotmail, Live) :
// connexion OAuth 2.0 a la plateforme d'identite Microsoft, qui remplace le
// mot de passe (refuse en IMAP depuis septembre 2024), et controle de la boite
// par IMAP. Bibliotheque standard uniquement.
//
// Deux manieres d'obtenir les jetons :
//   - le code d'appareil (RFC 8628) : l'application affiche un code, saisi sur
//     une page Microsoft depuis n'importe quel appareil. C'est la voie
//     normale, la seule praticable quand l'application tourne sans navigateur
//     (conteneur) ;
//   - l'adresse collee (code d'autorisation + PKCE, RFC 7636) : la page de
//     connexion redirige vers une adresse locale que rien n'ecoute ; son
//     adresse, recopiee dans l'application, porte le code. Repli quand
//     l'identifiant d'application n'a pas droit au code d'appareil.
//
// Aucun jeton n'apparait dans une erreur ni dans le journal.
package microsoft

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// ClientIDParDefaut : identifiant de l'application « Purgatorius Web »,
	// enregistree chez Microsoft pour ce fork (public, ce n'est pas un
	// secret). La variable PURGATORIUS_MS_CLIENT_ID le remplace (enregistrer
	// le sien : FORK.md). Un code construit avec une valeur vide, sans cette
	// variable, rend ErrSansIdentifiant a toute connexion a une boite Outlook.
	ClientIDParDefaut = "6974b5c1-f6bb-416b-a01b-fefe85651a94"
	// LocataireParDefaut : « common » accepte les comptes personnels comme
	// les comptes d'organisation.
	LocataireParDefaut = "common"
	// RedirectionParDefaut : adresse de retour a enregistrer avec
	// l'identifiant (connexion par adresse collee). Rien n'y ecoute : seule
	// son adresse compte.
	RedirectionParDefaut = "https://localhost"
	// HoteIMAP : serveur IMAP des boites Outlook.com (port 993).
	HoteIMAP = "outlook.office365.com"

	baseParDefaut = "https://login.microsoftonline.com"
	// portee : acces IMAP a la boite, et jeton de rafraichissement.
	portee = "https://outlook.office.com/IMAP.AccessAsUser.All offline_access"
)

// Variables d'environnement qui remplacent les reglages par defaut.
const (
	EnvClientID    = "PURGATORIUS_MS_CLIENT_ID"
	EnvLocataire   = "PURGATORIUS_MS_TENANT"
	EnvRedirection = "PURGATORIUS_MS_REDIRECT"
)

// Reglages : l'application enregistree chez Microsoft et ses adresses.
type Reglages struct {
	ClientID    string
	Locataire   string
	Redirection string
	// Base : adresse de la plateforme d'identite (tests : faux serveur).
	Base string
	// HTTP : client des requetes (30 s par requete par defaut).
	HTTP *http.Client
	// IntervalleMin : attente minimale entre deux interrogations pendant une
	// connexion par code (1 s par defaut ; abaissee par les tests).
	IntervalleMin time.Duration
}

// ReglagesParDefaut lit les variables d'environnement, sinon les valeurs par
// defaut.
func ReglagesParDefaut() Reglages { return reglagesDepuis(os.Getenv) }

func reglagesDepuis(getenv func(string) string) Reglages {
	ou := func(cle, defaut string) string {
		if v := strings.TrimSpace(getenv(cle)); v != "" {
			return v
		}
		return defaut
	}
	return Reglages{
		ClientID:    ou(EnvClientID, ClientIDParDefaut),
		Locataire:   ou(EnvLocataire, LocataireParDefaut),
		Redirection: ou(EnvRedirection, RedirectionParDefaut),
	}
}

func (r Reglages) adresse(chemin string) string {
	base := r.Base
	if base == "" {
		base = baseParDefaut
	}
	return strings.TrimRight(base, "/") + "/" + url.PathEscape(r.Locataire) + "/oauth2/v2.0/" + chemin
}

func (r Reglages) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// Jetons obtenus de Microsoft.
type Jetons struct {
	Acces            string
	Rafraichissement string
	Expire           time.Time
}

// Erreur : refus de la plateforme d'identite (champs « error » et
// « error_description » de sa reponse).
type Erreur struct {
	Statut      int
	Code        string
	Description string // premiere ligne seulement (la suite : identifiants de trace)
}

func (e *Erreur) Error() string {
	if e.Description == "" {
		return "Microsoft : " + e.Code
	}
	return "Microsoft : " + e.Code + " (" + e.Description + ")"
}

// FluxRefuse : l'identifiant d'application n'a pas droit a ce mode de
// connexion (application non declaree « cliente publique » pour le code
// d'appareil, par exemple) ; l'autre mode reste a essayer.
func (e *Erreur) FluxRefuse() bool {
	switch e.Code {
	case "unauthorized_client", "invalid_client", "unsupported_grant_type":
		return true
	}
	return false
}

var (
	// ErrSansIdentifiant : aucun identifiant d'application n'est regle
	// (ni fourni avec le code, ni donne par PURGATORIUS_MS_CLIENT_ID).
	ErrSansIdentifiant = errors.New("aucun identifiant d'application Microsoft n'est regle (PURGATORIUS_MS_CLIENT_ID)")
	// ErrCodeExpire : le code d'appareil n'a pas ete saisi a temps.
	ErrCodeExpire = errors.New("le code de connexion a expire")
	// ErrRefusee : la personne a refuse la connexion sur la page Microsoft.
	ErrRefusee = errors.New("connexion refusee sur la page Microsoft")
	// ErrReconnexion : le jeton de rafraichissement n'est plus accepte
	// (expire, revoque, mot de passe change) ; il faut se reconnecter.
	ErrReconnexion = errors.New("la connexion Microsoft a expire, il faut se reconnecter")
	// ErrSansCode : l'adresse collee ne porte pas de code d'autorisation.
	ErrSansCode = errors.New("l'adresse collee ne contient pas de code de connexion")
	// ErrEtat : l'adresse collee vient d'une autre demande de connexion.
	ErrEtat = errors.New("l'adresse collee ne correspond pas a cette demande de connexion")
	// ErrSansRafraichissement : Microsoft n'a pas fourni de jeton de
	// rafraichissement ; la connexion ne tiendrait qu'une heure.
	ErrSansRafraichissement = errors.New("Microsoft n'a pas fourni de jeton de rafraichissement")
)

// tailleMaxReponse borne la lecture d'une reponse de la plateforme.
const tailleMaxReponse = 1 << 20

// poster envoie un formulaire et decode la reponse JSON dans dest. Un refus
// (statut hors 2xx, ou champ « error ») devient une *Erreur.
func (r Reglages) poster(ctx context.Context, chemin string, champs url.Values, dest any) error {
	if r.ClientID == "" {
		return ErrSansIdentifiant
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.adresse(chemin), strings.NewReader(champs.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	rep, err := r.client().Do(req)
	if err != nil {
		// Une erreur d'URL recopie l'adresse appelee, jamais le corps (ou
		// sont les jetons) : rien a masquer.
		return fmt.Errorf("plateforme d'identite Microsoft injoignable : %w", err)
	}
	defer rep.Body.Close()
	corps, err := io.ReadAll(io.LimitReader(rep.Body, tailleMaxReponse))
	if err != nil {
		return fmt.Errorf("reponse de Microsoft illisible : %w", err)
	}
	var e struct {
		Code        string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(corps, &e)
	if e.Code != "" || rep.StatusCode < 200 || rep.StatusCode > 299 {
		if e.Code == "" {
			e.Code = "http_" + fmt.Sprint(rep.StatusCode)
		}
		return &Erreur{Statut: rep.StatusCode, Code: e.Code, Description: premiereLigne(e.Description)}
	}
	if err := json.Unmarshal(corps, dest); err != nil {
		return fmt.Errorf("reponse de Microsoft inattendue : %w", err)
	}
	return nil
}

func premiereLigne(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(s)
}

// jetons appelle le point d'acces des jetons. exigerRafraichissement : une
// reponse sans jeton de rafraichissement est une erreur (premiere connexion).
func (r Reglages) jetons(ctx context.Context, champs url.Values, exigerRafraichissement bool) (Jetons, error) {
	champs.Set("client_id", r.ClientID)
	var rep struct {
		Acces            string `json:"access_token"`
		Rafraichissement string `json:"refresh_token"`
		Duree            int    `json:"expires_in"`
	}
	if err := r.poster(ctx, "token", champs, &rep); err != nil {
		return Jetons{}, err
	}
	if rep.Acces == "" {
		return Jetons{}, errors.New("reponse de Microsoft sans jeton d'acces")
	}
	if exigerRafraichissement && rep.Rafraichissement == "" {
		return Jetons{}, ErrSansRafraichissement
	}
	if rep.Duree <= 0 {
		rep.Duree = 3600
	}
	return Jetons{Acces: rep.Acces, Rafraichissement: rep.Rafraichissement, Expire: time.Now().Add(time.Duration(rep.Duree) * time.Second)}, nil
}

// CodeAppareil : une demande de connexion par code.
type CodeAppareil struct {
	// Appareil : code secret de la demande (jamais affiche).
	Appareil string
	// Utilisateur : code a saisir sur la page Adresse.
	Utilisateur string
	Adresse     string
	Expire      time.Time
	Intervalle  time.Duration
}

// DemanderCode ouvre une demande de connexion par code d'appareil.
func (r Reglages) DemanderCode(ctx context.Context) (CodeAppareil, error) {
	var rep struct {
		Appareil    string `json:"device_code"`
		Utilisateur string `json:"user_code"`
		Adresse     string `json:"verification_uri"`
		Duree       int    `json:"expires_in"`
		Intervalle  int    `json:"interval"`
	}
	if err := r.poster(ctx, "devicecode", url.Values{"client_id": {r.ClientID}, "scope": {portee}}, &rep); err != nil {
		return CodeAppareil{}, err
	}
	if rep.Appareil == "" || rep.Utilisateur == "" || rep.Adresse == "" {
		return CodeAppareil{}, errors.New("reponse de Microsoft sans code de connexion")
	}
	if rep.Duree <= 0 {
		rep.Duree = 900
	}
	return CodeAppareil{
		Appareil: rep.Appareil, Utilisateur: rep.Utilisateur, Adresse: rep.Adresse,
		Expire:     time.Now().Add(time.Duration(rep.Duree) * time.Second),
		Intervalle: time.Duration(rep.Intervalle) * time.Second,
	}, nil
}

// ralentissement : ce que « slow_down » ajoute a l'attente entre deux
// interrogations (RFC 8628). Abaisse par les tests.
var ralentissement = 5 * time.Second

// echecsReseauToleres : coupures passageres admises pendant l'attente du
// code, avant d'abandonner.
const echecsReseauToleres = 3

// AttendreJetons interroge Microsoft jusqu'a ce que le code ait ete saisi et
// la connexion acceptee. Rend ErrCodeExpire, ErrRefusee, l'erreur du contexte
// (annulation) ou le refus de Microsoft.
func (r Reglages) AttendreJetons(ctx context.Context, c CodeAppareil) (Jetons, error) {
	intervalle := c.Intervalle
	if plancher := r.IntervalleMin; plancher > 0 {
		intervalle = max(intervalle, plancher)
	} else {
		intervalle = max(intervalle, time.Second)
	}
	echecs := 0
	for {
		select {
		case <-ctx.Done():
			return Jetons{}, ctx.Err()
		case <-time.After(intervalle):
		}
		if !c.Expire.IsZero() && time.Now().After(c.Expire) {
			return Jetons{}, ErrCodeExpire
		}
		j, err := r.jetons(ctx, url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {c.Appareil},
		}, true)
		if err == nil {
			return j, nil
		}
		if ctx.Err() != nil {
			return Jetons{}, ctx.Err()
		}
		var e *Erreur
		if !errors.As(err, &e) {
			if errors.Is(err, ErrSansRafraichissement) {
				return Jetons{}, err
			}
			if echecs++; echecs > echecsReseauToleres {
				return Jetons{}, err
			}
			continue
		}
		echecs = 0
		switch e.Code {
		case "authorization_pending":
			continue
		case "slow_down":
			intervalle += ralentissement
			continue
		case "authorization_declined", "access_denied":
			return Jetons{}, fmt.Errorf("%w : %w", ErrRefusee, err)
		case "expired_token", "code_expired":
			return Jetons{}, ErrCodeExpire
		}
		return Jetons{}, err
	}
}

// DemandeAdresse : une demande de connexion par adresse collee.
type DemandeAdresse struct {
	// URL : page de connexion Microsoft a ouvrir dans un navigateur.
	URL string
	// etat et verificateur lient la reponse a cette demande (PKCE).
	etat, verificateur string
}

func aleatoire(octets int) (string, error) {
	b := make([]byte, octets)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// PreparerAdresse construit la page de connexion pour la boite adresse (qui
// y est proposee d'office).
func (r Reglages) PreparerAdresse(adresse string) (DemandeAdresse, error) {
	if r.ClientID == "" {
		return DemandeAdresse{}, ErrSansIdentifiant
	}
	etat, err := aleatoire(16)
	if err != nil {
		return DemandeAdresse{}, err
	}
	verificateur, err := aleatoire(32)
	if err != nil {
		return DemandeAdresse{}, err
	}
	defi := sha256.Sum256([]byte(verificateur))
	q := url.Values{
		"client_id":             {r.ClientID},
		"response_type":         {"code"},
		"response_mode":         {"query"},
		"redirect_uri":          {r.Redirection},
		"scope":                 {portee},
		"state":                 {etat},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(defi[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	if adresse != "" {
		q.Set("login_hint", adresse)
	}
	return DemandeAdresse{URL: r.adresse("authorize") + "?" + q.Encode(), etat: etat, verificateur: verificateur}, nil
}

// extraireCode tire le code d'autorisation de ce que la personne a colle :
// l'adresse complete de la page d'arrivee (https://localhost/?code=...), sa
// seule partie apres « ? », ou le code seul.
func extraireCode(collee, etat string) (string, error) {
	s := strings.TrimSpace(collee)
	if s == "" {
		return "", ErrSansCode
	}
	requete := ""
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		requete = u.RawQuery
		if requete == "" {
			requete = u.Fragment
		}
		if requete == "" {
			return "", ErrSansCode
		}
	} else {
		// Adresse recopiee sans « https:// », ou seule partie apres « ? ».
		reste := s
		if i := strings.IndexByte(reste, '?'); i >= 0 {
			reste = reste[i+1:]
		}
		if i := strings.IndexByte(reste, '#'); i > 0 {
			reste = reste[:i]
		}
		if strings.Contains(reste, "=") {
			requete = reste
		}
	}
	if requete == "" {
		if strings.ContainsAny(s, " \t\r\n") {
			return "", ErrSansCode
		}
		return s, nil // le code seul
	}
	v, err := url.ParseQuery(requete)
	if err != nil {
		return "", ErrSansCode
	}
	if e := v.Get("error"); e != "" {
		return "", &Erreur{Code: e, Description: premiereLigne(v.Get("error_description"))}
	}
	code := v.Get("code")
	if code == "" {
		return "", ErrSansCode
	}
	if st := v.Get("state"); st != "" && st != etat {
		return "", ErrEtat
	}
	return code, nil
}

// EchangerAdresse termine une connexion par adresse collee.
func (r Reglages) EchangerAdresse(ctx context.Context, d DemandeAdresse, collee string) (Jetons, error) {
	code, err := extraireCode(collee, d.etat)
	if err != nil {
		return Jetons{}, err
	}
	return r.jetons(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {r.Redirection},
		"code_verifier": {d.verificateur},
		"scope":         {portee},
	}, true)
}

// Rafraichir echange le jeton de rafraichissement contre un jeton d'acces
// frais. Microsoft peut fournir un nouveau jeton de rafraichissement, a
// enregistrer a la place de l'ancien ; sinon l'ancien reste valable et il est
// rendu tel quel. ErrReconnexion : le jeton n'est plus accepte.
func (r Reglages) Rafraichir(ctx context.Context, rafraichissement string) (Jetons, error) {
	if rafraichissement == "" {
		return Jetons{}, ErrReconnexion
	}
	j, err := r.jetons(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {rafraichissement},
		"scope":         {portee},
	}, false)
	if err != nil {
		var e *Erreur
		if errors.As(err, &e) && (e.Code == "invalid_grant" || e.Code == "interaction_required") {
			return Jetons{}, fmt.Errorf("%w : %w", ErrReconnexion, err)
		}
		return Jetons{}, err
	}
	if j.Rafraichissement == "" {
		j.Rafraichissement = rafraichissement
	}
	return j, nil
}
