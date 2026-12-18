package web

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

const (
	utilisateurTest = "camille"
	motDePasseTest  = "Vacances  d'été 100%"
)

// Le journal du serveur (connexions, refus) n'encombre pas la sortie des
// tests.
func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		// La version web est un serveur pour Linux (image Docker) : ses moteurs
		// recoivent leurs tubes par ExtraFiles, que Windows n'a pas, et ses
		// fichiers sont proteges par des droits Unix.
		fmt.Println("version web : pas de serveur sous Windows, tests passes")
		os.Exit(0)
	}
	if os.Getenv(envMoteurTest) != "" {
		// Le binaire de test relance en moteur d'une personne (processus_test.go).
		os.Exit(moteurDeTest())
	}
	log.SetOutput(io.Discard)
	// L'empreinte d'un mot de passe coute, expres, une fraction de seconde :
	// les tests s'en passent.
	iterationsMotDePasse = 1000
	os.Exit(m.Run())
}

// moteurFaux : ce que le serveur relaie dans les tests.
type moteurFaux struct {
	nom    string // la personne a qui il appartient
	mu     sync.Mutex
	appels []string
}

func (m *moteurFaux) Qui() string { m.noter("Qui"); return m.nom }

func (m *moteurFaux) vus() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.appels...)
}

// moteursTest : un moteur factice par personne, cree a sa premiere demande.
type moteursTest struct {
	mu                 sync.Mutex
	faux               map[string]*moteurFaux
	locaux             map[string]Moteur
	arretes, supprimes []string
	// echecSuppression : l'effacement des donnees echoue.
	echecSuppression error
}

func nouveauxMoteursTest() *moteursTest {
	return &moteursTest{faux: map[string]*moteurFaux{}, locaux: map[string]Moteur{}}
}

func (m *moteursTest) Moteur(id string) (Moteur, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.locaux[id]; ok {
		return x, nil
	}
	f := &moteurFaux{nom: id}
	x, err := NouveauMoteurLocal(f, methodesTest, NouveauDiffuseur())
	if err != nil {
		return nil, err
	}
	m.faux[id], m.locaux[id] = f, x
	return x, nil
}

func (m *moteursTest) Arreter(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.arretes = append(m.arretes, id)
	if x, ok := m.locaux[id]; ok {
		x.Evenements().Fermer()
		delete(m.locaux, id)
		delete(m.faux, id)
	}
}

func (m *moteursTest) Supprimer(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Le moteur s'arrete dans tous les cas ; ce sont ses donnees qui
	// peuvent resister.
	if x, ok := m.locaux[id]; ok {
		x.Evenements().Fermer()
		delete(m.locaux, id)
		delete(m.faux, id)
	}
	if m.echecSuppression != nil {
		return m.echecSuppression
	}
	m.supprimes = append(m.supprimes, id)
	return nil
}

// de rend le moteur factice de la personne (nil : pas lance).
func (m *moteursTest) de(id string) *moteurFaux {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.faux[id]
}

func (m *moteursTest) diffuseur(id string) *Diffuseur {
	x, _ := m.Moteur(id)
	return x.Evenements()
}

func (m *moteursTest) releve() (arretes, supprimes []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.arretes...), append([]string(nil), m.supprimes...)
}

type colis struct {
	Nom    string `json:"nom"`
	Taille int64  `json:"taille"`
}

func (m *moteurFaux) noter(n string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appels = append(m.appels, n)
}

func (m *moteurFaux) Version() string { m.noter("Version"); return "1.2.3" }
func (m *moteurFaux) Ajouter(a, b int) int {
	m.noter("Ajouter")
	return a + b
}
func (m *moteurFaux) Ranger(id string, uids []uint32, c colis) (colis, error) {
	m.noter("Ranger")
	if id == "" {
		return colis{}, errors.New("compte_inconnu")
	}
	return colis{Nom: id + "/" + c.Nom, Taille: int64(len(uids)) + c.Taille}, nil
}
func (m *moteurFaux) Effacer(id string) error {
	m.noter("Effacer")
	if id == "refus" {
		return errors.New("lecture_seule")
	}
	return nil
}
func (m *moteurFaux) Rien()   { m.noter("Rien") }
func (m *moteurFaux) Casser() { panic("secret-du-moteur") }
func (m *moteurFaux) Interdit() string {
	m.noter("Interdit")
	return "jamais"
}

var methodesTest = []string{"Version", "Ajouter", "Ranger", "Effacer", "Rien", "Casser", "Qui"}

var interfaceTest = fstest.MapFS{
	"index.html":           {Data: []byte("<!doctype html><title>app</title>")},
	"assets/index-abc.js":  {Data: []byte("console.log(1)")},
	"assets/index-abc.css": {Data: []byte("body{}")},
	"assets/police.woff2":  {Data: []byte("w")},
}

// banc : un serveur de test et son horloge.
type banc struct {
	t       *testing.T
	s       *Serveur
	moteur  *moteurFaux // celui de l'administrateur
	moteurs *moteursTest
	dossier string
	mu      sync.Mutex
	heure   time.Time
	pauses  []time.Duration
}

func (b *banc) maintenant() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.heure
}

func (b *banc) avancer(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.heure = b.heure.Add(d)
}

func (b *banc) options() Options {
	return Options{
		Utilisateur: utilisateurTest, MotDePasse: motDePasseTest, Moteurs: b.moteurs,
		Interface: interfaceTest, Dossier: b.dossier, Maintenant: b.maintenant,
		Pause: func(d time.Duration) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.pauses = append(b.pauses, d)
		},
	}
}

func nouveauBanc(t *testing.T) *banc {
	t.Helper()
	b := &banc{t: t, moteurs: nouveauxMoteursTest(), dossier: t.TempDir(), heure: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	_, _ = b.moteurs.Moteur(IDAdmin)
	b.moteur = b.moteurs.de(IDAdmin)
	s, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	b.s = s
	t.Cleanup(s.Fermer)
	return b
}

// demande : une demande au serveur, hors reseau.
type demande struct {
	methode, chemin, corps string
	entetes                map[string]string
	cookie                 string
	poste                  string
}

func (b *banc) faire(d demande) *httptest.ResponseRecorder {
	b.t.Helper()
	if d.methode == "" {
		d.methode = http.MethodGet
	}
	r := httptest.NewRequest(d.methode, "https://purgatorius.test:8443"+d.chemin, strings.NewReader(d.corps))
	for k, v := range d.entetes {
		r.Header.Set(k, v)
	}
	if d.cookie != "" {
		r.AddCookie(&http.Cookie{Name: nomCookie, Value: d.cookie})
	}
	r.RemoteAddr = "192.168.1.20:50000"
	if d.poste != "" {
		r.RemoteAddr = d.poste + ":50000"
	}
	w := httptest.NewRecorder()
	b.s.ServeHTTP(w, r)
	return w
}

// dePage : les en-tetes que la page joint a une ecriture.
func dePage() map[string]string {
	return map[string]string{"Content-Type": "application/json", enTeteAppel: "1", "Origin": "https://purgatorius.test:8443", "Sec-Fetch-Site": "same-origin"}
}

func corpsConnexion(u, m string) string {
	brut, _ := json.Marshal(map[string]string{"utilisateur": u, "motDePasse": m})
	return string(brut)
}

func (b *banc) connecter() string {
	b.t.Helper()
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage()})
	if w.Code != http.StatusOK {
		b.t.Fatalf("connexion : %d %s", w.Code, w.Body)
	}
	return cookieDe(b.t, w).Value
}

// connecterAvec : l'administrateur, avec un autre mot de passe que celui du
// banc (serveur redemarre avec d'autres identifiants).
func (b *banc) connecterAvec(motDePasse string) string {
	b.t.Helper()
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasse), entetes: dePage()})
	if w.Code != http.StatusOK {
		b.t.Fatalf("connexion : %d %s", w.Code, w.Body)
	}
	return cookieDe(b.t, w).Value
}

func enBase64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func cookieDe(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == nomCookie {
			return c
		}
	}
	t.Fatal("pas de cookie de session")
	return nil
}

