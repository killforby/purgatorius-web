package app

import (
	"context"
	"errors"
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
	"github.com/louis49/purgatorius/internal/synchro"
)

// Actions sur des messages choisis d'un compte Microsoft, de bout en bout :
// deplacement au courrier indesirable (apercu, confirmation, evenements,
// synchro de rattrapage), puis desinscription (lecture seule des en-tetes,
// demandes « en un clic » preparees cote application, issues).
func TestActionsMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	jour := func(j int) time.Time { return time.Date(2024, 5, j, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "actions@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 61, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: jour(1), De: "Veepee <lettre@veepee.example>", Objet: "vente un", Desabonnement: "<https://ancien.veepee.example/u?id=1>", UnClic: true},
				{UID: 2, Taille: 2000, Date: jour(9), De: "Veepee <lettre@veepee.example>", Objet: "vente deux", Desabonnement: "<mailto:stop@veepee.example>, <https://clic.veepee.example/u?id=2>", UnClic: true},
				{UID: 3, Taille: 300, Date: jour(3), De: "Shein <info@shein.example>", Objet: "promo", Desabonnement: "<https://shein.example/preferences?u=3>"},
				{UID: 4, Taille: 40, Date: jour(4), De: "Club <club@asso.example>", Objet: "bulletin", Desabonnement: "<mailto:quitter@asso.example?subject=stop>"},
				{UID: 5, Taille: 50, Date: jour(5), De: "Julien <julien@gmail.example>", Objet: "dimanche"},
				{UID: 6, Taille: 60, Date: jour(6), De: "Redir <lettre@redir.example>", Objet: "redirige", Desabonnement: "<https://redir.example/u>", UnClic: true},
				{UID: 7, Taille: 70, Date: jour(7), De: "Panne <lettre@panne.example>", Objet: "en panne", Desabonnement: "<https://panne.example/u>", UnClic: true},
				{UID: 8, Taille: 80, Date: jour(8), De: "Interne <lettre@interne.example>", Objet: "nom piege", Desabonnement: "<https://interne.example/u>", UnClic: true},
				{UID: 9, Taille: 90, Date: jour(8), De: "Local <lettre@local.example>", Objet: "reseau local", Desabonnement: "<https://192.168.1.1/u>", UnClic: true},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 62, Contenu: []imaptest.Message{
				{UID: 1, Taille: 9, Date: jour(2), De: "loto@spam.example", Objet: "gagnant"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 63, Contenu: []imaptest.Message{
				{UID: 1, Taille: 5, Date: jour(4), De: "actions@hotmail.example", A: "julien@gmail.example", Objet: "re dimanche"},
			}},
			{Nom: "Outbox", Attributs: `\HasNoChildren`, UIDValidity: 64, Contenu: []imaptest.Message{
				{UID: 1, Taille: 7, Date: jour(5), De: "actions@hotmail.example", Objet: "en attente"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 65},
		},
	}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 8)
	finEcriture := make(chan FinCorbeille, 8)
	var muEtapes sync.Mutex
	var etapes, actionsVues []string
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case FinCorbeille:
			finEcriture <- x
		case ProgressionCorbeille:
			muEtapes.Lock()
			if n := len(etapes); n == 0 || etapes[n-1] != x.Etape {
				etapes = append(etapes, x.Etape)
			}
			if !slices.Contains(actionsVues, x.Action) {
				actionsVues = append(actionsVues, x.Action)
			}
			muEtapes.Unlock()
		}
	}
	// Aucun site n'est joint : les demandes sont notees, leur issue dictee.
	var muDemandes sync.Mutex
	var demandes []string
	a.demanderDesinscription = func(_ context.Context, lien string) error {
		muDemandes.Lock()
		demandes = append(demandes, lien)
		muDemandes.Unlock()
		switch {
		case strings.Contains(lien, "redir.example"):
			return desinscription.ErrRedirection
		case strings.Contains(lien, "panne.example"):
			return &desinscription.ErrRefus{Statut: 500}
		case strings.Contains(lien, "interne.example"):
			return desinscription.ErrAdresse // un nom qui designe en fait le reseau local
		case strings.Contains(lien, "injoignable"):
			return errors.New("dial tcp: i/o timeout")
		}
		return nil
	}
	a.DemarrerConnexionMicrosoft("actions@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Actions", Adresse: "actions@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	supprime := false
	t.Cleanup(func() {
		if !supprime {
			if err := a.SupprimerCompte(cv.ID); err != nil {
				t.Errorf("suppression du compte : %v", err)
			}
		}
	})
	synchroFinie := func() FinSynchro {
		t.Helper()
		select {
		case x := <-finSynchro:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
			return FinSynchro{}
		}
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := synchroFinie(); x.Code != "" || x.Lus != 12 {
		t.Fatalf("synchro : %+v", x)
	}
	uid := func(objet string) uint32 {
		t.Helper()
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
		if err != nil {
			t.Fatal(err)
		}
		lignes, err := a.LignesListe(cv.ID, idx.UIDs)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lignes {
			if l.Objet == objet {
				return l.UID
			}
		}
		t.Fatalf("message %q introuvable", objet)
		return 0
	}
	parDossier := func() map[string]int {
		t.Helper()
		n, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre"})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, x := range n.Noeuds {
			out[x.Cle] = x.Nombre
		}
		return out
	}

	// 1. Courrier indesirable : apercu sans contacter le serveur.
	choisis := []uint32{uid("promo"), uid("dimanche"), uid("gagnant"), uid("en attente"), uid("re dimanche")}
	o.OublierCommandes()
	ap, err := a.ApercuIndesirablesOutlook(cv.ID, choisis)
	if err != nil || ap != (ApercuIndesirables{Nombre: 3, Taille: 355, Deja: 1, Fixes: 1}) {
		t.Fatalf("apercu : %+v %v", ap, err)
	}
	if len(o.Commandes()) != 0 {
		t.Fatalf("l'apercu a contacte le serveur : %q", o.Commandes())
	}
	// Sans le nombre confirme, ou avec un nombre qui ne correspond pas : rien.
	if r := a.MettreEnIndesirablesOutlook(cv.ID, choisis, 0); r.Code != "ecart" {
		t.Fatalf("sans confirmation : %+v", r)
	}
	if r := a.MettreEnIndesirablesOutlook(cv.ID, choisis, 5); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("nombre different : %+v", r)
	}
	if x := <-finEcriture; x.Action != actionIndesirables || x.Resultat.Code != "ecart" {
		t.Fatalf("fin de l'ecriture refusee : %+v", x)
	}
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures sans confirmation : %q", o.Ecritures())
	}
	// Deplacement.
	r := a.MettreEnIndesirablesOutlook(cv.ID, choisis, 3)
	if r.Code != "" || r.Deplaces != 3 || r.Taille != 355 || r.Refuses != 0 {
		t.Fatalf("deplacement : %+v", r)
	}
	if x := <-finEcriture; x.Compte != cv.ID || x.Action != actionIndesirables || x.Vidage || x.Resultat.Deplaces != 3 {
		t.Fatalf("fin de l'ecriture : %+v", x)
	}
	muEtapes.Lock()
	vues := slices.Clone(etapes)
	annoncees := slices.Clone(actionsVues)
	muEtapes.Unlock()
	// L'avancement dit de quelle operation il s'agit : l'ecran ne le montre
	// pas comme une mise a la corbeille.
	if !slices.Equal(annoncees, []string{actionIndesirables}) {
		t.Fatalf("action annoncee avec l'avancement : %q", annoncees)
	}
	if !slices.Equal(vues, []string{synchro.CorbeilleVerification, synchro.CorbeilleDeplacement}) {
		t.Fatalf("etapes : %v", vues)
	}
	ecritures := o.Ecritures()
	slices.Sort(ecritures)
	if want := []string{`UID MOVE 1 "Junk"`, `UID MOVE 3,5 "Junk"`}; !slices.Equal(ecritures, want) {
		t.Fatalf("ecritures : %q", ecritures)
	}
	// La synchro de rattrapage retrouve les messages au courrier indesirable.
	if x := synchroFinie(); x.Code != "" {
		t.Fatalf("synchro de rattrapage : %+v", x)
	}
	if got := parDossier(); got["Junk"] != 4 || got["Inbox"] != 7 || got["Sent"] != 0 || got["Outbox"] != 1 {
		t.Fatalf("carte apres deplacement : %v", got)
	}

	// 2. Desinscription : lecture seule des en-tetes du message le plus
	// recent de chaque expediteur.
	choisis = []uint32{uid("vente un"), uid("bulletin"), uid("redirige"), uid("en panne"), uid("nom piege"), uid("reseau local"), uid("en attente")}
	o.OublierCommandes()
	jetonsAvant := len(f.demandes)
	p := a.PreparerDesinscriptionOutlook(cv.ID, choisis)
	if !p.OK || p.Autres != 0 || len(p.Lignes) != 6 {
		t.Fatalf("preparation : %+v", p)
	}
	o.VerifierLectureSeule(t)
	if cmds := strings.Join(o.Commandes(), "|"); !strings.Contains(cmds, "UID FETCH 2 (UID BODY.PEEK[HEADER.FIELDS (LIST-UNSUBSCRIBE LIST-UNSUBSCRIBE-POST)])") || strings.Contains(cmds, "UID FETCH 1 ") {
		t.Fatalf("le message le plus recent de l'expediteur doit etre lu, pas celui qui est choisi : %q", cmds)
	}
	par := map[string]LigneDesinscription{}
	for _, l := range p.Lignes {
		par[l.Expediteur] = l
	}
	if v := par["lettre@veepee.example"]; v.Methode != "clic" || v.Cible != "clic.veepee.example" || v.Lien != "" || v.Nom != "Veepee" || v.Messages != 2 || v.Taille != 3000 {
		t.Fatalf("veepee : %+v", v)
	}
	if c := par["club@asso.example"]; c.Methode != "mail" || c.Cible != "quitter@asso.example" || c.Lien != "" {
		t.Fatalf("club : %+v", c)
	}
	// Une adresse IP du reseau local n'est ni une demande ni un lien.
	if l := par["lettre@local.example"]; l.Methode != "aucune" || l.Cible != "" || l.Lien != "" {
		t.Fatalf("adresse du reseau local : %+v", l)
	}
	// L'adresse du compte (message de la boite d'envoi) n'est pas un expediteur.
	if _, ok := par["actions@hotmail.example"]; ok {
		t.Fatalf("le compte lui-meme parmi les expediteurs : %+v", p.Lignes)
	}
	// L'adresse d'une demande en un clic ne part pas vers le front.
	for _, l := range p.Lignes {
		if l.Methode == "clic" && l.Lien != "" {
			t.Fatalf("adresse de demande rendue au front : %+v", l)
		}
	}
	if len(demandes) != 0 {
		t.Fatalf("demande envoyee des la preparation : %q", demandes)
	}
	// Lien seulement, rien de propose, message illisible.
	p2 := a.PreparerDesinscriptionOutlook(cv.ID, []uint32{uid("vente deux")})
	if !p2.OK || len(p2.Lignes) != 1 || p2.Lignes[0].Methode != "clic" {
		t.Fatalf("seconde preparation : %+v", p2)
	}
	if n := len(f.demandes) - jetonsAvant; n > 1 {
		t.Fatalf("%d demandes de jeton pour deux preparations", n)
	}
	// La seconde preparation remplace la premiere : seul Veepee est pret.
	res := a.SeDesinscrireOutlook(cv.ID, []string{"lettre@redir.example", "lettre@veepee.example", "lettre@veepee.example", "inconnu@nulle-part.example"})
	if len(res) != 3 || res[0].Code != "inconnu" || !res[1].OK || res[1].Expediteur != "lettre@veepee.example" || res[2].Code != "inconnu" {
		t.Fatalf("demandes : %+v", res)
	}
	if !slices.Equal(demandes, []string{"https://clic.veepee.example/u?id=2"}) {
		t.Fatalf("demandes envoyees : %q", demandes)
	}
	// Une demande preparee ne sert qu'une fois.
	if res = a.SeDesinscrireOutlook(cv.ID, []string{"lettre@veepee.example"}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != 1 {
		t.Fatalf("demande rejouee : %+v %q", res, demandes)
	}

	// 3. Issues d'une demande : redirection, refus, adresse refusee.
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); !p.OK {
		t.Fatalf("troisieme preparation : %+v", p)
	}
	res = a.SeDesinscrireOutlook(cv.ID, []string{"lettre@redir.example", "lettre@panne.example", "lettre@interne.example", "club@asso.example", "lettre@local.example"})
	codes := []string{}
	for _, x := range res {
		codes = append(codes, fmt.Sprintf("%v:%s", x.OK, x.Code))
	}
	if got := strings.Join(codes, " "); got != "false:redirection false:refus false:adresse false:inconnu false:inconnu" {
		t.Fatalf("issues : %s (%+v)", got, res)
	}
	if res[1].Detail != "500" {
		t.Fatalf("detail du refus : %+v", res[1])
	}
	// Pas de message sans expediteur dont se desabonner : rien a lire.
	o.OublierCommandes()
	if p = a.PreparerDesinscriptionOutlook(cv.ID, []uint32{uid("en attente"), 4000000}); !p.OK || len(p.Lignes) != 0 || len(o.Commandes()) != 0 {
		t.Fatalf("aucun expediteur : %+v, commandes %q", p, o.Commandes())
	}

	// 4. Echecs de la preparation : debit limite. Les demandes de la
	// preparation precedente, jamais envoyees, ne valent plus.
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); !p.OK {
		t.Fatalf("preparation avant l'echec : %+v", p)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 50 })
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); p.OK || p.Code != erreurMSLimite || p.Lignes == nil {
		t.Fatalf("debit limite : %+v", p)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })
	avantEchec := len(demandes)
	if res = a.SeDesinscrireOutlook(cv.ID, []string{"lettre@veepee.example"}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != avantEchec {
		t.Fatalf("demande apres une preparation en echec : %+v", res)
	}
	// De meme apres une preparation sans expediteur.
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); !p.OK {
		t.Fatalf("preparation avant la selection vide : %+v", p)
	}
	if p = a.PreparerDesinscriptionOutlook(cv.ID, []uint32{uid("en attente")}); !p.OK || len(p.Lignes) != 0 {
		t.Fatalf("selection sans expediteur : %+v", p)
	}
	if res = a.SeDesinscrireOutlook(cv.ID, []string{"lettre@veepee.example"}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != avantEchec {
		t.Fatalf("demande apres une preparation sans expediteur : %+v", res)
	}

	// Le jeton garde n'est plus accepte : un seul nouvel essai, jeton neuf.
	f.mu.Lock()
	f.jetons = []string{`{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`}
	f.mu.Unlock()
	o.Modifier(func(o *imaptest.Outlook) { o.Jeton = "ACCES-2" })
	jetonsAvant = len(f.demandes)
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); !p.OK || len(p.Lignes) != 6 {
		t.Fatalf("preparation apres expiration du jeton : %+v", p)
	}
	if n := len(f.demandes) - jetonsAvant; n != 1 {
		t.Fatalf("%d demandes de jeton apres expiration, attendu 1", n)
	}

	// Le serveur ne designe plus de courrier indesirable : rien ne bouge.
	o.Modifier(func(o *imaptest.Outlook) {
		for i := range o.Dossiers {
			if o.Dossiers[i].Nom == "Junk" {
				o.Dossiers[i].Attributs = `\HasNoChildren`
			}
		}
	})
	o.OublierCommandes()
	seul := []uint32{uid("bulletin")}
	if r := a.MettreEnIndesirablesOutlook(cv.ID, seul, 1); r.Code != "indesirables_absent" || r.Deplaces != 0 {
		t.Fatalf("sans dossier de courrier indesirable : %+v", r)
	}
	if x := <-finEcriture; x.Action != actionIndesirables || x.Resultat.Code != "indesirables_absent" {
		t.Fatalf("fin sans dossier de courrier indesirable : %+v", x)
	}
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures sans dossier de courrier indesirable : %q", o.Ecritures())
	}
	if p = a.PreparerDesinscriptionOutlook("inconnu", choisis); p.OK || p.Code != synchro.ErreurAutre {
		t.Fatalf("compte inconnu : %+v", p)
	}

	// 5. Le compte part : ses demandes preparees aussi.
	if p = a.PreparerDesinscriptionOutlook(cv.ID, choisis); !p.OK {
		t.Fatalf("derniere preparation : %+v", p)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	supprime = true
	a.mu.Lock()
	restes := len(a.desinscriptions)
	a.mu.Unlock()
	if restes != 0 {
		t.Fatalf("%d comptes gardent des demandes apres suppression", restes)
	}
	avant := len(demandes)
	if res = a.SeDesinscrireOutlook(cv.ID, []string{"lettre@panne.example"}); len(res) != 1 || res[0].Code != "inconnu" || len(demandes) != avant {
		t.Fatalf("demande pour un compte supprime : %+v", res)
	}
}

