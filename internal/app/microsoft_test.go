package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
)

// fausseIdentite : fausse plateforme d'identite Microsoft. Le point d'acces
// des jetons sert ses reponses dans l'ordre (la derniere est repetee) et note
// les formulaires recus.
type fausseIdentite struct {
	mu        sync.Mutex
	code      string // reponse (JSON) du point d'acces devicecode ; "" : refus
	jetons    []string
	demandes  []url.Values
	attendues chan struct{} // recoit a chaque interrogation du point d'acces des jetons
}

func (f *fausseIdentite) reglages(t *testing.T) func() microsoft.Reglages {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		corps := f.code
		if strings.HasSuffix(r.URL.Path, "/token") {
			f.demandes = append(f.demandes, r.PostForm)
			corps = f.jetons[min(len(f.demandes), len(f.jetons))-1]
		} else if corps == "" {
			corps = `{"error":"unauthorized_client","error_description":"AADSTS700016: application inconnue"}`
		}
		f.mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/token") && f.attendues != nil {
			select {
			case f.attendues <- struct{}{}:
			default:
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(corps, `"error"`) {
			w.WriteHeader(http.StatusBadRequest)
		}
		w.Write([]byte(corps))
	}))
	t.Cleanup(srv.Close)
	return func() microsoft.Reglages {
		return microsoft.Reglages{ClientID: clientDeTest, Locataire: "common", Redirection: "https://localhost",
			Base: srv.URL, IntervalleMin: time.Millisecond}
	}
}

func (f *fausseIdentite) recues() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.demandes...)
}

// clientDeTest : identifiant d'application des faux reglages Microsoft.
const clientDeTest = "client-de-test"

const (
	msCode    = `{"device_code":"APPAREIL","user_code":"ABCD2345","verification_uri":"https://www.microsoft.com/link","expires_in":900,"interval":0}`
	msAttente = `{"error":"authorization_pending","error_description":"AADSTS70016"}`
	msJetons  = `{"access_token":"ACCES-1","refresh_token":"RAFRAICHIR-1","expires_in":3600}`
)

func boiteHotmail() *imaptest.Outlook {
	return &imaptest.Outlook{
		Adresse: "moi@hotmail.example",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, Messages: 900},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, Messages: 100},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, Messages: 40},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, Messages: 5},
		},
	}
}

func appMicrosoft(t *testing.T, f *fausseIdentite, o *imaptest.Outlook) *App {
	t.Helper()
	a := NewApp()
	a.reglagesMS = f.reglages(t)
	a.connecterIMAP = func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }
	return a
}