func (b *banc) appeler(cookie, methode, args string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.faire(demande{methode: "POST", chemin: "/api/appel", corps: `{"methode":"` + methode + `","args":` + args + `}`, entetes: dePage(), cookie: cookie})
}

func codeDe(t *testing.T, w *httptest.ResponseRecorder) reponse {
	t.Helper()
	var r reponse
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatalf("corps illisible : %q", w.Body)
	}
	return r
}

func TestValiderIdentifiants(t *testing.T) {
	for _, c := range []struct {
		u, m string
		veut error
	}{
		{"camille", "12345678", nil},
		{"camille", "été-été!", nil}, // 8 caracteres, davantage d'octets
		{"camille", "1234567", ErrMotDePasseCourt},
		{"camille", "ééééééé", ErrMotDePasseCourt}, // 7 caracteres, 14 octets
		{"camille", "", ErrIdentifiants},
		{"", "12345678", ErrIdentifiants},
		{"  ", "12345678", ErrIdentifiants},
	} {
		if err := ValiderIdentifiants(c.u, c.m); !errors.Is(err, c.veut) {
			t.Errorf("%q/%q : %v, attendu %v", c.u, c.m, err, c.veut)
		}
	}
}

// Les valeurs annoncees a la personne (page de connexion, reglages,
// documentation) : les changer se decide, et se dit.
func TestValeursAnnoncees(t *testing.T) {
	if MotDePasseMin != 8 || essaisLibres != 5 || attenteBase != 30*time.Second || attenteMax != 15*time.Minute ||
		dureeSession != 30*24*time.Hour || delaiEchec < 300*time.Millisecond || essaisLibresEnsemble > 20 || sessionsMax > 64 {
		t.Error("une valeur annoncee a change")
	}
}

func TestNouveauRefus(t *testing.T) {
	b := &banc{t: t, moteurs: nouveauxMoteursTest(), dossier: t.TempDir(), heure: time.Now()}
	for nom, change := range map[string]func(*Options){
		"sans mot de passe":  func(o *Options) { o.MotDePasse = "" },
		"mot de passe court": func(o *Options) { o.MotDePasse = "court" },
		"sans identifiant":   func(o *Options) { o.Utilisateur = "" },
		"sans moteurs":       func(o *Options) { o.Moteurs = nil },
		"registre illisible": func(o *Options) {
			o.Dossier = t.TempDir()
			_ = os.WriteFile(filepath.Join(o.Dossier, fichierUtilisateurs), []byte(`{"utilisateurs":[{"id":"x"}]}`), 0o600)
		},
		"registre tronque": func(o *Options) {
			o.Dossier = t.TempDir()
			_ = os.WriteFile(filepath.Join(o.Dossier, fichierUtilisateurs), []byte(`{"utilisateurs":[`), 0o600)
		},
		"interface absente": func(o *Options) { o.Interface = fstest.MapFS{"gitkeep": {}} },
		"sans interface":    func(o *Options) { o.Interface = nil },
		"sans dossier":      func(o *Options) { o.Dossier = "" },
		"dossier inutilisable": func(o *Options) {
			f := filepath.Join(t.TempDir(), "fichier")
			_ = os.WriteFile(f, nil, 0o600)
			o.Dossier = filepath.Join(f, "dessous")
		},
	} {
		o := b.options()
		change(&o)
		if s, err := Nouveau(o); err == nil {
			s.Fermer()
			t.Errorf("%s : serveur accepte", nom)
		}
	}
}

func TestToutDemandeUneSession(t *testing.T) {
	b := nouveauBanc(t)
	// Sans session : la page principale renvoie a la connexion, le reste est
	// refuse, et rien n'atteint le moteur.
	w := b.faire(demande{chemin: "/"})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/connexion" {
		t.Errorf("/ sans session : %d vers %q", w.Code, w.Header().Get("Location"))
	}
	for _, chemin := range []string{"/index.html", "/assets/index-abc.js", "/assets/index-abc.css", "/api/evenements", "/inconnu", "/assets/", "/../index.html"} {
		w := b.faire(demande{chemin: chemin})
		if chemin == "/index.html" || chemin == "/../index.html" {
			if w.Code != http.StatusSeeOther {
				t.Errorf("%s sans session : %d", chemin, w.Code)
			}
			continue
		}
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s sans session : %d", chemin, w.Code)
		}
		if strings.Contains(w.Body.String(), "console.log") || strings.Contains(w.Body.String(), "body{}") {
			t.Errorf("%s sans session : contenu servi", chemin)
		}
	}
	if w := b.appeler("", "Version", "[]"); w.Code != http.StatusUnauthorized || codeDe(t, w).Code != "session" {
		t.Errorf("appel sans session : %d %s", w.Code, w.Body)
	}
	if w := b.appeler("jeton-invente", "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("appel avec un faux jeton : %d", w.Code)
	}
	if len(b.moteur.appels) != 0 {
		t.Errorf("le moteur a ete appele sans session : %v", b.moteur.appels)
	}
	// La page de connexion et la sonde, elles, sont publiques.
	for chemin, attendu := range map[string]string{"/connexion": "text/html", "/connexion.css": "text/css", "/connexion.js": "text/javascript", "/icone.png": "image/png", "/favicon.ico": "image/png", "/api/sante": ""} {
		w := b.faire(demande{chemin: chemin})
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), attendu) {
			t.Errorf("%s : %d %q", chemin, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if w := b.faire(demande{chemin: "/api/session"}); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"ouverte":false}` {
		t.Errorf("/api/session sans session : %d %s", w.Code, w.Body)
	}
	if w := b.faire(demande{chemin: "/api/session", cookie: "jeton-invente"}); strings.TrimSpace(w.Body.String()) != `{"ouverte":false}` {
		t.Errorf("/api/session avec un faux jeton : %s", w.Body)
	}
	// La sonde ne dit rien de l'application.
	if corps := b.faire(demande{chemin: "/api/sante"}).Body.String(); corps != "ok\n" {
		t.Errorf("sonde : %q", corps)
	}
}

func TestConnexionEtInterface(t *testing.T) {
	b := nouveauBanc(t)
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage()})
	if w.Code != http.StatusOK {
		t.Fatalf("connexion : %d %s", w.Code, w.Body)
	}
	c := cookieDe(t, w)
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.MaxAge != int(dureeSession/time.Second) {
		t.Errorf("cookie mal protege : %+v", c)
	}
	if !strings.HasPrefix(c.Name, "__Host-") || len(c.Value) < 40 {
		t.Errorf("cookie : nom %q, jeton de %d caracteres", c.Name, len(c.Value))
	}
	if strings.Contains(w.Body.String(), c.Value) {
		t.Error("le jeton figure dans le corps de la reponse")
	}
	// Le jeton n'est pas garde tel quel sur le disque.
	brut, err := os.ReadFile(filepath.Join(b.dossier, fichierSessions))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(brut), c.Value) || strings.Contains(string(brut), motDePasseTest) || strings.Contains(string(brut), utilisateurTest) {
		t.Error("le fichier des sessions contient le jeton ou les identifiants")
	}
	if info, _ := os.Stat(filepath.Join(b.dossier, fichierSessions)); info.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier des sessions : %v", info.Mode().Perm())
	}
	for chemin, veut := range map[string][2]string{
		"/":                     {"text/html; charset=utf-8", "no-store"},
		"/index.html":           {"text/html; charset=utf-8", "no-store"},
		"/assets/index-abc.js":  {"text/javascript; charset=utf-8", "private, max-age=31536000, immutable"},
		"/assets/index-abc.css": {"text/css; charset=utf-8", "private, max-age=31536000, immutable"},
		"/assets/police.woff2":  {"font/woff2", "private, max-age=31536000, immutable"},
	} {
		w := b.faire(demande{chemin: chemin, cookie: c.Value})
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != veut[0] || w.Header().Get("Cache-Control") != veut[1] {
			t.Errorf("%s : %d %q %q", chemin, w.Code, w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
		}
	}
	for _, chemin := range []string{"/absent.js", "/assets", "/assets/", "/assets/../../serveur.go"} {
		if w := b.faire(demande{chemin: chemin, cookie: c.Value}); w.Code != http.StatusNotFound {
			t.Errorf("%s : %d", chemin, w.Code)
		}
	}
	if w := b.faire(demande{chemin: "/api/session", cookie: c.Value}); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"ouverte":true,"identifiant":"camille","admin":true}` {
		t.Errorf("/api/session : %d %s", w.Code, w.Body)
	}
	if w := b.faire(demande{chemin: "/api/autre", cookie: c.Value}); w.Code != http.StatusNotFound {
		t.Errorf("/api/autre : %d", w.Code)
	}
	if w := b.faire(demande{methode: "POST", chemin: "/", cookie: c.Value, entetes: dePage()}); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / : %d", w.Code)
	}
	if w := b.faire(demande{methode: "HEAD", chemin: "/", cookie: c.Value}); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Errorf("HEAD / : %d, %d octets", w.Code, w.Body.Len())
	}
}

