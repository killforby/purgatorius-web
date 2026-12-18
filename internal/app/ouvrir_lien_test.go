package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// Visite d'un lien de desinscription a la place de la personne, de bout en
// bout : seuls les liens https acceptables sont proposes, l'adresse visitee
// est celle que l'application a lue (jamais une adresse venue du front), et
// le resultat montre ce que le site a repondu, en texte seul.
func TestOuvrirLienMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	jour := func(j int) time.Time { return time.Date(2024, 5, j, 8, 0, 0, 0, time.UTC) }
	lettre := func(uid uint32, nom, lien string) imaptest.Message {
		return imaptest.Message{UID: uid, Taille: 100, Date: jour(int(uid)), De: nom + " <lettre@" + nom + ".example>", Objet: "lettre " + nom, Desabonnement: "<" + lien + ">"}
	}
	o := &imaptest.Outlook{
		Adresse: "liens@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 81, Contenu: []imaptest.Message{
				lettre(1, "films", "https://films.example/desinscription-abc.htm"),
				lettre(2, "vieux", "http://vieux.example/u"),
				lettre(3, "port", "https://port.example:8443/u"),
				{UID: 4, Taille: 100, Date: jour(4), De: "veepee <lettre@veepee.example>", Objet: "lettre veepee", Desabonnement: "<https://clic.veepee.example/u>", UnClic: true},
				lettre(5, "panne", "https://panne.example/u"),
				lettre(6, "redir", "https://redir.example/u"),
				lettre(7, "muet", "https://muet.example/u"),
				lettre(8, "lent", "https://lent.example/u"),
				lettre(9, "image", "https://image.example/u"),
				lettre(10, "brut", "https://brut.example/u"),
				lettre(11, "long", "https://long.example/u"),
				lettre(12, "interne", "https://interne.example/u"),
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 82},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 83},
		},
	}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 8)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			finSynchro <- x
		}
	}
	// Aucun site n'est joint : les visites sont notees, les pages dictees.
	var mu sync.Mutex
	var visites, demandes []string
	lentPret := false
	a.demanderDesinscription = func(_ context.Context, lien string) error {
		mu.Lock()
		demandes = append(demandes, lien)
		mu.Unlock()
		return nil
	}
	a.ouvrirLien = func(_ context.Context, lien string) (desinscription.Page, error) {
		mu.Lock()
		visites = append(visites, lien)
		pret := lentPret
		mu.Unlock()
		html := func(hote, corps string) (desinscription.Page, error) {
			return desinscription.Page{Hote: hote, Type: "text/html; charset=utf-8", Corps: []byte(corps)}, nil
		}
		switch {
		case strings.Contains(lien, "films.example"):
			return html("www.films.example", `<html><head><title>D&eacute;sinscription confirm&eacute;e</title><script>suivre()</script></head><body><nav>Accueil Films S&eacute;ries</nav><p>Vous ne recevrez plus la lettre <b>hebdomadaire</b>.</p><img src="https://pisteur.example/p.gif"></body></html>`)
		case strings.Contains(lien, "panne.example"):
			return desinscription.Page{}, &desinscription.ErrRefus{Statut: 500}
		case strings.Contains(lien, "redir.example"):
			return desinscription.Page{}, desinscription.ErrRedirection
		case strings.Contains(lien, "interne.example"):
			return desinscription.Page{}, desinscription.ErrAdresse
		case strings.Contains(lien, "muet.example"):
			return html("muet.example", `<html><head><script src="/app.js"></script></head><body><div id="root"></div><noscript>Activez JavaScript</noscript></body></html>`)
		case strings.Contains(lien, "lent.example"):
			if !pret {
				return desinscription.Page{}, errors.New("dial tcp: i/o timeout")
			}
			return html("lent.example", "<p>C'est fait.</p>")
		case strings.Contains(lien, "image.example"):
			return desinscription.Page{Hote: "image.example", Type: "image/png", Corps: []byte("\x89PNG\r\n\x1a\n<p>pas du texte</p>")}, nil
		case strings.Contains(lien, "brut.example"):
			return desinscription.Page{Hote: "brut.example", Corps: []byte("Adresse retiree de la liste.\n")}, nil
		case strings.Contains(lien, "long.example"):
			return desinscription.Page{Hote: "long.example", Type: "text/html", Corps: []byte("<p>" + strings.Repeat("mot ", 1000) + "</p>")}, nil
		}
		return desinscription.Page{}, errors.New("site inattendu")
	}
	a.DemarrerConnexionMicrosoft("liens@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Liens", Adresse: "liens@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	supprime := false
	t.Cleanup(func() {
		if !supprime {
			_ = a.SupprimerCompte(cv.ID)
		}
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-finSynchro:
		if x.Code != "" || x.Lus != 12 {
			t.Fatalf("synchro : %+v", x)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro ne se termine pas")
	}
	for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatal("la synchro terminee reste en cours")
		}
	}
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
	if err != nil || len(idx.UIDs) != 12 {
		t.Fatalf("liste : %d messages, %v", len(idx.UIDs), err)
	}
	tous := idx.UIDs
	adresse := func(nom string) string { return "lettre@" + nom + ".example" }
	vues := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(visites)
	}

	// 1. Preparation : quels liens l'application peut visiter.
	p := a.PreparerDesinscriptionOutlook(cv.ID, tous)
	if !p.OK || len(p.Lignes) != 12 {
		t.Fatalf("preparation : %+v", p)
	}
	par := map[string]LigneDesinscription{}
	for _, l := range p.Lignes {
		par[l.Expediteur] = l
	}
	if l := par[adresse("films")]; l.Methode != "lien" || !l.Ouvrable || l.Lien != "https://films.example/desinscription-abc.htm" || l.Cible != "films.example" {
		t.Fatalf("lien https : %+v", l)
	}
	// Un lien http ou vers un autre port se montre, mais ne se visite pas d'ici.
	if l := par[adresse("vieux")]; l.Methode != "lien" || l.Ouvrable || l.Lien != "http://vieux.example/u" {
		t.Fatalf("lien http : %+v", l)
	}
	if l := par[adresse("port")]; l.Methode != "lien" || l.Ouvrable || l.Lien == "" {
		t.Fatalf("lien vers un autre port : %+v", l)
	}
	if l := par[adresse("veepee")]; l.Methode != "clic" || l.Ouvrable || l.Lien != "" {
		t.Fatalf("demande en un clic : %+v", l)
	}
	if len(vues()) != 0 {
		t.Fatalf("visite des la preparation : %q", vues())
	}

	// 2. Visite : l'adresse lue par l'application, le texte de la page.
	r := a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("films"))
	want := ResultatOuverture{Expediteur: adresse("films"), OK: true, Site: "www.films.example", Texte: "Désinscription confirmée\n\nVous ne recevrez plus la lettre hebdomadaire."}
	if r != want {
		t.Fatalf("visite :\n%+v\nattendu :\n%+v", r, want)
	}
	if v := vues(); !slices.Equal(v, []string{"https://films.example/desinscription-abc.htm"}) {
		t.Fatalf("adresse visitee : %q", v)
	}
	// Un lien visite ne sert qu'une fois.
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("films")); r.OK || r.Code != "inconnu" || len(vues()) != 1 {
		t.Fatalf("lien revisite : %+v, visites %q", r, vues())
	}
	// Ce qui n'est pas un lien prepare ne se visite pas : lien http, autre
	// port, demande en un clic, expediteur ou compte inconnu, adresse passee
	// a la place d'un expediteur.
	for _, qui := range []string{adresse("vieux"), adresse("port"), adresse("veepee"), "inconnu@nulle-part.example", "https://films.example/desinscription-abc.htm", ""} {
		if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, qui); r.OK || r.Code != "inconnu" {
			t.Fatalf("visite pour %q : %+v", qui, r)
		}
	}
	if r = a.OuvrirLienDesinscriptionOutlook("inconnu", adresse("panne")); r.OK || r.Code != "inconnu" {
		t.Fatalf("visite pour un compte inconnu : %+v", r)
	}
	if len(vues()) != 1 {
		t.Fatalf("visites inattendues : %q", vues())
	}
	// Et un lien a visiter n'est pas une demande en un clic.
	if res := a.SeDesinscrireOutlook(cv.ID, []string{adresse("panne")}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != 0 {
		t.Fatalf("demande en un clic vers un simple lien : %+v, demandes %q", res, demandes)
	}

	// 3. Issues.
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("panne")); r.OK || r.Code != "refus" || r.Detail != "500" || r.Texte != "" {
		t.Fatalf("erreur du site : %+v", r)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("redir")); r.OK || r.Code != "redirection" {
		t.Fatalf("redirection refusee : %+v", r)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("interne")); r.OK || r.Code != "adresse" {
		t.Fatalf("adresse refusee : %+v", r)
	}
	// Apres une reponse du site, quelle qu'elle soit, le lien est consomme.
	for _, nom := range []string{"panne", "redir", "interne"} {
		if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse(nom)); r.Code != "inconnu" {
			t.Fatalf("lien %s reste disponible : %+v", nom, r)
		}
	}
	// Site injoignable : rien n'a ete fait, le lien reste a essayer.
	avant := len(vues())
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("lent")); r.OK || r.Code != "reseau" {
		t.Fatalf("site injoignable : %+v", r)
	}
	mu.Lock()
	lentPret = true
	mu.Unlock()
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("lent")); !r.OK || r.Texte != "C'est fait." || r.Site != "lent.example" {
		t.Fatalf("nouvel essai : %+v", r)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("lent")); r.Code != "inconnu" || len(vues()) != avant+2 {
		t.Fatalf("lien revisite apres succes : %+v, %d visites", r, len(vues())-avant)
	}
	// Page sans texte lisible (elle ne s'affiche qu'avec un navigateur),
	// contenu qui n'est pas du texte, type non annonce.
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("muet")); !r.OK || r.Texte != "" || r.Tronque || r.Site != "muet.example" {
		t.Fatalf("page sans texte : %+v", r)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("image")); !r.OK || r.Texte != "" {
		t.Fatalf("image : %+v", r)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("brut")); !r.OK || r.Texte != "Adresse retiree de la liste." {
		t.Fatalf("texte sans type annonce : %+v", r)
	}
	// Longue page : le debut seulement, et c'est dit.
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("long")); !r.OK || !r.Tronque || utf8.RuneCountInString(r.Texte) > extraitPage || utf8.RuneCountInString(r.Texte) < extraitPage-10 {
		t.Fatalf("longue page : %d caracteres, tronque %v", utf8.RuneCountInString(r.Texte), r.Tronque)
	}

	// 4. Une nouvelle preparation remplace les liens de la precedente, meme
	// quand elle echoue ou ne trouve aucun expediteur.
	seul := func(nom string) []uint32 {
		t.Helper()
		lignes, err := a.LignesListe(cv.ID, tous)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lignes {
			if l.Objet == "lettre "+nom {
				return []uint32{l.UID}
			}
		}
		t.Fatalf("lettre %s introuvable", nom)
		return nil
	}
	avant = len(vues())
	if p = a.PreparerDesinscriptionOutlook(cv.ID, tous); !p.OK {
		t.Fatalf("deuxieme preparation : %+v", p)
	}
	if p = a.PreparerDesinscriptionOutlook(cv.ID, seul("vieux")); !p.OK || len(p.Lignes) != 1 {
		t.Fatalf("preparation d'un seul expediteur : %+v", p)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("films")); r.Code != "inconnu" {
		t.Fatalf("lien d'une preparation remplacee : %+v", r)
	}
	if p = a.PreparerDesinscriptionOutlook(cv.ID, tous); !p.OK {
		t.Fatalf("troisieme preparation : %+v", p)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 50 })
	if p = a.PreparerDesinscriptionOutlook(cv.ID, tous); p.OK {
		t.Fatalf("preparation sous limite : %+v", p)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("films")); r.Code != "inconnu" || len(vues()) != avant {
		t.Fatalf("lien d'avant une preparation en echec : %+v", r)
	}

	// 5. Le compte part : ses liens aussi.
	if p = a.PreparerDesinscriptionOutlook(cv.ID, tous); !p.OK {
		t.Fatalf("derniere preparation : %+v", p)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	supprime = true
	a.mu.Lock()
	restes := len(a.liensAOuvrir)
	a.mu.Unlock()
	if restes != 0 {
		t.Fatalf("%d comptes gardent des liens apres suppression", restes)
	}
	if r = a.OuvrirLienDesinscriptionOutlook(cv.ID, adresse("films")); r.Code != "inconnu" || len(vues()) != avant {
		t.Fatalf("visite pour un compte supprime : %+v", r)
	}
}

