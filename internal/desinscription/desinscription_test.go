package desinscription

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestLiens(t *testing.T) {
	cas := map[string][]string{
		"<https://a.example/u?id=1>, <mailto:u@a.example?subject=stop>": {"https://a.example/u?id=1", "mailto:u@a.example?subject=stop"},
		"<https://a.example/une/adresse/\r\n repliee?id=1>":             {"https://a.example/une/adresse/repliee?id=1"},
		"  <mailto:u@a.example>  ":                                      {"mailto:u@a.example"},
		"https://sans.chevrons.example/u":                               nil,
		"<https://a.example/u":                                          nil,
		"<>, <https://b.example/>":                                      {"https://b.example/"},
		"":                                                              nil,
		"<https://a.example/" + strings.Repeat("x", longueurMax) + ">":   nil,
		"commentaire <https://a.example/u> (texte) <mailto:x@a.example>": {"https://a.example/u", "mailto:x@a.example"},
	}
	for entete, attendu := range cas {
		if got := liens(entete); strings.Join(got, "|") != strings.Join(attendu, "|") {
			t.Errorf("liens(%.60q) = %q, attendu %q", entete, got, attendu)
		}
	}
}

func TestLire(t *testing.T) {
	const unClic = "List-Unsubscribe=One-Click"
	cas := []struct {
		liste, poste string
		attendu      Offre
	}{
		{"<mailto:u@a.example>, <https://a.example/u?id=1>", unClic, Offre{Methode: Clic, URL: "https://a.example/u?id=1", Hote: "a.example"}},
		{"<https://A.Example/u>", " list-unsubscribe = one-click ", Offre{Methode: Clic, URL: "https://A.Example/u", Hote: "a.example"}},
		{"<https://a.example:443/u>", unClic, Offre{Methode: Clic, URL: "https://a.example:443/u", Hote: "a.example"}},
		// Sans l'annonce « en un clic » : un lien a ouvrir, jamais de demande.
		{"<https://a.example/u>, <mailto:u@a.example>", "", Offre{Methode: Lien, URL: "https://a.example/u", Hote: "a.example"}},
		{"<https://a.example/u>", "List-Unsubscribe=Autre", Offre{Methode: Lien, URL: "https://a.example/u", Hote: "a.example"}},
		// Annonce en un clic mais adresse non https, ou port inhabituel : un lien.
		{"<http://a.example/u>", unClic, Offre{Methode: Lien, URL: "http://a.example/u", Hote: "a.example"}},
		{"<https://a.example:8443/u>", unClic, Offre{Methode: Lien, URL: "https://a.example:8443/u", Hote: "a.example"}},
		// https prefere a http pour le lien.
		{"<http://a.example/u>, <https://b.example/u>", "", Offre{Methode: Lien, URL: "https://b.example/u", Hote: "b.example"}},
		{"<mailto:stop%2Bliste@a.example?subject=unsubscribe&body=x>", unClic, Offre{Methode: Mail, Adresse: "stop+liste@a.example"}},
		{"<MAILTO:u@a.example>", "", Offre{Methode: Mail, Adresse: "u@a.example"}},
		// Rien d'utilisable.
		{"", unClic, Offre{Methode: Aucune}},
		{"<javascript:alert(1)>, <file:///etc/passwd>, <ftp://a.example/u>", unClic, Offre{Methode: Aucune}},
		{"<https://utilisateur:secret@a.example/u>", unClic, Offre{Methode: Aucune}},
		{"<https:///chemin>, <mailto:pas-une-adresse>, <mailto:@>, <mailto:a@>, <mailto:Nom%20%3Ca@b.example%3E>", unClic, Offre{Methode: Aucune}},
		// Adresse IP ou nom local : ni demande, ni lien a ouvrir.
		{"<https://192.168.1.1/u>, <https://[::1]/u>, <https://localhost/u>, <https://routeur/u>, <https://nas.local/u>, <http://10.0.0.1/u>, <https://8.8.8.8/u>", unClic, Offre{Methode: Aucune}},
		{"<https://127.0.0.1/u>, <https://a.example./u>", unClic, Offre{Methode: Clic, URL: "https://a.example./u", Hote: "a.example."}},
	}
	for _, c := range cas {
		if got := Lire(c.liste, c.poste); got != c.attendu {
			t.Errorf("Lire(%q, %q) = %+v, attendu %+v", c.liste, c.poste, got, c.attendu)
		}
	}
}

