package generique

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
)

func TestValiderServeur(t *testing.T) {
	for _, x := range []struct {
		hote     string
		port     int
		attendu  string
		portRecu int
		err      error
	}{
		{hote: "imap.orange.fr", attendu: "imap.orange.fr", portRecu: 993},
		{hote: "  IMAP.Free.FR. ", port: 993, attendu: "imap.free.fr", portRecu: 993},
		{hote: "mail.infomaniak.com", port: 1993, attendu: "mail.infomaniak.com", portRecu: 1993},
		{hote: "serveur", port: 65535, attendu: "serveur", portRecu: 65535},
		{hote: "192.168.1.20", attendu: "192.168.1.20", portRecu: 993},
		{hote: "", err: ErrServeur},
		{hote: "imap.orange.fr/chemin", err: ErrServeur},
		{hote: "imap.orange.fr:993", err: ErrServeur},
		{hote: "moi@imap.orange.fr", err: ErrServeur},
		{hote: "imap orange.fr", err: ErrServeur},
		{hote: "-imap.orange.fr", err: ErrServeur},
		{hote: "imap..orange.fr", err: ErrServeur},
		{hote: strings.Repeat("a", 64) + ".fr", err: ErrServeur},
		{hote: strings.Repeat("abcdefgh.", 30) + "fr", err: ErrServeur},
		{hote: "imap.orange.fr", port: -1, err: ErrServeur},
		{hote: "imap.orange.fr", port: 65536, err: ErrServeur},
		{hote: "imap.gmail.com", err: ErrAutreFournisseur},
		{hote: "IMAP.GMAIL.COM.", err: ErrAutreFournisseur},
		{hote: "outlook.office365.com", err: ErrAutreFournisseur},
	} {
		h, p, err := ValiderServeur(x.hote, x.port)
		if !errors.Is(err, x.err) || h != x.attendu || p != x.portRecu {
			t.Errorf("%q:%d -> %q %d %v, attendu %q %d %v", x.hote, x.port, h, p, err, x.attendu, x.portRecu, x.err)
		}
	}
}

// Les prereglages sont tous valides, et la liste rendue est une copie.
func TestPrereglages(t *testing.T) {
	liste := Prereglages()
	if len(liste) != 3 || liste[0].Cle != "orange" || liste[1].Cle != "free" || liste[2].Cle != "infomaniak" {
		t.Fatalf("prereglages : %+v", liste)
	}
	for _, p := range liste {
		if h, port, err := ValiderServeur(p.Hote, p.Port); err != nil || h != p.Hote || port != imap.PortTLS || len(p.Domaines) == 0 {
			t.Errorf("%s : %q %d %v", p.Cle, h, port, err)
		}
	}
	liste[0].Hote, liste[0].Domaines[0] = "ailleurs.example", "ailleurs.example"
	if p := Prereglages()[0]; p.Hote != "imap.orange.fr" || p.Domaines[0] != "orange.fr" {
		t.Fatalf("la liste rendue n'est pas une copie : %+v", p)
	}
}

func dossier(nom, sep string, attributs ...string) imap.Dossier {
	return imap.Dossier{Nom: nom, Attributs: attributs, Separateur: sep}
}

type vu struct {
	role           string
	devine, compte bool
}

func classes(t *testing.T, hote string, dossiers ...imap.Dossier) map[string]vu {
	t.Helper()
	out := map[string]vu{}
	liste := Classer(hote)(dossiers)
	if len(liste) != len(dossiers) {
		t.Fatalf("%d dossiers classes pour %d", len(liste), len(dossiers))
	}
	for i, d := range liste {
		if d.Nom != dossiers[i].Nom {
			t.Fatalf("ordre change : %q en position %d", d.Nom, i)
		}
		out[d.Nom] = vu{d.Role, d.Devine, d.Compte}
	}
	return out
}

