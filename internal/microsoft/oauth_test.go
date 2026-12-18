package microsoft

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fausse plateforme d'identite : points d'acces devicecode et token.
type plateforme struct {
	mu sync.Mutex
	// reponses du point d'acces des jetons, dans l'ordre ; la derniere est
	// repetee.
	jetons []reponse
	// code : reponse du point d'acces devicecode.
	code     reponse
	demandes []url.Values // formulaires recus par le point d'acces des jetons
	chemins  []string
}

type reponse struct {
	statut int
	corps  string
}

func (p *plateforme) servir(t *testing.T) Reglages {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("requete inattendue : %s %s (%s)", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		_ = r.ParseForm()
		p.mu.Lock()
		p.chemins = append(p.chemins, r.URL.Path)
		rep := p.code
		if strings.HasSuffix(r.URL.Path, "/token") {
			p.demandes = append(p.demandes, r.PostForm)
			rep = p.jetons[min(len(p.demandes), len(p.jetons))-1]
		}
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rep.statut)
		w.Write([]byte(rep.corps))
	}))
	t.Cleanup(srv.Close)
	return Reglages{ClientID: "client-de-test", Locataire: "common", Redirection: "https://localhost", Base: srv.URL, IntervalleMin: time.Millisecond}
}

func (p *plateforme) recues() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.demandes...)
}

const (
	repCode    = `{"device_code":"APPAREIL-SECRET","user_code":"ABCD2345","verification_uri":"https://www.microsoft.com/link","expires_in":900,"interval":0,"message":"..."}`
	repJetons  = `{"token_type":"Bearer","scope":"https://outlook.office.com/IMAP.AccessAsUser.All","expires_in":3599,"access_token":"ACCES-1","refresh_token":"RAFRAICHIR-1"}`
	repAttente = `{"error":"authorization_pending","error_description":"AADSTS70016: OAuth 2.0 device flow error. Authorization is pending. Continue polling.\r\nTrace ID: 0000\r\nCorrelation ID: 1111"}`
)

func accelerer(t *testing.T) {
	t.Helper()
	ra := ralentissement
	ralentissement = 2 * time.Millisecond
	t.Cleanup(func() { ralentissement = ra })
}

// Connexion par code : la demande, l'attente (en cours, puis « ralentir »),
// puis les jetons.
func TestCodeAppareil(t *testing.T) {
	accelerer(t)
	p := &plateforme{code: reponse{200, repCode}, jetons: []reponse{
		{400, repAttente},
		{400, `{"error":"slow_down","error_description":"AADSTS50196"}`},
		{400, repAttente},
		{200, repJetons},
	}}
	r := p.servir(t)
	c, err := r.DemanderCode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Utilisateur != "ABCD2345" || c.Adresse != "https://www.microsoft.com/link" || c.Appareil != "APPAREIL-SECRET" || time.Until(c.Expire) < 14*time.Minute {
		t.Fatalf("code : %+v", c)
	}
	j, err := r.AttendreJetons(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if j.Acces != "ACCES-1" || j.Rafraichissement != "RAFRAICHIR-1" || time.Until(j.Expire) < 59*time.Minute {
		t.Fatalf("jetons : %+v", j)
	}
	recues := p.recues()
	if len(recues) != 4 {
		t.Fatalf("interrogations : %d, attendu 4", len(recues))
	}
	for _, f := range recues {
		if f.Get("client_id") != "client-de-test" || f.Get("device_code") != "APPAREIL-SECRET" || f.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
			t.Fatalf("interrogation : %v", f)
		}
	}
	if p.chemins[0] != "/common/oauth2/v2.0/devicecode" || p.chemins[1] != "/common/oauth2/v2.0/token" {
		t.Fatalf("chemins : %v", p.chemins)
	}
}

