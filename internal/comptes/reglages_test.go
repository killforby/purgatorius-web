package comptes

import (
	"encoding/json"
	"testing"
)

// Les reglages absents valent leurs defauts ; une valeur hors des choix
// proposes aussi. Le seuil des expediteurs bloques ne depasse jamais son
// defaut.
func TestReglagesEffectifs(t *testing.T) {
	defauts := Reglages{PeriodeSynchro: 60, PlafondBlocage: 100, LettresMax: 100, HistoriqueJours: 365}
	if e := (Reglages{}).Effectifs(); e != defauts {
		t.Fatalf("defauts : %+v", e)
	}
	if PeriodeSynchroDefaut != 60 || PlafondBlocageDefaut != 100 || LettresMaxDefaut != 100 || HistoriqueJoursDefaut != 365 {
		t.Fatal("les defauts annonces a l'ecran ont change")
	}
	// Chaque choix propose est garde tel quel.
	for _, p := range PeriodesSynchro {
		if e := (Reglages{PeriodeSynchro: p}).Effectifs(); e.PeriodeSynchro != p {
			t.Errorf("periode %d : %d", p, e.PeriodeSynchro)
		}
	}
	for _, p := range PlafondsBlocage {
		if e := (Reglages{PlafondBlocage: p}).Effectifs(); e.PlafondBlocage != p {
			t.Errorf("plafond %d : %d", p, e.PlafondBlocage)
		}
	}
	for _, n := range ChoixLettresMax {
		if e := (Reglages{LettresMax: n}).Effectifs(); e.LettresMax != n {
			t.Errorf("lettres %d : %d", n, e.LettresMax)
		}
	}
	for _, j := range DureesHistorique {
		if e := (Reglages{HistoriqueJours: j}).Effectifs(); e.HistoriqueJours != j {
			t.Errorf("historique %d : %d", j, e.HistoriqueJours)
		}
	}
	// Hors des choix : le defaut.
	hors := Reglages{PeriodeSynchro: 1, PlafondBlocage: 100000, LettresMax: 5000, HistoriqueJours: 7, Theme: "rose", Daltonien: true}
	if e := hors.Effectifs(); e != (Reglages{PeriodeSynchro: 60, PlafondBlocage: 100, LettresMax: 100, HistoriqueJours: 365, Daltonien: true}) {
		t.Fatalf("valeurs hors des choix : %+v", e)
	}
	// Le seuil : de PlafondBlocageMin a PlafondBlocageDefaut, bornes
	// comprises, jamais au-dela ni en dessous.
	for v, want := range map[int]int{-5: 100, 0: 100, 9: 100, 10: 10, 11: 11, 99: 99, 100: 100, 101: 100} {
		if e := (Reglages{PlafondBlocage: v}).Effectifs(); e.PlafondBlocage != want {
			t.Errorf("plafond %d : %d, attendu %d", v, e.PlafondBlocage, want)
		}
	}
	for _, th := range []string{ThemeClair, ThemeSombre} {
		if e := (Reglages{Theme: th}).Effectifs(); e.Theme != th {
			t.Errorf("theme %q : %q", th, e.Theme)
		}
	}
}

// Un registre d'avant les reglages se lit, et un registre sans reglage ne
// s'alourdit pas.
func TestReglagesDansLeRegistre(t *testing.T) {
	var r Registre
	if err := json.Unmarshal([]byte(`{"comptes":[],"langue":"fr"}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Reglages != (Reglages{}) || r.HistoriqueRepris {
		t.Fatalf("registre d'avant : %+v", r)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"comptes":[],"langue":"fr"}` {
		t.Fatalf("registre sans reglage : %s", data)
	}
	r.Reglages = Reglages{PeriodeSynchro: 180, Theme: ThemeSombre}
	data, _ = json.Marshal(r)
	var relu Registre
	if err := json.Unmarshal(data, &relu); err != nil || relu.Reglages != r.Reglages {
		t.Fatalf("aller-retour : %s -> %+v (%v)", data, relu, err)
	}
}
