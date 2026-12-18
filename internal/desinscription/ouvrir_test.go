package desinscription

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// certificatLocal : certificat de test valable pour la boucle locale sous
// son adresse et sous son nom, pour un faux site joint des deux facons.
func certificatLocal(t *testing.T) tls.Certificate {
	t.Helper()
	cle, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	modele := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "faux site"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true,
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, modele, modele, &cle.PublicKey, cle)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: cle}
}

// siteVisite : faux site https sur la boucle locale, pour Ouvrir. Il note
// chaque requete recue.
type siteVisite struct {
	mu      sync.Mutex
	recues  []string // "METHODE chemin|temoin|autorisation|origine|agent|taille du corps"
	serveur *httptest.Server
	// servis : octets de la page sans fin que le site a pu ecrire ; fini :
	// ferme quand il a cesse d'ecrire.
	servis atomic.Int64
	fini   chan struct{}
}

func nouveauSiteVisite(t *testing.T) *siteVisite {
	t.Helper()
	f := &siteVisite{fini: make(chan struct{})}
	f.serveur = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corps, _ := io.ReadAll(io.LimitReader(r.Body, 1<<10))
		f.mu.Lock()
		f.recues = append(f.recues, strings.Join([]string{r.Method + " " + r.URL.RequestURI(), r.Header.Get("Cookie"), r.Header.Get("Authorization"),
			r.Header.Get("Referer"), r.Header.Get("User-Agent"), fmt.Sprint(len(corps))}, "|"))
		f.mu.Unlock()
		vers := func(cible string) {
			w.Header().Set("Location", cible)
			w.WriteHeader(http.StatusFound)
		}
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<html><body><h1>Vous etes desinscrit</h1></body></html>")
		case "/depart":
			http.SetCookie(w, &http.Cookie{Name: "suivi", Value: "1", Path: "/"})
			vers("/milieu?jeton=abc")
		case "/milieu":
			vers("/page")
		case "/boucle":
			vers("/boucle")
		case "/vers-http":
			vers("http://" + r.Host + "/page")
		case "/vers-ip":
			vers("https://192.168.1.1/page")
		case "/vers-port":
			vers("https://lettres.example:8443/page")
		case "/304":
			w.WriteHeader(http.StatusNotModified)
		case "/404":
			http.NotFound(w, r)
		case "/500":
			w.WriteHeader(http.StatusInternalServerError)
		case "/grosse":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, strings.Repeat("x", LimitePage+10))
		case "/juste":
			_, _ = io.WriteString(w, strings.Repeat("x", LimitePage))
		case "/vers-nom":
			// Le meme site sous son nom : c'est lui qui repond a la fin.
			_, port, _ := net.SplitHostPort(r.Host)
			vers("https://localhost:" + port + "/page")
		case "/sans-fin":
			// 64 Mio au plus, tant que le visiteur ecoute.
			defer close(f.fini)
			bloc := []byte(strings.Repeat("x", 1<<20))
			for i := 0; i < 64; i++ {
				n, err := w.Write(bloc)
				f.servis.Add(int64(n))
				if err != nil {
					return
				}
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	cert := certificatLocal(t)
	f.serveur.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	f.serveur.StartTLS()
	// Le faux site est sur la boucle locale, port quelconque : le controle
	// strict de la connexion et celui des redirections sont remplaces par
	// des controles qui n'admettent que lui, en plus de la regle reelle.
	ancienControle, ancienTLS, ancienneEtape := controle, configTLS, etapeAcceptable
	adresse := f.serveur.Listener.Addr().String()
	_, port, _ := net.SplitHostPort(adresse)
	controle = func(_, a string, _ syscall.RawConn) error {
		if a != adresse {
			return ErrAdresse
		}
		return nil
	}
	etapeAcceptable = func(u *url.URL) bool {
		return u.Scheme == "https" && (u.Host == adresse || u.Host == "localhost:"+port) || ancienneEtape(u)
	}
	pool := x509.NewCertPool()
	feuille, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool.AddCert(feuille)
	configTLS = &tls.Config{RootCAs: pool}
	t.Cleanup(func() {
		controle, configTLS, etapeAcceptable = ancienControle, ancienTLS, ancienneEtape
		f.serveur.Close()
	})
	return f
}