func TestPublique(t *testing.T) {
	cas := map[string]bool{
		"93.184.216.34": true, "2606:2800:220:1:248:1893:25c8:1946": true, "8.8.8.8": true,
		"127.0.0.1": false, "127.8.9.10": false, "::1": false, "0.0.0.0": false, "::": false,
		"10.1.2.3": false, "172.16.0.1": false, "172.31.255.254": false, "192.168.1.1": false,
		"169.254.169.254": false, "fe80::1": false, "fc00::1": false, "fd12:3456::1": false,
		"100.64.0.1": false, "100.127.255.254": false, "192.0.0.8": false, "198.18.0.1": false, "240.0.0.1": false,
		"224.0.0.1": false, "ff02::1": false, "255.255.255.255": false,
		"::ffff:127.0.0.1": false, "::ffff:192.168.1.1": false, "::ffff:8.8.8.8": true, "64:ff9b::7f00:1": false,
		// Adresse IPv4 ecrite en IPv6 : les plages reservees valent aussi pour elle.
		"::ffff:100.64.0.1": false, "::ffff:198.18.0.1": false, "::ffff:192.0.2.1": false, "::ffff:240.0.0.1": false,
		"192.0.2.1": false, "2001:db8::1": false,
	}
	for ip, attendu := range cas {
		if got := Publique(netip.MustParseAddr(ip)); got != attendu {
			t.Errorf("Publique(%s) = %v, attendu %v", ip, got, attendu)
		}
	}
	if Publique(netip.Addr{}) {
		t.Error("adresse invalide tenue pour publique")
	}
}

// fauxSite : un site https local qui note ce qu'il recoit.
type fauxSite struct {
	mu       sync.Mutex
	recues   []string // "METHODE chemin|type|corps|temoin|autorisation|agent"
	statut   func(chemin string) int
	serveur  *httptest.Server
	restaure func()
}

func nouveauFauxSite(t *testing.T) *fauxSite {
	t.Helper()
	f := &fauxSite{statut: func(string) int { return http.StatusOK }}
	f.serveur = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corps, _ := io.ReadAll(io.LimitReader(r.Body, 1<<10))
		f.mu.Lock()
		f.recues = append(f.recues, strings.Join([]string{r.Method + " " + r.URL.RequestURI(), r.Header.Get("Content-Type"), string(corps),
			r.Header.Get("Cookie"), r.Header.Get("Authorization"), r.Header.Get("User-Agent")}, "|"))
		statut := f.statut(r.URL.Path)
		f.mu.Unlock()
		if statut >= 300 && statut < 400 {
			w.Header().Set("Location", "/ailleurs")
		}
		w.WriteHeader(statut)
		_, _ = io.WriteString(w, strings.Repeat("reponse ", 100000)) // plus que ce qui est lu
	}))
	// Le faux site est sur la boucle locale, port quelconque : le controle
	// strict est remplace par un controle qui n'admet que lui.
	ancienControle, ancienTLS := controle, configTLS
	adresse := f.serveur.Listener.Addr().String()
	controle = func(_, a string, _ syscall.RawConn) error {
		if a != adresse {
			return ErrAdresse
		}
		return nil
	}
	pool := x509.NewCertPool()
	pool.AddCert(f.serveur.Certificate())
	configTLS = &tls.Config{RootCAs: pool}
	f.restaure = func() { controle, configTLS = ancienControle, ancienTLS }
	t.Cleanup(func() { f.restaure(); f.serveur.Close() })
	return f
}

// adresse du faux site sans son port (le controle de test le retrouve).
func (f *fauxSite) lien(chemin string) string { return f.serveur.URL + chemin }

func (f *fauxSite) vues() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.recues...)
}

