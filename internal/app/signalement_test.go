package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/signalspam"
	"github.com/louis49/purgatorius/internal/store"
)

// mdpSignalSpam : espaces, accent et signes qu'un formulaire malmene.
const mdpSignalSpam = "Signal & spam : été 100%"

// fauxSignalSpam : un faux service Signal Spam. Il accepte un seul compte
// (moi@free.example, mdpSignalSpam) et note ce qu'il recoit.
type fauxSignalSpam struct {
	mu       sync.Mutex
	srv      *httptest.Server
	options  int            // reponse aux OPTIONS
	codes    map[string]int // objet du message -> reponse (202 par defaut)
	recus    []signalement
	options_ int           // OPTIONS recus
	attente  chan struct{} // si non nil : chaque signalement attend sa fermeture
	arrivee  chan struct{} // un signal par signalement recu
	refuse   bool          // refuser les identifiants pour les signalements
}

type signalement struct {
	identifiant, motDePasse, dossier, message string
}

func nouveauFauxSignalSpam(t *testing.T, a *App) *fauxSignalSpam {
	t.Helper()
	f := &fauxSignalSpam{options: http.StatusNoContent, codes: map[string]int{}, arrivee: make(chan struct{}, 64)}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, mdp, _ := r.BasicAuth()
		corps, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		refuse, options, attente := f.refuse, f.options, f.attente
		f.mu.Unlock()
		if r.URL.Path != "/api/signaler" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodOptions {
			f.mu.Lock()
			f.options_++
			f.mu.Unlock()
			if id != "moi@free.example" || mdp != mdpSignalSpam {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(options)
			return
		}
		champs, _ := url.ParseQuery(string(corps))
		brut, _ := base64.StdEncoding.DecodeString(champs.Get("message"))
		f.mu.Lock()
		f.recus = append(f.recus, signalement{id, mdp, champs.Get("dossier"), string(brut)})
		code := http.StatusAccepted
		for objet, c := range f.codes {
			if strings.Contains(string(brut), "Subject: "+objet+"\r\n") {
				code = c
			}
		}
		f.mu.Unlock()
		f.arrivee <- struct{}{}
		if attente != nil {
			<-attente
		}
		if refuse || id != "moi@free.example" || mdp != mdpSignalSpam {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(f.srv.Close)
	a.signalSpam = signalspam.PourTests(f.srv.URL+"/api/signaler", f.srv.Client())
	return f
}

func (f *fauxSignalSpam) signalements() []signalement {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]signalement(nil), f.recus...)
}

func (f *fauxSignalSpam) regler(g func(f *fauxSignalSpam)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g(f)
}

// uidsParObjet : numeros du cache des messages d'objet donne.
func uidsParObjet(t *testing.T, a *App, id string, objets ...string) []uint32 {
	t.Helper()
	idx, err := a.IndexListe(id, cache.RequeteListe{Tri: "taille"})
	if err != nil {
		t.Fatal(err)
	}
	lignes, err := a.LignesListe(id, idx.UIDs)
	if err != nil {
		t.Fatal(err)
	}
	var out []uint32
	for _, obj := range objets {
		trouve := false
		for _, l := range lignes {
			if l.Objet == obj {
				out, trouve = append(out, l.UID), true
			}
		}
		if !trouve {
			t.Fatalf("message %q introuvable", obj)
		}
	}
	return out
}

func lignesSignalement(t *testing.T) []historique.Entree {
	t.Helper()
	toutes, err := historique.Lire()
	if err != nil {
		t.Fatal(err)
	}
	var out []historique.Entree
	for _, e := range toutes {
		if e.Action == historique.Signalement {
			out = append(out, e)
		}
	}
	return out
}