func (f *siteVisite) lien(chemin string) string { return f.serveur.URL + chemin }

func (f *siteVisite) vues() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.recues...)
}

func (f *siteVisite) oublier() {
	f.mu.Lock()
	f.recues = nil
	f.mu.Unlock()
}

func TestOuvrable(t *testing.T) {
	for lien, want := range map[string]bool{
		"https://lettres.example/u?id=1":       true,
		"https://lettres.example:443/u":        true,
		"http://lettres.example/u":             false, // pas de https
		"https://lettres.example:8443/u":       false, // autre port
		"https://utilisateur:secret@a.example": false, // identifiant
		"https://192.168.1.1/u":                false, // adresse IP
		"https://8.8.8.8/u":                    false,
		"https://[::1]/u":                      false,
		"https://localhost/u":                  false, // nom local
		"https://nas.local/u":                  false,
		"ftp://lettres.example/u":              false,
		"mailto:stop@lettres.example":          false,
		"":                                     false,
		"https://lettres.example/" + strings.Repeat("a", longueurMax): false, // trop longue
	} {
		if got := Ouvrable(lien); got != want {
			t.Errorf("Ouvrable(%.40q) = %v, attendu %v", lien, got, want)
		}
	}
	// La regle des redirections est celle de l'adresse de depart.
	for lien, want := range map[string]bool{"https://autre.example/p": true, "http://autre.example/p": false, "https://10.0.0.1/p": false, "https://autre.example:8443/p": false} {
		u, err := url.Parse(lien)
		if err != nil {
			t.Fatal(err)
		}
		if got := etapeAcceptable(u); got != want {
			t.Errorf("etapeAcceptable(%q) = %v, attendu %v", lien, got, want)
		}
	}
}