func TestEntetesDeSecurite(t *testing.T) {
	b := nouveauBanc(t)
	jeton := b.connecter()
	for _, d := range []demande{{chemin: "/connexion"}, {chemin: "/", cookie: jeton}, {chemin: "/assets/index-abc.js", cookie: jeton}, {chemin: "/api/session"}, {chemin: "/inconnu"}, {methode: "POST", chemin: "/api/appel"}} {
		e := b.faire(d).Header()
		csp := e.Get("Content-Security-Policy")
		for _, regle := range []string{"default-src 'self'", "script-src 'self'", "connect-src 'self'", "object-src 'none'", "base-uri 'none'", "form-action 'self'", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, regle) {
				t.Errorf("%s : politique sans %q", d.chemin, regle)
			}
		}
		if strings.Contains(strings.SplitN(csp, "style-src", 2)[0], "unsafe") || strings.Contains(csp, "unsafe-eval") {
			t.Errorf("%s : scripts en ligne permis (%s)", d.chemin, csp)
		}
		for nom, veut := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin"} {
			if e.Get(nom) != veut {
				t.Errorf("%s : %s = %q", d.chemin, nom, e.Get(nom))
			}
		}
		if e.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s : ouverture a d'autres sites", d.chemin)
		}
		if d.chemin != "/assets/index-abc.js" && e.Get("Cache-Control") != "no-store" {
			// (seule l'icone de l'onglet, publique, se garde aussi : voir plus bas)
			t.Errorf("%s : Cache-Control %q", d.chemin, e.Get("Cache-Control"))
		}
	}
	if w := b.faire(demande{chemin: "/icone.png"}); w.Header().Get("Cache-Control") != "public, max-age=86400" || !strings.HasPrefix(w.Body.String(), "\x89PNG") {
		t.Errorf("icone : %q", w.Header().Get("Cache-Control"))
	}
	// La page de connexion n'a ni script ni style en ligne (la politique les
	// refuserait).
	page := b.faire(demande{chemin: "/connexion"}).Body.String()
	if strings.Contains(page, "<style") || strings.Contains(page, "onclick") || strings.Count(page, "<script") != 1 || !strings.Contains(page, `<script src="/connexion.js"></script>`) {
		t.Error("page de connexion : script ou style en ligne")
	}
}

func TestConnexionRefusee(t *testing.T) {
	b := nouveauBanc(t)
	for nom, corps := range map[string]string{
		"mauvais mot de passe":  corpsConnexion(utilisateurTest, "Vacances  d'été 100"),
		"mot de passe allonge":  corpsConnexion(utilisateurTest, motDePasseTest+" "),
		"casse":                 corpsConnexion(utilisateurTest, strings.ToUpper(motDePasseTest)),
		"mauvais identifiant":   corpsConnexion("camill", motDePasseTest),
		"identifiant en trop":   corpsConnexion(utilisateurTest+" ", motDePasseTest),
		"identifiant casse":     corpsConnexion("Camille", motDePasseTest),
		"vides":                 corpsConnexion("", ""),
		"mot de passe vide":     corpsConnexion(utilisateurTest, ""),
		"champs inverses":       corpsConnexion(motDePasseTest, utilisateurTest),
		"champs absents":        `{}`,
		"mot de passe en liste": `{"utilisateur":"camille","motDePasse":["Vacances  d'été 100%"]}`,
	} {
		bb := nouveauBanc(t)
		w := bb.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corps, entetes: dePage()})
		if w.Code == http.StatusOK || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s : %d, cookies %v", nom, w.Code, w.Result().Cookies())
		}
		if bb.s.sessions.nombre() != 0 {
			t.Errorf("%s : session ouverte", nom)
		}
	}
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion("camill", "faux-mot-de-passe"), entetes: dePage()})
	if w.Code != http.StatusUnauthorized || codeDe(t, w).Code != "refus" {
		t.Fatalf("refus : %d %s", w.Code, w.Body)
	}
	// La reponse ne dit pas lequel des deux est faux, et ne renvoie rien de
	// la saisie.
	autre := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, "faux-mot-de-passe"), entetes: dePage()})
	if autre.Body.String() != w.Body.String() || strings.Contains(w.Body.String(), "faux") {
		t.Errorf("reponses distinctes : %q / %q", w.Body, autre.Body)
	}
	if len(b.pauses) != 2 || b.pauses[0] != delaiEchec {
		t.Errorf("attente apres un refus : %v", b.pauses)
	}
	// Corps illisible ou trop gros : refuse, sans compter comme un essai.
	if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: `{"utilisateur":`, entetes: dePage()}); w.Code != http.StatusBadRequest {
		t.Errorf("corps tronque : %d", w.Code)
	}
	gros := corpsConnexion(utilisateurTest, strings.Repeat("x", tailleMaxConnexion))
	if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: gros, entetes: dePage()}); w.Code != http.StatusBadRequest {
		t.Errorf("corps trop gros : %d", w.Code)
	}
}

func TestLimiteDesEssais(t *testing.T) {
	b := nouveauBanc(t)
	essayer := func(poste, motDePasse string) *httptest.ResponseRecorder {
		return b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasse), entetes: dePage(), poste: poste})
	}
	for i := 1; i < essaisLibres; i++ {
		if w := essayer("10.0.0.5", "faux"); w.Code != http.StatusUnauthorized || codeDe(t, w).Secondes != 0 {
			t.Fatalf("essai %d : %d %s", i, w.Code, w.Body)
		}
	}
	// Le cinquieme echec ouvre l'attente, annoncee dans la reponse.
	if w := essayer("10.0.0.5", "faux"); w.Code != http.StatusUnauthorized || codeDe(t, w).Secondes != 30 {
		t.Fatalf("cinquieme essai : %d %s", w.Code, w.Body)
	}
	// Pendant l'attente, meme le bon mot de passe n'est pas examine.
	w := essayer("10.0.0.5", motDePasseTest)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" || codeDe(t, w).Code != "attente" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("essai pendant l'attente : %d %s", w.Code, w.Body)
	}
	// Un autre poste n'est pas touche.
	if w := essayer("10.0.0.6", "faux"); w.Code != http.StatusUnauthorized {
		t.Errorf("autre poste : %d", w.Code)
	}
	b.avancer(29 * time.Second)
	if w := essayer("10.0.0.5", motDePasseTest); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Errorf("a une seconde de la fin : %d %q", w.Code, w.Header().Get("Retry-After"))
	}
	b.avancer(time.Second)
	// L'attente double a chaque nouvel echec, jusqu'au plafond.
	for _, veut := range []int{60, 120, 240, 480, 900, 900} {
		w := essayer("10.0.0.5", "faux")
		if w.Code != http.StatusUnauthorized || codeDe(t, w).Secondes != veut {
			t.Fatalf("attente attendue %d s : %d %s", veut, w.Code, w.Body)
		}
		b.avancer(time.Duration(veut) * time.Second)
	}
	// Une connexion reussie remet le compteur a zero.
	if w := essayer("10.0.0.5", motDePasseTest); w.Code != http.StatusOK {
		t.Fatalf("bon mot de passe apres l'attente : %d", w.Code)
	}
	for i := 1; i < essaisLibres; i++ {
		if w := essayer("10.0.0.5", "faux"); codeDe(t, w).Secondes != 0 {
			t.Fatalf("compteur non remis a zero (essai %d)", i)
		}
	}
}