// Au-dela de la limite d'expediteurs : les premiers sont prepares, les
// autres comptes.
func TestDesinscriptionLimite(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	var msgs []imaptest.Message
	for i := 1; i <= expediteursMax+5; i++ {
		msgs = append(msgs, imaptest.Message{UID: uint32(i), Taille: 10, Date: time.Date(2024, 5, 1, 8, i, 0, 0, time.UTC),
			De: fmt.Sprintf("lettre@site%02d.example", i), Objet: fmt.Sprintf("lettre %02d", i),
			Desabonnement: fmt.Sprintf("<https://site%02d.example/u>", i), UnClic: true})
	}
	o := &imaptest.Outlook{Adresse: "limite@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{{Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 71, Contenu: msgs}}}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fin <- x
		}
	}
	// Les demandes partent a plusieurs, jamais plus de demandesEnParallele.
	var muEnvois sync.Mutex
	envoyees, encours, pointe := 0, 0, 0
	a.demanderDesinscription = func(context.Context, string) error {
		muEnvois.Lock()
		envoyees++
		encours++
		pointe = max(pointe, encours)
		muEnvois.Unlock()
		time.Sleep(5 * time.Millisecond)
		muEnvois.Lock()
		encours--
		muEnvois.Unlock()
		return nil
	}
	a.DemarrerConnexionMicrosoft("limite@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Limite", Adresse: "limite@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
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
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
	if err != nil {
		t.Fatal(err)
	}
	p := a.PreparerDesinscriptionOutlook(cv.ID, idx.UIDs)
	if !p.OK || len(p.Lignes) != expediteursMax || p.Autres != 5 {
		t.Fatalf("preparation : %d lignes, %d autres, %+v", len(p.Lignes), p.Autres, p.Code)
	}
	tous := make([]string, 0, len(msgs))
	for _, m := range msgs {
		tous = append(tous, m.De)
	}
	res := a.SeDesinscrireOutlook(cv.ID, tous)
	if len(res) != expediteursMax || envoyees != expediteursMax {
		t.Fatalf("%d issues, %d demandes envoyees, attendu %d", len(res), envoyees, expediteursMax)
	}
	if pointe < 2 || pointe > demandesEnParallele {
		t.Fatalf("%d demandes en meme temps, attendu entre 2 et %d", pointe, demandesEnParallele)
	}
	// Issues dans l'ordre demande, chacune pour son expediteur.
	n := 0
	for _, x := range res {
		if x.OK {
			n++
		}
	}
	for i, x := range res[:expediteursMax] {
		if x.Expediteur == "" || i > 0 && x.Expediteur == res[i-1].Expediteur {
			t.Fatalf("issue %d : %+v", i, x)
		}
	}
	if n != expediteursMax {
		t.Fatalf("%d demandes acceptees sur %d", n, expediteursMax)
	}
}