// Le parcours complet par code d'appareil : demande, attente, controle de la
// boite, enregistrement du compte (jeton de rafraichissement au coffre), puis
// controle du compte enregistre avec un jeton renouvele.
func TestCompteMicrosoftParCode(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msAttente, msAttente, msJetons,
		`{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`}}
	o := boiteHotmail()
	a := appMicrosoft(t, f, o)

	if d := a.DemarrerConnexionMicrosoft("pas une adresse"); d.Code != "adresse_invalide" {
		t.Fatalf("adresse invalide : %+v", d)
	}
	if r := a.AttendreConnexionMicrosoft(); r.Code != erreurMSAbsente {
		t.Fatalf("attente sans demande : %+v", r)
	}
	d := a.DemarrerConnexionMicrosoft(" Moi@Hotmail.Example ")
	if d.Mode != modeMSCode || d.CodeUtilisateur != "ABCD2345" || d.Adresse != "https://www.microsoft.com/link" || d.ExpireSecondes < 800 || d.Code != "" {
		t.Fatalf("demande : %+v", d)
	}
	// Avant la fin de la connexion : ni controle ni compte.
	if r := a.TesterConnexionMicrosoft("moi@hotmail.example"); r.OK || r.Code != erreurMSAbsente {
		t.Fatalf("controle avant connexion : %+v", r)
	}
	if _, err := a.AjouterCompte(NouveauCompte{Adresse: "moi@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft}); err == nil {
		t.Fatal("compte Microsoft cree sans connexion")
	}
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	// Les jetons ne valent que pour la boite de la demande.
	if r := a.TesterConnexionMicrosoft("autre@hotmail.example"); r.OK || r.Code != erreurMSAbsente {
		t.Fatalf("controle d'une autre boite : %+v", r)
	}
	o.Jeton = "ACCES-1"
	r := a.TesterConnexionMicrosoft("moi@hotmail.example")
	if !r.OK || r.Messages != 1045 || len(r.Dossiers) != 4 || r.Dossiers[2].Role != microsoft.RoleCorbeille || !r.Dossiers[2].Compte || len(r.Capacites) == 0 {
		t.Fatalf("controle : %+v", r)
	}
	o.VerifierLectureSeule(t)

	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Hotmail", Adresse: "moi@hotmail.example", Couleur: "#187A63", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	if cv.Fournisseur != comptes.FournisseurMicrosoft || cv.Nom != "Hotmail" || cv.SynchroComplete {
		t.Fatalf("compte : %+v", cv)
	}
	cle := secrets.Cle{ID: cv.ID, Adresse: cv.Adresse}
	if s, err := secrets.Lire(cle); err != nil || s != "RAFRAICHIR-1" {
		t.Fatalf("secret : %q %v", s, err)
	}
	reg, _ := comptes.Lire()
	if c, ok := reg.Compte(cv.ID); !ok || c.Mode != comptes.ModeOAuthMicrosoft {
		t.Fatalf("registre : %+v", reg)
	}
	if e := a.Etat(); len(e.Comptes) == 0 || e.Actif != cv.ID {
		t.Fatalf("etat : %+v", e)
	}
	// La connexion a servi : ses jetons ont quitte la memoire.
	if r := a.TesterConnexionMicrosoft("moi@hotmail.example"); r.Code != erreurMSAbsente {
		t.Fatalf("jetons gardes apres l'ajout : %+v", r)
	}
	// Un compte Microsoft n'a pas de mot de passe d'application.
	if r := a.ChangerMotDePasse(cv.ID, "abcd efgh ijkl mnop"); r.OK {
		t.Fatalf("mot de passe d'application accepte : %+v", r)
	}

	// Compte enregistre : jeton d'acces renouvele, nouveau jeton de
	// rafraichissement range a la place de l'ancien.
	o.Jeton = "ACCES-2"
	v := a.VerifierCompteMicrosoft(cv.ID)
	if !v.OK || v.Messages != 1045 {
		t.Fatalf("verification : %+v", v)
	}
	if s, _ := secrets.Lire(cle); s != "RAFRAICHIR-2" {
		t.Fatalf("jeton de rafraichissement non renouvele : %q", s)
	}
	recues := f.recues()
	if derniere := recues[len(recues)-1]; derniere.Get("grant_type") != "refresh_token" || derniere.Get("refresh_token") != "RAFRAICHIR-1" {
		t.Fatalf("rafraichissement : %v", derniere)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	if v := a.VerifierCompteMicrosoft(cv.ID); v.OK {
		t.Fatalf("compte supprime verifie : %+v", v)
	}
}

// Microsoft refuse le code d'appareil a l'identifiant d'application : au
// moment de l'attente (bascule), ou des la demande. La connexion se termine
// par l'adresse collee.
func TestCompteMicrosoftParAdresse(t *testing.T) {
	refusCode := `{"error":"invalid_client","error_description":"AADSTS7000218: The request body must contain the following parameter: 'client_assertion' or 'client_secret'."}`
	for _, cas := range []string{"bascule a l'attente", "refus des la demande"} {
		f := &fausseIdentite{code: msCode, jetons: []string{refusCode, msJetons}}
		if cas == "refus des la demande" {
			f.code, f.jetons = "", []string{msJetons}
		}
		o := boiteHotmail()
		a := appMicrosoft(t, f, o)
		d := a.DemarrerConnexionMicrosoft("moi@hotmail.example")
		page := d.URL
		if cas == "bascule a l'attente" {
			if d.Mode != modeMSCode {
				t.Fatalf("%s : demande : %+v", cas, d)
			}
			r := a.AttendreConnexionMicrosoft()
			if r.OK || r.Code != "bascule" || r.URL == "" || !strings.Contains(r.Detail, "AADSTS7000218") {
				t.Fatalf("%s : attente : %+v", cas, r)
			}
			page = r.URL
		} else if d.Mode != modeMSAdresse || d.URL == "" || !strings.Contains(d.Detail, "unauthorized_client") {
			t.Fatalf("%s : demande : %+v", cas, d)
		}
		u, err := url.Parse(page)
		if err != nil || u.Query().Get("login_hint") != "moi@hotmail.example" || u.Query().Get("client_id") != clientDeTest {
			t.Fatalf("%s : page de connexion : %s (%v)", cas, page, err)
		}
		// Collages inutilisables : la demande reste ouverte.
		if r := a.TerminerConnexionMicrosoft("https://localhost/"); r.OK || r.Code != erreurMSSansCode {
			t.Fatalf("%s : collage sans code : %+v", cas, r)
		}
		if r := a.TerminerConnexionMicrosoft("https://localhost/?code=X&state=autre"); r.OK || r.Code != erreurMSEtat {
			t.Fatalf("%s : collage d'une autre demande : %+v", cas, r)
		}
		if r := a.TerminerConnexionMicrosoft("https://localhost/?error=access_denied&error_description=refus"); r.OK || r.Code != erreurMSRefus {
			t.Fatalf("%s : refus sur la page : %+v", cas, r)
		}
		r := a.TerminerConnexionMicrosoft("https://localhost/?code=CODE-1&state=" + url.QueryEscape(u.Query().Get("state")))
		if !r.OK {
			t.Fatalf("%s : fin de connexion : %+v", cas, r)
		}
		recues := f.recues()
		if derniere := recues[len(recues)-1]; derniere.Get("grant_type") != "authorization_code" || derniere.Get("code") != "CODE-1" || derniere.Get("code_verifier") == "" {
			t.Fatalf("%s : echange : %v", cas, derniere)
		}
		o.Jeton = "ACCES-1"
		if r := a.TesterConnexionMicrosoft("moi@hotmail.example"); !r.OK || r.Messages != 1045 {
			t.Fatalf("%s : controle : %+v", cas, r)
		}
		a.AnnulerConnexionMicrosoft()
		if r := a.TesterConnexionMicrosoft("moi@hotmail.example"); r.Code != erreurMSAbsente {
			t.Fatalf("%s : jetons gardes apres l'abandon : %+v", cas, r)
		}
	}
}