// Une rafale d'essais envoyes en meme temps : pas plus d'essais examines que
// s'ils etaient venus a la suite.
func TestConnexionsSimultanees(t *testing.T) {
	b := nouveauBanc(t)
	// Les calculs d'empreinte sont retenus : les essais admis restent en
	// cours d'examen pendant que les autres arrivent.
	b.s.hachage <- struct{}{}
	b.s.hachage <- struct{}{}
	const rafale = 60
	codes := make(chan *httptest.ResponseRecorder, rafale)
	for i := 0; i < rafale; i++ {
		go func() {
			codes <- b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, "faux"), entetes: dePage(), poste: "10.0.0.5"})
		}()
	}
	for i := 0; i < rafale-essaisLibres; i++ {
		select {
		case w := <-codes:
			if w.Code != http.StatusTooManyRequests || codeDe(t, w).Code != "attente" || w.Header().Get("Retry-After") != "2" {
				t.Fatalf("essai en trop : %d %s", w.Code, w.Body)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%d essais refuses seulement, attendu %d", i, rafale-essaisLibres)
		}
	}
	select {
	case w := <-codes:
		t.Fatalf("un essai admis a deja sa reponse : %d", w.Code)
	case <-time.After(50 * time.Millisecond):
	}
	<-b.s.hachage
	<-b.s.hachage
	for i := 0; i < essaisLibres; i++ {
		select {
		case w := <-codes:
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("essai admis : %d %s", w.Code, w.Body)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("un essai admis n'a pas eu de reponse")
		}
	}
	// La rafale a coute ses essais libres au poste : meme le bon mot de passe
	// attend.
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage(), poste: "10.0.0.5"})
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" {
		t.Fatalf("apres la rafale : %d %s", w.Code, w.Body)
	}
	if b.s.sessions.nombre() != 0 {
		t.Error("session ouverte pendant la rafale")
	}
	// Un autre poste n'est pas touche.
	if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage(), poste: "10.0.0.6"}); w.Code != http.StatusOK {
		t.Errorf("autre poste : %d %s", w.Code, w.Body)
	}
}

func TestLimiteDEnsemble(t *testing.T) {
	b := nouveauBanc(t)
	// Des essais venus de nombreux postes : chacun reste sous sa limite, mais
	// l'ensemble finit par etre arrete.
	for i := 0; i < essaisLibresEnsemble; i++ {
		poste := "10.1." + string(rune('0'+i/10)) + "." + string(rune('0'+i%10))
		w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion("x", "faux"), entetes: dePage(), poste: poste})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("essai %d : %d", i, w.Code)
		}
	}
	w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage(), poste: "10.9.9.9"})
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" {
		t.Fatalf("poste neuf apres %d echecs : %d %s", essaisLibresEnsemble, w.Code, w.Body)
	}
	b.avancer(30 * time.Second)
	if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage(), poste: "10.9.9.9"}); w.Code != http.StatusOK {
		t.Errorf("apres l'attente : %d", w.Code)
	}
}

// essai : un essai refuse de ce poste sur ce compte, s'il peut etre presente.
func essai(g *garde, poste, compte string) bool {
	if _, ok := g.entrer(poste); !ok {
		return false
	}
	g.echec(poste, compte)
	return true
}

func TestGardeBornee(t *testing.T) {
	b := nouveauBanc(t)
	g := nouvelleGarde(b.maintenant)
	for i := 0; i < postesMax+50; i++ {
		g.entrer("poste-" + string(rune(0x4e00+i)))
		g.echec("poste-"+string(rune(0x4e00+i)), "c")
		b.avancer(time.Second)
	}
	if n := len(g.parPoste); n > postesMax {
		t.Errorf("%d postes gardes, plafond %d", n, postesMax)
	}
	if n := len(g.ensemble); n != ensembleMax {
		t.Errorf("%d echecs d'ensemble gardes, plafond %d", n, ensembleMax)
	}
	if g.ensembleEnCours != 0 {
		t.Errorf("%d essais encore en cours", g.ensembleEnCours)
	}
	// Un poste revenu apres un long silence repart de zero.
	g = nouvelleGarde(b.maintenant)
	for i := 0; i < essaisLibres-1; i++ {
		if !essai(g, "p", "c") {
			t.Fatalf("essai %d refuse", i+1)
		}
	}
	b.avancer(oubliApres + time.Minute)
	if !essai(g, "p", "c") {
		t.Fatal("essai refuse apres un long silence")
	}
	if d := g.attente("p"); d != 0 {
		t.Errorf("attente apres un long silence : %v", d)
	}
	// Les comptes vises par un meme poste sont bornes : au-dela, les echecs
	// vont a l'entree commune.
	g = nouvelleGarde(b.maintenant)
	for i := 0; i < comptesParPosteMax+20; i++ {
		g.entrer("p")
		g.echec("p", "compte-"+string(rune(0x4e00+i)))
		b.avancer(attenteMax + time.Second)
	}
	if n := len(g.parPoste["p"].par); n > comptesParPosteMax+1 {
		t.Errorf("%d comptes gardes pour un poste, plafond %d", n, comptesParPosteMax+1)
	}
	if g.parPoste["p"].par[""] != 20 || g.parPoste["p"].echecs != comptesParPosteMax+20 {
		t.Errorf("entree commune : %d, echecs %d", g.parPoste["p"].par[""], g.parPoste["p"].echecs)
	}
}

// Un essai en cours d'examen compte autant qu'un echec : des essais presentes
// en meme temps ne passent pas plus nombreux que des essais a la suite.
func TestGardeEssaisSimultanes(t *testing.T) {
	b := nouveauBanc(t)
	g := nouvelleGarde(b.maintenant)
	admis := 0
	for i := 0; i < 60; i++ {
		d, ok := g.entrer("p")
		if ok {
			admis++
		} else if d != attenteOccupe {
			t.Fatalf("essai %d refuse avec %v, attendu %v", i+1, d, attenteOccupe)
		}
	}
	if admis != essaisLibres {
		t.Fatalf("%d essais admis en meme temps, attendu %d", admis, essaisLibres)
	}
	// A mesure que les essais admis echouent, aucun autre n'est admis.
	for i := 0; i < essaisLibres; i++ {
		g.echec("p", "c")
		if _, ok := g.entrer("p"); ok {
			t.Fatalf("essai admis apres %d echecs et %d essais en cours", i+1, essaisLibres-i-1)
		}
	}
	if d := g.attente("p"); d != attenteBase {
		t.Fatalf("attente apres la rafale : %v", d)
	}
	// Apres l'attente : un seul a la fois.
	b.avancer(attenteBase)
	if _, ok := g.entrer("p"); !ok {
		t.Fatal("essai refuse apres l'attente")
	}
	if d, ok := g.entrer("p"); ok || d != attenteOccupe {
		t.Fatalf("second essai simultane apres l'attente : %v %v", d, ok)
	}
	g.echec("p", "c")
	if d := g.attente("p"); d != 2*attenteBase {
		t.Errorf("attente doublee : %v", d)
	}
	// Un essai interrompu rend sa place sans rien retenir.
	g = nouvelleGarde(b.maintenant)
	for i := 0; i < essaisLibres; i++ {
		g.entrer("q")
	}
	g.abandon("q")
	if _, ok := g.entrer("q"); !ok {
		t.Error("place non rendue par un essai interrompu")
	}
	for i := 0; i < essaisLibres; i++ {
		g.abandon("q")
	}
	if len(g.parPoste) != 0 || g.ensembleEnCours != 0 {
		t.Errorf("restes apres abandons : %d postes, %d en cours", len(g.parPoste), g.ensembleEnCours)
	}
	// Tous postes confondus aussi.
	g = nouvelleGarde(b.maintenant)
	admis = 0
	for i := 0; i < 3*essaisLibresEnsemble; i++ {
		if _, ok := g.entrer("poste-" + string(rune(0x4e00+i))); ok {
			admis++
		}
	}
	if admis != essaisLibresEnsemble {
		t.Errorf("%d essais admis en meme temps tous postes confondus, attendu %d", admis, essaisLibresEnsemble)
	}
}