// Chez Orange, les dossiers speciaux sont sous INBOX, en majuscules, sans
// attribut special-use : leur role est devine d'apres leur nom, « OUTBOX »
// compris (les messages envoyes). La boite de reception n'est jamais devinee.
func TestClasserOrange(t *testing.T) {
	r := classes(t, "imap.orange.fr",
		dossier("INBOX", "/", `\HasChildren`),
		dossier("INBOX/OUTBOX", "/"),
		dossier("INBOX/DRAFT", "/"),
		dossier("INBOX/TRASH", "/"),
		dossier("INBOX/QUARANTAINE", "/"),
		dossier("INBOX/TRASH/vieux", "/"),
		dossier("INBOX/Factures", "/"),
		dossier("INBOX/Factures/Trash", "/"),
		dossier("Perso", "/", `\Noselect`),
		dossier("Perso/Trash", "/"),
	)
	attendu := map[string]vu{
		"INBOX":                {microsoft.RoleReception, false, true},
		"INBOX/OUTBOX":         {microsoft.RoleEnvoyes, true, true},
		"INBOX/DRAFT":          {microsoft.RoleBrouillons, true, true},
		"INBOX/TRASH":          {microsoft.RoleCorbeille, true, true},
		"INBOX/QUARANTAINE":    {microsoft.RoleIndesirables, true, true},
		"INBOX/TRASH/vieux":    {microsoft.RoleCorbeille, true, true},
		"INBOX/Factures":       {microsoft.RoleAutre, false, true},
		"INBOX/Factures/Trash": {microsoft.RoleAutre, false, true},
		"Perso":                {microsoft.RoleAutre, false, false},
		"Perso/Trash":          {microsoft.RoleAutre, false, true},
	}
	for nom, a := range attendu {
		if r[nom] != a {
			t.Errorf("%s : %+v, attendu %+v", nom, r[nom], a)
		}
	}
}

// Un serveur qui designe ses dossiers (special-use) : l'attribut passe avant
// le nom et le role n'est pas une supposition ; un sous-dossier herite de la
// corbeille designee sans devenir une supposition. Un role designe n'est
// devine pour aucun autre dossier. Ailleurs que chez Orange, « Outbox » est
// la boite d'envoi. Separateur « . » et noms francais reconnus.
func TestClasserAutresServeurs(t *testing.T) {
	r := classes(t, "mail.infomaniak.com",
		dossier("INBOX", "/"),
		dossier("Envoi", "/", `\Sent`),
		dossier("Poubelle", "/", `\HasChildren`, `\Trash`),
		dossier("Poubelle/2023", "/"),
		dossier("Spam", "/", `\Junk`),
		dossier("Trash", "/"),       // simple dossier nomme Trash, a cote de la corbeille designee
		dossier("INBOX/Junk", "/"),  // de meme pour les indesirables, sous la boite de reception
		dossier("Trash/vieux", "/"), // et son sous-dossier n'herite de rien
		dossier("Outbox", "/"),
		dossier("Brouillons", "/"),
		dossier("Archives", "/", `\Archive`),
	)
	attendu := map[string]vu{
		"INBOX":         {microsoft.RoleReception, false, true},
		"Envoi":         {microsoft.RoleEnvoyes, false, true},
		"Poubelle":      {microsoft.RoleCorbeille, false, true},
		"Poubelle/2023": {microsoft.RoleCorbeille, false, true},
		"Spam":          {microsoft.RoleIndesirables, false, true},
		"Trash":         {microsoft.RoleAutre, false, true},
		"INBOX/Junk":    {microsoft.RoleAutre, false, true},
		"Trash/vieux":   {microsoft.RoleAutre, false, true},
		"Outbox":        {microsoft.RoleSortie, true, true},
		"Brouillons":    {microsoft.RoleBrouillons, true, true},
		"Archives":      {microsoft.RoleArchive, false, true},
	}
	for nom, a := range attendu {
		if r[nom] != a {
			t.Errorf("%s : %+v, attendu %+v", nom, r[nom], a)
		}
	}

	r = classes(t, "imap.free.fr",
		dossier("inbox", "."),
		dossier("INBOX.Sent", "."),
		dossier("INBOX.Junk", "."),
		dossier("INBOX.Junk.faux", "."),
		dossier("INBOX.Éléments supprimés", "."),
		dossier("Courrier indésirable", "."),
		dossier("Divers.Sent", "."),
		dossier("SansSeparateur/Trash", ""),
	)
	attendu = map[string]vu{
		"inbox":                    {microsoft.RoleReception, false, true},
		"INBOX.Sent":               {microsoft.RoleEnvoyes, true, true},
		"INBOX.Junk":               {microsoft.RoleIndesirables, true, true},
		"INBOX.Junk.faux":          {microsoft.RoleIndesirables, true, true},
		"INBOX.Éléments supprimés": {microsoft.RoleCorbeille, true, true},
		"Courrier indésirable":     {microsoft.RoleIndesirables, true, true},
		"Divers.Sent":              {microsoft.RoleAutre, false, true},
		"SansSeparateur/Trash":     {microsoft.RoleAutre, false, true},
	}
	for nom, a := range attendu {
		if r[nom] != a {
			t.Errorf("%s : %+v, attendu %+v", nom, r[nom], a)
		}
	}
}