// Ouvrir visite le lien comme un navigateur sans memoire : un GET sans corps,
// sans temoin, identifiant ni page d'origine ; les redirections sont suivies
// tant que chaque etape est acceptable.
func TestOuvrir(t *testing.T) {
	f := nouveauSiteVisite(t)
	ctx := context.Background()

	p, err := visiter(ctx, f.lien("/page?id=7"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Hote != "127.0.0.1" || p.Type != "text/html; charset=utf-8" || !strings.Contains(string(p.Corps), "Vous etes desinscrit") || p.Tronque {
		t.Fatalf("page : %+v", p)
	}
	if v := f.vues(); len(v) != 1 || v[0] != "GET /page?id=7||||Purgatorius|0" {
		t.Fatalf("requete : %q", v)
	}

	// Redirections : suivies, sans le temoin pose en route ni page d'origine.
	f.oublier()
	if p, err = visiter(ctx, f.lien("/depart")); err != nil || !strings.Contains(string(p.Corps), "Vous etes desinscrit") {
		t.Fatalf("apres redirections : %+v %v", p, err)
	}
	want := []string{"GET /depart||||Purgatorius|0", "GET /milieu?jeton=abc||||Purgatorius|0", "GET /page||||Purgatorius|0"}
	if v := f.vues(); strings.Join(v, "\n") != strings.Join(want, "\n") {
		t.Fatalf("etapes : %q", v)
	}

	// Une etape qui n'est pas acceptable n'est pas visitee.
	for _, chemin := range []string{"/vers-http", "/vers-ip", "/vers-port"} {
		f.oublier()
		// L'erreur rendue est ErrRedirection elle-meme : pas une erreur qui
		// porterait l'adresse visitee, donc le jeton de desinscription.
		if _, err := visiter(ctx, f.lien(chemin)); err != ErrRedirection {
			t.Errorf("%s : %v", chemin, err)
		}
		if v := f.vues(); len(v) != 1 {
			t.Errorf("%s : %d requetes, attendu la premiere seulement : %q", chemin, len(v), v)
		}
	}
	// Pas de ronde sans fin : la visite de depart, puis redirectionsMax etapes.
	f.oublier()
	if _, err := visiter(ctx, f.lien("/boucle")); !errors.Is(err, ErrRedirection) {
		t.Fatalf("boucle : %v", err)
	}
	if n := len(f.vues()); n != redirectionsMax+1 {
		t.Fatalf("boucle : %d requetes, attendu %d", n, redirectionsMax+1)
	}
	// Le site rendu est celui qui a repondu a la fin, pas celui du lien.
	if p, err = visiter(ctx, f.lien("/vers-nom")); err != nil || p.Hote != "localhost" || !strings.Contains(string(p.Corps), "Vous etes desinscrit") {
		t.Fatalf("site qui a repondu : %+v %v", p, err)
	}
	// Redirection sans adresse a suivre.
	if _, err := visiter(ctx, f.lien("/304")); !errors.Is(err, ErrRedirection) {
		t.Fatalf("304 : %v", err)
	}

	// Erreurs du site.
	for chemin, statut := range map[string]int{"/404": 404, "/500": 500} {
		var refus *ErrRefus
		if _, err := visiter(ctx, f.lien(chemin)); !errors.As(err, &refus) || refus.Statut != statut {
			t.Errorf("%s : %v", chemin, err)
		}
	}

	// Une longue page n'est lue qu'en partie, et le dit.
	if p, err = visiter(ctx, f.lien("/grosse")); err != nil || len(p.Corps) != LimitePage || !p.Tronque || p.Type != "text/plain" {
		t.Fatalf("grosse page : %d octets, tronquee %v, %v", len(p.Corps), p.Tronque, err)
	}
	if p, err = visiter(ctx, f.lien("/juste")); err != nil || len(p.Corps) != LimitePage || p.Tronque {
		t.Fatalf("page a la limite : %d octets, tronquee %v, %v", len(p.Corps), p.Tronque, err)
	}

	// Une page sans fin n'est pas telechargee : la lecture s'arrete a la
	// limite, et le site cesse d'ecrire.
	if p, err = visiter(ctx, f.lien("/sans-fin")); err != nil || len(p.Corps) != LimitePage || !p.Tronque {
		t.Fatalf("page sans fin : %d octets, tronquee %v, %v", len(p.Corps), p.Tronque, err)
	}
	select {
	case <-f.fini:
	case <-time.After(10 * time.Second):
		t.Fatal("le site ecrit encore la page sans fin")
	}
	if n := f.servis.Load(); n > 32<<20 {
		t.Fatalf("page sans fin : %d Mio servis, la lecture n'est pas bornee", n>>20)
	}

	// Visite abandonnee.
	annulee, annuler := context.WithCancel(ctx)
	annuler()
	if _, err := visiter(annulee, f.lien("/page")); err == nil {
		t.Fatal("visite d'un contexte annule acceptee")
	}
}

// Ouvrir refuse d'emblee une adresse qui n'est pas ouvrable, et la connexion
// refuse toute adresse qui n'est pas publique.
func TestOuvrirAdressesRefusees(t *testing.T) {
	f := nouveauSiteVisite(t)
	ctx := context.Background()
	for _, lien := range []string{
		"http://a.example/u", "ftp://a.example/u", "https://utilisateur:secret@a.example/u", "https:///u", "pas une adresse",
		"https://192.168.1.1/u", "https://localhost/u", "https://[::1]/u", "https://nas.local/u", "https://a.example:8443/u",
		f.lien("/page"), // le faux site lui-meme : une adresse IP, un autre port
	} {
		if _, err := Ouvrir(ctx, lien); !errors.Is(err, ErrAdresse) {
			t.Errorf("%s : %v", lien, err)
		}
	}
	if v := f.vues(); len(v) != 0 {
		t.Fatalf("requetes envoyees pour des adresses refusees : %q", v)
	}
}

// Avec le controle reel, rien ne part vers la machine ou le reseau local,
// meme une fois l'adresse de depart acceptee.
func TestVisiterControleReel(t *testing.T) {
	for _, lien := range []string{"https://127.0.0.1/u", "https://192.168.1.1/u", "https://10.0.0.1/u", "https://169.254.169.254/u"} {
		if _, err := visiter(context.Background(), lien); !errors.Is(err, ErrAdresse) {
			t.Errorf("%s : %v", lien, err)
		}
	}
}
