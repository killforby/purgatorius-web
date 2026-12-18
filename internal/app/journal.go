package app

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/louis49/purgatorius/internal/store"
)

// tailleMaxJournal : au-dela, le journal est archive en purgatorius.log.1 au
// demarrage (un seul fichier precedent garde).
const tailleMaxJournal = 1 << 20

// ouvrirJournal duplique le journal (log.Printf) dans <dossier de donnees>/
// purgatorius.log : une app lancee depuis le Finder, le menu Demarrer (pas de
// console sous Windows) ou un lanceur Linux n'a pas de sortie d'erreur visible.
// Contenu : identifiants de compte, etapes et chiffres de synchro, diagnostic
// des boites Outlook et IMAP generiques (accueil et capacites du serveur,
// dossiers standard et leur taille ; le serveur n'est nomme que si c'est celui
// d'un fournisseur connu) ; jamais de mot de passe ni de jeton, d'adresse de
// correspondant, d'objet de message ni de nom de dossier personnel. Version
// web : s'y ajoutent les connexions ouvertes ou refusees, avec l'adresse du
// poste, jamais l'identifiant ni le mot de passe essayes. Echec silencieux :
// le journal reste alors sur stderr seulement.
func ouvrirJournal() io.Closer {
	dir, err := store.Dir()
	if err != nil {
		return nil
	}
	f, err := ouvrirJournalDans(dir)
	if err != nil {
		return nil
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	return f
}

// ouvrirJournalDans ouvre dir/purgatorius.log en ajout, apres archivage de
// l'ancien s'il depasse tailleMaxJournal.
func ouvrirJournalDans(dir string) (*os.File, error) {
	chemin := filepath.Join(dir, "purgatorius.log")
	if st, err := os.Stat(chemin); err == nil && st.Size() > tailleMaxJournal {
		ancien := chemin + ".1"
		_ = os.Remove(ancien) // Windows : Rename n'ecrase pas une cible existante
		_ = os.Rename(chemin, ancien)
	}
	return os.OpenFile(chemin, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}