// L'abandon interrompt l'attente du code ; une nouvelle demande remplace
// l'ancienne.
func TestConnexionMicrosoftAbandon(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msAttente}, attendues: make(chan struct{}, 1)}
	a := appMicrosoft(t, f, boiteHotmail())
	if d := a.DemarrerConnexionMicrosoft("moi@hotmail.example"); d.Mode != modeMSCode {
		t.Fatalf("demande : %+v", d)
	}
	issue := make(chan ResultatConnexionMS, 1)
	go func() { issue <- a.AttendreConnexionMicrosoft() }()
	select {
	case <-f.attendues: // l'attente tourne
	case <-time.After(5 * time.Second):
		t.Fatal("aucune interrogation de Microsoft")
	}
	if r := a.AttendreConnexionMicrosoft(); r.Code != erreurMSEnCours {
		t.Fatalf("deuxieme attente : %+v", r)
	}
	a.AnnulerConnexionMicrosoft()
	select {
	case r := <-issue:
		if r.OK || r.Code != "annulee" {
			t.Fatalf("issue apres abandon : %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l'attente ne s'arrete pas apres l'abandon")
	}
	if r := a.AttendreConnexionMicrosoft(); r.Code != erreurMSAbsente {
		t.Fatalf("attente apres abandon : %+v", r)
	}
}

// Microsoft accepte la connexion mais la boite refuse le jeton en IMAP
// (autre compte que l'adresse saisie, IMAP coupe) : code ms_imap, sans fuite
// du jeton.
func TestConnexionMicrosoftBoiteRefusee(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	o := boiteHotmail()
	o.Adresse = "quelquun.dautre@hotmail.example"
	a := appMicrosoft(t, f, o)
	a.DemarrerConnexionMicrosoft("moi@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	r := a.TesterConnexionMicrosoft("moi@hotmail.example")
	if r.OK || r.Code != erreurMSIMAP || strings.Contains(r.Detail, "ACCES-1") {
		t.Fatalf("controle : %+v", r)
	}
}

// Jeton de rafraichissement perime : le compte demande une reconnexion.
func TestCompteMicrosoftReconnexion(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons, `{"error":"invalid_grant","error_description":"AADSTS70000"}`}}
	o := boiteHotmail()
	a := appMicrosoft(t, f, o)
	a.DemarrerConnexionMicrosoft("perime@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Adresse: "perime@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	if v := a.VerifierCompteMicrosoft(cv.ID); v.OK || v.Code != erreurMSReconnexion {
		t.Fatalf("verification : %+v", v)
	}
	if _, err := a.AjouterCompte(NouveauCompte{Adresse: "x@hotmail.example", Fournisseur: "yahoo"}); err == nil {
		t.Fatal("fournisseur inconnu accepte")
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
}

// Sans identifiant d'application regle, l'ajout d'une boite Outlook le dit
// d'emblee, et une boite deja ajoutee le dit a sa synchro (au lieu d'un refus
// obscur de Microsoft).
func TestMicrosoftSansIdentifiant(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	a := appMicrosoft(t, f, boiteHotmail())
	avec := a.reglagesMS
	a.reglagesMS = func() microsoft.Reglages {
		r := avec()
		r.ClientID = ""
		return r
	}
	d := a.DemarrerConnexionMicrosoft("moi@hotmail.example")
	if d.Code != erreurMSSansIdentifiant || d.Mode != "" || d.URL != "" || d.CodeUtilisateur != "" {
		t.Fatalf("demande sans identifiant : %+v", d)
	}
	if got := codeErreurMS(fmt.Errorf("synchro : %w", microsoft.ErrSansIdentifiant)); got != erreurMSSansIdentifiant {
		t.Fatalf("code d'erreur : %q", got)
	}
}