// Une reussite n'efface que les echecs de son poste sur son propre compte.
func TestGardeReussiteDUnAutreCompte(t *testing.T) {
	b := nouveauBanc(t)
	g := nouvelleGarde(b.maintenant)
	reussir := func(poste, compte string) bool {
		if _, ok := g.entrer(poste); !ok {
			return false
		}
		g.succes(poste, compte)
		return true
	}
	// Quatre echecs sur le compte A, puis une reussite sur le compte B, en
	// boucle : les echecs sur A restent, et l'attente finit par tomber.
	echecs := 0
	for cycle := 0; cycle < 10; cycle++ {
		for i := 0; i < essaisLibres-1; i++ {
			if essai(g, "p", "A") {
				echecs++
			}
		}
		reussir("p", "B")
	}
	if echecs != essaisLibres {
		t.Fatalf("%d essais examines sur le compte A malgre les reussites sur B, attendu %d", echecs, essaisLibres)
	}
	if d := g.attente("p"); d == 0 {
		t.Fatal("pas d'attente apres les echecs sur A")
	}
	// Ses propres fautes de frappe, elles, sont effacees par sa reussite.
	g = nouvelleGarde(b.maintenant)
	for i := 0; i < essaisLibres-1; i++ {
		essai(g, "p", "A")
	}
	if !reussir("p", "A") {
		t.Fatal("reussite refusee")
	}
	if len(g.parPoste) != 0 || len(g.ensemble) != 0 {
		t.Errorf("restes apres la reussite : %d postes, %d echecs d'ensemble", len(g.parPoste), len(g.ensemble))
	}
	// Une reussite apres une attente efface l'attente et ses echecs.
	for i := 0; i < essaisLibres; i++ {
		essai(g, "p", "A")
	}
	b.avancer(attenteBase)
	if !reussir("p", "A") || g.attente("p") != 0 || len(g.parPoste) != 0 {
		t.Errorf("apres attente puis reussite : attente %v, %d postes", g.attente("p"), len(g.parPoste))
	}
	// Limite d'ensemble : la reussite d'un poste n'efface pas les echecs des
	// autres, et ne leve pas l'attente qu'ils ont ouverte.
	g = nouvelleGarde(b.maintenant)
	for i := 0; i < essaisLibresEnsemble-1; i++ {
		essai(g, "poste-"+string(rune(0x4e00+i)), "A")
	}
	if !reussir("invite", "B") {
		t.Fatal("reussite refusee sous la limite d'ensemble")
	}
	if len(g.ensemble) != essaisLibresEnsemble-1 {
		t.Fatalf("echecs d'ensemble apres la reussite d'un autre : %d", len(g.ensemble))
	}
	// Meme apres une faute de frappe sur son propre compte : sa reussite
	// n'efface que celle-la.
	essai(g, "invite", "B")
	if len(g.ensemble) != essaisLibresEnsemble || g.attente("invite") != attenteBase {
		t.Fatalf("vingtieme echec : %d echecs d'ensemble, attente %v", len(g.ensemble), g.attente("invite"))
	}
	b.avancer(attenteBase)
	if !reussir("invite", "B") || len(g.ensemble) != essaisLibresEnsemble-1 {
		t.Fatalf("apres la reussite de l'invite sur son compte : %d echecs d'ensemble", len(g.ensemble))
	}
	// Une reussite deja en cours d'examen quand l'attente d'ensemble s'ouvre
	// ne la leve pas.
	if _, ok := g.entrer("invite"); !ok {
		t.Fatal("essai de l'invite refuse")
	}
	g.entrer("dernier")
	g.echec("dernier", "A")
	if d := g.attente("ailleurs"); d != attenteBase {
		t.Fatalf("attente d'ensemble : %v", d)
	}
	g.succes("invite", "B")
	if d := g.attente("ailleurs"); d != attenteBase {
		t.Fatalf("attente d'ensemble levee par la reussite d'un autre : %v", d)
	}
	// Les echecs d'ensemble s'oublient avec le temps, pas avec les reussites.
	b.avancer(oubliApres + time.Minute)
	if d := g.attente("invite"); d != 0 || len(g.ensemble) != 0 {
		t.Errorf("apres %v : attente %v, %d echecs d'ensemble", oubliApres, d, len(g.ensemble))
	}
}

func TestDemandesForgees(t *testing.T) {
	b := nouveauBanc(t)
	jeton := b.connecter()
	corps := `{"methode":"Effacer","args":["boite"]}`
	sans := func(k string) map[string]string { e := dePage(); delete(e, k); return e }
	avec := func(k, v string) map[string]string { e := dePage(); e[k] = v; return e }
	for nom, c := range map[string]struct {
		d      demande
		statut int
	}{
		"sans l'en-tete de la page":  {demande{methode: "POST", entetes: sans(enTeteAppel)}, http.StatusForbidden},
		"en-tete a une autre valeur": {demande{methode: "POST", entetes: avec(enTeteAppel, "0")}, http.StatusForbidden},
		"autre site":                 {demande{methode: "POST", entetes: avec("Origin", "https://pirate.example")}, http.StatusForbidden},
		"meme hote, autre port":      {demande{methode: "POST", entetes: avec("Origin", "https://purgatorius.test:9000")}, http.StatusForbidden},
		"sous-domaine":               {demande{methode: "POST", entetes: avec("Origin", "https://x.purgatorius.test:8443")}, http.StatusForbidden},
		"origine nulle":              {demande{methode: "POST", entetes: avec("Origin", "null")}, http.StatusForbidden},
		"origine illisible":          {demande{methode: "POST", entetes: avec("Origin", "://")}, http.StatusForbidden},
		"site voisin":                {demande{methode: "POST", entetes: avec("Sec-Fetch-Site", "same-site")}, http.StatusForbidden},
		"site tiers":                 {demande{methode: "POST", entetes: avec("Sec-Fetch-Site", "cross-site")}, http.StatusForbidden},
		"formulaire":                 {demande{methode: "POST", entetes: avec("Content-Type", "application/x-www-form-urlencoded")}, http.StatusUnsupportedMediaType},
		"texte brut":                 {demande{methode: "POST", entetes: avec("Content-Type", "text/plain")}, http.StatusUnsupportedMediaType},
		"sans type":                  {demande{methode: "POST", entetes: sans("Content-Type")}, http.StatusUnsupportedMediaType},
		"lecture":                    {demande{methode: "GET", entetes: dePage()}, http.StatusMethodNotAllowed},
		"PUT":                        {demande{methode: "PUT", entetes: dePage()}, http.StatusMethodNotAllowed},
		"DELETE":                     {demande{methode: "DELETE", entetes: dePage()}, http.StatusMethodNotAllowed},
	} {
		for _, chemin := range []string{"/api/appel", "/api/connexion", "/api/deconnexion"} {
			d := c.d
			d.chemin, d.cookie, d.corps = chemin, jeton, corps
			if chemin == "/api/connexion" {
				d.corps = corpsConnexion(utilisateurTest, motDePasseTest)
			}
			if w := b.faire(d); w.Code != c.statut {
				t.Errorf("%s sur %s : %d, attendu %d", nom, chemin, w.Code, c.statut)
			}
		}
	}
	if len(b.moteur.appels) != 0 {
		t.Errorf("une demande forgee a atteint le moteur : %v", b.moteur.appels)
	}
	if b.s.sessions.nombre() != 1 {
		t.Errorf("sessions apres les demandes forgees : %d", b.s.sessions.nombre())
	}
	// Sans Origin ni Sec-Fetch-Site (vieux navigateur, outil) : l'en-tete
	// propre suffit ; l'hote est compare sans tenir compte de la casse.
	e := sans("Origin")
	delete(e, "Sec-Fetch-Site")
	if w := b.faire(demande{methode: "POST", chemin: "/api/appel", corps: corps, entetes: e, cookie: jeton}); w.Code != http.StatusOK {
		t.Errorf("sans Origin : %d", w.Code)
	}
	if w := b.faire(demande{methode: "POST", chemin: "/api/appel", corps: corps, entetes: avec("Origin", "https://PURGATORIUS.test:8443"), cookie: jeton}); w.Code != http.StatusOK {
		t.Errorf("origine en capitales : %d", w.Code)
	}
	if w := b.faire(demande{methode: "POST", chemin: "/api/appel", corps: corps, entetes: avec("Content-Type", "application/json; charset=utf-8"), cookie: jeton}); w.Code != http.StatusOK {
		t.Errorf("type avec jeu de caracteres : %d", w.Code)
	}
}