func boiteOrange() *imaptest.Outlook {
	return &imaptest.Outlook{
		Adresse: "moi@orange.example", MotDePasse: "Mot de passe 1",
		Accueil: "IMAP4 server ready", Capacites: "UIDPLUS MOVE NAMESPACE",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasChildren`, Messages: 80, UIDValidity: 31},
			{Nom: "INBOX/OUTBOX", Attributs: `\HasNoChildren`, Messages: 12, UIDValidity: 32},
			{Nom: "INBOX/TRASH", Attributs: `\HasNoChildren`, Messages: 5, UIDValidity: 33},
			{Nom: "INBOX/QUARANTAINE", Attributs: `\HasNoChildren`, Messages: 3, UIDValidity: 34, RefusStatus: true},
			{Nom: "Classeur", Attributs: `\Noselect \HasChildren`},
			{Nom: "Classeur/Imp&APQ-ts", Attributs: `\HasNoChildren`, Messages: 9, UIDValidity: 35}, // « Impôts »
		},
	}
}

// Le controle d'une boite : connexion par mot de passe, dossiers classes et
// comptes, accueil et capacites du serveur, sans rien modifier.
func TestTester(t *testing.T) {
	o := boiteOrange()
	opt := Options{Identifiant: "moi@orange.example", MotDePasse: "Mot de passe 1", Hote: "imap.orange.fr",
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }}
	b, err := Tester(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if b.Messages != 80+12+5+9 || len(b.Dossiers) != 6 || b.Accueil != "IMAP4 server ready" || !slices.Contains(b.Capacites, "MOVE") {
		t.Fatalf("bilan : %+v", b)
	}
	if d := b.Dossiers[1]; d.Nom != "INBOX/OUTBOX" || d.Role != microsoft.RoleEnvoyes || !d.Devine || d.Messages != 12 || !d.Compte {
		t.Errorf("envoyes : %+v", d)
	}
	if d := b.Dossiers[3]; d.Role != microsoft.RoleIndesirables || d.Messages != -1 || !d.Compte {
		t.Errorf("dossier que le serveur refuse de compter : %+v", d)
	}
	if d := b.Dossiers[4]; d.Compte || d.Messages != -1 {
		t.Errorf("dossier non selectionnable : %+v", d)
	}
	if d := b.Dossiers[5]; d.Nom != "Classeur/Impôts" || d.Role != microsoft.RoleAutre || d.Devine {
		t.Errorf("dossier personnel : %+v", d)
	}
	o.VerifierLectureSeule(t)
	if recus := o.MotsDePasseRecus(); len(recus) != 1 || recus[0] != "Mot de passe 1" {
		t.Fatalf("mot de passe recu : %q", recus)
	}
	cmds := o.Commandes()
	if cmds[len(cmds)-1] != "LOGOUT" {
		t.Errorf("session non close : %q", cmds)
	}
	for _, c := range cmds {
		if strings.HasPrefix(c, "EXAMINE") || strings.HasPrefix(c, "UID ") {
			t.Errorf("le controle a ouvert un dossier ou lu un message : %q", c)
		}
	}

	// Mot de passe refuse : une seule session, rien n'est lu.
	o = boiteOrange()
	opt.Connecter = func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }
	opt.MotDePasse = "autre"
	if _, err := Tester(context.Background(), opt); !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("mot de passe refuse : %v", err)
	}
	if o.Sessions() != 1 || len(o.Commandes()) != 2 {
		t.Fatalf("apres un refus : %d sessions, %q", o.Sessions(), o.Commandes())
	}

	// Arret demande en cours de session (la connexion tombe) : l'erreur
	// rendue est celle du contexte, pas celle de la connexion.
	ctx, annuler := context.WithCancel(context.Background())
	opt.MotDePasse = "Mot de passe 1"
	opt.Connecter = func(context.Context) (*imap.Client, error) {
		c := o.Connecter(t)
		annuler()
		c.Fermer()
		return c, nil
	}
	if _, err := Tester(ctx, opt); !errors.Is(err, context.Canceled) {
		t.Fatalf("arret demande : %v", err)
	}

	// Sans serveur designe : refus avant toute connexion.
	sans := opt
	sans.Hote = ""
	sans.Connecter = func(context.Context) (*imap.Client, error) {
		t.Error("connexion ouverte sans serveur designe")
		return o.Connecter(t), nil
	}
	if _, err := Tester(context.Background(), sans); !errors.Is(err, ErrServeur) {
		t.Fatalf("sans serveur : %v", err)
	}

	// Serveur injoignable : l'erreur de connexion est rendue telle quelle.
	panne := errors.New("serveur injoignable")
	opt.Connecter = func(context.Context) (*imap.Client, error) { return nil, panne }
	if _, err := Tester(context.Background(), opt); !errors.Is(err, panne) {
		t.Fatalf("connexion impossible : %v", err)
	}
}

// Un serveur qui ne designe qu'une partie de ses dossiers : les autres roles
// restent devines d'apres les noms. Chez Orange, « OUTBOX » n'est pas devine
// non plus si le serveur designe ses envoyes.
func TestClasserDesignationPartielle(t *testing.T) {
	r := classes(t, "imap.orange.fr",
		dossier("INBOX", "/"),
		dossier("Corbeille", "/", `\Trash`),
		dossier("Junk", "/"),
		dossier("Trash", "/"),
		dossier("INBOX/OUTBOX", "/"),
		dossier("Messages envoyes", "/", `\Sent`),
	)
	attendu := map[string]vu{
		"Corbeille":        {microsoft.RoleCorbeille, false, true},
		"Junk":             {microsoft.RoleIndesirables, true, true},
		"Trash":            {microsoft.RoleAutre, false, true},
		"INBOX/OUTBOX":     {microsoft.RoleAutre, false, true},
		"Messages envoyes": {microsoft.RoleEnvoyes, false, true},
	}
	for nom, a := range attendu {
		if r[nom] != a {
			t.Errorf("%s : %+v, attendu %+v", nom, r[nom], a)
		}
	}
}

// Les ecritures ne sont possibles que si le serveur designe lui-meme sa
// corbeille (attribut \Trash sur un dossier selectionnable) et sait deplacer
// (MOVE) et supprimer des messages precis (UIDPLUS). Un nom ne suffit jamais.
func TestEcrituresPossibles(t *testing.T) {
	free := []imap.Dossier{
		dossier("Trash", "/", `\HasNoChildren`, `\UnMarked`, `\Trash`),
		dossier("Junk", "/", `\HasNoChildren`, `\Junk`),
		dossier("INBOX", "/", `\HasNoChildren`),
	}
	orange := []imap.Dossier{dossier("INBOX", "/"), dossier("INBOX/TRASH", "/"), dossier("INBOX/QUARANTAINE", "/")}
	horsCarte := []imap.Dossier{dossier("INBOX", "/"), dossier("Trash", "/", `\Noselect`, `\Trash`)}
	minuscules := []imap.Dossier{dossier("INBOX", "/"), dossier("Poubelle", "/", `\trash`)}
	sansCorbeille := []imap.Dossier{dossier("INBOX", "/"), dossier("Junk", "/", `\Junk`), dossier("Trash", "/")}
	for _, x := range []struct {
		nom       string
		dossiers  []imap.Dossier
		capacites []string
		attendu   bool
	}{
		{"Free", free, []string{"IMAP4REV1", "MOVE", "SPECIAL-USE", "UIDPLUS"}, true},
		{"capacites en minuscules", free, []string{"move", "uidplus"}, true},
		{"attribut en minuscules", minuscules, []string{"MOVE", "UIDPLUS"}, true},
		{"sans MOVE", free, []string{"UIDPLUS", "SPECIAL-USE"}, false},
		{"sans UIDPLUS", free, []string{"MOVE", "SPECIAL-USE"}, false},
		{"sans capacite", free, nil, false},
		{"corbeille seulement devinee (Orange)", orange, []string{"MOVE", "UIDPLUS"}, false},
		{"corbeille non selectionnable", horsCarte, []string{"MOVE", "UIDPLUS"}, false},
		{"indesirables designes mais pas la corbeille", sansCorbeille, []string{"MOVE", "UIDPLUS"}, false},
		{"aucun dossier", nil, []string{"MOVE", "UIDPLUS"}, false},
	} {
		for _, hote := range []string{"imap.free.fr", "imap.orange.fr"} {
			if got := EcrituresPossibles(Classer(hote)(x.dossiers), x.capacites); got != x.attendu {
				t.Errorf("%s (%s) : %v, attendu %v", x.nom, hote, got, x.attendu)
			}
		}
	}
}
