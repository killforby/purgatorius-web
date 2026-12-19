package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// L'ecran « Newsletters » d'une boite Outlook, de bout en bout : les plus
// gros expediteurs, l'analyse (lecture seule, rien de garde pour agir), puis
// la desinscription et la visite d'un lien par expediteur, avec relecture du
// message au moment d'agir, et le suivi des demandes.
func TestLettresMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	jour := func(j int) time.Time { return time.Date(2024, 5, j, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "lettres@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 71, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: jour(1), De: "Veepee <lettre@veepee.example>", Objet: "vente 1", Desabonnement: "<https://ancien.veepee.example/u?id=1>", UnClic: true},
				{UID: 2, Taille: 2000, Date: jour(9), De: "Veepee <lettre@veepee.example>", Objet: "vente 2", Desabonnement: "<https://clic.veepee.example/u?id=2>", UnClic: true},
				{UID: 3, Taille: 3000, Date: jour(5), De: "Veepee <lettre@veepee.example>", Objet: "vente 3", Desabonnement: "<https://ancien.veepee.example/u?id=3>", UnClic: true},
				{UID: 4, Taille: 400, Date: jour(2), De: "Films <lettre@films.example>", Objet: "sorties 1", Desabonnement: "<https://films.example/stop-1.htm>"},
				{UID: 5, Taille: 500, Date: jour(6), De: "Films <lettre@films.example>", Objet: "sorties 2", Desabonnement: "<https://films.example/stop-2.htm>"},
				{UID: 6, Taille: 60, Date: jour(3), De: "Club <club@asso.example>", Objet: "bulletin", Desabonnement: "<mailto:quitter@asso.example>"},
				{UID: 7, Taille: 70, Date: jour(4), De: "Julien <julien@gmail.example>", Objet: "dimanche"},
				{UID: 8, Taille: 80, Date: jour(7), De: "Julien <julien@gmail.example>", Objet: "lundi"},
				// Messages que le compte s'est envoyes : pas un expediteur a quitter.
				{UID: 9, Taille: 90, Date: jour(8), De: "Moi <LETTRES@hotmail.example>", Objet: "note 1"},
				{UID: 10, Taille: 90, Date: jour(8), De: "Moi <lettres@hotmail.example>", Objet: "note 2"},
				{UID: 11, Taille: 90, Date: jour(8), De: "Moi <lettres@hotmail.example>", Objet: "note 3"},
				{UID: 12, Taille: 90, Date: jour(8), De: "Moi <lettres@hotmail.example>", Objet: "note 4"},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 72, Contenu: []imaptest.Message{
				{UID: 1, Taille: 9, Date: jour(2), De: "loto@spam.example", Objet: "gagnant 1"},
				{UID: 2, Taille: 9, Date: jour(3), De: "loto@spam.example", Objet: "gagnant 2"},
				{UID: 3, Taille: 9, Date: jour(4), De: "loto@spam.example", Objet: "gagnant 3"},
				{UID: 4, Taille: 9, Date: jour(5), De: "loto@spam.example", Objet: "gagnant 4"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 73, Contenu: []imaptest.Message{
				{UID: 1, Taille: 5, Date: jour(4), De: "lettres@hotmail.example", A: "julien@gmail.example", Objet: "re dimanche"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 74},
		},
	}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 8)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			finSynchro <- x
		}
	}
	var mu sync.Mutex
	var demandes, visites []string
	a.demanderDesinscription = func(_ context.Context, lien string) error {
		mu.Lock()
		demandes = append(demandes, lien)
		mu.Unlock()
		return nil
	}
	a.ouvrirLien = func(_ context.Context, lien string) (desinscription.Page, error) {
		mu.Lock()
		visites = append(visites, lien)
		mu.Unlock()
		return desinscription.Page{Hote: "films.example", Type: "text/html", Corps: []byte("<p>Vous ne recevrez plus nos sorties.</p>")}, nil
	}
	a.DemarrerConnexionMicrosoft("lettres@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Lettres", Adresse: "lettres@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	synchroniser := func() {
		t.Helper()
		if err := a.LancerSynchro(cv.ID); err != nil {
			t.Fatal(err)
		}
		select {
		case x := <-finSynchro:
			if x.Code != "" {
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
	}
	synchroniser()
	recent := func(unix int64) bool { return unix > 0 && time.Since(time.Unix(unix, 0)) < time.Minute }

	// 1. Avant toute analyse : les plus gros expediteurs, sans leur offre.
	// Ni l'adresse du compte ni l'expediteur du courrier indesirable.
	e, err := a.LettresOutlook(cv.ID)
	if err != nil || e.AnalyseLe != 0 || e.Lot != expediteursMax {
		t.Fatalf("lettres : %+v %v", e, err)
	}
	var ordre []string
	for _, l := range e.Lignes {
		ordre = append(ordre, fmt.Sprintf("%s:%d:%s", l.Adresse, l.Messages, l.Methode))
	}
	if want := []string{"lettre@veepee.example:3:", "julien@gmail.example:2:", "lettre@films.example:2:", "club@asso.example:1:"}; !slices.Equal(ordre, want) {
		t.Fatalf("expediteurs : %v", ordre)
	}

	// 2. Analyse : lecture seule, un message par expediteur (le plus
	// recent), et rien n'est garde pour agir.
	o.OublierCommandes()
	an := a.AnalyserLettresOutlook(cv.ID)
	if !an.OK || an.Lus != 4 {
		t.Fatalf("analyse : %+v", an)
	}
	o.VerifierLectureSeule(t)
	if n := strings.Count(strings.Join(o.Commandes(), "|"), "LIST-UNSUBSCRIBE-POST"); n != 4 {
		t.Fatalf("%d lectures d'en-tetes pour 4 expediteurs : %q", n, o.Commandes())
	}
	a.mu.Lock()
	gardees := len(a.desinscriptions[cv.ID]) + len(a.liensAOuvrir[cv.ID])
	a.mu.Unlock()
	if gardees != 0 || len(demandes) != 0 || len(visites) != 0 {
		t.Fatalf("l'analyse garde %d adresses, a envoye %q, visite %q", gardees, demandes, visites)
	}
	if res := a.SeDesinscrireOutlook(cv.ID, []string{"lettre@veepee.example"}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != 0 {
		t.Fatalf("demande juste apres l'analyse, sans relecture : %+v", res)
	}
	// L'analyse ne defait pas non plus ce qu'une fenetre d'actions vient de
	// preparer.
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
	if err != nil {
		t.Fatal(err)
	}
	if p := a.PreparerDesinscriptionOutlook(cv.ID, idx.UIDs); !p.OK {
		t.Fatalf("preparation depuis la liste : %+v", p)
	}
	if an = a.AnalyserLettresOutlook(cv.ID); !an.OK {
		t.Fatalf("seconde analyse : %+v", an)
	}
	a.mu.Lock()
	gardees = len(a.desinscriptions[cv.ID]) + len(a.liensAOuvrir[cv.ID])
	a.mu.Unlock()
	if gardees != 2 {
		t.Fatalf("apres une analyse, %d adresses preparees par la fenetre d'actions, attendu 2", gardees)
	}
	a.oublierDesinscriptions(cv.ID)
	o.OublierCommandes()
	if e, err = a.LettresOutlook(cv.ID); err != nil || !recent(e.AnalyseLe) {
		t.Fatalf("lettres apres analyse : %+v %v", e, err)
	}
	par := map[string]int{}
	for i, l := range e.Lignes {
		par[l.Adresse] = i
		if !recent(l.LuLe) || l.DemandeLe != 0 || l.Bloque {
			t.Fatalf("ligne : %+v", l)
		}
	}
	ligne := func(adresse string) string {
		l := e.Lignes[par[adresse]]
		return fmt.Sprintf("%s|%s|%v|%s", l.Methode, l.Cible, l.Ouvrable, l.Nom)
	}
	for adresse, want := range map[string]string{
		"lettre@veepee.example": "clic|clic.veepee.example|false|Veepee",
		"lettre@films.example":  "lien|films.example|true|Films",
		"club@asso.example":     "mail|quitter@asso.example|false|Club",
		"julien@gmail.example":  "aucune||false|Julien",
	} {
		if got := ligne(adresse); got != want {
			t.Errorf("%s : %s, attendu %s", adresse, got, want)
		}
	}

	// 3. Desinscription par expediteur : le message est relu, la demande
	// part pour ceux qui la proposent, une seule fois par expediteur.
	o.OublierCommandes()
	res := a.SeDesinscrireLettresOutlook(cv.ID, []string{" Lettre@Veepee.example", "lettre@films.example", "club@asso.example", "inconnu@nulle-part.example", "lettre@veepee.example", ""})
	var issues []string
	for _, r := range res {
		issues = append(issues, fmt.Sprintf("%s:%v:%s", r.Expediteur, r.OK, r.Code))
	}
	if want := []string{"lettre@veepee.example:true:", "lettre@films.example:false:change", "club@asso.example:false:change", "inconnu@nulle-part.example:false:change"}; !slices.Equal(issues, want) {
		t.Fatalf("issues : %v", issues)
	}
	if !slices.Equal(demandes, []string{"https://clic.veepee.example/u?id=2"}) {
		t.Fatalf("demandes envoyees : %q", demandes)
	}
	o.VerifierLectureSeule(t)
	if e, err = a.LettresOutlook(cv.ID); err != nil {
		t.Fatal(err)
	}
	if l := e.Lignes[par["lettre@veepee.example"]]; !recent(l.DemandeLe) || l.Moyen != "clic" || l.Depuis != 0 {
		t.Fatalf("suivi de la demande : %+v", l)
	}
	if l := e.Lignes[par["lettre@films.example"]]; l.DemandeLe != 0 {
		t.Fatalf("suivi d'un expediteur sans demande : %+v", l)
	}

	// 4. Visite du lien par expediteur.
	r := a.OuvrirLienLettreOutlook(cv.ID, " Lettre@Films.example ")
	if !r.OK || r.Expediteur != "lettre@films.example" || r.Texte != "Vous ne recevrez plus nos sorties." || r.Site != "films.example" {
		t.Fatalf("visite : %+v", r)
	}
	if !slices.Equal(visites, []string{"https://films.example/stop-2.htm"}) {
		t.Fatalf("lien visite : %q", visites)
	}
	// Pas de lien a visiter pour qui propose autre chose.
	for _, qui := range []string{"lettre@veepee.example", "club@asso.example", "julien@gmail.example", "inconnu@nulle-part.example"} {
		if r = a.OuvrirLienLettreOutlook(cv.ID, qui); r.OK || r.Code != "change" {
			t.Fatalf("visite pour %s : %+v", qui, r)
		}
	}
	if len(visites) != 1 || len(demandes) != 1 {
		t.Fatalf("visites %q, demandes %q", visites, demandes)
	}
	if e, err = a.LettresOutlook(cv.ID); err != nil {
		t.Fatal(err)
	}
	if l := e.Lignes[par["lettre@films.example"]]; !recent(l.DemandeLe) || l.Moyen != "lien" {
		t.Fatalf("suivi de la visite : %+v", l)
	}

	// 5. Il continue d'ecrire apres la demande : c'est compte. Bloque : dit.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossiers[0].Contenu = append(o.Dossiers[0].Contenu, imaptest.Message{UID: 20, Taille: 10, Date: time.Now().Add(time.Minute), De: "Veepee <lettre@veepee.example>", Objet: "vente 4", Desabonnement: "<https://clic.veepee.example/u?id=4>", UnClic: true})
	})
	synchroniser()
	if _, err := a.BloquerExpediteursOutlook(cv.ID, []string{"lettre@films.example"}); err != nil {
		t.Fatal(err)
	}
	if e, err = a.LettresOutlook(cv.ID); err != nil {
		t.Fatal(err)
	}
	if l := e.Lignes[par["lettre@veepee.example"]]; l.Messages != 4 || l.Depuis != 1 || l.Bloque {
		t.Fatalf("apres un nouveau message : %+v", l)
	}
	if l := e.Lignes[par["lettre@films.example"]]; !l.Bloque {
		t.Fatalf("expediteur bloque : %+v", l)
	}

	// 6. La boite ne se lit pas : rien n'est envoye ni visite, l'analyse
	// garde sa date.
	avant := e.AnalyseLe
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 50 })
	res = a.SeDesinscrireLettresOutlook(cv.ID, []string{"lettre@veepee.example", "lettre@films.example", " LETTRE@veepee.example"})
	if len(res) != 2 || res[0].Code != "lecture" || res[0].Detail != erreurMSLimite || res[1].Code != "lecture" || len(demandes) != 1 {
		t.Fatalf("boite illisible : %+v", res)
	}
	if r = a.OuvrirLienLettreOutlook(cv.ID, "lettre@films.example"); r.OK || r.Code != "lecture" || r.Detail != erreurMSLimite || len(visites) != 1 {
		t.Fatalf("visite, boite illisible : %+v", r)
	}
	if an = a.AnalyserLettresOutlook(cv.ID); an.OK || an.Code != erreurMSLimite {
		t.Fatalf("analyse, boite illisible : %+v", an)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })
	if e, err = a.LettresOutlook(cv.ID); err != nil || e.AnalyseLe != avant {
		t.Fatalf("date de l'analyse apres un echec : %d, avant %d (%v)", e.AnalyseLe, avant, err)
	}
}