func TestAppels(t *testing.T) {
	b := nouveauBanc(t)
	jeton := b.connecter()
	for nom, c := range map[string]struct{ methode, args, veut string }{
		"sans argument":       {"Version", "[]", `{"resultat":"1.2.3"}`},
		"args absents":        {"Version", "null", `{"resultat":"1.2.3"}`},
		"nombres":             {"Ajouter", "[2,40]", `{"resultat":42}`},
		"structures":          {"Ranger", `["boite",[7,8,9],{"nom":"lot","taille":10}]`, `{"resultat":{"nom":"boite/lot","taille":13}}`},
		"liste nulle":         {"Ranger", `["boite",null,{"nom":"lot"}]`, `{"resultat":{"nom":"boite/lot","taille":0}}`},
		"erreur du moteur":    {"Ranger", `["",[],{}]`, `{"erreur":"compte_inconnu"}`},
		"erreur seule":        {"Effacer", `["refus"]`, `{"erreur":"lecture_seule"}`},
		"sans resultat":       {"Effacer", `["boite"]`, `{"resultat":null}`},
		"ni resultat ni rien": {"Rien", `[]`, `{"resultat":null}`},
	} {
		w := b.appeler(jeton, c.methode, c.args)
		if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != c.veut {
			t.Errorf("%s : %d %s, attendu %s", nom, w.Code, w.Body, c.veut)
		}
	}
	avant := len(b.moteur.appels)
	for nom, c := range map[string]struct {
		methode, args string
		statut        int
	}{
		"methode non inscrite": {"Interdit", "[]", http.StatusNotFound},
		"methode inconnue":     {"Disparue", "[]", http.StatusNotFound},
		"methode du langage":   {"String", "[]", http.StatusNotFound},
		"nom vide":             {"", "[]", http.StatusNotFound},
		"minuscule":            {"version", "[]", http.StatusNotFound},
		"argument en trop":     {"Version", "[1]", http.StatusBadRequest},
		"argument manquant":    {"Ajouter", "[1]", http.StatusBadRequest},
		"mauvais type":         {"Ajouter", `[1,"deux"]`, http.StatusBadRequest},
		"nombre hors bornes":   {"Ranger", `["b",[4294967296],{}]`, http.StatusBadRequest},
		"nombre negatif":       {"Ranger", `["b",[-1],{}]`, http.StatusBadRequest},
		"args pas une liste":   {"Ajouter", `{"a":1}`, http.StatusBadRequest},
	} {
		w := b.appeler(jeton, c.methode, c.args)
		if w.Code != c.statut {
			t.Errorf("%s : %d %s, attendu %d", nom, w.Code, w.Body, c.statut)
		}
	}
	if len(b.moteur.appels) != avant {
		t.Errorf("un appel mal forme a atteint le moteur : %v", b.moteur.appels[avant:])
	}
	// Une panique du moteur ne tue pas le serveur et ne dit rien au dehors.
	w := b.appeler(jeton, "Casser", "[]")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("panique : %d %s", w.Code, w.Body)
	}
	if w := b.appeler(jeton, "Version", "[]"); w.Code != http.StatusOK {
		t.Errorf("apres la panique : %d", w.Code)
	}
	if w := b.faire(demande{methode: "POST", chemin: "/api/appel", corps: `{"methode":"Version"`, entetes: dePage(), cookie: jeton}); w.Code != http.StatusBadRequest {
		t.Errorf("corps tronque : %d", w.Code)
	}
}

func TestSessionsDuree(t *testing.T) {
	b := nouveauBanc(t)
	jeton := b.connecter()
	// Une session utilisee est prolongee (et son cookie renouvele), au plus
	// une fois par heure.
	b.avancer(30 * time.Minute)
	if w := b.appeler(jeton, "Version", "[]"); w.Code != http.StatusOK || len(w.Result().Cookies()) != 0 {
		t.Errorf("avant une heure : %d, cookies %v", w.Code, w.Result().Cookies())
	}
	b.avancer(31 * time.Minute)
	w := b.appeler(jeton, "Version", "[]")
	if w.Code != http.StatusOK || cookieDe(t, w).Value != jeton || cookieDe(t, w).MaxAge != int(dureeSession/time.Second) {
		t.Errorf("apres une heure : %d", w.Code)
	}
	b.avancer(dureeSession - time.Second)
	if w := b.appeler(jeton, "Version", "[]"); w.Code != http.StatusOK {
		t.Errorf("juste avant l'expiration : %d", w.Code)
	}
	// Sans usage pendant trente jours, elle expire.
	b.avancer(dureeSession)
	if w := b.appeler(jeton, "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("a l'expiration : %d", w.Code)
	}
	if b.s.sessions.nombre() != 0 {
		t.Errorf("session expiree gardee")
	}
}

func TestDeconnexion(t *testing.T) {
	b := nouveauBanc(t)
	jeton, autre := b.connecter(), b.connecter()
	if jeton == autre {
		t.Fatal("deux connexions, un seul jeton")
	}
	w := b.faire(demande{methode: "POST", chemin: "/api/deconnexion", corps: "{}", entetes: dePage(), cookie: jeton})
	if w.Code != http.StatusOK || cookieDe(t, w).MaxAge >= 0 || cookieDe(t, w).Value != "" {
		t.Fatalf("deconnexion : %d %+v", w.Code, w.Result().Cookies())
	}
	if w := b.appeler(jeton, "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("jeton reutilise apres la deconnexion : %d", w.Code)
	}
	if w := b.faire(demande{chemin: "/", cookie: jeton}); w.Code != http.StatusSeeOther {
		t.Errorf("page apres la deconnexion : %d", w.Code)
	}
	// L'autre appareil reste connecte.
	if w := b.appeler(autre, "Version", "[]"); w.Code != http.StatusOK {
		t.Errorf("autre session : %d", w.Code)
	}
	// Se deconnecter sans session ne casse rien.
	if w := b.faire(demande{methode: "POST", chemin: "/api/deconnexion", corps: "{}", entetes: dePage()}); w.Code != http.StatusOK {
		t.Errorf("deconnexion sans session : %d", w.Code)
	}
}

