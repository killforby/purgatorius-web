package microsoft

import (
	"context"
	"errors"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

func TestClasser(t *testing.T) {
	d := func(nom string, attributs ...string) imap.Dossier {
		return imap.Dossier{Nom: nom, Attributs: attributs, Separateur: "/"}
	}
	vus := Classer([]imap.Dossier{
		d("Deleted/Vieux", `\HasNoChildren`), // avant son parent dans la liste
		d("INBOX", `\Marked`, `\HasChildren`),
		d("INBOX/Factures", `\HasNoChildren`),
		d("Sent", `\Sent`),
		d("Drafts", `\Drafts`),
		d("Deleted", `\Trash`, `\HasChildren`),
		d("Junk", `\Junk`),
		d("Archive"),
		d("Outbox"),
		d("Projets", `\Noselect`, `\HasChildren`),
		d("Projets/Maison"),
		d("Courrier indésirable"),     // nom francais, sans attribut
		d("Éléments supprimés"),       // idem
		d("Éléments supprimés/Trash"), // sous-dossier de la corbeille
		d("Trash/Mes dessins"),        // parent absent de la liste : pas d'heritage
		d("Notes"),
	})
	attendu := []struct {
		nom, role string
		compte    bool
	}{
		{"Deleted/Vieux", RoleCorbeille, true},
		{"INBOX", RoleReception, true},
		{"INBOX/Factures", RoleAutre, true},
		{"Sent", RoleEnvoyes, true},
		{"Drafts", RoleBrouillons, true},
		{"Deleted", RoleCorbeille, true},
		{"Junk", RoleIndesirables, true},
		{"Archive", RoleArchive, true},
		{"Outbox", RoleSortie, true},
		{"Projets", RoleAutre, false},
		{"Projets/Maison", RoleAutre, true},
		{"Courrier indésirable", RoleIndesirables, true},
		{"Éléments supprimés", RoleCorbeille, true},
		{"Éléments supprimés/Trash", RoleCorbeille, true},
		{"Trash/Mes dessins", RoleAutre, true},
		{"Notes", RoleAutre, true},
	}
	if len(vus) != len(attendu) {
		t.Fatalf("%d dossiers, attendu %d", len(vus), len(attendu))
	}
	// Devine : le role vient du nom et non d'un attribut du serveur. Jamais
	// pour la boite de reception ; un sous-dossier suit son parent.
	devines := map[string]bool{"Archive": true, "Outbox": true, "Courrier indésirable": true, "Éléments supprimés": true, "Éléments supprimés/Trash": true}
	for _, v := range vus {
		if v.Devine != devines[v.Nom] {
			t.Errorf("%s : devine %v, attendu %v", v.Nom, v.Devine, devines[v.Nom])
		}
	}
	for i, a := range attendu {
		if vus[i].Nom != a.nom || vus[i].Role != a.role || vus[i].Compte != a.compte {
			t.Errorf("%s : role %q compte %v, attendu %q %v", vus[i].Nom, vus[i].Role, vus[i].Compte, a.role, a.compte)
		}
	}
	if vus[9].Messages != -1 || vus[1].Messages != 0 {
		t.Errorf("dossier non selectionnable : %+v ; boite de reception : %+v", vus[9], vus[1])
	}
}

func fauxOutlook() *imaptest.Outlook {
	return &imaptest.Outlook{
		Adresse: "moi@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasChildren`, Messages: 1200},
			{Nom: "Inbox/Factures", Attributs: `\HasNoChildren`, Messages: 80},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, Messages: 300},
			{Nom: "Drafts", Attributs: `\HasNoChildren \Drafts`, Messages: 2},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, Messages: 55},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, Messages: 9},
			{Nom: "Archive", Attributs: `\HasNoChildren`, Messages: 4000},
			{Nom: "Notes", Attributs: `\HasNoChildren`, RefusStatus: true},
			{Nom: "Voyages &AOk-t&AOk-", Attributs: `\HasNoChildren`, Messages: 18}, // « Voyages été »
		},
	}
}

// Le controle additionne tous les dossiers (corbeille et indesirables
// compris, reperes par leur role), signale un dossier que le serveur refuse de
// compter, et n'envoie que des commandes de lecture.
func TestTester(t *testing.T) {
	o := fauxOutlook()
	b, err := Tester(context.Background(), OptionsBoite{Adresse: "moi@hotmail.example", Jeton: "ACCES-1",
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }})
	if err != nil {
		t.Fatal(err)
	}
	if b.Messages != 1200+80+300+2+55+9+4000+18 {
		t.Fatalf("total : %d", b.Messages)
	}
	if len(b.Dossiers) != 9 || b.Dossiers[4].Role != RoleCorbeille || b.Dossiers[4].Messages != 55 || !b.Dossiers[4].Compte {
		t.Fatalf("dossiers : %+v", b.Dossiers)
	}
	if b.Dossiers[7].Messages != -1 || !b.Dossiers[7].Compte || b.Dossiers[8].Nom != "Voyages été" || b.Dossiers[8].Messages != 18 {
		t.Fatalf("dossiers : %+v", b.Dossiers[7:])
	}
	trouve := false
	for _, c := range b.Capacites {
		trouve = trouve || c == "MOVE"
	}
	if !trouve {
		t.Fatalf("capacites : %v", b.Capacites)
	}
	o.VerifierLectureSeule(t)
	for _, cmd := range o.Commandes() {
		if len(cmd) >= 7 && cmd[:7] == "EXAMINE" {
			t.Fatalf("dossier ouvert pendant le controle : %q", cmd)
		}
	}
}

func TestTesterJetonRefuse(t *testing.T) {
	o := fauxOutlook()
	_, err := Tester(context.Background(), OptionsBoite{Adresse: "moi@hotmail.example", Jeton: "PERIME",
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }})
	if !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("erreur attendue ErrAuthentification, obtenu %v", err)
	}
}

func TestTesterAnnule(t *testing.T) {
	ctx, annuler := context.WithCancel(context.Background())
	annuler()
	_, err := Tester(ctx, OptionsBoite{Adresse: "moi@hotmail.example", Jeton: "ACCES-1",
		Connecter: func(ctx context.Context) (*imap.Client, error) { return nil, ctx.Err() }})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("erreur : %v", err)
	}
}