// Par appel, expediteursMax expediteurs au plus : l'ecran traite les suivants
// dans un autre appel.
func TestLettresParLot(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	var msgs []imaptest.Message
	var tous []string
	for i := 1; i <= expediteursMax+3; i++ {
		de := fmt.Sprintf("lettre@site%02d.example", i)
		tous = append(tous, de)
		msgs = append(msgs, imaptest.Message{UID: uint32(i), Taille: 10, Date: time.Date(2024, 5, 1, 8, i, 0, 0, time.UTC), De: de, Objet: fmt.Sprintf("lettre %02d", i),
			Desabonnement: fmt.Sprintf("<https://site%02d.example/u>", i), UnClic: true})
	}
	o := &imaptest.Outlook{Adresse: "lots@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{{Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 75, Contenu: msgs}}}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fin <- x
		}
	}
	var mu sync.Mutex
	envoyees := 0
	a.demanderDesinscription = func(context.Context, string) error {
		mu.Lock()
		envoyees++
		mu.Unlock()
		return nil
	}
	a.DemarrerConnexionMicrosoft("lots@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Lots", Adresse: "lots@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fin:
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro ne se termine pas")
	}
	for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatal("la synchro terminee reste en cours")
		}
	}
	// L'analyse lit tous les expediteurs en une fois.
	if an := a.AnalyserLettresOutlook(cv.ID); !an.OK || an.Lus != expediteursMax+3 {
		t.Fatalf("analyse : %+v", an)
	}
	o.OublierCommandes()
	res := a.SeDesinscrireLettresOutlook(cv.ID, tous)
	if len(res) != expediteursMax || envoyees != expediteursMax || res[0].Expediteur != tous[0] || res[expediteursMax-1].Expediteur != tous[expediteursMax-1] {
		t.Fatalf("%d issues, %d demandes, attendu %d", len(res), envoyees, expediteursMax)
	}
	// Seuls les messages du lot sont relus.
	if n := strings.Count(strings.Join(o.Commandes(), "|"), "LIST-UNSUBSCRIBE-POST"); n != expediteursMax {
		t.Fatalf("%d lectures d'en-tetes pour un lot de %d", n, expediteursMax)
	}
	if res = a.SeDesinscrireLettresOutlook(cv.ID, tous[expediteursMax:]); len(res) != 3 || envoyees != expediteursMax+3 {
		t.Fatalf("lot suivant : %d issues, %d demandes", len(res), envoyees)
	}
}