// Les identifiants Signal Spam : presentes au service avant d'etre
// enregistres, ranges a part de ceux des boites, jamais rendus.
func TestIdentifiantsSignalSpam(t *testing.T) {
	registreAPart(t)
	o := boiteFree()
	a, _ := appIMAP(t, o)
	cv := ajouterFree(t, a)
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	options := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.options_
	}

	if e := a.EtatSignalSpam(); e.Configure || e.Identifiant != "" {
		t.Fatalf("etat de depart : %+v", e)
	}
	if r := a.TesterSignalSpam(); r.OK || r.Code != ssAbsent || options() != 0 {
		t.Fatalf("controle sans identifiants : %+v", r)
	}
	// Saisies inutilisables : rien ne part.
	for _, x := range [][2]string{{"", mdpSignalSpam}, {"  ", mdpSignalSpam}, {"moi@free.example", ""}, {"moi:autre", mdpSignalSpam}, {"moi\r\nX-Injecte: 1", mdpSignalSpam}} {
		if r := a.EnregistrerSignalSpam(x[0], x[1]); r.OK || r.Code != ssSaisie {
			t.Errorf("saisie %q : %+v", x[0], r)
		}
	}
	if options() != 0 {
		t.Fatalf("%d demandes parties pour des saisies invalides", options())
	}
	// Identifiants refuses par le service : rien n'est enregistre.
	if r := a.EnregistrerSignalSpam("moi@free.example", "mauvais"); r.OK || r.Verifie || r.Code != ssIdentifiants {
		t.Fatalf("identifiants refuses : %+v", r)
	}
	if e := a.EtatSignalSpam(); e.Configure || e.Identifiant != "" {
		t.Fatalf("identifiants refuses, mais enregistres : %+v", e)
	}
	if _, err := secrets.Lire(cleSignalSpam); err == nil {
		t.Fatal("mot de passe refuse, mais range au coffre")
	}

	// Acceptes : enregistres, l'identifiant sans ses espaces, le mot de passe
	// tel quel. L'identifiant est ici l'adresse d'une boite : son mot de
	// passe a elle ne bouge pas.
	if r := a.EnregistrerSignalSpam("  moi@free.example ", mdpSignalSpam); !r.OK || !r.Verifie || r.Code != "" {
		t.Fatalf("enregistrement : %+v", r)
	}
	if e := a.EtatSignalSpam(); !e.Configure || e.Identifiant != "moi@free.example" {
		t.Fatalf("etat : %+v", e)
	}
	if s, err := secrets.Lire(cleSignalSpam); err != nil || s != mdpSignalSpam {
		t.Fatalf("coffre : %q %v", s, err)
	}
	if s, err := secrets.Lire(secrets.Cle{ID: cv.ID, Adresse: "moi@free.example"}); err != nil || s != mdpFree {
		t.Fatalf("le mot de passe de la boite a change : %q %v", s, err)
	}
	if cleSignalSpam.Adresse == "moi@free.example" || cleSignalSpam.ID == cv.ID {
		t.Fatal("le secret Signal Spam partage la cle d'une boite")
	}
	reg, _ := comptes.Lire()
	if reg.SignalSpam != "moi@free.example" || len(reg.Comptes) != 1 {
		t.Fatalf("registre : %+v", reg)
	}
	// Le registre ne contient jamais le mot de passe.
	if brut, err := store.Load("travail/comptes.json"); err != nil || bytes.Contains(brut, []byte("Signal & spam")) || bytes.Contains(brut, []byte("été 100")) {
		t.Fatalf("mot de passe dans le registre : %v", err)
	}
	if r := a.TesterSignalSpam(); !r.OK || !r.Verifie {
		t.Fatalf("controle : %+v", r)
	}

	// Service qui ne sait pas repondre au controle : les identifiants sont
	// enregistres quand meme, sans etre dits verifies.
	f.regler(func(f *fauxSignalSpam) { f.options = http.StatusMethodNotAllowed })
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK || r.Verifie || r.Code != ssReponse || r.Detail != "405" {
		t.Fatalf("controle impossible : %+v", r)
	}
	if r := a.TesterSignalSpam(); r.OK || r.Code != ssReponse || r.Detail != "405" {
		t.Fatalf("controle des identifiants enregistres : %+v", r)
	}
	// Changer de mot de passe ne garde pas l'ancien.
	f.regler(func(f *fauxSignalSpam) { f.options = http.StatusNoContent })
	if r := a.EnregistrerSignalSpam("moi@free.example", "autre"); r.OK || r.Code != ssIdentifiants {
		t.Fatalf("nouveau mot de passe refuse : %+v", r)
	}
	if s, _ := secrets.Lire(cleSignalSpam); s != mdpSignalSpam {
		t.Fatalf("un mot de passe refuse a remplace le bon : %q", s)
	}

	// Service injoignable : enregistres sans etre verifies.
	f.srv.Close()
	r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam)
	if !r.OK || r.Verifie || r.Code != ssReseau || strings.Contains(r.Detail, "Signal & spam") || strings.Contains(r.Detail, "moi@free.example") {
		t.Fatalf("service injoignable : %+v", r)
	}
	if r := a.TesterSignalSpam(); r.OK || r.Code != ssReseau {
		t.Fatalf("controle, service injoignable : %+v", r)
	}

	// Oublier : plus rien.
	if err := a.OublierSignalSpam(); err != nil {
		t.Fatal(err)
	}
	if e := a.EtatSignalSpam(); e.Configure || e.Identifiant != "" {
		t.Fatalf("etat apres l'oubli : %+v", e)
	}
	if _, err := secrets.Lire(cleSignalSpam); err == nil {
		t.Fatal("mot de passe garde apres l'oubli")
	}
	if s, err := secrets.Lire(secrets.Cle{ID: cv.ID, Adresse: "moi@free.example"}); err != nil || s != mdpFree {
		t.Fatalf("l'oubli a touche au mot de passe de la boite : %q %v", s, err)
	}
	// Un identifiant sans mot de passe n'est pas un compte configure.
	if _, err := comptes.Modifier(func(r *comptes.Registre) error { r.SignalSpam = "moi@free.example"; return nil }); err != nil {
		t.Fatal(err)
	}
	if e := a.EtatSignalSpam(); e.Configure || e.Identifiant != "moi@free.example" {
		t.Fatalf("identifiant sans mot de passe : %+v", e)
	}
}