func TestCodeAppareilIssues(t *testing.T) {
	accelerer(t)
	for _, cas := range []struct {
		nom     string
		rep     reponse
		attendu error
		refuse  bool // FluxRefuse attendu
	}{
		{nom: "expire", rep: reponse{400, `{"error":"expired_token","error_description":"AADSTS70020"}`}, attendu: ErrCodeExpire},
		{nom: "refusee", rep: reponse{400, `{"error":"authorization_declined","error_description":"AADSTS70018"}`}, attendu: ErrRefusee},
		{nom: "client non public", rep: reponse{401, `{"error":"invalid_client","error_description":"AADSTS7000218: The request body must contain the following parameter: 'client_assertion' or 'client_secret'.\r\nTrace ID: 42"}`}, refuse: true},
		{nom: "sans rafraichissement", rep: reponse{200, `{"access_token":"ACCES-1","expires_in":3600}`}, attendu: ErrSansRafraichissement},
	} {
		p := &plateforme{code: reponse{200, repCode}, jetons: []reponse{{400, repAttente}, cas.rep}}
		r := p.servir(t)
		c, err := r.DemanderCode(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.AttendreJetons(context.Background(), c)
		if err == nil {
			t.Fatalf("%s : connexion acceptee", cas.nom)
		}
		if cas.attendu != nil && !errors.Is(err, cas.attendu) {
			t.Fatalf("%s : erreur %v, attendu %v", cas.nom, err, cas.attendu)
		}
		var e *Erreur
		if cas.refuse {
			if !errors.As(err, &e) || !e.FluxRefuse() || e.Statut != 401 {
				t.Fatalf("%s : refus du mode de connexion attendu, obtenu %v", cas.nom, err)
			}
			if strings.Contains(e.Description, "Trace ID") || !strings.HasPrefix(e.Description, "AADSTS7000218") {
				t.Fatalf("%s : description %q (premiere ligne attendue)", cas.nom, e.Description)
			}
		}
		if strings.Contains(err.Error(), "APPAREIL-SECRET") || strings.Contains(err.Error(), "ACCES-1") {
			t.Fatalf("%s : un secret apparait dans l'erreur : %v", cas.nom, err)
		}
	}
}

// Le code deja expire n'interroge plus Microsoft ; l'annulation rend l'erreur
// du contexte.
func TestCodeAppareilExpireEtAnnule(t *testing.T) {
	accelerer(t)
	p := &plateforme{code: reponse{200, repCode}, jetons: []reponse{{400, repAttente}}}
	r := p.servir(t)
	c, _ := r.DemanderCode(context.Background())
	perime := c
	perime.Expire = time.Now().Add(-time.Second)
	if _, err := r.AttendreJetons(context.Background(), perime); !errors.Is(err, ErrCodeExpire) || len(p.recues()) != 0 {
		t.Fatalf("code perime : %v, %d interrogations", err, len(p.recues()))
	}
	ctx, annuler := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); annuler() }()
	if _, err := r.AttendreJetons(ctx, c); !errors.Is(err, context.Canceled) {
		t.Fatalf("annulation : %v", err)
	}
}

// Une demande de code refusee (identifiant inconnu, mode interdit) est une
// *Erreur ; une reponse qui n'est pas du JSON aussi.
func TestDemanderCodeRefuse(t *testing.T) {
	p := &plateforme{code: reponse{400, `{"error":"unauthorized_client","error_description":"AADSTS700016: Application with identifier 'x' was not found in the directory."}`}}
	r := p.servir(t)
	_, err := r.DemanderCode(context.Background())
	var e *Erreur
	if !errors.As(err, &e) || e.Code != "unauthorized_client" || !e.FluxRefuse() {
		t.Fatalf("erreur : %v", err)
	}
	p.code = reponse{502, "<html>Bad Gateway</html>"}
	if _, err := r.DemanderCode(context.Background()); !errors.As(err, &e) || e.Code != "http_502" || e.FluxRefuse() {
		t.Fatalf("erreur : %v", err)
	}
	p.code = reponse{200, `{"user_code":"ABCD"}`}
	if _, err := r.DemanderCode(context.Background()); err == nil {
		t.Fatal("reponse incomplete acceptee")
	}
}

// Plateforme injoignable : l'attente tolere quelques coupures puis abandonne.
func TestCodeAppareilReseauCoupe(t *testing.T) {
	accelerer(t)
	p := &plateforme{code: reponse{200, repCode}, jetons: []reponse{{400, repAttente}}}
	r := p.servir(t)
	c, _ := r.DemanderCode(context.Background())
	r.Base = "http://127.0.0.1:1" // port ferme
	r.HTTP = &http.Client{Timeout: time.Second}
	_, err := r.AttendreJetons(context.Background(), c)
	var e *Erreur
	if err == nil || errors.As(err, &e) || !strings.Contains(err.Error(), "injoignable") {
		t.Fatalf("erreur : %v", err)
	}
}

