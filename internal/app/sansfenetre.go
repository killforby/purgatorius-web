package app

// Le moteur sans fenetre, pour la version web (cmd/purgatorius-web) : le meme
// App, les memes methodes, mais ce qui allait a la fenetre Wails (les
// evenements) est remis a qui l'a demarre.

import (
	"context"
	"log"
	"os"
	"sync"
	"time"
)

// MethodesInterface : les methodes de l'App que l'interface appelle, celles
// que Wails lie dans la version bureau. La version web n'en expose aucune
// autre : une methode ajoutee a l'App n'est joignable par le reseau qu'une
// fois inscrite ici (un test verifie que la liste suit les liaisons).
var MethodesInterface = []string{
	"AjouterCompte", "AnalyserLettresOutlook", "AnnulerConnexionMicrosoft", "ApercuBlocageOutlook", "ApercuCorbeilleOutlook",
	"ApercuIndesirablesOutlook", "ApercuMessageOutlook", "ApercuSignalement", "ApercuVidageCorbeilleOutlook",
	"ApercuVidageIndesirablesOutlook", "AppliquerBlocagesOutlook", "AttendreConnexionMicrosoft", "BlocagesOutlook",
	"BloquerExpediteursOutlook", "Carte", "ChangerMotDePasse", "ChoisirCompte", "CorbeilleEnCours", "DebloquerExpediteurOutlook",
	"DefinirLangue", "DefinirReglages", "DefinirSynchroAuto", "DemarrerConnexionMicrosoft", "DetailCarte", "DossiersOutlook",
	"EnregistrerSignalSpam", "EnvoyerBlocPurgatoire", "EnvoyerPurgatoire", "Etat", "EtatPurgatoire", "EtatSignalSpam", "Historique",
	"IndexListe", "LancerSynchro", "LettresOutlook", "LibellesGmail", "LignesListe", "MettreALaCorbeille", "MettreALaCorbeilleOutlook",
	"MettreEnIndesirablesOutlook", "ModifierCompte", "NoterActivite", "OublierRechercheTexte", "OublierSignalSpam",
	"OuvrirLienDesinscriptionOutlook", "OuvrirLienLettreOutlook", "PauseSynchro", "PreparerDesinscriptionOutlook", "PrereglagesIMAP",
	"PurgatoireMisDeCote", "RebutGmail", "RechercherTexteOutlook", "ResumeCompte", "RetirerPurgatoire", "SeDesinscrireLettresOutlook",
	"SeDesinscrireOutlook", "SignalerMessages", "SupprimerCompte", "SynchroEnCours", "TerminerConnexionMicrosoft", "TesterConnexion",
	"TesterConnexionIMAP", "TesterConnexionMicrosoft", "TesterSignalSpam", "TotauxRecherche", "VerifierCompteIMAP",
	"VerifierCompteMicrosoft", "Version", "ViderCorbeilleOutlook", "ViderIndesirablesOutlook", "ViderPurgatoire",
}

// delaiArret : temps laisse, a l'arret, aux synchros interrompues et aux
// taches de fond pour finir (caches fermes proprement). Docker accorde dix
// secondes a un conteneur qu'il arrete.
const delaiArret = 4 * time.Second

// DemarrerSansFenetre demarre le moteur sans fenetre Wails. version : celle
// de l'application ("" : version de developpement). emettre recoit les
// evenements destines a l'interface (avancement d'une synchro, fin d'une
// ecriture...) ; il peut etre appele de plusieurs goroutines. ctx borne ce
// que le moteur lance (synchros, veille de la synchro automatique). arreter
// interrompt les synchros en cours, attend au plus delaiArret qu'elles et
// les taches de fond aient fini, puis ferme les caches et le journal.
func DemarrerSansFenetre(ctx context.Context, version string, emettre func(nom string, donnees any)) (a *App, arreter func()) {
	journal := ouvrirJournal()
	a = NewApp()
	if version != "" {
		a.version = version
	}
	log.Printf("Purgatorius %s (moteur de la version web)", a.version)
	ctx, annuler := context.WithCancel(ctx)
	a.ctx = ctx
	a.emettre = emettre
	a.verifierCaches()
	var fond sync.WaitGroup
	fond.Add(2)
	go func() { defer fond.Done(); a.entretenirHistorique() }()
	go func() { defer fond.Done(); a.veilleSynchroAuto(ctx) }()
	return a, func() {
		annuler()
		a.mu.Lock()
		var fins []chan struct{}
		for _, s := range a.synchros {
			s.annuler()
			fins = append(fins, s.fini)
		}
		a.mu.Unlock()
		finFond := make(chan struct{})
		go func() { fond.Wait(); close(finFond) }()
		limite, liberer := context.WithTimeout(context.Background(), delaiArret)
		defer liberer()
		for _, f := range append(fins, finFond) {
			select {
			case <-f:
			case <-limite.Done():
			}
		}
		a.shutdown(ctx)
		if journal != nil {
			log.SetOutput(os.Stderr)
			_ = journal.Close()
		}
	}
}
