package signalspam

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// faux : un faux service Signal Spam, qui note ce qu'il recoit.
type faux struct {
	mu       sync.Mutex
	srv      *httptest.Server
	code     int    // reponse aux signalements (202 par defaut)
	options  int    // reponse aux OPTIONS (204 par defaut)
	vers     string // si non vide : redirection vers cette adresse
	demandes []demande
}

type demande struct {
	methode, chemin, type_, agent, xagent, xhr string
	identifiant, motDePasse                    string
	authentifie                                bool
	corps                                      string
}

func nouveauFaux(t *testing.T) *faux {
	f := &faux{code: http.StatusAccepted, options: http.StatusNoContent}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corps, _ := io.ReadAll(r.Body)
		d := demande{methode: r.Method, chemin: r.URL.Path, type_: r.Header.Get("Content-Type"), agent: r.Header.Get("User-Agent"),
			xagent: r.Header.Get("X-User-Agent"), xhr: r.Header.Get("X-Requested-With"), corps: string(corps)}
		d.identifiant, d.motDePasse, d.authentifie = r.BasicAuth()
		f.mu.Lock()
		f.demandes = append(f.demandes, d)
		code, options, vers := f.code, f.options, f.vers
		f.mu.Unlock()
		switch {
		case vers != "":
			http.Redirect(w, r, vers, http.StatusTemporaryRedirect)
		case d.identifiant != "moi@exemple.example" || d.motDePasse != mdp:
			w.Header().Set("WWW-Authenticate", `Basic realm="Signal Spam"`)
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodOptions:
			w.WriteHeader(options)
		default:
			w.WriteHeader(code)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *faux) client() *Client { return PourTests(f.srv.URL+"/api/signaler", f.srv.Client()) }

func (f *faux) recues() []demande {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]demande(nil), f.demandes...)
}

// mdp : espaces, accent, deux-points et signes que l'authentification et un
// formulaire malmenent volontiers.
const mdp = "Mot de passe : d'été + 100% & =fin"

// brut : un message dont le base64 contient « + », « / » et « = ».
var brut = []byte("From: Banque <alerte@faux.example>\r\nSubject: =?utf-8?B?w6l0w6k=?=\r\n\r\nCliquez ici ?>>> \xff\xfe\xfb\xef\r\n")

func TestSignaler(t *testing.T) {
	f := nouveauFaux(t)
	c := f.client()
	ctx := context.Background()
	if b := base64.StdEncoding.EncodeToString(brut); !strings.ContainsAny(b, "+") || !strings.Contains(b, "/") || !strings.HasSuffix(b, "=") {
		t.Fatalf("message de test trop simple : %s", b)
	}

	if err := c.Signaler(ctx, "moi@exemple.example", mdp, brut, DossierIndesirables); err != nil {
		t.Fatalf("signalement : %v", err)
	}
	d := f.recues()
	if len(d) != 1 {
		t.Fatalf("%d demandes", len(d))
	}
	x := d[0]
	if x.methode != http.MethodPost || x.chemin != "/api/signaler" || x.type_ != "application/x-www-form-urlencoded" || x.xhr != "XMLHttpRequest" {
		t.Errorf("demande : %+v", x)
	}
	if x.agent != "Purgatorius/test" || x.xagent != "Purgatorius/test" {
		t.Errorf("le client ne se presente pas sous son nom : %q %q", x.agent, x.xagent)
	}
	if !x.authentifie || x.identifiant != "moi@exemple.example" || x.motDePasse != mdp {
		t.Errorf("identifiants recus : %q %q", x.identifiant, x.motDePasse)
	}
	champs, err := url.ParseQuery(x.corps)
	if err != nil || len(champs) != 2 || champs.Get("dossier") != "1" {
		t.Fatalf("formulaire : %v %v", champs, err)
	}
	recu, err := base64.StdEncoding.DecodeString(champs.Get("message"))
	if err != nil || !bytes.Equal(recu, brut) {
		t.Fatalf("le message n'arrive pas tel quel : %q %v", recu, err)
	}
	// Rien du formulaire ne voyage sans encodage (un « + » nu deviendrait une espace).
	if strings.ContainsAny(strings.TrimPrefix(x.corps, "dossier=1&message="), "+/= ") {
		t.Errorf("base64 non encode pour l'URL : %s", x.corps)
	}

	// Tout autre dossier d'origine vaut « autre ».
	for _, dossier := range []int{DossierAutre, 0, 7, -1} {
		if err := c.Signaler(ctx, "moi@exemple.example", mdp, brut, dossier); err != nil {
			t.Fatal(err)
		}
		d = f.recues()
		if champs, _ := url.ParseQuery(d[len(d)-1].corps); champs.Get("dossier") != "2" {
			t.Errorf("dossier %d : %q", dossier, champs.Get("dossier"))
		}
	}
}