// Un compte Gmail n'a pas d'ecran « Newsletters ».
func TestLettresGmailBoiteVide(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	sorties := 0
	a.demanderDesinscription = func(context.Context, string) error { sorties++; return nil }
	a.ouvrirLien = func(context.Context, string) (desinscription.Page, error) {
		sorties++
		return desinscription.Page{}, nil
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "lettres-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	// Le suivi des lettres est ouvert a Gmail. Boite vide ici : aucun
	// expediteur, et un expediteur inconnu ne declenche rien.
	if e, err := a.LettresOutlook(cv.ID); err != nil || len(e.Lignes) != 0 {
		t.Fatalf("lettres d'un compte Gmail vide : %+v %v", e, err)
	}
	if an := a.AnalyserLettresOutlook(cv.ID); !an.OK || an.Lus != 0 {
		t.Fatalf("analyse d'un compte Gmail vide : %+v", an)
	}
	if res := a.SeDesinscrireLettresOutlook(cv.ID, []string{"x@y.example"}); len(res) != 1 || res[0].OK || res[0].Code != "change" {
		t.Fatalf("desinscription sur un compte Gmail vide : %+v", res)
	}
	if r := a.OuvrirLienLettreOutlook(cv.ID, "x@y.example"); r.OK || r.Code != "change" {
		t.Fatalf("visite sur un compte Gmail vide : %+v", r)
	}
	if sorties != 0 {
		t.Fatalf("%d demandes ou visites pour un compte Gmail", sorties)
	}
}