// Le signalement : le message lu en entier dans la boite (lecture seule),
// envoye au service avec les identifiants Signal Spam, note a l'historique
// par son expediteur seulement.
func TestSignalerMessages(t *testing.T) {
	registreAPart(t)
	o := boiteFree()
	a, _ := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterFree(t, a)
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	var journal bytes.Buffer
	log.SetOutput(&journal)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro : %+v", x)
	}
	var progres []ProgressionSignalement
	var muProgres sync.Mutex
	a.emettre = func(nom string, d any) {
		if p, ok := d.(ProgressionSignalement); ok && nom == EvSignalement {
			muProgres.Lock()
			progres = append(progres, p)
			muProgres.Unlock()
		}
	}
	un, gagne := uidsParObjet(t, a, cv.ID, "un")[0], uidsParObjet(t, a, cv.ID, "gagne")[0]
	sessions := o.Sessions()

	// Sans compte Signal Spam : l'apercu le dit, rien ne part, la boite
	// n'est pas contactee.
	ap, err := a.ApercuSignalement(cv.ID, []uint32{un, gagne})
	if err != nil || ap.Configure || ap.Nombre != 2 || len(ap.Lignes) != 2 || ap.Max != signalementsMax {
		t.Fatalf("apercu sans compte Signal Spam : %+v %v", ap, err)
	}
	if r := a.SignalerMessages(cv.ID, []uint32{un, gagne}, 2); r.Code != ssAbsent || len(r.Issues) != 0 {
		t.Fatalf("signalement sans compte Signal Spam : %+v", r)
	}
	if o.Sessions() != sessions || len(f.signalements()) != 0 {
		t.Fatal("la boite ou le service ont ete contactes sans compte Signal Spam")
	}
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK {
		t.Fatalf("enregistrement : %+v", r)
	}

	// L'apercu : ce que le cache sait des messages, sans contacter personne.
	ap, err = a.ApercuSignalement(cv.ID, []uint32{un, gagne, un, 4000000})
	if err != nil || !ap.Configure || ap.Identifiant != "moi@free.example" || ap.Nombre != 2 || ap.Taille != 1400 || ap.TropGros != 0 {
		t.Fatalf("apercu : %+v %v", ap, err)
	}
	if l := ap.Lignes; len(l) != 2 || !slices.ContainsFunc(l, func(x LigneSignalement) bool {
		return x.UID == un && x.Expediteur == "alice@x.example" && x.Nom == "Alice" && x.Objet == "un" && x.Taille == 1000
	}) {
		t.Fatalf("lignes de l'apercu : %+v", l)
	}
	if o.Sessions() != sessions || len(f.signalements()) != 0 {
		t.Fatal("l'apercu a contacte la boite ou le service")
	}

	// Le nombre confirme doit etre celui du cache : sinon rien ne part.
	for _, x := range []struct {
		uids    []uint32
		attendu int
	}{{[]uint32{un, gagne}, 0}, {[]uint32{un, gagne}, 1}, {[]uint32{un, gagne}, 3}, {[]uint32{un, 4000000}, 2}, {[]uint32{un, 4000000}, 1}, {nil, 1}, {[]uint32{un, un}, 2}} {
		if r := a.SignalerMessages(cv.ID, x.uids, x.attendu); r.Code != "ecart" || len(r.Issues) != 0 {
			t.Errorf("signalement de %v confirme pour %d : %+v", x.uids, x.attendu, r)
		}
	}
	if o.Sessions() != sessions || len(f.signalements()) != 0 {
		t.Fatal("un signalement au nombre faux a contacte la boite ou le service")
	}

	// Deux messages : un de la boite de reception, un du courrier indesirable.
	o.OublierCommandes()
	r := a.SignalerMessages(cv.ID, []uint32{un, gagne, un}, 2)
	if r.Code != "" || len(r.Acceptes) != 2 || len(r.Issues) != 2 || !r.Issues[0].OK || !r.Issues[1].OK {
		t.Fatalf("signalement : %+v", r)
	}
	recus := f.signalements()
	if len(recus) != 2 {
		t.Fatalf("%d signalements recus", len(recus))
	}
	parObjet := map[string]signalement{}
	for _, s := range recus {
		if s.identifiant != "moi@free.example" || s.motDePasse != mdpSignalSpam {
			t.Errorf("identifiants recus par le service : %q %q", s.identifiant, s.motDePasse)
		}
		for _, objet := range []string{"un", "gagne"} {
			if strings.Contains(s.message, "\r\nSubject: "+objet+"\r\n") {
				parObjet[objet] = s
			}
		}
	}
	if s := parObjet["un"]; s.dossier != "2" || !strings.HasPrefix(s.message, "From: Alice <alice@x.example>\r\n") || !strings.Contains(s.message, "\r\n\r\nBonjour,") {
		t.Errorf("message de la boite de reception : %+v", s)
	}
	if s := parObjet["gagne"]; s.dossier != "1" || !strings.Contains(s.message, "From: loterie@v.example") {
		t.Errorf("message du courrier indesirable : %+v", s)
	}
	// La boite : une session, en lecture seule, par son mot de passe a elle.
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions pour un signalement", o.Sessions()-sessions)
	}
	o.VerifierLectureSeule(t)
	if mdps := o.MotsDePasseRecus(); mdps[len(mdps)-1] != mdpFree || slices.Contains(mdps, mdpSignalSpam) {
		t.Fatalf("mots de passe recus par la boite : %q", mdps)
	}
	if cmds := strings.Join(o.Commandes(), "|"); strings.Count(cmds, "BODY.PEEK[]") != 2 || strings.Contains(cmds, "SELECT") {
		t.Fatalf("commandes : %q", cmds)
	}
	// L'historique : une ligne par message, avec son expediteur.
	h := lignesSignalement(t)
	qui := []string{}
	for _, e := range h {
		if e.Compte != cv.ID || e.Issue != historique.Fait || e.Mode != historique.Manuel || e.Code != "" || e.Nombre != 0 {
			t.Errorf("ligne d'historique : %+v", e)
		}
		qui = append(qui, e.Qui)
	}
	slices.Sort(qui)
	if !slices.Equal(qui, []string{"alice@x.example", "loterie@v.example"}) {
		t.Fatalf("expediteurs notes : %v", qui)
	}
	// L'avancement : de 0 a 2 sur 2.
	muProgres.Lock()
	if n := len(progres); n != 3 || progres[0].Faits != 0 || progres[n-1].Faits != 2 || progres[n-1].Total != 2 || progres[0].Compte != cv.ID {
		t.Errorf("avancement : %+v", progres)
	}
	muProgres.Unlock()

	// Un message refuse pour lui-meme (400) n'arrete pas les suivants ; il
	// est note en echec.
	f.regler(func(f *fauxSignalSpam) { f.recus, f.codes = nil, map[string]int{"un": http.StatusBadRequest} })
	huit := uidsParObjet(t, a, cv.ID, "huit")[0]
	r = a.SignalerMessages(cv.ID, []uint32{un, huit}, 2)
	if r.Code != "" || len(r.Acceptes) != 1 || r.Acceptes[0] != huit || len(r.Issues) != 2 {
		t.Fatalf("message refuse : %+v", r)
	}
	for _, i := range r.Issues {
		if i.UID == un && (i.OK || i.Code != ssReponse || i.Detail != "400") {
			t.Errorf("issue du message refuse : %+v", i)
		}
	}
	h = lignesSignalement(t)
	if n := len(h); n != 4 || !slices.ContainsFunc(h, func(e historique.Entree) bool {
		return e.Qui == "alice@x.example" && e.Issue == historique.Echec && e.Code == ssReponse
	}) {
		t.Fatalf("historique apres un refus : %+v", h)
	}

	// Le service en panne (503) ou qui refuse le compte (403) : le
	// signalement s'arrete au premier message.
	for _, code := range []int{http.StatusServiceUnavailable, http.StatusForbidden, http.StatusOK} {
		f.regler(func(f *fauxSignalSpam) {
			f.recus, f.codes = nil, map[string]int{"un": code, "huit": code, "gagne": code}
		})
		r = a.SignalerMessages(cv.ID, []uint32{un, huit, gagne}, 3)
		if r.Code != ssReponse || len(r.Acceptes) != 0 || len(r.Issues) != 1 || len(f.signalements()) != 1 {
			t.Fatalf("reponse %d : %+v, %d demandes", code, r, len(f.signalements()))
		}
	}
	// Identifiants refuses en cours de route : un seul essai.
	f.regler(func(f *fauxSignalSpam) { f.recus, f.codes, f.refuse = nil, map[string]int{}, true })
	r = a.SignalerMessages(cv.ID, []uint32{un, huit, gagne}, 3)
	if r.Code != ssIdentifiants || len(r.Issues) != 1 || len(f.signalements()) != 1 {
		t.Fatalf("identifiants refuses : %+v, %d demandes", r, len(f.signalements()))
	}
	f.regler(func(f *fauxSignalSpam) { f.recus, f.refuse = nil, false })

	// Un message parti de la boite, un autre remplace par un message du
	// meme numero : ni l'un ni l'autre n'est envoye, et rien n'est note.
	avant := len(lignesSignalement(t))
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("INBOX")
		for i := range d.Contenu {
			if d.Contenu[i].UID == 8 {
				d.Contenu[i].Date, d.Contenu[i].Objet = d.Contenu[i].Date.Add(time.Hour), "autre message"
			}
		}
		for i, m := range d.Contenu {
			if m.UID == 1 {
				d.Contenu = append(d.Contenu[:i:i], d.Contenu[i+1:]...)
				break
			}
		}
	})
	r = a.SignalerMessages(cv.ID, []uint32{un, huit, gagne}, 3)
	if r.Code != "" || len(r.Acceptes) != 1 || r.Acceptes[0] != gagne || len(r.Issues) != 3 {
		t.Fatalf("messages qui ne sont plus les memes : %+v", r)
	}
	codes := map[uint32]string{}
	for _, i := range r.Issues {
		codes[i.UID] = i.Code
	}
	if codes[un] != "absent" || codes[huit] != "different" || codes[gagne] != "" {
		t.Fatalf("issues : %v", codes)
	}
	if s := f.signalements(); len(s) != 1 || strings.Contains(s[0].message, "autre message") {
		t.Fatalf("envoyes au service : %d", len(s))
	}
	if n := len(lignesSignalement(t)); n != avant+1 {
		t.Fatalf("%d lignes notees pour un seul message envoye", n-avant)
	}

	// Trop de messages a la fois : rien ne part.
	trop := make([]uint32, signalementsMax+1)
	for i := range trop {
		trop[i] = uint32(5000000 + i)
	}
	if r := a.SignalerMessages(cv.ID, trop, len(trop)); r.Code != ssTrop {
		t.Fatalf("trop de messages : %+v", r)
	}
	if ap, err := a.ApercuSignalement(cv.ID, trop); err != nil || ap.Nombre != len(trop) || len(ap.Lignes) != 0 {
		t.Fatalf("apercu de trop de messages : %+v %v", ap, err)
	}

	// Compte inconnu.
	if r := a.SignalerMessages("inconnu", []uint32{gagne}, 1); r.Code == "" || len(r.Issues) != 0 {
		t.Fatalf("compte inconnu : %+v", r)
	}
	if _, err := a.ApercuSignalement("inconnu", []uint32{gagne}); err == nil {
		t.Fatal("apercu d'un compte inconnu")
	}

	// Le journal de l'application : ni adresse, ni objet, ni mot de passe,
	// ni contenu.
	texte := journal.String()
	if !strings.Contains(texte, "signalement "+cv.ID+" : 2 acceptes sur 2") {
		t.Errorf("signalement absent du journal : %s", texte)
	}
	for _, interdit := range []string{"alice@x.example", "loterie@v.example", "Subject:", "gagne", "Signal & spam", mdpFree, "Bonjour,", base64.StdEncoding.EncodeToString([]byte("moi@free.example:"))[:12]} {
		if strings.Contains(texte, interdit) {
			t.Errorf("le journal cite %q", interdit)
		}
	}
	// L'historique sur le disque : ni objet ni contenu.
	if brut, err := store.Load(historique.Fichier); err != nil || bytes.Contains(brut, []byte("gagne")) || bytes.Contains(brut, []byte("Bonjour")) || bytes.Contains(brut, []byte("Signal & spam")) {
		t.Errorf("historique : objet, contenu ou mot de passe sur le disque (%v)", err)
	}
}

