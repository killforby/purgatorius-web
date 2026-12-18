package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// La version web est un serveur pour Linux (image Docker) : ses tests ne
// sont pas joues sous Windows, ou les droits Unix des fichiers n'existent pas.
func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		fmt.Println("version web : pas de serveur sous Windows, tests passes")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// Le controle d'ecriture ne laisse rien derriere lui, et refuse un dossier
// qui n'existe pas.
func TestInscriptible(t *testing.T) {
	d := t.TempDir()
	if err := inscriptible(d); err != nil {
		t.Fatalf("dossier inscriptible refuse : %v", err)
	}
	if restes, _ := os.ReadDir(d); len(restes) != 0 {
		t.Fatalf("le controle a laisse %d fichier(s)", len(restes))
	}
	if err := inscriptible(filepath.Join(d, "absent")); err == nil {
		t.Fatal("dossier absent accepte")
	}
}

// Le conseil ne s'ajoute qu'aux erreurs de droits, et garde l'erreur d'origine.
func TestConseilDroits(t *testing.T) {
	autre := errors.New("disque plein")
	if conseilDroits(autre) != autre {
		t.Fatal("une erreur sans rapport avec les droits a ete modifiee")
	}
	refus := &fs.PathError{Op: "mkdir", Path: "/config/xdg", Err: fs.ErrPermission}
	err := conseilDroits(refus)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatal("l'erreur d'origine est perdue")
	}
	compte := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	for _, attendu := range []string{"/config/xdg", "chown -R " + compte, "ici " + compte} {
		if !strings.Contains(err.Error(), attendu) {
			t.Fatalf("message sans %q : %s", attendu, err)
		}
	}
}