// Connexion par adresse collee : la page de connexion porte le defi PKCE,
// l'echange envoie le verificateur correspondant.
func TestAdresseCollee(t *testing.T) {
	p := &plateforme{jetons: []reponse{{200, repJetons}}}
	r := p.servir(t)
	d, err := r.PreparerAdresse("moi@hotmail.example")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/common/oauth2/v2.0/authorize" || q.Get("client_id") != "client-de-test" || q.Get("response_type") != "code" ||
		q.Get("redirect_uri") != "https://localhost" || q.Get("login_hint") != "moi@hotmail.example" || q.Get("code_challenge_method") != "S256" ||
		!strings.Contains(q.Get("scope"), "IMAP.AccessAsUser.All") || !strings.Contains(q.Get("scope"), "offline_access") {
		t.Fatalf("page de connexion : %s", d.URL)
	}
	if len(q.Get("state")) < 16 || len(q.Get("code_challenge")) != 43 {
		t.Fatalf("etat ou defi trop courts : %v", q)
	}
	autre, _ := r.PreparerAdresse("moi@hotmail.example")
	if autre.URL == d.URL {
		t.Fatal("deux demandes identiques : etat et defi non aleatoires")
	}

	collee := "  https://localhost/?code=M.C507_BAY.2.U.code-abc&state=" + url.QueryEscape(q.Get("state")) + "\n"
	j, err := r.EchangerAdresse(context.Background(), d, collee)
	if err != nil || j.Acces != "ACCES-1" || j.Rafraichissement != "RAFRAICHIR-1" {
		t.Fatalf("echange : %+v %v", j, err)
	}
	f := p.recues()[0]
	defi := sha256.Sum256([]byte(f.Get("code_verifier")))
	if f.Get("grant_type") != "authorization_code" || f.Get("code") != "M.C507_BAY.2.U.code-abc" || f.Get("redirect_uri") != "https://localhost" ||
		f.Get("client_id") != "client-de-test" || base64.RawURLEncoding.EncodeToString(defi[:]) != q.Get("code_challenge") {
		t.Fatalf("echange : %v", f)
	}
}

func TestExtraireCode(t *testing.T) {
	for _, cas := range []struct {
		collee, code string
		err          error
	}{
		{"https://localhost/?code=ABC&state=ETAT", "ABC", nil},
		{"https://localhost/?code=ABC&state=ETAT#", "ABC", nil},
		{"https://localhost/?state=ETAT&code=A%2FB", "A/B", nil},
		{"https://localhost/?code=ABC", "ABC", nil}, // sans etat : admis
		{"localhost/?code=ABC&state=ETAT", "ABC", nil},
		{"?code=ABC&state=ETAT", "ABC", nil},
		{"code=ABC&state=ETAT", "ABC", nil},
		{"https://localhost/#code=ABC&state=ETAT", "ABC", nil},
		{"M.C507_BAY.2.U.abc-def", "M.C507_BAY.2.U.abc-def", nil},
		{"https://localhost/?code=ABC&state=AUTRE", "", ErrEtat},
		{"https://localhost/", "", ErrSansCode},
		{"https://localhost/?state=ETAT", "", ErrSansCode},
		{"   ", "", ErrSansCode},
		{"je ne sais pas quoi coller", "", ErrSansCode},
	} {
		code, err := extraireCode(cas.collee, "ETAT")
		if code != cas.code || !errors.Is(err, cas.err) {
			t.Errorf("%q : %q %v, attendu %q %v", cas.collee, code, err, cas.code, cas.err)
		}
	}
	_, err := extraireCode("https://localhost/?error=access_denied&error_description=The+user+has+denied+access.%0D%0ATrace&state=ETAT", "ETAT")
	var e *Erreur
	if !errors.As(err, &e) || e.Code != "access_denied" || e.Description != "The user has denied access." {
		t.Fatalf("refus dans l'adresse : %v", err)
	}
}