func TestSignalerReponses(t *testing.T) {
	f := nouveauFaux(t)
	c := f.client()
	ctx := context.Background()

	// Seul 202 vaut acceptation.
	for _, code := range []int{200, 201, 204, 400, 403, 404, 500, 503} {
		f.mu.Lock()
		f.code = code
		f.mu.Unlock()
		err := c.Signaler(ctx, "moi@exemple.example", mdp, brut, DossierAutre)
		var er *ErreurReponse
		if !errors.As(err, &er) || er.Code != code {
			t.Errorf("reponse %d : %v", code, err)
		}
	}
	// Identifiants refuses.
	err := c.Signaler(ctx, "moi@exemple.example", "mauvais", brut, DossierAutre)
	if !errors.Is(err, ErrIdentifiants) {
		t.Errorf("mot de passe refuse : %v", err)
	}
	if err := c.Signaler(ctx, "autre@exemple.example", mdp, brut, DossierAutre); !errors.Is(err, ErrIdentifiants) {
		t.Errorf("identifiant refuse : %v", err)
	}

	// Rien ne part quand la demande ne peut pas etre faite.
	avant := len(f.recues())
	for nom, x := range map[string]struct {
		id, mdp string
		brut    []byte
		attendu error
	}{
		"identifiant vide":    {"", mdp, brut, ErrSaisie},
		"mot de passe vide":   {"moi@exemple.example", "", brut, ErrSaisie},
		"deux-points":         {"moi:autre", mdp, brut, ErrSaisie},
		"retour a la ligne":   {"moi@exemple.example", "a\r\nX-Injecte: 1", brut, ErrSaisie},
		"identifiant injecte": {"moi\n", mdp, brut, ErrSaisie},
		"message vide":        {"moi@exemple.example", mdp, nil, ErrVide},
		"message trop gros":   {"moi@exemple.example", mdp, make([]byte, TailleMax+1), ErrTropGros},
	} {
		if err := c.Signaler(ctx, x.id, x.mdp, x.brut, DossierAutre); !errors.Is(err, x.attendu) {
			t.Errorf("%s : %v", nom, err)
		}
	}
	if n := len(f.recues()); n != avant {
		t.Errorf("%d demandes parties malgre le refus", n-avant)
	}
	// La taille maximale exacte passe.
	f.mu.Lock()
	f.code = http.StatusAccepted
	f.mu.Unlock()
	if err := c.Signaler(ctx, "moi@exemple.example", mdp, bytes.Repeat([]byte("a"), TailleMax), DossierAutre); err != nil {
		t.Errorf("message de la taille maximale : %v", err)
	}
}

// Une redirection n'est pas suivie : ni le mot de passe ni le message ne
// partent vers un autre serveur.
func TestSignalerRedirection(t *testing.T) {
	recu := 0
	autre := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recu++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer autre.Close()
	f := nouveauFaux(t)
	f.vers = autre.URL + "/api/signaler"
	// Un client qui ferait confiance aux deux serveurs.
	h := f.srv.Client()
	h.Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify = true
	c := PourTests(f.srv.URL+"/api/signaler", h)
	err := c.Signaler(context.Background(), "moi@exemple.example", mdp, brut, DossierAutre)
	var er *ErreurReponse
	if !errors.As(err, &er) || er.Code != http.StatusTemporaryRedirect {
		t.Fatalf("redirection : %v", err)
	}
	if err := c.Verifier(context.Background(), "moi@exemple.example", mdp); !errors.As(err, &er) || er.Code != http.StatusTemporaryRedirect {
		t.Fatalf("redirection a la verification : %v", err)
	}
	if recu != 0 {
		t.Fatalf("la redirection a ete suivie %d fois", recu)
	}
}

