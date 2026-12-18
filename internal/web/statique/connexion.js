// Page de connexion de la version web. Rien n'est garde ici : le serveur pose
// le cookie de session, que les scripts ne peuvent pas lire.
(() => {
  const FR = {
    invite: 'Connectez-vous pour continuer',
    utilisateur: 'Identifiant',
    motDePasse: 'Mot de passe',
    entrer: 'Se connecter',
    encours: 'Connexion',
    refus: 'Identifiant ou mot de passe refusé',
    attente: "Trop d'essais. Nouvel essai possible dans {n} s",
    attenteMin: "Trop d'essais. Nouvel essai possible dans {n} min",
    serveur: 'Le serveur ne répond pas. Réessayez dans un instant',
    choixInvite: 'Votre mot de passe est provisoire. Choisissez le vôtre pour continuer',
    nouveau: 'Nouveau mot de passe',
    confirmer: 'Nouveau mot de passe, une seconde fois',
    choisir: 'Enregistrer et entrer',
    court: 'Mot de passe trop court : 8 caractères au moins',
    identique: 'Choisissez un mot de passe différent du mot de passe provisoire',
    differents: 'Les deux saisies du nouveau mot de passe ne sont pas les mêmes',
  };
  const EN = {
    invite: 'Sign in to continue',
    utilisateur: 'Username',
    motDePasse: 'Password',
    entrer: 'Sign in',
    encours: 'Signing in',
    refus: 'Username or password refused',
    attente: 'Too many attempts. You can try again in {n} s',
    attenteMin: 'Too many attempts. You can try again in {n} min',
    serveur: 'The server is not responding. Try again in a moment',
    choixInvite: 'Your password is temporary. Choose your own to continue',
    nouveau: 'New password',
    confirmer: 'New password, once more',
    choisir: 'Save and sign in',
    court: 'Password too short: at least 8 characters',
    identique: 'Choose a password different from the temporary one',
    differents: 'The two entries of the new password do not match',
  };
  const T = (navigator.language || 'fr').toLowerCase().startsWith('fr') ? FR : EN;
  const $ = (id) => document.getElementById(id);
  document.documentElement.lang = T === FR ? 'fr' : 'en';
  $('invite').textContent = T.invite;
  $('etiquette-utilisateur').textContent = T.utilisateur;
  $('etiquette-mot-de-passe').textContent = T.motDePasse;
  $('choix-invite').textContent = T.choixInvite;
  $('etiquette-nouveau').textContent = T.nouveau;
  $('etiquette-confirmer').textContent = T.confirmer;
  $('entrer').textContent = T.entrer;

  const message = $('message');
  const bouton = $('entrer');
  let minuterie = 0;
  // choix : le serveur a reconnu un mot de passe provisoire ; la page demande
  // celui que la personne veut a la place.
  let choix = false;
  const libelle = () => (choix ? T.choisir : T.entrer);
  function dire(texte) { message.textContent = texte; message.hidden = !texte; }
  function demanderChoix(oui) {
    choix = oui;
    $('choix').hidden = !oui;
    $('utilisateur').readOnly = oui;
    $('mot-de-passe').readOnly = oui;
    $('nouveau').required = oui;
    $('confirmer').required = oui;
    if (!oui) { $('nouveau').value = ''; $('confirmer').value = ''; }
    bouton.textContent = libelle();
    if (oui) $('nouveau').focus();
  }
  // Compte a rebours : le bouton revient quand un essai redevient possible.
  function attendre(s) {
    clearInterval(minuterie);
    const fin = Date.now() + s * 1000;
    const tic = () => {
      const reste = Math.ceil((fin - Date.now()) / 1000);
      if (reste <= 0) { clearInterval(minuterie); bouton.disabled = false; dire(''); return; }
      bouton.disabled = true;
      dire(reste > 90 ? T.attenteMin.replace('{n}', Math.ceil(reste / 60)) : T.attente.replace('{n}', reste));
    };
    tic();
    minuterie = setInterval(tic, 1000);
  }
  const entrer = () => location.replace('/');

  // Deja connecte (page ouverte depuis un lien d'un autre site : le cookie
  // n'a pas ete joint a la premiere demande) : droit a l'application.
  fetch('/api/session', { credentials: 'same-origin', cache: 'no-store' }).then((r) => r.json()).then((j) => { if (j && j.ouverte) entrer(); }).catch(() => {});

  $('formulaire').addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (bouton.disabled) return;
    const corps = { utilisateur: $('utilisateur').value, motDePasse: $('mot-de-passe').value };
    if (choix) {
      if ($('nouveau').value !== $('confirmer').value) { dire(T.differents); $('confirmer').focus(); return; }
      if ([...$('nouveau').value].length < 8) { dire(T.court); $('nouveau').focus(); return; }
      corps.nouveau = $('nouveau').value;
    }
    bouton.disabled = true;
    bouton.textContent = T.encours;
    dire('');
    let attente = 0;
    try {
      const r = await fetch('/api/connexion', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Purgatorius': '1' },
        body: JSON.stringify(corps),
      });
      if (r.ok) { entrer(); return; }
      const j = await r.json().catch(() => ({}));
      attente = j.secondes || 0;
      if (r.status === 409 && j.code === 'changer') {
        demanderChoix(true);
      } else if (r.status === 400 && (j.code === 'court' || j.code === 'identique')) {
        dire(T[j.code]);
        $('nouveau').focus();
      } else if (r.status === 401) {
        // Refuse (ou le mot de passe provisoire a change entre-temps) : on
        // repart de la saisie ordinaire.
        demanderChoix(false);
        dire(T.refus);
        $('mot-de-passe').value = '';
        $('mot-de-passe').focus();
      } else if (r.status !== 429) {
        dire(T.serveur);
      }
    } catch (_) {
      dire(T.serveur);
    }
    bouton.textContent = libelle();
    bouton.disabled = false;
    if (attente > 0) attendre(attente);
  });
})();