// Un seul signalement a la fois par compte ; l'arret de l'application
// l'interrompt.
func TestSignalerMessagesEnCours(t *testing.T) {
	registreAPart(t)
	o := boiteFree()
	a, _ := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterFree(t, a)
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	attendre()
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK {
		t.Fatalf("enregistrement : %+v", r)
	}
	un, huit := uidsParObjet(t, a, cv.ID, "un")[0], uidsParObjet(t, a, cv.ID, "huit")[0]
	porte := make(chan struct{})
	f.regler(func(f *fauxSignalSpam) { f.attente = porte })
	fini := make(chan ResultatSignalement, 1)
	go func() { fini <- a.SignalerMessages(cv.ID, []uint32{un, huit}, 2) }()
	select {
	case <-f.arrivee:
	case <-time.After(10 * time.Second):
		t.Fatal("le service ne recoit rien")
	}
	if r := a.SignalerMessages(cv.ID, []uint32{un}, 1); r.Code != "en_cours" {
		t.Fatalf("second signalement pendant le premier : %+v", r)
	}
	close(porte)
	select {
	case r := <-fini:
		if r.Code != "" || len(r.Acceptes) != 2 {
			t.Fatalf("premier signalement : %+v", r)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("le signalement ne se termine pas")
	}
	// Le compte est de nouveau libre.
	f.regler(func(f *fauxSignalSpam) { f.attente = nil })
	if r := a.SignalerMessages(cv.ID, []uint32{un}, 1); r.Code != "" || len(r.Acceptes) != 1 {
		t.Fatalf("signalement suivant : %+v", r)
	}
}

// Signaler lit la boite, donc marche pour une boite Outlook comme pour une
// boite IMAP en lecture seule (et pour Gmail : TestGmailSignalement). Un
// compte dont aucun message n'est connu ne signale rien.
func TestSignalerMessagesComptes(t *testing.T) {
	registreAPart(t)
	o := boiteOrange()
	a, _ := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterOrange(t, a)
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	attendre()
	if e := a.Etat(); len(e.Comptes) != 1 || !e.Comptes[0].LectureSeule {
		t.Fatalf("la boite de test devait etre en lecture seule : %+v", e.Comptes)
	}
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK {
		t.Fatalf("enregistrement : %+v", r)
	}
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
	if err != nil || len(idx.UIDs) == 0 {
		t.Fatalf("liste : %v %v", idx.UIDs, err)
	}
	o.OublierCommandes()
	r := a.SignalerMessages(cv.ID, idx.UIDs[:1], 1)
	if r.Code != "" || len(r.Acceptes) != 1 || len(f.signalements()) != 1 {
		t.Fatalf("signalement depuis une boite en lecture seule : %+v", r)
	}
	o.VerifierLectureSeule(t)
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures dans la boite : %q", o.Ecritures())
	}

	// Compte Gmail jamais synchronise : aucun message connu, rien ne part.
	if _, err := comptes.Modifier(func(r *comptes.Registre) error {
		r.Comptes = append(r.Comptes, comptes.Compte{ID: comptes.ID("moi@gmail.example"), Nom: "Gmail", Adresse: "moi@gmail.example", Mode: comptes.ModeMotDePasseApp})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	avant := len(f.signalements())
	if r := a.SignalerMessages(comptes.ID("moi@gmail.example"), []uint32{1}, 1); r.Code == "" || len(f.signalements()) != avant {
		t.Fatalf("signalement depuis Gmail : %+v", r)
	}
	if ap, err := a.ApercuSignalement(comptes.ID("moi@gmail.example"), []uint32{1}); err != nil || ap.Nombre != 0 || len(ap.Lignes) != 0 {
		t.Fatalf("apercu de signalement pour un compte Gmail vide : %+v %v", ap, err)
	}
	t.Cleanup(func() { a.fermerLecteur(comptes.ID("moi@gmail.example")) })
	if r := a.SignalerMessages("compte-inconnu", []uint32{1}, 1); r.Code != "autre" {
		t.Fatalf("signalement depuis un compte inconnu : %+v", r)
	}
	if _, err := a.ApercuSignalement("compte-inconnu", []uint32{1}); err == nil {
		t.Fatal("apercu de signalement pour un compte inconnu")
	}
}

func TestCodeSignalSpam(t *testing.T) {
	for _, x := range []struct {
		err          error
		code, detail string
	}{
		{signalspam.ErrIdentifiants, ssIdentifiants, ""},
		{signalspam.ErrSaisie, ssSaisie, ""},
		{signalspam.ErrTropGros, "trop_gros", ""},
		{&signalspam.ErreurReponse{Code: 503}, ssReponse, "503"},
		{context.Canceled, "annulee", ""},
		{context.DeadlineExceeded, "annulee", ""},
		{io.ErrUnexpectedEOF, "autre", ""},
	} {
		if code, detail := codeSignalSpam(x.err); code != x.code || detail != x.detail {
			t.Errorf("%v : %q %q", x.err, code, detail)
		}
	}
	for code, attendu := range map[int]bool{400: true, 413: true, 422: true, 401: false, 403: false, 404: false, 500: false, 503: false, 200: false, 302: false} {
		if reponseDuMessage(&signalspam.ErreurReponse{Code: code}) != attendu {
			t.Errorf("reponse %d propre au message : attendu %v", code, attendu)
		}
	}
	if reponseDuMessage(signalspam.ErrIdentifiants) || reponseDuMessage(nil) {
		t.Error("erreur prise pour une reponse propre au message")
	}
}