// Un compte Gmail n'a ni deplacement au courrier indesirable ni
// desinscription.
func TestActionsGmailBoiteVide(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	envoyees := 0
	a.demanderDesinscription = func(context.Context, string) error { envoyees++; return nil }
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "actions-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{1}, 1); r.Code != synchro.ErreurAutre || r.Deplaces != 0 {
		t.Fatalf("courrier indesirable d'un compte Gmail : %+v", r)
	}
	// La desinscription ne fait que lire : elle est ouverte a Gmail. Boite
	// vide ici : rien a lire, donc rien a demander.
	if p := a.PreparerDesinscriptionOutlook(cv.ID, []uint32{1}); !p.OK || len(p.Lignes) != 0 {
		t.Fatalf("desinscription d'un compte Gmail vide : %+v", p)
	}
	if res := a.SeDesinscrireOutlook(cv.ID, []string{"x@y.example"}); len(res) != 1 || res[0].Code != "inconnu" || envoyees != 0 {
		t.Fatalf("demande pour un compte Gmail : %+v", res)
	}
	visites := 0
	a.ouvrirLien = func(context.Context, string) (desinscription.Page, error) {
		visites++
		return desinscription.Page{}, nil
	}
	if r := a.OuvrirLienDesinscriptionOutlook(cv.ID, "x@y.example"); r.OK || r.Code != "inconnu" || visites != 0 {
		t.Fatalf("visite de lien pour un compte Gmail : %+v", r)
	}
}