func TestVerifier(t *testing.T) {
	f := nouveauFaux(t)
	c := f.client()
	ctx := context.Background()
	if err := c.Verifier(ctx, "moi@exemple.example", mdp); err != nil {
		t.Fatalf("verification : %v", err)
	}
	d := f.recues()
	if len(d) != 1 || d[0].methode != http.MethodOptions || d[0].corps != "" || d[0].type_ != "" || d[0].motDePasse != mdp {
		t.Fatalf("demande de verification : %+v", d)
	}
	if err := c.Verifier(ctx, "moi@exemple.example", "mauvais"); !errors.Is(err, ErrIdentifiants) {
		t.Errorf("mot de passe refuse : %v", err)
	}
	for _, code := range []int{200, 204} {
		f.mu.Lock()
		f.options = code
		f.mu.Unlock()
		if err := c.Verifier(ctx, "moi@exemple.example", mdp); err != nil {
			t.Errorf("reponse %d : %v", code, err)
		}
	}
	for _, code := range []int{403, 404, 405, 500} {
		f.mu.Lock()
		f.options = code
		f.mu.Unlock()
		var er *ErreurReponse
		if err := c.Verifier(ctx, "moi@exemple.example", mdp); !errors.As(err, &er) || er.Code != code {
			t.Errorf("reponse %d : %v", code, err)
		}
	}
	avant := len(f.recues())
	if err := c.Verifier(ctx, "", mdp); !errors.Is(err, ErrSaisie) {
		t.Errorf("identifiant vide : %v", err)
	}
	if len(f.recues()) != avant {
		t.Error("verification partie sans identifiant")
	}
}

// Aucune erreur ne cite le mot de passe, l'identifiant ou le message.
func TestErreursSansSecret(t *testing.T) {
	f := nouveauFaux(t)
	c := f.client()
	f.srv.Close() // service injoignable
	ctx := context.Background()
	err := c.Signaler(ctx, "moi@exemple.example", mdp, brut, DossierAutre)
	var reseau *ErreurReseau
	if !errors.As(err, &reseau) {
		t.Fatalf("service injoignable : %v", err)
	}
	annule, annuler := context.WithCancel(ctx)
	annuler()
	errAnnule := c.Signaler(annule, "moi@exemple.example", mdp, brut, DossierAutre)
	if !errors.Is(errAnnule, context.Canceled) || errors.As(errAnnule, &reseau) {
		t.Errorf("annulation prise pour une panne du reseau : %v", errAnnule)
	}
	for _, e := range []error{err, errAnnule, c.Verifier(ctx, "moi@exemple.example", mdp), ErrIdentifiants, ErrSaisie, &ErreurReponse{Code: 500}} {
		s := e.Error()
		for _, interdit := range []string{mdp, "d'été", "moi@exemple.example", "Cliquez", base64.StdEncoding.EncodeToString(brut)[:16], "Basic "} {
			if strings.Contains(s, interdit) {
				t.Errorf("erreur qui cite %q : %s", interdit, s)
			}
		}
	}
}

// Le vrai client ne parle qu'a l'adresse fixe du service, en HTTPS, sans
// suivre de redirection.
func TestNouveau(t *testing.T) {
	c := Nouveau("1.2.3")
	u, err := url.Parse(Adresse)
	if err != nil || u.Scheme != "https" || u.Host != "www.signal-spam.fr" || u.Path != "/api/signaler" || u.User != nil || u.RawQuery != "" {
		t.Fatalf("adresse du service : %q", Adresse)
	}
	if c.adresse != Adresse || c.agent != "Purgatorius/1.2.3" {
		t.Errorf("client : %q %q", c.adresse, c.agent)
	}
	if c.http.CheckRedirect == nil || c.http.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Error("le client suivrait une redirection")
	}
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.InsecureSkipVerify || tr.TLSClientConfig.MinVersion < 0x0303 {
		t.Errorf("transport : %+v", c.http.Transport)
	}
	if tr.ResponseHeaderTimeout <= 0 || tr.ResponseHeaderTimeout > 5*time.Minute {
		t.Errorf("delai de reponse : %v", tr.ResponseHeaderTimeout)
	}
	if Nouveau("").agent != "Purgatorius/dev" {
		t.Errorf("agent sans version : %q", Nouveau("").agent)
	}
	if strings.Contains(c.String(), "signal-spam.fr") || !strings.Contains(c.String(), "Purgatorius/1.2.3") {
		t.Errorf("String : %s", c.String())
	}
}

func TestValider(t *testing.T) {
	for _, ok := range [][2]string{{"moi@exemple.example", mdp}, {"Prénom Nom", "p"}, {"a", strings.Repeat("x", 1024)}} {
		if err := Valider(ok[0], ok[1]); err != nil {
			t.Errorf("%q : %v", ok[0], err)
		}
	}
	for _, ko := range [][2]string{{"", "x"}, {"x", ""}, {"a:b", "x"}, {"a\x00", "x"}, {"a", "x\x7f"}, {"a\tb", "x"}, {strings.Repeat("a", 321), "x"}, {"a", strings.Repeat("x", 1025)}} {
		if err := Valider(ko[0], ko[1]); !errors.Is(err, ErrSaisie) {
			t.Errorf("%q / %d caracteres : %v", ko[0], len(ko[1]), err)
		}
	}
}