// Le texte montre d'une page depend du type de contenu que le site annonce,
// et de son jeu de caracteres.
func TestTexteDeLaPage(t *testing.T) {
	for _, c := range []struct {
		nom, genre, corps, want string
	}{
		{"html", "text/html; charset=utf-8", "<title>Fait</title><p>Au revoir.</p>", "Fait\n\nAu revoir."},
		{"html, majuscules", "Text/HTML", "<p>Au revoir.</p>", "Au revoir."},
		{"xhtml", "application/xhtml+xml", "<p>Au revoir.</p>", "Au revoir."},
		{"texte", "text/plain", "Au <b>revoir</b>.", "Au <b>revoir</b>."},
		{"jeu de caracteres du site", "text/html; charset=iso-8859-15", "<p>5 \xa4</p>", "5 €"},
		{"jeu de caracteres du site, texte", "text/plain; charset=ISO-8859-15", "5 \xa4", "5 €"},
		{"image", "image/png", "<p>pas du texte</p>", ""},
		{"document", "application/pdf", "%PDF-1.7 texte", ""},
		{"json", "application/json", `{"ok":true}`, ""},
		{"type absent, page", "", "<!doctype html><html><body><p>Au revoir.</p></body></html>", "Au revoir."},
		{"type absent, texte", "", "Au revoir.", "Au revoir."},
		{"type absent, image", "", "\x89PNG\r\n\x1a\n....", ""},
		{"type illisible", ";;;", "Au revoir.", "Au revoir."},
	} {
		if got, _ := texteDeLaPage(desinscription.Page{Type: c.genre, Corps: []byte(c.corps)}); got != c.want {
			t.Errorf("%s : %q, attendu %q", c.nom, got, c.want)
		}
	}
}