func TestSessionsApresRedemarrage(t *testing.T) {
	b := nouveauBanc(t)
	redemarrer := func(change func(*Options)) *banc {
		o := b.options()
		if change != nil {
			change(&o)
		}
		s, err := Nouveau(o)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Fermer)
		// L'horloge reste celle de b (le serveur la tient des options).
		return &banc{t: t, s: s, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	}
	// Une session ouverte a l'instant est deja enregistree.
	autre := b.connecter()
	if w := redemarrer(nil).appeler(autre, "Version", "[]"); w.Code != http.StatusOK {
		t.Fatalf("session neuve perdue au redemarrage : %d", w.Code)
	}
	// Une session fermee ne revient pas avec le redemarrage.
	sortie := b.connecter()
	b.faire(demande{methode: "POST", chemin: "/api/deconnexion", corps: "{}", entetes: dePage(), cookie: sortie})
	r := redemarrer(nil)
	if w := r.appeler(sortie, "Version", "[]"); w.Code != http.StatusUnauthorized || r.s.sessions.nombre() != 1 {
		t.Errorf("session fermee revenue au redemarrage : %d, %d sessions", w.Code, r.s.sessions.nombre())
	}
	// Une session prolongee garde sa prolongation : creee a T, prolongee a
	// T + 2 h, elle vaut encore a T + 30 jours + 1 h, apres un redemarrage.
	jeton := b.connecter()
	b.avancer(2 * time.Hour)
	_ = b.appeler(jeton, "Version", "[]")
	b.avancer(dureeSession - time.Hour)
	r = redemarrer(nil)
	if w := r.appeler(jeton, "Version", "[]"); w.Code != http.StatusOK {
		t.Fatalf("prolongation perdue au redemarrage : %d", w.Code)
	}
	// Mot de passe change : toutes les sessions tombent.
	r = redemarrer(func(o *Options) { o.MotDePasse = motDePasseTest + "!" })
	if w := r.appeler(jeton, "Version", "[]"); w.Code != http.StatusUnauthorized || r.s.sessions.nombre() != 0 {
		t.Errorf("session gardee apres un changement de mot de passe : %d", w.Code)
	}
	// Et ne reviennent pas si l'ancien mot de passe est remis.
	r = redemarrer(nil)
	if w := r.appeler(jeton, "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session revenue avec l'ancien mot de passe : %d", w.Code)
	}
	jeton = r.connecter()
	r = redemarrer(func(o *Options) { o.Utilisateur = "autre" })
	if w := r.appeler(jeton, "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session gardee apres un changement d'identifiant : %d", w.Code)
	}
	// Session expiree pendant l'arret : oubliee au redemarrage.
	r = redemarrer(nil)
	jeton = r.connecter()
	b.avancer(dureeSession + time.Hour)
	r = redemarrer(nil)
	if r.s.sessions.nombre() != 0 {
		t.Errorf("session expiree relue")
	}
	// Fichier abime ou forge : pas de session, le serveur demarre quand meme.
	for _, contenu := range []string{"{", `{"cle":"AAAA","empreinte":"x","sessions":[{"h":"` + hacheJeton("forge") + `","expire":99999999999}]}`, ""} {
		if err := os.WriteFile(filepath.Join(b.dossier, fichierSessions), []byte(contenu), 0o600); err != nil {
			t.Fatal(err)
		}
		r = redemarrer(nil)
		if w := r.appeler("forge", "Version", "[]"); w.Code != http.StatusUnauthorized || r.s.sessions.nombre() != 0 {
			t.Errorf("fichier %q : %d, %d sessions", contenu, w.Code, r.s.sessions.nombre())
		}
	}
	// Meme avec la cle de l'installation, une session ne se forge pas sans
	// connaitre les identifiants.
	r = redemarrer(nil)
	brut, _ := os.ReadFile(filepath.Join(b.dossier, fichierSessions))
	var c contenuSessions
	_ = json.Unmarshal(brut, &c)
	c.Empreinte = strings.Repeat("0", 64)
	c.Sessions = []session{{Hache: hacheJeton("forge"), Expire: b.maintenant().Add(time.Hour).Unix()}}
	brut, _ = json.Marshal(c)
	_ = os.WriteFile(filepath.Join(b.dossier, fichierSessions), brut, 0o600)
	r = redemarrer(nil)
	if w := r.appeler("forge", "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session forgee acceptee : %d", w.Code)
	}
}

func TestSessionsBornees(t *testing.T) {
	b := nouveauBanc(t)
	premier := b.connecter()
	b.avancer(time.Minute)
	second := b.connecter()
	for i := 2; i < sessionsMax; i++ {
		b.avancer(time.Minute)
		b.connecter()
	}
	if b.s.sessions.nombre() != sessionsMax {
		t.Fatalf("%d sessions", b.s.sessions.nombre())
	}
	// La premiere sert encore : c'est la deuxieme, la moins recemment
	// utilisee, qui cede la place.
	b.avancer(2 * time.Hour)
	if w := b.appeler(premier, "Version", "[]"); w.Code != http.StatusOK {
		t.Fatal("premiere session perdue")
	}
	b.connecter()
	if b.s.sessions.nombre() != sessionsMax {
		t.Errorf("%d sessions apres une de plus", b.s.sessions.nombre())
	}
	if w := b.appeler(premier, "Version", "[]"); w.Code != http.StatusOK {
		t.Error("la session en usage a ete retiree")
	}
	if w := b.appeler(second, "Version", "[]"); w.Code != http.StatusUnauthorized {
		t.Error("la session la moins recemment utilisee est restee")
	}
}

// --- evenements, sur un vrai serveur HTTPS -----------------------------------

type fluxTest struct {
	t      *testing.T
	rep    *http.Response
	lignes *bufio.Reader
}

type evenementLu struct{ id, nom, donnees string }

func (f *fluxTest) lire() evenementLu {
	f.t.Helper()
	var e evenementLu
	for {
		ligne, err := f.lignes.ReadString('\n')
		if err != nil {
			f.t.Fatalf("flux coupe : %v", err)
		}
		ligne = strings.TrimRight(ligne, "\n")
		switch {
		case ligne == "":
			if e != (evenementLu{}) {
				return e
			}
		case strings.HasPrefix(ligne, "id: "):
			e.id = ligne[4:]
		case strings.HasPrefix(ligne, "event: "):
			e.nom = ligne[7:]
		case strings.HasPrefix(ligne, "data: "):
			e.donnees = ligne[6:]
		}
	}
}

func ouvrirFlux(t *testing.T, srv *httptest.Server, jeton, dernier string) *fluxTest {
	t.Helper()
	ctx, annuler := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(annuler)
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/evenements", nil)
	if jeton != "" {
		r.AddCookie(&http.Cookie{Name: nomCookie, Value: jeton})
	}
	if dernier != "" {
		r.Header.Set("Last-Event-ID", dernier)
	}
	rep, err := srv.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rep.Body.Close() })
	return &fluxTest{t: t, rep: rep, lignes: bufio.NewReader(rep.Body)}
}