// Rafraichissement : le nouveau jeton de rafraichissement remplace l'ancien ;
// sans nouveau jeton, l'ancien est rendu ; un jeton perime demande une
// reconnexion.
func TestRafraichir(t *testing.T) {
	p := &plateforme{jetons: []reponse{
		{200, `{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`},
		{200, `{"access_token":"ACCES-3","expires_in":3600}`},
		{400, `{"error":"invalid_grant","error_description":"AADSTS70000: The user could not be authenticated as the grant is expired."}`},
	}}
	r := p.servir(t)
	j, err := r.Rafraichir(context.Background(), "RAFRAICHIR-1")
	if err != nil || j.Acces != "ACCES-2" || j.Rafraichissement != "RAFRAICHIR-2" {
		t.Fatalf("premier : %+v %v", j, err)
	}
	if f := p.recues()[0]; f.Get("grant_type") != "refresh_token" || f.Get("refresh_token") != "RAFRAICHIR-1" || f.Get("client_id") != "client-de-test" {
		t.Fatalf("demande : %v", f)
	}
	j, err = r.Rafraichir(context.Background(), "RAFRAICHIR-2")
	if err != nil || j.Acces != "ACCES-3" || j.Rafraichissement != "RAFRAICHIR-2" {
		t.Fatalf("deuxieme : %+v %v", j, err)
	}
	_, err = r.Rafraichir(context.Background(), "RAFRAICHIR-2")
	if !errors.Is(err, ErrReconnexion) || strings.Contains(err.Error(), "RAFRAICHIR") {
		t.Fatalf("perime : %v", err)
	}
	if _, err := r.Rafraichir(context.Background(), ""); !errors.Is(err, ErrReconnexion) || len(p.recues()) != 3 {
		t.Fatalf("jeton vide : %v", err)
	}
}

func TestReglages(t *testing.T) {
	r := reglagesDepuis(func(string) string { return "" })
	if r.ClientID != ClientIDParDefaut || r.Locataire != "common" || r.Redirection != "https://localhost" {
		t.Fatalf("defaut : %+v", r)
	}
	if got := r.adresse("token"); got != "https://login.microsoftonline.com/common/oauth2/v2.0/token" {
		t.Fatalf("adresse : %s", got)
	}
	env := map[string]string{EnvClientID: " 11111111-2222-3333-4444-555555555555 ", EnvLocataire: "consumers", EnvRedirection: "http://localhost:8400"}
	r = reglagesDepuis(func(k string) string { return env[k] })
	if r.ClientID != "11111111-2222-3333-4444-555555555555" || r.Locataire != "consumers" || r.Redirection != "http://localhost:8400" {
		t.Fatalf("environnement : %+v", r)
	}
}

// Les reponses de la fausse plateforme sont du JSON valide (garde-fou des
// constantes de ce fichier).
func TestConstantesJSON(t *testing.T) {
	for _, s := range []string{repCode, repJetons, repAttente} {
		if !json.Valid([]byte(s)) {
			t.Fatalf("JSON invalide : %s", s)
		}
	}
}

// Sans identifiant d'application, rien ne part vers Microsoft : ni demande de
// code, ni page de connexion, ni rafraichissement.
func TestSansIdentifiant(t *testing.T) {
	p := &plateforme{code: reponse{200, repCode}, jetons: []reponse{{200, repJetons}}}
	r := p.servir(t)
	r.ClientID = ""
	if _, err := r.DemanderCode(context.Background()); !errors.Is(err, ErrSansIdentifiant) {
		t.Fatalf("demande de code : %v", err)
	}
	if _, err := r.PreparerAdresse("moi@hotmail.example"); !errors.Is(err, ErrSansIdentifiant) {
		t.Fatalf("page de connexion : %v", err)
	}
	if _, err := r.Rafraichir(context.Background(), "jeton-garde"); !errors.Is(err, ErrSansIdentifiant) {
		t.Fatalf("rafraichissement : %v", err)
	}
	p.mu.Lock()
	n := len(p.chemins)
	p.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d requete(s) envoyee(s) sans identifiant", n)
	}
	// L'identifiant fourni avec le code, s'il existe, a la forme d'un
	// identifiant d'application, et n'est pas celui de Thunderbird, qu'une
	// version de travail de ce fork empruntait : il est reconnu a son
	// empreinte, pour ne pas l'ecrire ici.
	if id := ClientIDParDefaut; id != "" {
		empreinte := fmt.Sprintf("%x", sha256.Sum256([]byte(id)))
		if len(id) != 36 || strings.Count(id, "-") != 4 || empreinte == "a3b71a3e048e0e44a82478e54615b4aa1838b518bf1259b4b0925da3d032048f" {
			t.Fatalf("identifiant par defaut inattendu : %q", id)
		}
	}
}