// La demande en un clic : un POST, le corps prevu par la RFC 8058, ni temoin
// ni identifiant ; 2xx vaut acceptation, une redirection n'est pas suivie,
// une erreur est rapportee.
func TestDemander(t *testing.T) {
	f := nouveauFauxSite(t)
	// Le port du faux site n'est pas 443 : la verification de l'adresse le
	// refuserait avant toute connexion. Les tests passent par demander().
	demander := func(chemin string) error { return envoyer(context.Background(), f.lien(chemin)) }
	if err := demander("/u?id=42"); err != nil {
		t.Fatal(err)
	}
	if v := f.vues(); len(v) != 1 || v[0] != "POST /u?id=42|application/x-www-form-urlencoded|List-Unsubscribe=One-Click|||Purgatorius" {
		t.Fatalf("requete recue : %q", v)
	}
	f.statut = func(chemin string) int {
		return map[string]int{"/ok204": 204, "/redirige": 302, "/redirige307": 307, "/absent": 404, "/panne": 500}[chemin]
	}
	if err := demander("/ok204"); err != nil {
		t.Fatalf("204 : %v", err)
	}
	for _, chemin := range []string{"/redirige", "/redirige307"} {
		if err := demander(chemin); !errors.Is(err, ErrRedirection) {
			t.Fatalf("%s : %v", chemin, err)
		}
	}
	for _, v := range f.vues() {
		if strings.Contains(v, "/ailleurs") {
			t.Fatalf("redirection suivie : %q", v)
		}
	}
	var refus *ErrRefus
	if err := demander("/absent"); !errors.As(err, &refus) || refus.Statut != 404 {
		t.Fatalf("404 : %v", err)
	}
	if err := demander("/panne"); !errors.As(err, &refus) || refus.Statut != 500 {
		t.Fatalf("500 : %v", err)
	}
	// Arret demande.
	ctx, annuler := context.WithCancel(context.Background())
	annuler()
	if err := envoyer(ctx, f.lien("/u")); !errors.Is(err, context.Canceled) {
		t.Fatalf("arret : %v", err)
	}
}

// Adresses refusees avant toute connexion, et adresses refusees au moment de
// la connexion par le controle strict (celui de la production).
func TestDemanderAdressesRefusees(t *testing.T) {
	f := nouveauFauxSite(t)
	avant := len(f.vues())
	for _, lien := range []string{
		"http://a.example/u", "ftp://a.example/u", "https://utilisateur:secret@a.example/u", "https:///u", "pas une adresse",
		"https://192.168.1.1/u", "https://localhost/u", "https://[::1]/u", "https://nas.local/u",
		"https://a.example:8443/u", f.lien("/u"), // port inhabituel : le faux site lui-meme est refuse par Demander
		"https://a.example/" + strings.Repeat("x", longueurMax),
	} {
		if err := Demander(context.Background(), lien); !errors.Is(err, ErrAdresse) {
			t.Errorf("%.50q : %v", lien, err)
		}
	}
	if len(f.vues()) != avant {
		t.Fatalf("une adresse refusee a ete jointe : %q", f.vues())
	}
	// Controle strict : la boucle locale, le reseau local et l'adresse des
	// metadonnees d'un hebergeur sont refuses a la connexion, y compris sous
	// un nom (localhost).
	f.restaure()
	// Controle strict a la connexion (envoyer : l'adresse a passe la premiere
	// verification, par exemple un nom de domaine qui designe en fait le
	// reseau local) : rien n'est joint.
	for _, lien := range []string{"https://127.0.0.1/u", "https://192.168.1.1/u", "https://10.0.0.1/u", "https://169.254.169.254/u"} {
		if err := envoyer(context.Background(), lien); !errors.Is(err, ErrAdresse) {
			t.Errorf("%s : %v", lien, err)
		}
	}
	// Sous un nom, ou en IPv6 (que la machine de test n'a pas forcement) :
	// la demande echoue, et le controle lui-meme refuse ces adresses.
	for _, lien := range []string{"https://localhost/u", "https://[::1]/u", "https://[fd00::1]/u"} {
		if err := envoyer(context.Background(), lien); err == nil {
			t.Errorf("%s : demande acceptee", lien)
		}
	}
	for _, adresse := range []string{"127.0.0.1:443", "[::1]:443", "[fd00::1]:443", "[fe80::1%eth0]:443", "[::ffff:10.0.0.1]:443"} {
		if err := controle("tcp", adresse, nil); !errors.Is(err, ErrAdresse) {
			t.Errorf("controle(%s) : %v", adresse, err)
		}
	}
	// Le controle refuse aussi une adresse publique sur un autre port.
	if err := controle("tcp4", "8.8.8.8:80", nil); !errors.Is(err, ErrAdresse) {
		t.Errorf("port 80 : %v", err)
	}
	if err := controle("tcp4", "8.8.8.8:443", nil); err != nil {
		t.Errorf("adresse publique, port 443 : %v", err)
	}
	if err := controle("tcp4", "pas une adresse", nil); !errors.Is(err, ErrAdresse) {
		t.Errorf("adresse illisible : %v", err)
	}
}