func TestEvenements(t *testing.T) {
	b := nouveauBanc(t)
	srv := httptest.NewTLSServer(b.s)
	defer srv.Close()
	d := b.moteurs.diffuseur(IDAdmin)
	jeton := b.connecter()

	if f := ouvrirFlux(t, srv, "", ""); f.rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("flux sans session : %d", f.rep.StatusCode)
	}
	d.Publier("avant", 0) // publie avant l'ouverture : pas rejoue a un nouveau venu
	f := ouvrirFlux(t, srv, jeton, "")
	if f.rep.StatusCode != http.StatusOK || !strings.HasPrefix(f.rep.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("flux : %d %q", f.rep.StatusCode, f.rep.Header.Get("Content-Type"))
	}
	if e := f.lire(); e.nom != "bonjour" || e.donnees != `{"epoque":"`+d.epoque+`"}` {
		t.Fatalf("premier evenement : %+v", e)
	}
	d.Publier("synchro:progression", map[string]any{"compte": "a", "fait": 3})
	d.Publier("fin", nil)
	e1, e2 := f.lire(), f.lire()
	if e1.donnees != `{"nom":"synchro:progression","donnees":{"compte":"a","fait":3}}` || e1.id != d.epoque+":2" {
		t.Errorf("evenement 1 : %+v", e1)
	}
	if e2.donnees != `{"nom":"fin","donnees":null}` || e2.id != d.epoque+":3" {
		t.Errorf("evenement 2 : %+v", e2)
	}
	f.rep.Body.Close()

	// Reconnexion : ce qui a ete publie entre-temps est rejoue, une fois.
	d.Publier("pendant", 1)
	d.Publier("pendant", 2)
	f = ouvrirFlux(t, srv, jeton, e2.id)
	f.lire() // bonjour
	if a, c := f.lire(), f.lire(); a.id != d.epoque+":4" || c.donnees != `{"nom":"pendant","donnees":2}` {
		t.Errorf("reprise : %+v %+v", a, c)
	}
	d.Publier("apres", 3)
	if e := f.lire(); e.id != d.epoque+":6" {
		t.Errorf("apres la reprise : %+v", e)
	}
	f.rep.Body.Close()

	// Identifiant d'une autre epoque (serveur redemarre), illisible ou en
	// avance : le flux part de maintenant, sans rien rejouer.
	for _, dernier := range []string{"autre:2", "n-importe-quoi", d.epoque + ":x", d.epoque + ":999"} {
		f = ouvrirFlux(t, srv, jeton, dernier)
		f.lire()
		d.Publier("neuf", dernier)
		if e := f.lire(); !strings.Contains(e.donnees, `"neuf"`) {
			t.Errorf("Last-Event-ID %q : %+v", dernier, e)
		}
		f.rep.Body.Close()
	}

	// Reprise de loin : tout ce qui est encore garde est rejoue, dans l'ordre.
	f = ouvrirFlux(t, srv, jeton, d.epoque+":1")
	f.lire()
	for n := 2; n <= 10; n++ {
		if e := f.lire(); e.id != d.epoque+":"+strconv.Itoa(n) {
			t.Fatalf("reprise de loin, evenement %d : %+v", n, e)
		}
	}
	f.rep.Body.Close()

	// Trop de retard : le navigateur est prevenu, le flux se ferme.
	for i := 0; i < tamponEvenements+5; i++ {
		d.Publier("masse", i)
	}
	f = ouvrirFlux(t, srv, jeton, d.epoque+":3")
	f.lire()
	if e := f.lire(); e.nom != "perdu" {
		t.Errorf("retard : %+v", e)
	}
	if _, err := f.lignes.ReadString('\n'); err != io.EOF {
		t.Errorf("flux reste ouvert apres « perdu » : %v", err)
	}

	// L'arret du serveur ferme les flux ouverts.
	f = ouvrirFlux(t, srv, jeton, "")
	f.lire()
	b.s.Fermer()
	b.s.Fermer() // sans effet la seconde fois
	if _, err := f.lignes.ReadString('\n'); err != io.EOF {
		t.Errorf("flux reste ouvert apres l'arret : %v", err)
	}
}

func TestEvenementsBornes(t *testing.T) {
	b := nouveauBanc(t)
	jeton := b.connecter()
	d := b.moteurs.diffuseur(IDAdmin)
	for i := 0; i < abonnesMax; i++ {
		if !d.abonner() {
			t.Fatalf("abonne %d refuse", i)
		}
	}
	if w := b.faire(demande{chemin: "/api/evenements", cookie: jeton}); w.Code != http.StatusServiceUnavailable {
		t.Errorf("flux de trop : %d", w.Code)
	}
	d.desabonner()
	if !d.abonner() {
		t.Error("place non rendue")
	}
	if w := b.faire(demande{methode: "POST", chemin: "/api/evenements", cookie: jeton, entetes: dePage()}); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST sur le flux : %d", w.Code)
	}
	// Un evenement qui ne se met pas en JSON est ignore sans rien casser.
	avant := d.suivant()
	d.Publier("illisible", make(chan int))
	if d.suivant() != avant {
		t.Error("evenement illisible garde")
	}
	if a, c := NouveauDiffuseur().epoque, NouveauDiffuseur().epoque; a == c || len(a) != 16 {
		t.Errorf("epoques : %q %q", a, c)
	}
}

func TestPublierEnParallele(t *testing.T) {
	d := NouveauDiffuseur()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				d.Publier("x", i)
				d.depuis(d.suivant() - 1)
			}
		}()
	}
	wg.Wait()
	if n := d.suivant(); n != 4001 {
		t.Errorf("suivant = %d", n)
	}
	if e, perdu, _ := d.depuis(4001 - tamponEvenements); perdu || len(e) != tamponEvenements {
		t.Errorf("tampon : %d evenements, perdu=%v", len(e), perdu)
	}
	if _, perdu, _ := d.depuis(4000 - tamponEvenements); !perdu {
		t.Error("evenement hors tampon rendu")
	}
}

// --- certificat ---------------------------------------------------------------

func TestCertificat(t *testing.T) {
	dossier := filepath.Join(t.TempDir(), "web")
	n := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	c, err := Certificat(dossier, []string{"nas", "192.168.1.10", "fe80::1", "", "192.168.1.10"}, n)
	if err != nil {
		t.Fatal(err)
	}
	feuille, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, nom := range []string{"localhost", "nas", "127.0.0.1", "::1", "192.168.1.10"} {
		if err := feuille.VerifyHostname(nom); err != nil {
			t.Errorf("le certificat ne couvre pas %s : %v", nom, err)
		}
	}
	if feuille.VerifyHostname("ailleurs.example") == nil {
		t.Error("le certificat couvre un nom qu'on ne lui a pas donne")
	}
	if d := feuille.NotAfter.Sub(n); d != dureeCertificat || d > 825*24*time.Hour {
		t.Errorf("validite : %v", d)
	}
	if feuille.IsCA || feuille.PublicKeyAlgorithm != x509.ECDSA {
		t.Errorf("certificat : CA=%v, cle %v", feuille.IsCA, feuille.PublicKeyAlgorithm)
	}
	for _, f := range []string{fichierCle, fichierCertificat} {
		if info, err := os.Stat(filepath.Join(dossier, f)); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s : %v %v", f, info, err)
		}
	}
	if restes, _ := filepath.Glob(filepath.Join(dossier, "*.tmp*")); len(restes) != 0 {
		t.Errorf("fichiers temporaires laisses : %v", restes)
	}
	// Relu tel quel aux demarrages suivants (le navigateur le reconnait).
	c2, err := Certificat(dossier, []string{"autre-nom"}, n.Add(dureeCertificat-margeCertificat-time.Minute))
	if err != nil || string(c2.Certificate[0]) != string(c.Certificate[0]) {
		t.Errorf("certificat refait sans raison (%v)", err)
	}
	// Refait quand il expire bientot, quand il n'est pas encore valable, ou
	// quand un fichier manque ou ne se lit pas.
	for nom, prepare := range map[string]func() time.Time{
		"bientot expire":  func() time.Time { return n.Add(dureeCertificat - margeCertificat + time.Minute) },
		"horloge reculee": func() time.Time { return n.Add(-2 * time.Hour) },
		"cle absente": func() time.Time {
			_ = os.Remove(filepath.Join(dossier, fichierCle))
			return n
		},
		"certificat abime": func() time.Time {
			_ = os.WriteFile(filepath.Join(dossier, fichierCertificat), []byte("abime"), 0o600)
			return n
		},
	} {
		avant, _ := os.ReadFile(filepath.Join(dossier, fichierCertificat))
		quand := prepare()
		c3, err := Certificat(dossier, nil, quand)
		apres, _ := os.ReadFile(filepath.Join(dossier, fichierCertificat))
		if err != nil || string(avant) == string(apres) {
			t.Errorf("%s : certificat garde (%v)", nom, err)
			continue
		}
		f3, _ := x509.ParseCertificate(c3.Certificate[0])
		if !f3.NotAfter.Equal(quand.Add(dureeCertificat).Truncate(time.Second)) {
			t.Errorf("%s : expire le %v", nom, f3.NotAfter)
		}
	}
	// Dossier inutilisable : une erreur, pas de serveur sans certificat.
	fichier := filepath.Join(t.TempDir(), "fichier")
	_ = os.WriteFile(fichier, nil, 0o600)
	if _, err := Certificat(filepath.Join(fichier, "web"), nil, n); err == nil {
		t.Error("certificat rendu sans pouvoir l'ecrire")
	}
	// Le certificat sert bien a une poignee de main TLS 1.2 ou plus.
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") }))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	defer srv.Close()
	racines := x509.NewCertPool()
	racines.AddCert(feuille)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: racines, ServerName: "nas", MinVersion: tls.VersionTLS12}}}
	rep, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("poignee de main : %v", err)
	}
	rep.Body.Close()
}
