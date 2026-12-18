package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/web"
)

func valeur(env []string, nom string) (string, bool) {
	for _, v := range env {
		if n, x, _ := strings.Cut(v, "="); n == nom {
			return x, true
		}
	}
	return "", false
}

// Le dossier d'une personne : sous celui du serveur, et nulle part ailleurs.
func TestDossierUtilisateur(t *testing.T) {
	racine := filepath.Join(t.TempDir(), "purgatorius")
	d, err := dossierUtilisateur(racine, "0123456789ab")
	if err != nil || d != filepath.Join(racine, "utilisateurs", "0123456789ab") {
		t.Errorf("dossier : %q %v", d, err)
	}
	for _, id := range []string{"", web.IDAdmin, "..", "../../etc", "0123456789a", "0123456789AB", "0123456789ab/..", "/etc/passwd", "0123456789ab\x00"} {
		if d, err := dossierUtilisateur(racine, id); err == nil {
			t.Errorf("identifiant %q accepte : %q", id, d)
		}
	}
}

func TestEnvironnementMoteur(t *testing.T) {
	racine := filepath.Join(t.TempDir(), "purgatorius")
	if err := os.MkdirAll(racine, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PURGATORIUS_USER", "admin")
	t.Setenv("PURGATORIUS_PASSWORD", "le mot de passe de l'administrateur")
	t.Setenv("XDG_DATA_HOME", filepath.Dir(racine))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/99/bus")
	t.Setenv("TZ", "Europe/Paris")
	t.Setenv("PURGATORIUS_MS_CLIENT_ID", "identifiant-du-conteneur")
	t.Setenv(envDonnees, "/ailleurs")
	env := environnementMoteur(racine)

	// L'administrateur : le dossier de donnees du serveur, tel quel.
	a, err := env(web.IDAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := valeur(a, "XDG_DATA_HOME"); x != filepath.Dir(racine) {
		t.Errorf("administrateur, XDG_DATA_HOME : %q", x)
	}
	if x, _ := valeur(a, envDonnees); x != racine {
		t.Errorf("administrateur, dossier attendu : %q", x)
	}
	if _, ok := valeur(a, "DBUS_SESSION_BUS_ADDRESS"); !ok {
		t.Error("administrateur : coffre du systeme retire")
	}

	// Une autre personne : son propre dossier, cree, lisible par son seul
	// proprietaire ; pas de coffre du systeme commun.
	id := "0123456789ab"
	u, err := env(id)
	if err != nil {
		t.Fatal(err)
	}
	dossier := filepath.Join(racine, "utilisateurs", id)
	if x, _ := valeur(u, "XDG_DATA_HOME"); x != dossier {
		t.Errorf("personne, XDG_DATA_HOME : %q", x)
	}
	if x, _ := valeur(u, envDonnees); x != filepath.Join(dossier, "purgatorius") {
		t.Errorf("personne, dossier attendu : %q", x)
	}
	if _, ok := valeur(u, "DBUS_SESSION_BUS_ADDRESS"); ok {
		t.Error("personne : coffre du systeme partage avec les autres")
	}
	if info, err := os.Stat(dossier); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("dossier de la personne : %v %v", info, err)
	}
	if n := strings.Count(strings.Join(u, "\n"), "XDG_DATA_HOME="); n != 1 {
		t.Errorf("XDG_DATA_HOME donne %d fois", n)
	}
	// Ni l'un ni l'autre ne recoit les identifiants de l'administrateur ; le
	// reste de l'environnement passe.
	for nom, e := range map[string][]string{"administrateur": a, "personne": u} {
		tout := strings.Join(e, "\n")
		if strings.Contains(tout, "PURGATORIUS_USER") || strings.Contains(tout, "PURGATORIUS_PASSWORD") || strings.Contains(tout, "le mot de passe") {
			t.Errorf("%s : identifiants de l'administrateur transmis au moteur", nom)
		}
		if x, _ := valeur(e, "TZ"); x != "Europe/Paris" {
			t.Errorf("%s : TZ = %q", nom, x)
		}
		// L'identifiant d'application Microsoft regle sur le conteneur vaut
		// pour chaque personne : son moteur le lit dans son environnement.
		if x, _ := valeur(e, "PURGATORIUS_MS_CLIENT_ID"); x != "identifiant-du-conteneur" {
			t.Errorf("%s : identifiant d'application Microsoft = %q", nom, x)
		}
		if strings.Count(tout, envDonnees+"=") != 1 || slices.Contains(e, envDonnees+"=/ailleurs") {
			t.Errorf("%s : dossier attendu herite de l'environnement", nom)
		}
	}
	// Deux personnes, deux dossiers.
	v, _ := env("ba9876543210")
	if x, _ := valeur(v, "XDG_DATA_HOME"); x == dossier || x == filepath.Dir(racine) {
		t.Errorf("dossier partage : %q", x)
	}
	// Identifiant interne invalide : pas de moteur, pas de dossier cree.
	for _, id := range []string{"", "..", "../autre", "0123456789AB"} {
		if e, err := env(id); err == nil {
			t.Errorf("identifiant %q accepte : %v", id, e)
		}
	}
	if entrees, _ := os.ReadDir(filepath.Join(racine, "utilisateurs")); len(entrees) != 2 {
		t.Errorf("dossiers crees : %v", entrees)
	}
}

func TestEffacerDonnees(t *testing.T) {
	racine := filepath.Join(t.TempDir(), "purgatorius")
	ecrire := func(chemin string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(chemin), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(chemin, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	admin := filepath.Join(racine, "travail", "comptes.json")
	serveur := filepath.Join(racine, "web", "utilisateurs.json")
	marie := filepath.Join(racine, "utilisateurs", "0123456789ab", "purgatorius", "secrets", "boite.secret")
	paul := filepath.Join(racine, "utilisateurs", "ba9876543210", "purgatorius", "travail", "comptes.json")
	for _, f := range []string{admin, serveur, marie, paul} {
		ecrire(f)
	}
	effacer := effacerDonnees(racine)
	// Rien ne s'efface pour l'administrateur ni pour un identifiant force.
	for _, id := range []string{web.IDAdmin, "", ".", "..", "../web", "../../purgatorius", "0123456789ab/..", "0123456789AB"} {
		if err := effacer(id); err == nil {
			t.Errorf("effacement accepte pour %q", id)
		}
	}
	for _, f := range []string{admin, serveur, marie, paul} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("%s efface par une demande refusee", f)
		}
	}
	if err := effacer("0123456789ab"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(racine, "utilisateurs", "0123456789ab")); !os.IsNotExist(err) {
		t.Error("dossier de la personne encore la")
	}
	for _, f := range []string{admin, serveur, paul} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s efface avec la personne", f)
		}
	}
	// Personne sans dossier (jamais connectee) : rien a effacer, pas d'erreur.
	if err := effacer("aaaaaaaaaaaa"); err != nil {
		t.Errorf("personne sans dossier : %v", err)
	}
}

func TestPort(t *testing.T) {
	for v, veut := range map[string]int{"": portParDefaut, "9443": 9443, " 9443 ": 9443} {
		t.Setenv("PURGATORIUS_PORT", v)
		if p, err := port(); err != nil || p != veut {
			t.Errorf("port %q : %d %v", v, p, err)
		}
	}
	for _, v := range []string{"abc", "0", "65536", "-1", "84 43"} {
		t.Setenv("PURGATORIUS_PORT", v)
		if p, err := port(); err == nil {
			t.Errorf("port %q accepte : %d", v, p)
		}
	}
}
